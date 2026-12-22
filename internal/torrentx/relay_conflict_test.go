// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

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
