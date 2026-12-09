// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
)

// TestE2EPushWithoutGitBinary is the gitless-pusher contract: a machine with
// no canonical git on PATH — only the got binary — clones through the built-in
// engine, commits with the go-git-backed local commands, and pushes the result
// through the daemon's authenticated receive-pack without Git's own send-pack.
// The push becomes the next published sequence and a fresh clone through the
// pointer serves it.
func TestE2EPushWithoutGitBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("push E2E starts real subprocesses")
	}
	h := newHarness(t)
	h.publish()

	// The publishing daemon: owns the signing key, holds the repository
	// registered as a writable publisher source, and keeps canonical git for
	// its receive-pack phases.
	d := startSeedingDaemon(t, h)
	daemonPort := waitForLiveSeed(t, d)
	pointer := h.pointer

	// A PATH with only the got binary: no git anywhere on it. Every client
	// command below resolves the built-in engine, never Git's own plumbing.
	gitless := newGitlessEnv(t, h)
	clientDir := gitlessClone(t, gitless, h, pointer, daemonPort, "gitless-client")
	gitlessCommit(t, gitless, clientDir, "pushed.txt", "pushed without git")
	gitlessPush(t, d, gitless, clientDir)

	// The daemon published the push as the next sequence and serves it.
	if err := h.waitForSequence(2, 30*time.Second); err != nil {
		out, statusErr := d.runGot("daemon", "status", "--json")
		t.Fatalf("pointer did not reach sequence 2 after the gitless push: %v (status %s, %v)", err, out, statusErr)
	}

	// A fresh consumer clone through the pointer must see the pushed commit.
	assertGitlessPushServed(t, h, pointer, daemonPort, clientDir)
}

// gitlessEnv is one gitless machine: a PATH holding only the got binary and
// the environment every client command below runs under.
type gitlessEnv struct {
	binDir string
	env    []string
}

// newGitlessEnv builds the gitless machine: a private bin directory with a
// link to the got binary and nothing else, so no command on PATH is git.
func newGitlessEnv(t *testing.T, h *harness) gitlessEnv {
	t.Helper()
	binDir := filepath.Join(h.root, "gitless-bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatalf("create gitless bin dir: %v", err)
	}
	if err := os.Symlink(filepath.Join(binaries, "got"), filepath.Join(binDir, "got")); err != nil {
		t.Fatalf("link got into the gitless PATH: %v", err)
	}
	return gitlessEnv{
		binDir: binDir,
		env: envWith(os.Environ(),
			"PATH="+binDir,
			"GOT_DHT=off",
			"GIT_TERMINAL_PROMPT=0",
			"LC_ALL=C",
		),
	}
}

// got runs one got command inside the gitless machine.
func (g gitlessEnv) got(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(g.binDir, "got"), args...)
	cmd.Dir = dir
	cmd.Env = g.env
	raw, err := cmd.CombinedOutput()
	return string(raw), err
}

// gitlessClone clones through the built-in engine: no git binary is consulted.
func gitlessClone(t *testing.T, g gitlessEnv, h *harness, pointer, daemonPort, name string) string {
	t.Helper()
	dir := filepath.Join(h.root, name)
	out, err := g.got(t, "", "clone", "--pointer", pointer,
		"--peer", "127.0.0.1:"+daemonPort, "--offline", dir)
	if err != nil {
		t.Fatalf("gitless clone: %v\n%s", err, out)
	}
	return dir
}

// gitlessCommit writes a file and commits it with the go-git-backed local
// commands: still no git on PATH.
func gitlessCommit(t *testing.T, g gitlessEnv, dir, file, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(message+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}
	if out, err := g.got(t, dir, "add", "."); err != nil {
		t.Fatalf("got add: %v\n%s", err, out)
	}
	if out, err := g.got(t, dir, "commit", "-m", message,
		"--author", "Gitless Dev <dev@example.com>"); err != nil {
		t.Fatalf("got commit: %v\n%s", err, out)
	}
}

// gitlessPush is the push itself: `got push` speaks receive-pack without any
// git on PATH. GOT_NO_DAEMON is cleared so the daemon policy resolves to the
// started daemon's state root (suite convention, current_test.go).
func gitlessPush(t *testing.T, d *daemonProc, g gitlessEnv, dir string) {
	t.Helper()
	push := exec.Command(filepath.Join(g.binDir, "got"), "push", "origin", "main")
	push.Dir = dir
	push.Env = envWith(g.env, "GOT_NO_DAEMON=", "GOT_DHT=off", "GOT_DAEMON_STATE_DIR="+d.stateDir)
	raw, err := push.CombinedOutput()
	out := string(raw)
	if err != nil {
		t.Fatalf("gitless got push: %v\n%s", err, out)
	}
	t.Logf("gitless got push output:\n%s", out)
	if !strings.Contains(out, "refs/heads/main") {
		t.Fatalf("gitless got push output omits the pushed ref:\n%s", out)
	}
}

// assertGitlessPushServed verifies the publication from a consumer's seat: a
// fresh clone through the pointer serves the pushed commit.
func assertGitlessPushServed(t *testing.T, h *harness, pointer, daemonPort, clientDir string) {
	t.Helper()
	cloneDir := filepath.Join(h.root, "gitless-verify")
	verify := exec.Command(filepath.Join(binaries, "got"), "clone", "--pointer", pointer,
		"--peer", "127.0.0.1:"+daemonPort, "--offline", cloneDir)
	verify.Env = envWith(gotOnlyEnv(filepath.Join(h.root, "gitless-verify-cache")),
		"GOT_NO_DAEMON=1", "GOT_DHT=off")
	if out, err := verify.CombinedOutput(); err != nil {
		t.Fatalf("fresh clone after gitless push: %v\n%s", err, out)
	}
	head := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "HEAD"))
	want := strings.TrimSpace(gittest.Git(t, clientDir, "rev-parse", "main"))
	if head != want {
		t.Fatalf("fresh clone head = %s, want the gitless-pushed %s", head, want)
	}
	b, err := os.ReadFile(filepath.Join(cloneDir, "pushed.txt"))
	if err != nil || string(b) != "pushed without git\n" {
		t.Fatalf("fresh clone pushed.txt = %q, %v", b, err)
	}
}
