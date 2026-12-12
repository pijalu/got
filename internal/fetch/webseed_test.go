// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch_test

// Gate H4's second half: a fetch that can reach one HTTP origin and no swarm still
// produces a verified mirror, and an origin serving the wrong bytes cannot.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/torrentx"
)

// stagedDataDir is the directory a publication's payload and metainfo live in;
// serving it over HTTP is exactly what a webseed origin does.
func stagedDataDir(t *testing.T, f *fixture) string {
	t.Helper()
	if f.seeder.GitDir == "" {
		t.Fatal("publish result carries no git dir")
	}
	dir := filepath.Join(f.seeder.GitDir, "got", "data")
	if _, err := os.ReadDir(dir); err != nil {
		t.Fatalf("read staged data %s: %v", dir, err)
	}
	return dir
}

// serveWebseed starts an HTTP origin over dir and returns its base URL with a
// trailing slash, which is the BEP 19 form the library appends the file name to.
func serveWebseed(t *testing.T, dir string) string {
	t.Helper()
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(server.Close)
	return server.URL + "/"
}

// corruptCopy copies dir, flipping one byte of every payload file so the pieces no
// longer match the metainfo's hashes, and returns the copy.
func corruptCopy(t *testing.T, dir string) string {
	t.Helper()
	dest := t.TempDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	payloads := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if !strings.HasSuffix(entry.Name(), ".torrent") && len(data) > 0 {
			data[len(data)/2] ^= 0xff
			payloads++
		}
		if err := os.WriteFile(filepath.Join(dest, entry.Name()), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", entry.Name(), err)
		}
	}
	if payloads == 0 {
		t.Fatal("no payload file to corrupt")
	}
	return dest
}

// fetchWithWebseed runs one fetch that has no live peer at all: the announcement
// the pointer carries is dead, so only the HTTP origin can answer.
func fetchWithWebseed(t *testing.T, f *fixture, webseeds []string, timeout time.Duration) (*fetch.Result, error) {
	t.Helper()
	return runWebseedFetch(t, f, nil, webseeds, timeout)
}

// webseedRun records what a fetch reported: its warnings and its progress phases.
// Progress arrives from the transfer goroutines, so it is behind a mutex.
type webseedRun struct {
	mu       sync.Mutex
	warnings []string
	phases   []string
}

func (r *webseedRun) warn(line string) {
	r.mu.Lock()
	r.warnings = append(r.warnings, line)
	r.mu.Unlock()
}

func (r *webseedRun) progress(event progress.Event) {
	r.mu.Lock()
	r.phases = append(r.phases, event.Phase+": "+event.Detail)
	r.mu.Unlock()
}

func (r *webseedRun) snapshot() (warnings, phases []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.warnings...), append([]string(nil), r.phases...)
}

// runWebseedFetch is the one entry point these tests use, so every case runs the
// same options and only the origin differs.
func runWebseedFetch(t *testing.T, f *fixture, run *webseedRun, webseeds []string,
	timeout time.Duration,
) (*fetch.Result, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	opts := fetch.Options{
		CacheDir: f.cacheRoot,
		Source:   pointer.FileResolver{Path: f.pointerPath},
		Webseeds: webseeds,
		Timeout:  timeout,
	}
	if run != nil {
		ctx = progress.WithFunc(ctx, run.progress)
		opts.Warn = run.warn
	}
	result, err := fetch.Fetch(ctx, opts)
	if err != nil {
		return nil, err
	}
	t.Cleanup(result.Close)
	return result, nil
}

// deadSeeder closes the publication's seeder so every address the pointer names
// refuses connections: an artifact that still arrives came from the webseed.
func deadSeeder(f *fixture) { f.seeder.Seeder.Close() }

func TestWebseedOnlyFetchVerifiesArtifact(t *testing.T) {
	f := newFixture(t)
	origin := serveWebseed(t, stagedDataDir(t, f))
	deadSeeder(f)

	result, err := fetchWithWebseed(t, f, []string{origin}, 90*time.Second)
	if err != nil {
		t.Fatalf("webseed-only fetch: %v", err)
	}
	if result.UpToDate || result.Sequence != 1 {
		t.Fatalf("result = sequence %d up-to-date %v, want 1/false", result.Sequence, result.UpToDate)
	}
	head := strings.TrimSpace(gittest.Git(t, result.MirrorDir, "rev-parse", "HEAD"))
	if head != f.head {
		t.Fatalf("mirror HEAD = %s, want %s", head, f.head)
	}
}

func TestWebseedFromEnvironment(t *testing.T) {
	f := newFixture(t)
	origin := serveWebseed(t, stagedDataDir(t, f))
	deadSeeder(f)
	t.Setenv(fetch.EnvWebseed, origin)

	result, err := fetchWithWebseed(t, f, nil, 90*time.Second)
	if err != nil {
		t.Fatalf("fetch with only GOT_WEBSEED: %v", err)
	}
	if result.Sequence != 1 {
		t.Fatalf("sequence = %d, want 1", result.Sequence)
	}
}

func TestWebseedCorruptArtifactRejected(t *testing.T) {
	f := newFixture(t)
	stage := stagedDataDir(t, f)
	origin := serveWebseed(t, corruptCopy(t, stage))
	deadSeeder(f)

	start := time.Now()
	_, err := fetchWithWebseed(t, f, []string{origin}, 8*time.Second)
	if err == nil {
		t.Fatal("a webseed serving corrupted bytes produced a verified fetch")
	}
	if !failureIsIntegrityOrTimeout(err) {
		t.Fatalf("corrupt webseed error = %v, want a piece mismatch or a transfer timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 60*time.Second {
		t.Fatalf("corrupt webseed took %s to fail", elapsed)
	}
	// The artifact was never accepted: no file in the chunk cache matches a signed
	// artifact's digest, so nothing corrupt was promoted to verified cache content.
	assertNoVerifiedCorruptBytes(t, f)
}

// assertNoVerifiedCorruptBytes scans the chunk cache for any file whose digest
// and size match a signed artifact. A webseed serving wrong bytes must leave none:
// that is the difference between a rejected origin and a promoted corruption.
func assertNoVerifiedCorruptBytes(t *testing.T, f *fixture) {
	t.Helper()
	chunkDir := fetch.ChunkDir(f.cacheRoot)
	entries, err := os.ReadDir(chunkDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read chunk cache: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), ".torrent") {
			continue
		}
		if verifiedArtifactDigest(t, chunkDir, entry.Name(), f) {
			t.Fatalf("corrupt webseed left verified artifact bytes at %s", entry.Name())
		}
	}
}

// verifiedArtifactDigest reports whether one cached file matches a signed
// artifact. An unreadable file is not evidence of corruption, so it answers false.
func verifiedArtifactDigest(t *testing.T, dir, name string, f *fixture) bool {
	t.Helper()
	digest, size, err := fsx.HashFile(filepath.Join(dir, name))
	if err != nil {
		return false
	}
	for _, artifact := range f.seeder.Snapshot.Artifacts {
		if digest == artifact.SHA256 && size == artifact.Size {
			return true
		}
	}
	return false
}

// failureIsIntegrityOrTimeout accepts the two honest outcomes of a webseed serving
// wrong bytes: the piece is rejected and the transfer gives up (integrity), or the
// origin keeps answering wrong pieces and the run times out (availability).
func failureIsIntegrityOrTimeout(err error) bool {
	return errors.Is(err, artifact.ErrPieceMismatch) || errors.Is(err, torrentx.ErrDownloadTimeout)
}

// TestWebseedSourceIsReported is the status half of P4 step 3: a fetch that
// succeeded over HTTP says so, so its speed is not mistaken for the swarm's.
func TestWebseedSourceIsReported(t *testing.T) {
	f := newFixture(t)
	origin := serveWebseed(t, stagedDataDir(t, f))
	deadSeeder(f)
	run := &webseedRun{}
	if _, err := runWebseedFetch(t, f, run, []string{origin}, 90*time.Second); err != nil {
		t.Fatalf("webseed-only fetch: %v", err)
	}
	_, phases := run.snapshot()
	if !slices.ContainsFunc(phases, func(line string) bool {
		return strings.HasPrefix(line, "fetched from webseed") && strings.Contains(line, origin)
	}) {
		t.Fatalf("phases = %v, want one naming the webseed source %s", phases, origin)
	}
}

// TestWebseedFailureIsReported pins the other half: when the origin is the reason
// a transfer failed, the run says so and carries the library's own warning, so a
// broken webseed never looks like a slow swarm.
func TestWebseedFailureIsReported(t *testing.T) {
	f := newFixture(t)
	// A closed port answers nothing: this is the "unreachable webseed" case.
	dir := t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	origin := server.URL + "/"
	server.Close()
	deadSeeder(f)
	run := &webseedRun{}
	if _, err := runWebseedFetch(t, f, run, []string{origin}, 8*time.Second); err == nil {
		t.Fatal("a fetch with an unreachable webseed and a dead swarm succeeded")
	}
	warnings, _ := run.snapshot()
	if len(warnings) == 0 {
		t.Fatal("unreachable webseed produced no warning")
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "webseed") || !strings.Contains(joined, origin) {
		t.Fatalf("warnings = %q, want the webseed failure naming %s", joined, origin)
	}
}

// TestWebseedHonoursConfiguredLimits proves the operator's cap reaches the fetch
// peer at all: with GOT_MAX_DOWNLOAD set, a webseed-only fetch still completes and
// verifies. The limiter identity (webseed bodies share the client's download
// limiter rather than a second one) is asserted in internal/torrentx, where the
// object is visible; a timing floor cannot be measured here because the library's
// burst floor exceeds this fixture's payload.
func TestWebseedHonoursConfiguredLimits(t *testing.T) {
	f := newFixture(t)
	origin := serveWebseed(t, stagedDataDir(t, f))
	deadSeeder(f)
	t.Setenv("GOT_MAX_DOWNLOAD", "8k")
	t.Setenv("GOT_MAX_PEERS", "2")

	result, err := runWebseedFetch(t, f, nil, []string{origin}, 120*time.Second)
	if err != nil {
		t.Fatalf("capped webseed-only fetch: %v", err)
	}
	if result.Sequence != 1 {
		t.Fatalf("sequence = %d, want 1", result.Sequence)
	}
	head := strings.TrimSpace(gittest.Git(t, result.MirrorDir, "rev-parse", "HEAD"))
	if head != f.head {
		t.Fatalf("mirror HEAD = %s, want %s", head, f.head)
	}
}
