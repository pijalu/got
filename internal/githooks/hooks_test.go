// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package githooks tests the versioned Git hooks in .githooks: the ones that
// keep work off main, where #75 requires every change to arrive through a
// pull request.
package githooks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hookRepo is a clone wired to the versioned hooks, plus a bare remote to
// push at.
type hookRepo struct {
	dir   string
	remote string
}

func git(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(t, dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// newHookRepo builds a repository with the versioned hooks installed, one
// commit on main, and a bare origin.
func newHookRepo(t *testing.T) hookRepo {
	t.Helper()
	root := t.TempDir()
	hooksPath, err := filepath.Abs(filepath.Join("..", "..", ".githooks"))
	if err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(root, "remote.git")
	mustGit(t, root, "init", "-q", "--bare", "--initial-branch=main", remote)
	dir := filepath.Join(root, "clone")
	mustGit(t, root, "init", "-q", "--initial-branch=main", dir)
	mustGit(t, dir, "config", "core.hooksPath", hooksPath)
	mustGit(t, dir, "config", "user.name", "test")
	mustGit(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "seed.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", "seed.txt")
	mustGit(t, dir, "commit", "-q", "-m", "seed", "--no-verify")
	mustGit(t, dir, "remote", "add", "origin", remote)
	// Seed the remote's main so an upstream can point at it — the shape the
	// pre-push test reproduces.
	if out, err := git(t, dir, "push", "-q", "--no-verify", "origin", "main"); err != nil {
		t.Fatalf("seed remote main: %v\n%s", err, out)
	}
	return hookRepo{dir: dir, remote: remote}
}

func writeAndStage(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", name)
}

// TestPreCommitRefusesDirectCommitsOnMain pins the rule #75 states: no direct
// commits on main. A commit there is refused with the remedy named; the same
// commit on a feature branch passes.
func TestPreCommitRefusesDirectCommitsOnMain(t *testing.T) {
	r := newHookRepo(t)
	writeAndStage(t, r.dir, "on-main.txt")
	out, err := git(t, r.dir, "commit", "-m", "direct on main")
	if err == nil {
		t.Fatalf("a direct commit on main passed the hook:\n%s", out)
	}
	for _, want := range []string{"main", "pull request", "--no-verify"} {
		if !strings.Contains(out, want) {
			t.Errorf("refusal does not mention %q:\n%s", want, out)
		}
	}
	mustGit(t, r.dir, "checkout", "-q", "-b", "fix/hooked")
	writeAndStage(t, r.dir, "on-branch.txt")
	if out, err := git(t, r.dir, "commit", "-m", "on a branch"); err != nil {
		t.Fatalf("a commit on a feature branch was refused:\n%s\n%v", out, err)
	}
}

// TestPrePushRefusesPushesToMain pins the other half: no direct push may
// update refs/heads/main on the remote — whatever the local branch is called,
// since a misconfigured upstream once pushed a feature branch's commits
// straight to main. A feature branch push to its own name passes.
func TestPrePushRefusesPushesToMain(t *testing.T) {
	r := newHookRepo(t)
	mustGit(t, r.dir, "checkout", "-q", "-b", "fix/hooked")
	writeAndStage(t, r.dir, "on-branch.txt")
	mustGit(t, r.dir, "commit", "-q", "-m", "on a branch")

	// The dangerous shape: a branch whose upstream is configured as main, the
	// exact misconfiguration that once landed commits on main directly.
	mustGit(t, r.dir, "branch", "--set-upstream-to=origin/main", "fix/hooked")
	out, err := git(t, r.dir, "push", "origin", "HEAD:refs/heads/main")
	if err == nil {
		t.Fatalf("a push to refs/heads/main passed the hook:\n%s", out)
	}
	for _, want := range []string{"main", "pull request", "--no-verify"} {
		if !strings.Contains(out, want) {
			t.Errorf("refusal does not mention %q:\n%s", want, out)
		}
	}
	if out, err := git(t, r.dir, "push", "origin", "HEAD:refs/heads/fix/hooked"); err != nil {
		t.Fatalf("a feature branch push was refused:\n%s\n%v", out, err)
	}
}

// TestHooksAllowBypass documents the escape hatch: --no-verify is the
// deliberate, visible override for the rare sanctioned case (a release
// correction), never an accident of a misconfigured upstream.
func TestHooksAllowBypass(t *testing.T) {
	r := newHookRepo(t)
	writeAndStage(t, r.dir, "on-main.txt")
	if out, err := git(t, r.dir, "commit", "-q", "-m", "sanctioned", "--no-verify"); err != nil {
		t.Fatalf("--no-verify did not bypass the pre-commit hook:\n%s\n%v", out, err)
	}
	out, err := git(t, r.dir, "push", "--no-verify", "origin", "main")
	if err != nil {
		t.Fatalf("--no-verify did not bypass the pre-push hook:\n%s\n%v", out, err)
	}
}
