// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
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
	if _, err = second.Hold(context.Background(), descB.Metainfo); err != nil {
		t.Fatalf("second publisher local Hold failed on relay route conflict: %v", err)
	}
	if got := second.RelayRouteConflicts(); got != 2 {
		t.Fatalf("second publisher RelayRouteConflicts = %d, want 2 conflicted wire routes", got)
	}
	requireRelayAdvertisement(t, second, endpoint, false)
	_, connected, registered := second.RelayState()
	if !connected || registered != 0 {
		t.Fatalf("conflicted second publisher RelayState = connected %t registered %d, want connected true, 0 routes held", connected, registered)
	}
	waitForRelayIdleRoutes(t, server, 2)

	_ = first.Close()
	requirePeerReclaimsRelayRoutes(t, second, server, endpoint)
}

func requirePeerReclaimsRelayRoutes(t *testing.T, peer *Peer, server *gotrelay.Server, endpoint string) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		_, _, registered := peer.RelayState()
		if peer.RelayRouteConflicts() == 0 && registered == 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, _, registered := peer.RelayState()
	if got := peer.RelayRouteConflicts(); got != 0 || registered != 2 {
		t.Fatalf("after victim disconnect conflicts=%d registered=%d, want automatic recovery to 0 conflicts and 2 routes", got, registered)
	}
	requireRelayAdvertisement(t, peer, endpoint, true)
	waitForRelayIdleRoutes(t, server, 2)
}

// TestPeerFetchWithRelayConflictStillFetchesAndReportsConflict proves a peer
// fetching an infohash that another session already publishes on its configured
// relay still completes the fetch (track never fails data on a route conflict)
// and reports the conflict instead of advertising an unowned relay route.
func TestPeerFetchWithRelayConflictStillFetchesAndReportsConflict(t *testing.T) {
	root := t.TempDir()
	server := startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"})
	artifacts, err := artifact.NewDir(filepath.Join(root, "publisher"))
	if err != nil {
		t.Fatal(err)
	}
	desc := stageHybridRelayPayload(t, artifacts, root, "fetch-conflict", 23)
	endpoint := server.Addr().String()

	victim, err := OpenPeer(PeerConfig{DataDir: artifacts.Path(), RelayEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	defer victim.Close()
	if _, err := victim.Hold(context.Background(), desc.Metainfo); err != nil {
		t.Fatalf("victim Hold: %v", err)
	}
	port, err := victim.Port()
	if err != nil {
		t.Fatal(err)
	}
	identity, err := NewIdentity(desc.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}

	consumer, err := OpenPeer(PeerConfig{
		DataDir:       filepath.Join(root, "consumer"),
		RelayEndpoint: endpoint,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	_, _, path, err := consumer.FetchByInfoHash(context.Background(), FetchSpec{
		Identity:   identity,
		Peers:      []string{net.JoinHostPort("127.0.0.1", strconv.Itoa(port))},
		WantSHA256: desc.SHA256,
		Timeout:    30 * time.Second,
	})
	if err != nil {
		t.Fatalf("fetch failed because peer's relay route conflicted with victim: %v", err)
	}
	gotBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantBytes, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, wantBytes) {
		t.Fatal("fetched bytes differ from published artifact")
	}
	if consumer.RelayRouteConflicts() == 0 {
		t.Fatal("consumer track conflict was not recorded in RelayRouteConflicts")
	}
	requireRelayAdvertisement(t, consumer, endpoint, false)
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

func waitPeerReclaimRoute(t *testing.T, _ context.Context, pub *gotrelay.Publisher, _ [20]byte) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if pub.RouteConflicts() == 0 && pub.Registered() == 2 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("conflicted route was not reclaimed automatically after victim close: conflicts=%d registered=%d",
		pub.RouteConflicts(), pub.Registered())
}
