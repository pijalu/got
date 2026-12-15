// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/transfer"
)

// TestDaemonReportsBannedPeerIPs is the status/statistics half of hostile-peer
// handling: the daemon's torrent client bans the peer that served bytes failing
// a piece hash, and that address appears in both the status snapshot and the
// statistics reply, so an operator can see why a seed stopped answering one
// machine.
//
// The ban is produced by the real library over a real loopback connection: a
// seeder whose payload was corrupted after it verified is the only peer the
// daemon's engine is offered, so it is the one peer that touched the failed
// piece.
func TestDaemonReportsBannedPeerIPs(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Two identical payloads: the honest copy is only here so the hostile one
	// can be corrupted without changing the metainfo's info-hash.
	const size = artifact.PieceLengthFloor*2 + 1234
	goodDir := filepath.Join(root, "good")
	desc := ingestArtifact(t, goodDir, "got-1.bundle", size)
	badDir := filepath.Join(root, "bad")
	if other := ingestArtifact(t, badDir, "got-1.bundle", size); other.InfoHash != desc.InfoHash {
		t.Fatalf("identical payloads hashed to %s and %s", desc.InfoHash, other.InfoHash)
	}
	hostile, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{DataDir: badDir}, desc.Metainfo)
	if err != nil {
		t.Fatalf("seed hostile artifact: %v", err)
	}
	t.Cleanup(hostile.Close)
	corruptPayload(t, filepath.Join(badDir, "got-1.bundle"))

	srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")), WithNetworkPolicy(LoopbackPolicy()))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.engine.Close() })

	header := &gotdv1.RequestHeader{Protocol: ProtocolVersion}
	before, err := srv.Status(ctx, &gotdv1.StatusRequest{Header: header})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(before.GetBannedPeerIps()) != 0 {
		t.Fatalf("a fresh daemon already banned %v", before.GetBannedPeerIps())
	}

	// The daemon's own engine fetches from the hostile seeder: the bytes fail
	// the piece hash and the library bans the peer that served them.
	lease, err := srv.engine.Fetch(ctx, transfer.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      hostile.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    8 * time.Second,
	})
	if err != nil {
		t.Fatalf("engine.Fetch: %v", err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	if _, err := lease.Wait(); err == nil {
		t.Fatal("the daemon fetched corrupted bytes successfully, want the seeder refused")
	}

	status, err := srv.Status(ctx, &gotdv1.StatusRequest{Header: header})
	if err != nil {
		t.Fatalf("Status after the ban: %v", err)
	}
	if !slices.Contains(status.GetBannedPeerIps(), "127.0.0.1") {
		t.Fatalf("status banned_peer_ips = %v, want the corrupt seeder 127.0.0.1", status.GetBannedPeerIps())
	}

	stats, err := srv.Statistics(ctx, &gotdv1.StatisticsRequest{Header: header})
	if err != nil {
		t.Fatalf("Statistics after the ban: %v", err)
	}
	if !slices.Contains(stats.GetBannedPeerIps(), "127.0.0.1") {
		t.Fatalf("statistics banned_peer_ips = %v, want the corrupt seeder 127.0.0.1", stats.GetBannedPeerIps())
	}
}

// corruptPayload flips one byte in the middle of a staged payload, so a seeder
// that already verified it serves bytes that no longer match the metainfo.
func corruptPayload(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded payload: %v", err)
	}
	data[len(data)/2] ^= 0xff
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("corrupt seeded payload: %v", err)
	}
}
