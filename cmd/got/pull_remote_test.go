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
