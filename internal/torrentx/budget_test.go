// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// budgetChunks is how many chunk torrents one client mounts in these tests, and
// budgetPeers is the client-wide budget it is given: two connections per chunk, six
// for the whole process, which is the shape a hundred-chunk publication has.
const (
	budgetChunks = 3
	budgetPeers  = 6
	// budgetLeechers is chosen above the budget, so a client that only capped each
	// torrent at the budget would admit twice as many connections as it was told to.
	budgetLeechers = 12
)

// TestPeerBudgetSplitsAcrossTheMountedChunkTorrents proves the client-wide budget is
// derived across the torrents a seeder actually holds: the same bucket divided by the
// mounted count, on every torrent. Before this, a per-torrent cap multiplied by the chunk
// count, so a 100-chunk publication under --max-peers 20 permitted 2000 connections.
func TestPeerBudgetSplitsAcrossTheMountedChunkTorrents(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	dataDir, metainfos := stageChunks(t, root, budgetChunks, 32<<10)
	seeder, err := torrentx.SeedWithLimits(ctx, dataDir, "127.0.0.1:0",
		torrentx.Limits{TotalPeers: budgetPeers}, nil, false, false, "", metainfos...)
	if err != nil {
		t.Fatalf("SeedWithLimits: %v", err)
	}
	t.Cleanup(seeder.Close)

	hashes := seeder.SeededInfoHashes()
	if len(hashes) != budgetChunks {
		t.Fatalf("seeded %d torrents, want %d", len(hashes), budgetChunks)
	}
	wantCap := budgetPeers / budgetChunks
	for _, hash := range hashes {
		if got := seeder.PeerCap(hash); got != wantCap {
			t.Fatalf("torrent %s holds a cap of %d, want %d (a %d-peer budget over %d torrents)",
				hash, got, wantCap, budgetPeers, budgetChunks)
		}
	}
	budget := seeder.PeerBudget()
	if budget.TotalPeers != budgetPeers || budget.Torrents != budgetChunks || budget.PerTorrent != wantCap {
		t.Fatalf("PeerBudget = %+v, want %d total over %d torrents at %d each",
			budget, budgetPeers, budgetChunks, wantCap)
	}
	if budget.Effective > budgetPeers {
		t.Fatalf("the effective global number is %d, above the %d-peer budget", budget.Effective, budgetPeers)
	}
}

// TestPeerBudgetGrowsPerTorrentCapsWhenATorrentIsDropped proves the derivation runs on
// Drop too: retiring a torrent hands its share back to the ones that remain, instead of
// leaving the client capped as if it still held everything it once did.
func TestPeerBudgetGrowsPerTorrentCapsWhenATorrentIsDropped(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	dataDir, metainfos := stageChunks(t, root, budgetChunks, 16<<10)
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:    dataDir,
		ListenAddr: "127.0.0.1:0",
		Limits:     torrentx.Limits{TotalPeers: budgetPeers},
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	held := make([]string, 0, len(metainfos))
	for _, miBytes := range metainfos {
		info, err := peer.Hold(ctx, miBytes)
		if err != nil {
			t.Fatalf("Hold: %v", err)
		}
		held = append(held, info.InfoHash)
	}
	if got := peer.PeerCap(held[0]); got != budgetPeers/budgetChunks {
		t.Fatalf("cap with %d torrents mounted is %d, want %d", budgetChunks, got, budgetPeers/budgetChunks)
	}
	if !peer.Drop(held[0]) {
		t.Fatalf("Drop(%s) reported it held no such torrent", held[0])
	}
	remaining := budgetChunks - 1
	wantCap := budgetPeers / remaining
	for _, hash := range held[1:] {
		if got := peer.PeerCap(hash); got != wantCap {
			t.Fatalf("after the drop, torrent %s holds a cap of %d, want %d (%d peers over %d torrents)",
				hash, got, wantCap, budgetPeers, remaining)
		}
	}
	if budget := peer.PeerBudget(); budget.Torrents != remaining || budget.PerTorrent != wantCap {
		t.Fatalf("PeerBudget after the drop = %+v, want %d torrents at %d each", budget, remaining, wantCap)
	}
}

// TestPeerBudgetBoundsObservedConnections is the loopback claim: many consumers hammer a
// seeder holding several chunk torrents under one client-wide budget, every consumer still
// verifies, and the connections the seeder holds at any instant stay inside the budget.
// Per-torrent capping alone fails this test by admitting twice the budget.
func TestPeerBudgetBoundsObservedConnections(t *testing.T) {
	if testing.Short() {
		t.Skip("the budget test starts twelve consumers")
	}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	dataDir, metainfos := stageChunks(t, root, budgetChunks, 64<<10)
	seeder, err := torrentx.SeedWithLimits(ctx, dataDir, "127.0.0.1:0",
		torrentx.Limits{TotalPeers: budgetPeers}, nil, false, false, "", metainfos...)
	if err != nil {
		t.Fatalf("SeedWithLimits: %v", err)
	}
	t.Cleanup(seeder.Close)
	hashes := seeder.SeededInfoHashes()
	addrs := seeder.Addrs()

	stopSampling := sampleEstablished(seeder, hashes)
	failures := runBudgetLeechers(ctx, root, addrs, metainfos)
	peaks, totals := stopSampling()

	if len(failures) != 0 {
		t.Fatalf("%d of %d consumers could not verify under a %d-peer budget:\n%v",
			len(failures), budgetLeechers, budgetPeers, failures)
	}
	for i, hash := range hashes {
		if cap := seeder.PeerCap(hash); peaks[i] > cap {
			t.Fatalf("torrent %s held %d connections at once, its cap is %d", hash, peaks[i], cap)
		}
	}
	for _, total := range totals {
		if total > budgetPeers {
			t.Fatalf("the seeder held %d established connections at once, above its %d-peer budget (samples %v)",
				total, budgetPeers, totals)
		}
	}
	if len(totals) == 0 {
		t.Fatal("no connections were sampled, so the budget was never measured")
	}
	t.Logf("per-torrent peaks %v, total peak %d, budget %d, %d consumers verified in %d samples",
		peaks, maxOf(totals), budgetPeers, budgetLeechers, len(totals))
}

// sampleEstablished watches every mounted torrent's connection count while traffic moves
// and answers, when stopped, the peak each torrent reached and every total sampled. A cap
// is only trustworthy if it holds while transfers are in flight, so the measurement is
// taken during them, not before or after.
func sampleEstablished(seeder *torrentx.Seeder, hashes []string) func() ([]int, []int) {
	peaks := make([]int, len(hashes))
	totals := make([]int, 0, 256)
	var mu sync.Mutex
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				total := 0
				mu.Lock()
				for i, hash := range hashes {
					n := seeder.ActivePeers(hash)
					if n > peaks[i] {
						peaks[i] = n
					}
					total += n
				}
				totals = append(totals, total)
				mu.Unlock()
			}
		}
	}()
	return func() ([]int, []int) {
		close(done)
		<-stopped
		mu.Lock()
		defer mu.Unlock()
		return append([]int(nil), peaks...), append([]int(nil), totals...)
	}
}

// maxOf is the largest sample, which is the concurrency the seeder actually reached.
func maxOf(samples []int) int {
	peak := 0
	for _, n := range samples {
		if n > peak {
			peak = n
		}
	}
	return peak
}

// runBudgetLeechers downloads one chunk per consumer, all at once, and reports the
// failures. Each consumer spreads over the chunks so every torrent in the budget is
// under pressure at the same time, and one gate releases them together so the
// concurrency is real rather than a coincidence of scheduling.
func runBudgetLeechers(ctx context.Context, root string, addrs []string, metainfos [][]byte) []string {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		failures []string
	)
	gate := make(chan struct{})
	for i := 0; i < budgetLeechers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-gate
			dir := filepath.Join(root, fmt.Sprintf("leecher-%d", i))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				mu.Lock()
				failures = append(failures, fmt.Sprintf("consumer %d: %v", i, err))
				mu.Unlock()
				return
			}
			_, err := torrentx.Download(ctx, torrentx.DownloadSpec{
				DataDir:  dir,
				Metainfo: metainfos[i%len(metainfos)],
				Peers:    addrs,
				Timeout:  120 * time.Second,
			})
			if err != nil {
				mu.Lock()
				failures = append(failures, fmt.Sprintf("consumer %d: %v", i, err))
				mu.Unlock()
			}
		}(i)
	}
	close(gate)
	wg.Wait()
	return failures
}

// stageChunks stages count artifacts into one directory, the way a publication stages its
// chunk packs: every one of them becomes its own torrent on the one client that serves them.
func stageChunks(t *testing.T, root string, count, size int) (string, [][]byte) {
	t.Helper()
	staging, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatalf("NewDir: %v", err)
	}
	metainfos := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("chunk-%02d.bundle", i)
		src := filepath.Join(root, name)
		data := make([]byte, size)
		for j := range data {
			data[j] = byte((j*31 + i*7) % 251)
		}
		if err := os.WriteFile(src, data, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		desc, err := staging.Ingest(src, name)
		if err != nil {
			t.Fatalf("Ingest %s: %v", name, err)
		}
		metainfos = append(metainfos, desc.Metainfo)
	}
	return staging.Path(), metainfos
}
