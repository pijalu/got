// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
)

// TestPeerSecondPublisherRouteConflictOnPublicRelay proves a second local Peer
// (separate TCP session, no key) cannot co-register an infohash held by another
// publisher on a public relay, and does not advertise the relay hint for it.
func TestPeerSecondPublisherRouteConflictOnPublicRelay(t *testing.T) {
	root := t.TempDir()
	server := startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"})
	artifacts, err := artifact.NewDir(filepath.Join(root, "publisher-a"))
	if err != nil {
		t.Fatal(err)
	}
	desc := stageHybridRelayPayload(t, artifacts, root, "public-conflict", 17)
	endpoint := server.Addr().String()

	first, err := OpenPeer(PeerConfig{DataDir: artifacts.Path(), RelayEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	if _, err := first.Hold(context.Background(), desc.Metainfo); err != nil {
		t.Fatalf("first publisher Hold: %v", err)
	}
	waitForRelayIdleRoutes(t, server, 2)

	artifactsB, err := artifact.NewDir(filepath.Join(root, "publisher-b"))
	if err != nil {
		t.Fatal(err)
	}
	descB, err := artifactsB.IngestHybrid(desc.Path, filepath.Base(desc.Path))
	if err != nil {
		t.Fatal(err)
	}
	second, err := OpenPeer(PeerConfig{
		DataDir:       artifactsB.Path(),
		RelayEndpoint: endpoint,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	_, err = second.Hold(context.Background(), descB.Metainfo)
	if err == nil || !strings.Contains(err.Error(), "route conflict") {
		t.Fatalf("second publisher Hold on held infohash = %v, want explicit route conflict error", err)
	}
	requireRelayAdvertisement(t, second, endpoint, false)
	_, connected, _ := second.RelayState()
	if connected {
		t.Fatal("refused second publisher reported relay connected")
	}
	waitForRelayIdleRoutes(t, server, 2)
}

func TestPeerRelayRouteConflictsGaugeTracksConflictedWorkers(t *testing.T) {
	server := startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"})
	endpoint := server.Addr().String()
	ctx := context.Background()

	victim, err := gotrelay.DialPublisher(ctx, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer victim.Close()
	conflictHash := [20]byte{0x71, 1}
	if err := victim.Register(ctx, conflictHash); err != nil {
		t.Fatal(err)
	}

	pub, err := gotrelay.DialPublisher(ctx, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()
	healthyHash := [20]byte{0x72, 2}
	if err := pub.Register(ctx, healthyHash); err != nil {
		t.Fatal(err)
	}
	if err := pub.Register(ctx, conflictHash); !gotrelay.IsRouteConflict(err) {
		t.Fatalf("conflicted registration error = %v, want route conflict", err)
	}

	peer := &Peer{relayEndpoint: endpoint}
	peer.liveRelay.Store(pub)
	if got := peer.RelayRouteConflicts(); got != 1 {
		t.Fatalf("Peer.RelayRouteConflicts = %d, want 1", got)
	}
	gotEndpoint, connected, registered := peer.RelayState()
	if gotEndpoint != endpoint || !connected || registered != 1 {
		t.Fatalf("conflicted sibling route degraded healthy relay session: %q %t %d", gotEndpoint, connected, registered)
	}

	victim.Close()
	waitPeerReclaimRoute(t, ctx, pub, conflictHash)
	if got := peer.RelayRouteConflicts(); got != 0 {
		t.Fatalf("Peer.RelayRouteConflicts after recovery = %d, want 0", got)
	}
}

func waitPeerReclaimRoute(t *testing.T, ctx context.Context, pub *gotrelay.Publisher, hash [20]byte) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		err := pub.Register(ctx, hash)
		if err == nil {
			return
		}
		if !gotrelay.IsRouteConflict(err) {
			t.Fatalf("registration after victim close = %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("route was not released after victim close")
}
