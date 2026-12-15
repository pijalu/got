// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// superSeedPeer starts one loopback peer with BEP 16 in the requested state. The
// data directory is created by the caller's staging when it seeds, or freshly
// here when the peer is a consumer.
func superSeedPeer(t *testing.T, dir string, enabled bool) *torrentx.Peer {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create peer directory: %v", err)
	}
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:    dir,
		ListenAddr: "127.0.0.1:0",
		SuperSeed:  enabled,
	})
	if err != nil {
		t.Fatalf("OpenPeer(%s): %v", dir, err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	return peer
}

// TestSuperSeedIsOptInOnly is the config half of gate H3: super-seeding is off
// unless the caller asks, and the answer status prints is read back from the
// library, not from the request.
func TestSuperSeedIsOptInOnly(t *testing.T) {
	root := t.TempDir()
	desc, staging := stageInDir(t, root, 4096)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	off := superSeedPeer(t, filepath.Join(root, "seeder-off"), false)
	if _, err := off.HoldIn(ctx, staging.Path(), desc.Metainfo); err != nil {
		t.Fatalf("HoldIn(off): %v", err)
	}
	if off.SuperSeeding() {
		t.Fatal("super-seeding is on without being requested")
	}

	on := superSeedPeer(t, filepath.Join(root, "seeder-on"), true)
	if _, err := on.HoldIn(ctx, staging.Path(), desc.Metainfo); err != nil {
		t.Fatalf("HoldIn(on): %v", err)
	}
	if !on.SuperSeeding() {
		t.Fatal("super-seeding is off after being requested")
	}
}

// TestSuperSeedClearedOnDropAndClose is the reversibility half of the gate: the
// mode belongs to the torrent, so a peer that forgets a torrent — or stops —
// must leave nothing of it behind for a later registration to inherit.
func TestSuperSeedClearedOnDropAndClose(t *testing.T) {
	root := t.TempDir()
	desc, staging := stageInDir(t, root, 4096)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	peer := superSeedPeer(t, filepath.Join(root, "seeder"), true)
	if _, err := peer.HoldIn(ctx, staging.Path(), desc.Metainfo); err != nil {
		t.Fatalf("HoldIn: %v", err)
	}
	if !peer.SuperSeeding() {
		t.Fatal("super-seeding is off after being requested")
	}
	if !peer.Drop(desc.InfoHash) {
		t.Fatal("Drop did not find the held torrent")
	}
	if peer.SuperSeeding() {
		t.Fatal("a dropped torrent is still super-seeding")
	}
	// Re-registering the same bytes puts the policy back: dropping one
	// registration is not a way to lose the switch the operator asked for.
	if _, err := peer.HoldIn(ctx, staging.Path(), desc.Metainfo); err != nil {
		t.Fatalf("HoldIn after Drop: %v", err)
	}
	if !peer.SuperSeeding() {
		t.Fatal("a re-registered torrent is not super-seeding")
	}
	if err := peer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if peer.SuperSeeding() {
		t.Fatal("a closed peer still holds a super-seeding torrent")
	}
}

// TestSuperSeedFeedsTwoConsumers is the transfer half of gate H3: one super-seed
// publisher feeds two consumers that both complete and verify. Upload counts are
// deliberately not asserted — super-seeding is a volume policy implemented by
// piece offers, and a counter would pin timing rather than the contract.
//
// The consumers also know each other, because BEP 16 assumes a swarm and not a
// star: the publisher offers a peer the next piece only once another peer is
// seen holding the offered one, so consumers that can never exchange pieces
// would wait for offers that never come. One connection between them carries
// pieces both ways, and no PEX is involved — LoopbackConfig disables it, so the
// address is handed over explicitly rather than discovered.
func TestSuperSeedFeedsTwoConsumers(t *testing.T) {
	root := t.TempDir()
	desc, staging := stageInDir(t, root, artifact.PieceLengthFloor*3+7919)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()

	publisher, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{
		DataDir:    staging.Path(),
		ListenAddr: "127.0.0.1:0",
		SuperSeed:  true,
	}, desc.Metainfo)
	if err != nil {
		t.Fatalf("SeedWithPeerConfig: %v", err)
	}
	t.Cleanup(publisher.Close)
	if !publisher.SuperSeeding() {
		t.Fatal("the publisher does not report super-seeding")
	}
	hints := publisher.Addrs()
	if len(hints) == 0 {
		t.Fatal("publisher reported no dialable address")
	}

	first := superSeedPeer(t, filepath.Join(root, "consumer-a"), false)
	errs := make(chan error, 2)
	fetch := func(peer *torrentx.Peer, dir string, peers []string) {
		path, err := peer.Fetch(ctx, torrentx.FetchSpec{
			Metainfo:   desc.Metainfo,
			Peers:      peers,
			WantSHA256: desc.SHA256,
			Timeout:    120 * time.Second,
		})
		if err == nil && path != filepath.Join(dir, desc.Name) {
			err = os.ErrNotExist
		}
		errs <- err
	}
	go fetch(first, filepath.Join(root, "consumer-a"), hints)
	if err := waitForPeers(first, desc.InfoHash, 2); err != nil {
		t.Fatalf("the first consumer never reached the publisher: %v", err)
	}

	// The second consumer is told about the first as well, so the two can
	// redistribute: that is the swarm super-seeding meters uploads into.
	second := superSeedPeer(t, filepath.Join(root, "consumer-b"), false)
	secondHints := append(append([]string(nil), hints...), first.ListenAddrs()...)
	go fetch(second, filepath.Join(root, "consumer-b"), secondHints)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("a consumer did not complete a verified transfer: %v", err)
		}
	}
	// The switch survives the swarm it served: it is a mode, not a one-shot
	// flag, and status reports it for as long as the publisher seeds.
	if !publisher.SuperSeeding() {
		t.Fatal("the publisher stopped reporting super-seeding after serving the swarm")
	}
}

// waitForPeers blocks until the peer holds a connection for the torrent, so a
// test hand-over of addresses happens between peers that are both online. It is
// setup, not an assertion about transfer timing.
func waitForPeers(peer *torrentx.Peer, infoHash string, seconds int) error {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for time.Now().Before(deadline) {
		if peer.ActivePeers(infoHash) > 0 {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return context.DeadlineExceeded
}
