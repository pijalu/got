// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gittest"
)

func TestRunPullSelectsNamedRemote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "checkout")
	if _, err := gitlocal.Init(dir, gitlocal.InitOptions{DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	repo, err := gitlocal.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(t.TempDir(), "missing-origin.json")
	upstream := filepath.Join(t.TempDir(), "missing-upstream.json")
	for name, path := range map[string]string{"origin": origin, "upstream": upstream} {
		if err := repo.AddRemote(name, path); err != nil {
			t.Fatal(err)
		}
	}

	err = runPull([]string{"--repo", dir, "--offline", "--no-daemon", "upstream"})
	if err == nil || !strings.Contains(err.Error(), upstream) {
		t.Fatalf("got pull upstream error = %v, want the selected upstream pointer %s", err, upstream)
	}
	if strings.Contains(err.Error(), origin) {
		t.Fatalf("got pull upstream contacted origin instead: %v", err)
	}
}

func TestApplyMirrorKeepsNamedRemoteRefsSeparate(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	cloneDir := filepath.Join(root, "clone")
	gittest.InitWorktree(t, sourceDir, "main")
	initial := gittest.Commit(t, sourceDir, "one.txt", "one\n", "first commit")
	gittest.Clone(t, sourceDir, cloneDir)
	upstream := gittest.Commit(t, sourceDir, "two.txt", "two\n", "second commit")
	mirrorDir := filepath.Join(root, "mirror.git")
	gittest.Git(t, "", "clone", "-q", "--mirror", sourceDir, mirrorDir)

	if _, err := applyMirror(context.Background(), mirrorDir, cloneDir, "upstream", false); err != nil {
		t.Fatalf("pull from upstream: %v", err)
	}
	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/remotes/upstream/main": upstream,
		"refs/remotes/origin/main":   initial,
		"refs/heads/main":            upstream,
	})
}

func TestApplyMirrorNamedRemoteDivergenceUsesSelectedRef(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	cloneDir := filepath.Join(root, "clone")
	gittest.InitWorktree(t, sourceDir, "main")
	initial := gittest.Commit(t, sourceDir, "base.txt", "base\n", "base commit")
	gittest.Clone(t, sourceDir, cloneDir)
	gittest.Git(t, cloneDir, "config", "user.name", "Test User")
	gittest.Git(t, cloneDir, "config", "user.email", "test@example.com")
	local := gittest.Commit(t, cloneDir, "local.txt", "local\n", "local commit")
	upstream := gittest.Commit(t, sourceDir, "upstream.txt", "upstream\n", "upstream commit")
	mirrorDir := filepath.Join(root, "mirror.git")
	gittest.Git(t, "", "clone", "-q", "--mirror", sourceDir, mirrorDir)

	_, err := applyMirror(context.Background(), mirrorDir, cloneDir, "upstream", false)
	if err == nil || !strings.Contains(err.Error(), "got pull upstream --merge") ||
		!strings.Contains(err.Error(), "got rebase refs/remotes/upstream/main") {
		t.Fatalf("named-remote divergence error = %v", err)
	}
	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/remotes/upstream/main": upstream,
		"refs/remotes/origin/main":   initial,
		"refs/heads/main":            local,
	})
	if _, err := applyMirror(context.Background(), mirrorDir, cloneDir, "upstream", true); err != nil {
		t.Fatalf("merge selected upstream: %v", err)
	}
	for _, ancestor := range []string{local, upstream} {
		gittest.Git(t, cloneDir, "merge-base", "--is-ancestor", ancestor, "HEAD")
	}
	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/remotes/upstream/main": upstream,
		"refs/remotes/origin/main":   initial,
	})
}

func TestRemoteSetURLCommandPreservesNamedRemote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "checkout")
	if _, err := gitlocal.Init(dir, gitlocal.InitOptions{DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	if err := runRemote([]string{"--repo", dir, "add", "upstream", "got::got1old"}); err != nil {
		t.Fatal(err)
	}
	if err := runRemote([]string{"--repo", dir, "set-url", "upstream", "got::got1new"}); err != nil {
		t.Fatal(err)
	}
	repo, err := gitlocal.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	remotes, err := repo.Remotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(remotes) != 1 || remotes[0].Name != "upstream" || len(remotes[0].URLs) != 1 || remotes[0].URLs[0] != "got::got1new" {
		t.Fatalf("remotes after set-url = %#v", remotes)
	}
	if err := runRemote([]string{"--repo", dir, "set-url", "missing", "got::got1new"}); err == nil {
		t.Fatal("set-url created a missing remote")
	}
}

// TestApplyMirrorRefusesTagOwnedByAnotherRemote drives the pull apply path
// with a second source whose v1 tag points into its own history while the
// checkout's v1 comes from origin: the update must stop before any ref moves,
// name the tag, and print the remedy.
func TestApplyMirrorRefusesTagOwnedByAnotherRemote(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	cloneDir := filepath.Join(root, "clone")
	forkDir := filepath.Join(root, "fork")
	gittest.InitWorktree(t, sourceDir, "main")
	first := gittest.Commit(t, sourceDir, "a.txt", "a\n", "first commit")
	gittest.Git(t, sourceDir, "tag", "v1")
	second := gittest.Commit(t, sourceDir, "b.txt", "b\n", "second commit")
	gittest.Clone(t, sourceDir, cloneDir)
	gittest.InitWorktree(t, forkDir, "main")
	gittest.Commit(t, forkDir, "fork.txt", "fork\n", "fork commit")
	gittest.Git(t, forkDir, "tag", "v1")
	mirrorDir := filepath.Join(root, "mirror.git")
	gittest.Git(t, "", "clone", "-q", "--mirror", forkDir, mirrorDir)

	_, err := applyMirror(context.Background(), mirrorDir, cloneDir, "fork", false)
	if err == nil || !strings.Contains(err.Error(), "refs/tags/v1") || !strings.Contains(err.Error(), "got tag -d v1") {
		t.Fatalf("pull from the fork error = %v, want the tag ownership refusal with its remedy", err)
	}
	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/tags/v1":             first,
		"refs/remotes/origin/main": second,
		"refs/heads/main":          second,
	})
	if _, err := gittest.GitOutput(cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/fork/main"); err == nil {
		t.Fatal("the refused pull recorded the fork's head anyway")
	}
}

// TestRemoteAddRefusesInvalidRemoteName keeps an unusable nickname out of the
// configuration at the command that creates it.
func TestRemoteAddRefusesInvalidRemoteName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "checkout")
	if _, err := gitlocal.Init(dir, gitlocal.InitOptions{DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"..", "bad name"} {
		if err := runRemote([]string{"--repo", dir, "add", name, "got::got1example"}); err == nil ||
			!strings.Contains(err.Error(), "not a valid remote name") {
			t.Errorf("got remote add %q error = %v, want a remote name refusal", name, err)
		}
	}
}

// TestRunPullRejectsInvalidRemoteNameBeforeResolving configures an unusable
// nickname the way a hand-edited config would and checks that pull refuses it
// before it resolves anything, whatever the locator would have said.
func TestRunPullRejectsInvalidRemoteNameBeforeResolving(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "checkout")
	if _, err := gitlocal.Init(dir, gitlocal.InitOptions{DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, dir, "config", "--local", "remote.bad name.url", "got::"+testRepositoryID(t))
	err := runPull([]string{"--repo", dir, "--offline", "--no-daemon", "bad name"})
	if err == nil || !strings.Contains(err.Error(), "not a valid remote name") {
		t.Fatalf("got pull with an invalid remote name error = %v, want the name refusal before any resolution", err)
	}
}

func TestRunPullRejectsAmbiguousSelection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "checkout")
	if _, err := gitlocal.Init(dir, gitlocal.InitOptions{DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	repo, err := gitlocal.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.AddRemote("origin", filepath.Join(t.TempDir(), "origin.json")); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddRemote("upstream", "got::"+testRepositoryID(t)); err != nil {
		t.Fatal(err)
	}
	pointer := filepath.Join(t.TempDir(), "explicit.json")

	for _, args := range [][]string{
		{"--repo", dir, "--no-daemon", "--pointer", pointer, "upstream"},
		{"--repo", dir, "--no-daemon", "origin", "upstream"},
	} {
		err := runPull(args)
		if err == nil || !strings.Contains(err.Error(), "accepts at most one remote") &&
			!strings.Contains(err.Error(), "cannot combine") {
			t.Fatalf("runPull(%q) error = %v, want an ambiguous-selection refusal", args, err)
		}
	}
}
