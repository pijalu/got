// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch_test

import (
	"context"
	"errors"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/torrentx"
)

// Chunk sizes for the parallel proof. Four incompressible commits give four
// chunks; each chunk is served by its own seeder capped at parallelCapBytes, so a
// serial fetch cannot finish faster than the sum over the chunks.
const (
	parallelBlobBytes = 400 << 10
	parallelCommits   = 4
	parallelCapBytes  = 128 << 10
)

// TestFetchTransfersChunksInParallel is the acceptance test for issue #130: a
// repository whose chunks are served by separate, capped seeders finishes far
// faster than the serial sum of those chunks. The fixed serial loop could not
// pass it — it would need every chunk's capped transfer time added together.
func TestFetchTransfersChunksInParallel(t *testing.T) {
	fx := newParallelFixture(t)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	started := time.Now()
	result, err := fetch.Fetch(ctx, fetch.Options{
		CacheDir: fx.cacheRoot,
		Source:   pointer.FileResolver{Path: fx.pointerPath},
		Peers:    fx.peers,
		Timeout:  60 * time.Second,
	})
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("fetch from %d capped chunk seeders: %v", len(fx.chunks), err)
	}
	t.Cleanup(result.Close)

	serial := fx.serialFloor
	if elapsed >= serial*3/5 {
		t.Fatalf("fetch of %d chunks took %s; serial would need %s at %d B/s per seeder, "+
			"so the chunks were not transferred in parallel",
			len(fx.chunks), elapsed, serial, parallelCapBytes)
	}
	if head := strings.TrimSpace(gittest.Git(t, result.MirrorDir, "rev-parse", "HEAD")); head != fx.head {
		t.Fatalf("mirror HEAD = %s, want %s", head, fx.head)
	}
	t.Logf("%d chunks fetched in %s (serial floor %s)", len(fx.chunks), elapsed, serial)
}

// TestFetchFailsOnInactivityNotOnTheClock proves the other half of the deadline:
// a fetch that moves nothing fails because its window closed on silence, and it
// fails when the window closes rather than when some larger clock happens to run
// out. The error says so out loud instead of reporting a cancelled context.
func TestFetchFailsOnInactivityNotOnTheClock(t *testing.T) {
	f := newFixture(t)
	// Nobody answers the pointer's addresses: the run can only wait.
	f.seeder.Seeder.Close()
	const window = 2 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	started := time.Now()
	_, err := fetch.Fetch(ctx, fetch.Options{
		CacheDir: f.cacheRoot,
		Source:   pointer.FileResolver{Path: f.pointerPath},
		Timeout:  window,
	})
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("a fetch with no reachable peer succeeded")
	}
	if !errors.Is(err, fetch.ErrStalled) {
		t.Fatalf("stalled fetch = %v, want it to report ErrStalled", err)
	}
	if elapsed < window {
		t.Fatalf("fetch failed after %s, before its %s inactivity window elapsed", elapsed, window)
	}
	if elapsed > window+30*time.Second {
		t.Fatalf("fetch stalled for %s with a %s window, so it did not fail on inactivity", elapsed, window)
	}
	if !strings.Contains(err.Error(), window.String()) {
		t.Fatalf("stalled fetch = %q, want the %s window named", err, window)
	}
	t.Logf("stalled fetch failed after %s (window %s): %v", elapsed, window, err)
}

// parallelFixture is a publication whose chunks are served by separate seeders,
// each capped so that a serial fetch would have to pay for every chunk in turn.
type parallelFixture struct {
	cacheRoot   string
	pointerPath string
	head        string
	chunks      []int64
	peers       []string
	// serialFloor is how long the chunks take if they are transferred one after
	// another at their seeder's cap.
	serialFloor time.Duration
}

func newParallelFixture(t *testing.T) *parallelFixture {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, "source")
	gittest.InitWorktree(t, repoDir, "main")
	for i := 0; i < parallelCommits; i++ {
		gittest.Commit(t, repoDir, "blob"+itoa(i)+".bin", incompressible(parallelBlobBytes, i),
			"commit "+itoa(i))
	}
	head := gittest.Head(t, repoDir)
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	pointerPath := filepath.Join(root, "pointer.json")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	result, err := publish.Publish(ctx, publish.Options{
		RepoPath:    repoDir,
		PointerPath: pointerPath,
		ListenAddr:  "127.0.0.1:0",
		ChunkBytes:  64 << 10,
		Now:         func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if len(result.Chunks) < 2 {
		t.Fatalf("the publication planned %d chunk(s), so it proves nothing about parallel chunk fetch",
			len(result.Chunks))
	}
	// Each chunk gets its own seeder, capped: the swarm is what limits the run now.
	dataDir := publish.DataDir(state.PublisherDir(gitDir))
	fx := &parallelFixture{cacheRoot: filepath.Join(root, "cache"), pointerPath: pointerPath, head: head}
	var total int64
	for _, chunk := range result.Chunks {
		seeder, err := torrentx.SeedWithLimits(ctx, dataDir, "127.0.0.1:0",
			torrentx.Limits{UploadBytesPerSecond: parallelCapBytes}, nil, false, false, "", chunk.Metainfo)
		if err != nil {
			t.Fatalf("seed chunk %s: %v", chunk.Name, err)
		}
		t.Cleanup(seeder.Close)
		addrs := seeder.Addrs()
		if len(addrs) == 0 {
			t.Fatalf("seeder for chunk %s reports no address", chunk.Name)
		}
		fx.peers = append(fx.peers, addrs[0])
		fx.chunks = append(fx.chunks, chunk.Size)
		total += chunk.Size
	}
	// The publisher's own seeder is unlimited, so it must not be one of the hints:
	// the capped per-chunk seeders are the whole swarm this run may use.
	result.Seeder.Close()
	fx.serialFloor = time.Duration(float64(total) / float64(parallelCapBytes) * float64(time.Second))
	return fx
}

// incompressible returns size deterministic bytes that pack badly, so Git cannot
// shrink the repository below the size the chunk plan is built for.
func incompressible(size, salt int) string {
	out := make([]byte, size)
	rng := rand.New(rand.NewSource(int64(salt) + 1))
	if _, err := rng.Read(out); err != nil {
		panic(err)
	}
	return string(out)
}
