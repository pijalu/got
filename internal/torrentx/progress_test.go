// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/torrentx"
)

func TestFetchReportsRealTransferCountersAndVerification(t *testing.T) {
	const size = 512 << 10
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	bundle, _, dataDir := stageOne(t, root, size)
	seeder, err := torrentx.SeedWithLimits(ctx, dataDir, "127.0.0.1:0",
		torrentx.Limits{UploadBytesPerSecond: 128 << 10}, nil, false, false, "", bundle.Metainfo)
	if err != nil {
		t.Fatalf("SeedWithLimits: %v", err)
	}
	t.Cleanup(seeder.Close)
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{DataDir: filepath.Join(root, "download")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })

	observed := fetchObserved(t, ctx, peer, bundle, seeder.Addrs())
	assertTransferEvents(t, observed, size)

	// A second fetch consumes the verified local artifact. It must not invent a
	// second network transfer just to make a progress display look busy.
	cached := fetchObserved(t, ctx, peer, bundle, seeder.Addrs())
	for _, event := range cached {
		if event.Phase == "downloading artifact" && event.Completed > 0 {
			t.Fatalf("cached artifact fabricated network progress: %#v", event)
		}
	}
}

func fetchObserved(t *testing.T, ctx context.Context, peer *torrentx.Peer, desc artifact.Descriptor, peers []string) []progress.Event {
	t.Helper()
	events := make(chan progress.Event, 128)
	transferCtx := progress.WithFunc(ctx, func(event progress.Event) { events <- event })
	done := make(chan error, 1)
	go func() {
		_, err := peer.Fetch(transferCtx, torrentx.FetchSpec{Metainfo: desc.Metainfo, WantSHA256: desc.SHA256, Peers: peers})
		done <- err
	}()
	var observed []progress.Event
	for {
		select {
		case event := <-events:
			observed = append(observed, event)
		case err := <-done:
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			for len(events) > 0 {
				observed = append(observed, <-events)
			}
			return observed
		case <-ctx.Done():
			t.Fatalf("Fetch did not finish: %v", ctx.Err())
		}
	}
}

func assertTransferEvents(t *testing.T, observed []progress.Event, size int64) {
	t.Helper()
	changing := slices.ContainsFunc(observed, func(event progress.Event) bool {
		return event.Phase == "downloading artifact" && event.Completed > 0 && event.Completed < event.Total && event.Total == size
	})
	final := slices.ContainsFunc(observed, func(event progress.Event) bool {
		return event.Phase == "downloading artifact" && event.Final && event.Completed == size && event.Total == size
	})
	verified := slices.ContainsFunc(observed, func(event progress.Event) bool { return event.Phase == "verified artifact" })
	activePeers := slices.ContainsFunc(observed, func(event progress.Event) bool {
		return event.Phase == "downloading artifact" && event.Peers > 0
	})
	if !changing || !final || !verified || !activePeers {
		t.Fatalf("changing bytes = %v, final bytes = %v, verification = %v, active peers = %v; events = %#v", changing, final, verified, activePeers, observed)
	}
}
