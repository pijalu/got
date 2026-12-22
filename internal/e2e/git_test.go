// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
)

// TestE2ECloneFetchPull is the M5 acceptance test: canonical git drives the real
// git-remote-got helper, which verifies a signed snapshot, downloads the bundle
// over a loopback torrent, and serves it from a verified mirror.
func TestE2ECloneFetchPull(t *testing.T) {
	h := newHarness(t)
	first := h.publish()

	remote := h.remote()
	lsRemote := h.mustGit(h.root, "ls-remote", remote)
	if !strings.Contains(lsRemote, first.Snapshot.Head.OID) {
		t.Fatalf("ls-remote output %q does not contain head %s", lsRemote, first.Snapshot.Head.OID)
	}
	if !strings.Contains(lsRemote, "refs/heads/main") {
		t.Fatalf("ls-remote output %q does not list refs/heads/main", lsRemote)
	}

	cloneDir := filepath.Join(h.root, "clone")
	if out, err := h.git(h.root, "clone", remote, cloneDir); err != nil {
		t.Fatalf("git clone: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(cloneDir, "README.md")); err != nil {
		t.Fatalf("clone is missing README.md: %v", err)
	}
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != first.Snapshot.Head.OID {
		t.Fatalf("clone HEAD = %s, want %s", head, first.Snapshot.Head.OID)
	}
	if status := h.mustGit(cloneDir, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Fatalf("clone worktree is dirty after clone:\n%s", status)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")

	// Publish an update, then fetch and fast-forward through the helper.
	secondHead := gittest.Commit(t, h.repoDir, "second.txt", "second\n", "second commit")
	h.publish()

	if out := h.mustGit(cloneDir, "fetch"); strings.Contains(out, "fatal") {
		t.Fatalf("git fetch reported a fatal error:\n%s", out)
	}
	pull := h.mustGit(cloneDir, "pull", "--ff-only")
	if !strings.Contains(pull, secondHead[:7]) && !strings.Contains(pull, "Fast-forward") {
		t.Fatalf("git pull --ff-only output:\n%s", pull)
	}
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != secondHead {
		t.Fatalf("after pull HEAD = %s, want %s", head, secondHead)
	}
	if _, err := os.Stat(filepath.Join(cloneDir, "second.txt")); err != nil {
		t.Fatalf("pull did not materialise second.txt: %v", err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

// TestE2EGotSlashSlashAndFileURIs proves documented got:// URLs, file:// inner
// URIs with percent-encoded paths and canonical got:: all drive plain git
// ls-remote, clone and fetch through the real git-remote-got binary.
func TestE2EGotSlashSlashAndFileURIs(t *testing.T) {
	h := newHarness(t)
	first := h.publish()
	wantHead := first.Snapshot.Head.OID
	fileURI := copyPointerIntoSpacedDir(t, h.root, h.pointer)

	remotes := []string{"got::" + h.pointer, "got::" + fileURI, "got://" + fileURI, "got://" + filepath.ToSlash(h.pointer)}
	t.Run("ls-remote", func(t *testing.T) {
		for _, remote := range remotes {
			out := h.mustGit(h.root, "-c", "protocol.ext.allow=never", "ls-remote", remote)
			if !strings.Contains(out, wantHead) || !strings.Contains(out, "refs/heads/main") {
				t.Fatalf("ls-remote %q output %q does not list head %s", remote, out, wantHead)
			}
		}
	})
	t.Run("clone", func(t *testing.T) {
		checkE2EGotURLClones(t, h, fileURI, wantHead)
	})
	t.Run("empty got:// refused cleanly", func(t *testing.T) {
		emptyOut, emptyErr := h.git(h.root, "ls-remote", "got://")
		if emptyErr == nil || !strings.Contains(emptyOut, "empty") || strings.Contains(emptyOut, "stat got://") {
			t.Fatalf("git ls-remote got:// = %v, output %q; want clean empty-locator error", emptyErr, emptyOut)
		}
	})
}

func checkE2EGotURLClones(t *testing.T, h *harness, fileURI, wantHead string) {
	t.Helper()
	for i, remote := range []string{"got://" + fileURI, "got://" + filepath.ToSlash(h.pointer), "got::" + h.pointer} {
		dest := filepath.Join(h.root, "got-url-clone", strings.Repeat("d", i+1))
		if out, err := h.git(h.root, "clone", remote, dest); err != nil {
			t.Fatalf("git clone %q: %v\n%s", remote, err, out)
		}
		if got := strings.TrimSpace(h.mustGit(dest, "rev-parse", "HEAD")); got != wantHead {
			t.Fatalf("clone %q HEAD = %s, want %s", remote, got, wantHead)
		}
		h.mustGit(dest, "fsck", "--strict", "--no-dangling", "--no-progress")
	}
}

func copyPointerIntoSpacedDir(t *testing.T, root, pointerPath string) string {
	t.Helper()
	spacedPtr := filepath.Join(root, "pointer space", "pointer.json")
	if err := os.MkdirAll(filepath.Dir(spacedPtr), 0o700); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(pointerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spacedPtr, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(spacedPtr)}).String()
}

// TestE2EPushIsRejected proves the read-only guarantee reaches the user through
// canonical git: a push from a machine with no daemon for the repository is
// refused, and the refusal explains why. The harness env is direct
// (GOT_NO_DAEMON=1), which is exactly the consumer situation — there is no
// daemon here to receive the push, so receive-pack refuses; against a daemon
// that does not hold the signing key the helper restates the same refusal as
// read-only (helper/explainReadOnly), which is the wording this test pins.
func TestE2EPushIsRejected(t *testing.T) {
	h := newHarness(t)
	h.publish()
	cloneDir := filepath.Join(h.root, "clone")
	if out, err := h.git(h.root, "clone", h.remote(), cloneDir); err != nil {
		t.Fatalf("git clone: %v\n%s", err, out)
	}
	gittest.Commit(t, cloneDir, "local.txt", "local\n", "local commit")

	out, err := h.git(cloneDir, "push", "origin", "main")
	if err == nil {
		t.Fatalf("git push succeeded against a read-only got remote:\n%s", out)
	}
	if !strings.Contains(out, "read-only") && !strings.Contains(out, "needs a running daemon") {
		t.Fatalf("git push failed without the read-only explanation:\n%s", out)
	}
	// The remote must be unchanged after a rejected push.
	lsRemote := h.mustGit(h.root, "ls-remote", h.remote())
	if !strings.Contains(lsRemote, h.result.Snapshot.Head.OID) {
		t.Fatalf("ls-remote after rejected push = %q", lsRemote)
	}
}

// TestE2ECLIPublishAndClone exercises the shipped CLI end to end: `got publish`
// in a subprocess seeds the artifact, and `got clone` drives git for us.
func TestE2ECLIPublishAndClone(t *testing.T) {
	h := newHarness(t)
	publishCmd := startProcess(t, h.gitEnv(), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer)
	if err := h.waitForSequence(1, 90*time.Second); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishCmd.output())
	}

	clone := startProcess(t, h.gitEnv(), filepath.Join(binaries, "got"), "clone", "--pointer", h.pointer)
	cloneDir := filepath.Join(clone.cmd.Dir, filepath.Base(h.repoDir))
	if err := clone.wait(); err != nil {
		t.Fatalf("got clone with an inferred destination: %v\n%s", err, clone.output())
	}
	wantHead := gittest.Head(t, h.repoDir)
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); got != wantHead {
		t.Fatalf("clone HEAD = %s, want %s", got, wantHead)
	}
	if origin := strings.TrimSpace(h.mustGit(cloneDir, "config", "--get", "remote.origin.url")); !strings.Contains(origin, h.pointer) {
		t.Fatalf("clone origin = %q, want pointer %s", origin, h.pointer)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
	if _, err := os.Stat(filepath.Join(cloneDir, "README.md")); err != nil {
		t.Fatalf("got clone did not check out README.md: %v", err)
	}
	resolve := startProcess(t, h.gitEnv(), filepath.Join(binaries, "got"), "resolve", "--pointer", h.pointer)
	if err := resolve.wait(); err != nil {
		t.Fatalf("got resolve: %v\n%s", err, resolve.output())
	}
	if out := resolve.output(); !strings.Contains(out, "sequence 1") {
		t.Fatalf("got resolve output:\n%s", out)
	}
}
