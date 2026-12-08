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

// TestE2ENamedBeaconRemoteFetchAndPull gives two read-only clones of one
// upstream a second, named beacon for its fork. The upstream is stopped before
// either operation, so success can come only from selecting the fork. Git fetch
// updates only remote-tracking refs; got pull also integrates that same remote.
func TestE2ENamedBeaconRemoteFetchAndPull(t *testing.T) {
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "upstream.txt", "upstream\n", "upstream commit")
	relay := dhtRelay(t)
	upstreamPublisher := startProcess(t, envWith(h.gitEnv(), "GOT_DHT=on"), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay.Addr())
	if err := h.waitForSequence(1, 90*time.Second); err != nil {
		t.Fatalf("upstream publish: %v\n%s", err, upstreamPublisher.output())
	}
	waitForItem(t, relay.Addr(), h.pubKey, 1)
	upstreamHead := gittest.Head(t, h.repoDir)
	_, _, fork, forkPublisher := publishForkProcessAnnouncing(t, h, relay.Addr(), true)
	forkHead := strings.TrimSpace(gittest.Git(t, filepath.Join(h.root, "fork"), "rev-parse", "HEAD"))

	gotCache := filepath.Join(h.root, "got-client-cache")
	gitCache := filepath.Join(h.root, "git-client-cache")
	gotClone := cloneBeaconForRemoteTest(t, h, relay.Addr(), gotCache, "got-client")
	gitClone := cloneBeaconForRemoteTest(t, h, relay.Addr(), gitCache, "git-client")
	upstreamPublisher.kill()

	for _, checkout := range []string{gotClone, gitClone} {
		addBeaconRemote(t, h, checkout, "fork", fork.Repository)
	}
	gotEnv := envWith(gotOnlyEnv(gotCache), "GOT_DHT=on", "GOT_DHT_BOOTSTRAP="+relay.Addr())
	pull := startProcess(t, gotEnv, filepath.Join(binaries, "got"), "pull", "--repo", gotClone, "fork")
	if err := pull.wait(); err != nil {
		t.Fatalf("got pull fork: %v\n%s\nfork publisher:\n%s", err, pull.output(), forkPublisher.output())
	}
	if !strings.Contains(pull.output(), "fast-forward") {
		t.Fatalf("got pull fork output = %q, want a fast-forward", pull.output())
	}
	assertRemoteTestRefs(t, gotClone, upstreamHead, forkHead, forkHead)

	gitEnv := envWith(h.dhtEnv(relay.Addr()), "GOT_CACHE="+gitCache)
	if out, err := h.gitWithEnv(gitEnv, gitClone, "fetch", "fork"); err != nil {
		t.Fatalf("git fetch fork: %v\n%s\nfork publisher:\n%s", err, out, forkPublisher.output())
	}
	assertRemoteTestRefs(t, gitClone, upstreamHead, forkHead, upstreamHead)
	h.mustGitEnv(t, gitEnv, gitClone, "merge", "--ff-only", "refs/remotes/fork/main")
	if head := gittest.Head(t, gitClone); head != forkHead {
		t.Fatalf("Git checkout HEAD = %s, want fetched fork head %s", head, forkHead)
	}
	h.mustGit(gotClone, "fsck", "--strict", "--no-dangling", "--no-progress")
	h.mustGit(gitClone, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func cloneBeaconForRemoteTest(t *testing.T, h *harness, relay, cache, name string) string {
	t.Helper()
	dir := filepath.Join(h.root, name)
	clone := startProcess(t, envWith(h.dhtEnv(relay), "GOT_CACHE="+cache), filepath.Join(binaries, "got"),
		"clone", "--bootstrap", relay, h.pubKey, dir)
	if err := clone.wait(); err != nil {
		t.Fatalf("clone upstream beacon for %s: %v\n%s", name, err, clone.output())
	}
	return dir
}

func addBeaconRemote(t *testing.T, h *harness, checkout, name, beacon string) {
	t.Helper()
	if out, err := runGot(t, h.gitEnv(), "remote", "--repo", checkout, "add", name, "got::"+beacon); err != nil {
		t.Fatalf("add %s beacon remote: %v\n%s", name, err, out)
	}
}

func assertRemoteTestRefs(t *testing.T, checkout, upstreamHead, forkHead, wantHead string) {
	t.Helper()
	refs := map[string]string{
		"refs/remotes/origin/main": upstreamHead,
		"refs/remotes/fork/main":   forkHead,
		"refs/heads/main":          wantHead,
	}
	for ref, want := range refs {
		if got := strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", ref)); got != want {
			t.Errorf("%s = %s, want %s", ref, got, want)
		}
	}
}
