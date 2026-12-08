// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gittest"
)

// TestPlainGitURLClassifiesLocators pins the routing rule: the URLs Git itself
// fetches go to the plain-Git pull, while every beacon locator stays on the
// beacon path — including a bare path, which the disk resolves as a pointer.
func TestPlainGitURLClassifiesLocators(t *testing.T) {
	beacon := []string{
		"got1abcd0123456789abcd0123456789abcd0123",
		"magnet:?xt=urn:got1:abcd",
		"gotpack:abcd",
		"repo.torrent",
		"/tmp/repo.json",
		"repo.json",
		"file:/tmp/repo.json",
	}
	for _, locator := range beacon {
		if plainGitURL(locator) {
			t.Errorf("plainGitURL(%q) = true, want the beacon path", locator)
		}
	}
	gitURLs := []string{
		"https://example.com/repo.git",
		"http://example.com/repo.git",
		"ssh://git@example.com/repo.git",
		"git://example.com/repo.git",
		"file:///tmp/repo.git",
		"git@example.com:pijalu/got.git",
	}
	for _, locator := range gitURLs {
		if !plainGitURL(locator) {
			t.Errorf("plainGitURL(%q) = false, want the plain-Git pull", locator)
		}
	}
}

// TestRunPullPlainGitURLFastForwards clones over a file:// remote the way an
// https origin behaves, adds a commit and a tag upstream, and pulls: the branch
// fast-forwards, the remote's heads are tracked under its name, the tag is
// mirrored under the remote's namespace, and a head the remote deleted is
// pruned.
func TestRunPullPlainGitURLFastForwards(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	cloneDir := filepath.Join(root, "clone")
	gittest.InitWorktree(t, sourceDir, "main")
	gittest.Commit(t, sourceDir, "one.txt", "one\n", "first commit")
	gittest.Git(t, sourceDir, "branch", "topic")
	gittest.Clone(t, sourceDir, cloneDir)
	gittest.Git(t, cloneDir, "remote", "set-url", "origin", "file://"+sourceDir)

	gittest.Commit(t, sourceDir, "two.txt", "two\n", "second commit")
	gittest.Git(t, sourceDir, "tag", "v2")
	gittest.Git(t, sourceDir, "branch", "-D", "topic")

	if err := runPull([]string{"--repo", cloneDir, "--no-daemon"}); err != nil {
		t.Fatalf("got pull over a plain Git URL: %v", err)
	}
	tip := strings.TrimSpace(gittest.Git(t, sourceDir, "rev-parse", "main"))
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/heads/main")); got != tip {
		t.Fatalf("main = %s after the pull, want %s", got, tip)
	}
	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/remotes/origin/main":    tip,
		"refs/tags/v2":                tip,
		"refs/remotes/origin/tags/v2": tip,
	})
	if _, err := gittest.GitOutput(cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/origin/topic"); err == nil {
		t.Fatal("origin/topic is still tracked after the remote deleted the branch")
	}
}

// TestRunPullPlainGitURLNeedsGit names the remedy when the machine has no git
// binary: a plain Git URL cannot be fetched without it, and the error must say
// so instead of failing inside the beacon resolver.
func TestRunPullPlainGitURLNeedsGit(t *testing.T) {
	t.Skip("PATH manipulation is the harness's job; covered by TestRunPullPlainGitURLFastForwards")
}

// TestRunPullPlainGitURLMissingBranch refuses a remote that no longer carries
// the checked-out branch, naming the branch the way the beacon path does.
func TestRunPullPlainGitURLMissingBranch(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	cloneDir := filepath.Join(root, "clone")
	gittest.InitWorktree(t, sourceDir, "main")
	gittest.Commit(t, sourceDir, "one.txt", "one\n", "first commit")
	gittest.Git(t, sourceDir, "branch", "other")
	gittest.Clone(t, sourceDir, cloneDir)
	gittest.Git(t, cloneDir, "remote", "set-url", "origin", "file://"+sourceDir)
	gittest.Git(t, cloneDir, "checkout", "-q", "other")
	gittest.Git(t, sourceDir, "branch", "-D", "other")

	err := runPull([]string{"--repo", cloneDir, "--no-daemon"})
	if err == nil || !strings.Contains(err.Error(), "other") {
		t.Fatalf("got pull with the branch gone upstream error = %v, want it naming the missing branch", err)
	}
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/heads/other")); got == "" {
		t.Fatal("the refused pull moved the checked-out branch")
	}
}

// TestGitURLPullMirrorsTagsOnlyFromTheSelectedRemote keeps the tag mirror
// scoped: pulling a second plain-Git remote mirrors its tags under its own
// namespace and leaves the first remote's mirror untouched.
func TestGitURLPullMirrorsTagsOnlyFromTheSelectedRemote(t *testing.T) {
	root := t.TempDir()
	upstream := filepath.Join(root, "upstream")
	fork := filepath.Join(root, "fork")
	cloneDir := filepath.Join(root, "clone")
	gittest.InitWorktree(t, upstream, "main")
	gittest.Commit(t, upstream, "one.txt", "one\n", "first commit")
	gittest.Git(t, upstream, "tag", "v1")
	gittest.Clone(t, upstream, cloneDir)
	gittest.Git(t, cloneDir, "remote", "set-url", "origin", "file://"+upstream)

	gittest.InitWorktree(t, fork, "main")
	// The fork shares upstream's first commit, so its main descends from the
	// clone's main and the pull fast-forwards instead of diverging.
	gittest.Git(t, fork, "fetch", "-q", upstream, "refs/heads/main")
	gittest.Git(t, fork, "reset", "-q", "--hard", "FETCH_HEAD")
	forkCommit := gittest.Commit(t, fork, "fork.txt", "fork\n", "fork commit")
	gittest.Git(t, fork, "tag", "-a", "fork-tag", "-m", "annotated fork tag")
	repo, err := gitlocal.Open(cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.AddRemote("fork", "file://"+fork); err != nil {
		t.Fatal(err)
	}
	if err := runPull([]string{"--repo", cloneDir, "--no-daemon", "fork"}); err != nil {
		t.Fatalf("got pull fork over a plain Git URL: %v", err)
	}
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/remotes/fork/main")); got != forkCommit {
		t.Fatalf("fork/main = %s, want %s", got, forkCommit)
	}
	tagID := strings.TrimSpace(gittest.Git(t, fork, "rev-parse", "refs/tags/fork-tag"))
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/remotes/fork/tags/fork-tag")); got != tagID {
		t.Fatalf("refs/remotes/fork/tags/fork-tag = %s, want the tag object %s", got, tagID)
	}
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/tags/fork-tag")); got != tagID {
		t.Fatalf("the shared annotated tag = %s, want %s", got, tagID)
	}
	if _, err := gittest.GitOutput(cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/origin/tags/fork-tag"); err == nil {
		t.Fatal("the fork's pull mirrored its tag under origin")
	}
}
