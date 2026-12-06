// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
)

// TestE2ESeedHandsTheCacheToTheDaemon proves `got seed` is not a dead end: a
// warm cache the seed command serves is registered with the local daemon as a
// cache source, so the seeding survives the seed process itself (bugs.md
// §8.6e). The flow is the documented one — clone into a cache, `got seed`
// that cache, ctrl-c — and the daemon is the only seeder left standing.
func TestE2ESeedHandsTheCacheToTheDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("seed handoff E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "seed-cache.txt", "seed handoff payload\n", "second commit")
	published := h.publish()

	// A consumer clones: the cache now holds verified chunks and the snapshot
	// document, exactly what `got seed` is meant to serve.
	cache := filepath.Join(h.root, "seed-cache")
	out, err := runGot(t, gotOnlyEnv(cache), "clone", "--pointer", h.pointer,
		"--peer", seederAddrOf(t, h), "--offline", filepath.Join(h.root, "consumer"))
	if err != nil {
		t.Fatalf("clone into the seeded cache: %v\n%s", err, out)
	}
	published.Seeder.Close()

	// A daemon that knows nothing about this cache yet: the seed command must
	// introduce them.
	d := startDaemon(t, filepath.Join(binaries, "got"), filepath.Join(h.root, "daemon-state"))

	// `got seed` serves the cache and, under the same policy, hands it to the
	// daemon. The daemon flags ride the environment because seed's flags do
	// not carry a state dir of their own.
	seedProc := startProcess(t,
		envWith(gotOnlyEnv(cache),
			"GOT_NO_DAEMON=0",
			"GOT_DAEMON_STATE_DIR="+filepath.Join(h.root, "daemon-state"),
			"GOT_DAEMON_PROFILE=loopback",
			"GOT_DHT=off",
		),
		filepath.Join(binaries, "got"), "seed", "--cache", cache,
		"--listen", "127.0.0.1:0")
	if err := seedProc.waitForOutput("serving;", 60*time.Second); err != nil {
		t.Fatalf("got seed never started serving: %v\n%s", err, seedProc.output())
	}

	// Registration is synchronous with the command: by the time seed prints
	// its header the daemon either holds the cache record or seed warned. The
	// daemon's registry must name the cache, and its engine must serve it.
	deadline := time.Now().Add(15 * time.Second)
	// The registry stores the canonical source (symlinks resolved); compare
	// the same spelling repo list prints.
	canonical, cerr := filepath.EvalSymlinks(cache)
	if cerr != nil {
		t.Fatalf("canonicalize cache: %v", cerr)
	}
	for {
		list, lerr := d.runGot("daemon", "repo", "list")
		if lerr == nil && strings.Contains(list, canonical) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("daemon never registered the seed cache %s; repo list:\n%s\nseed output:\n%s",
				cache, list, seedProc.output())
		}
		time.Sleep(200 * time.Millisecond)
	}
	stats, serr := daemonStatistics(t, d)
	if serr != nil || stats.Torrents == 0 {
		t.Fatalf("daemon registered the cache but serves nothing: %+v (%v)", stats, serr)
	}
	daemonPort := waitForLiveSeed(t, d)

	// Ctrl-C: the seed process dies, and the daemon — refcounted holder of
	// the same verified bytes — must be the swarm that remains.
	seedProc.kill()
	seedDir := filepath.Join(h.root, "from-daemon")
	clone := startProcess(t,
		envWith(gotOnlyEnv(filepath.Join(h.root, "from-daemon-cache")), "GOT_NO_DAEMON=1", "GOT_DHT=off"),
		filepath.Join(binaries, "got"), "clone", "--pointer", h.pointer,
		"--peer", "127.0.0.1:"+daemonPort, "--offline", seedDir)
	if err := clone.wait(); err != nil {
		t.Fatalf("clone from the daemon after seed exited: %v\n%s", err, clone.output())
	}
	verifyClone(t, h, seedDir, daemonPort, published.Snapshot.Head.OID, "seed-cache.txt")
}

// seederAddrOf reads the in-process seeder's address for a --peer hint.
func seederAddrOf(t *testing.T, h *harness) string {
	t.Helper()
	addrs := h.result.Seeder.Addrs()
	if len(addrs) == 0 {
		t.Fatalf("in-process seeder reports no address")
	}
	return addrs[0]
}
