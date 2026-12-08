// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gittest"
)

// twoSourceFixture is a checkout that cloned an upstream whose first commit
// carries the tag v1, plus a separate fork repository. The checkout's object
// database already holds the fork's commit (a bare fetch with no refspec), so
// RecordRemoteRefs can be driven with the fork's ref map the way a pull does.
type twoSourceFixture struct {
	cloneDir, forkDir string
	upstreamTagged    string // the commit origin's v1 points at
	upstreamTip       string // origin/main in the checkout
	forkCommit        string
}

func newTwoSourceFixture(t *testing.T) twoSourceFixture {
	t.Helper()
	root := t.TempDir()
	upstream := filepath.Join(root, "upstream")
	cloneDir := filepath.Join(root, "clone")
	forkDir := filepath.Join(root, "fork")
	gittest.InitWorktree(t, upstream, "main")
	tagged := gittest.Commit(t, upstream, "a.txt", "a\n", "first")
	gittest.Git(t, upstream, "tag", "v1")
	tip := gittest.Commit(t, upstream, "b.txt", "b\n", "second")
	gittest.Clone(t, upstream, cloneDir)
	gittest.InitWorktree(t, forkDir, "main")
	forkCommit := gittest.Commit(t, forkDir, "fork.txt", "fork\n", "fork commit")
	gittest.Git(t, cloneDir, "fetch", "-q", forkDir, "refs/heads/main")
	return twoSourceFixture{
		cloneDir: cloneDir, forkDir: forkDir,
		upstreamTagged: tagged, upstreamTip: tip, forkCommit: forkCommit,
	}
}

// TestRecordRemoteRefsRefusesTagOwnedByAnotherRemote gives the fork a v1 tag
// that points into the fork's own history while the checkout's v1 comes from
// origin. The pull must stop before any ref moves, name the tag and the remedy,
// and origin must still be allowed to move the tag inside its own history.
func TestRecordRemoteRefsRefusesTagOwnedByAnotherRemote(t *testing.T) {
	f := newTwoSourceFixture(t)
	repo, err := Open(f.cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	forkRefs := map[string]string{"refs/heads/main": f.forkCommit, "refs/tags/v1": f.forkCommit}
	err = repo.RecordRemoteRefs("fork", forkRefs)
	if err == nil || !strings.Contains(err.Error(), "refs/tags/v1") || !strings.Contains(err.Error(), "got tag -d v1") {
		t.Fatalf("RecordRemoteRefs from the fork error = %v, want the tag ownership refusal with its remedy", err)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/tags/v1")); got != f.upstreamTagged {
		t.Fatalf("the refused pull moved v1 to %s, want it kept at %s", got, f.upstreamTagged)
	}
	if _, err := gittest.GitOutput(f.cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/fork/main"); err == nil {
		t.Fatal("the refused pull recorded the fork's head anyway")
	}
	originRefs := map[string]string{"refs/heads/main": f.upstreamTip, "refs/tags/v1": f.upstreamTip}
	if err := repo.RecordRemoteRefs("origin", originRefs); err != nil {
		t.Fatalf("origin moving its own tag inside its history: %v", err)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/tags/v1")); got != f.upstreamTip {
		t.Fatalf("v1 = %s after origin's own update, want %s", got, f.upstreamTip)
	}
}

// TestRecordRemoteRefsPrunesHeadsTheRemoteStoppedPublishing records two
// heads, then a publication that dropped one: the missing head disappears
// from that remote only, and the symbolic HEAD is never touched.
func TestRecordRemoteRefsPrunesHeadsTheRemoteStoppedPublishing(t *testing.T) {
	f := newTwoSourceFixture(t)
	repo, err := Open(f.cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRemoteRefs("fork", map[string]string{"refs/heads/main": f.forkCommit}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRemoteRefs("origin", map[string]string{"refs/heads/topic": f.upstreamTagged}); err != nil {
		t.Fatal(err)
	}
	if _, err := gittest.GitOutput(f.cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/origin/main"); err == nil {
		t.Fatal("origin/main is still recorded after origin stopped publishing it")
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/remotes/origin/topic")); got != f.upstreamTagged {
		t.Fatalf("refs/remotes/origin/topic = %s, want %s", got, f.upstreamTagged)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/remotes/fork/main")); got != f.forkCommit {
		t.Fatalf("pruning origin touched fork/main: %s", got)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "symbolic-ref", "refs/remotes/origin/HEAD")); got != "refs/remotes/origin/main" {
		t.Fatalf("refs/remotes/origin/HEAD = %q, want the untouched symbolic ref", got)
	}
}

// TestRecordRemoteRefsMirrorsTagsUnderTheRemote records a publication with one
// head and one tag: the tag lands in the ordinary tag namespace for checkout
// and describe, and a namespaced copy under refs/remotes/REMOTE/tags/ names
// which remote published it, without touching other remotes.
func TestRecordRemoteRefsMirrorsTagsUnderTheRemote(t *testing.T) {
	f := newTwoSourceFixture(t)
	repo, err := Open(f.cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	forkRefs := map[string]string{"refs/heads/main": f.forkCommit, "refs/tags/v2": f.forkCommit}
	if err := repo.RecordRemoteRefs("fork", forkRefs); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"refs/tags/v2", "refs/remotes/fork/tags/v2", "refs/remotes/fork/main"} {
		if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", ref)); got != f.forkCommit {
			t.Fatalf("%s = %s, want %s", ref, got, f.forkCommit)
		}
	}
	if _, err := gittest.GitOutput(f.cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/origin/tags/v1"); err == nil {
		t.Fatal("the fork's pull wrote a tag mirror under origin")
	}
}

// TestRecordRemoteRefsPrunesMirroredTagsTheRemoteDropped records two mirrored
// tags, then a publication that dropped one: the stale namespaced copy is
// forgotten with the head that went with it, and the other remote's mirror
// stays.
func TestRecordRemoteRefsPrunesMirroredTagsTheRemoteDropped(t *testing.T) {
	f := newTwoSourceFixture(t)
	repo, err := Open(f.cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	two := map[string]string{"refs/heads/main": f.forkCommit, "refs/tags/v2": f.forkCommit, "refs/tags/v3": f.forkCommit}
	if err := repo.RecordRemoteRefs("fork", two); err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRemoteRefs("origin", map[string]string{"refs/heads/main": f.upstreamTip, "refs/tags/v1": f.upstreamTagged}); err != nil {
		t.Fatal(err)
	}
	one := map[string]string{"refs/heads/main": f.forkCommit, "refs/tags/v2": f.forkCommit}
	if err := repo.RecordRemoteRefs("fork", one); err != nil {
		t.Fatal(err)
	}
	if _, err := gittest.GitOutput(f.cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/fork/tags/v3"); err == nil {
		t.Fatal("refs/remotes/fork/tags/v3 is still recorded after the fork stopped publishing v3")
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/remotes/fork/tags/v2")); got != f.forkCommit {
		t.Fatalf("refs/remotes/fork/tags/v2 = %s, want %s", got, f.forkCommit)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/remotes/origin/tags/v1")); got != f.upstreamTagged {
		t.Fatalf("pruning the fork touched origin's tag mirror: %s", got)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/tags/v3")); got != f.forkCommit {
		t.Fatalf("the shared tag v3 = %s, want it left alone at %s", got, f.forkCommit)
	}
}

// TestMirrorRemoteTagsPrunesOnlyMirroredTags hands MirrorRemoteTags a
// publication with tags alone: the stale mirror is forgotten, the tracking
// heads are not pruned even though the map carries none, and the shared tag
// stays where Git wrote it.
func TestMirrorRemoteTagsPrunesOnlyMirroredTags(t *testing.T) {
	f := newTwoSourceFixture(t)
	repo, err := Open(f.cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordRemoteRefs("fork", map[string]string{
		"refs/heads/main": f.forkCommit, "refs/tags/v2": f.forkCommit, "refs/tags/v3": f.forkCommit,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.MirrorRemoteTags("fork", map[string]string{"refs/tags/v2": f.forkCommit}); err != nil {
		t.Fatal(err)
	}
	if _, err := gittest.GitOutput(f.cloneDir, "rev-parse", "--verify", "-q", "refs/remotes/fork/tags/v3"); err == nil {
		t.Fatal("the stale tag mirror survived")
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/remotes/fork/main")); got != f.forkCommit {
		t.Fatalf("fork/main = %s, want it untouched at %s", got, f.forkCommit)
	}
	if got := strings.TrimSpace(gittest.Git(t, f.cloneDir, "rev-parse", "refs/tags/v3")); got != f.forkCommit {
		t.Fatalf("the shared tag v3 = %s, want it untouched at %s", got, f.forkCommit)
	}
}

// TestAddRemoteRefusesNamesGitRefuses mirrors `git remote add`: the nickname
// cannot be empty, "." or "..", cannot start with "-", and must form a valid
// remote-tracking ref.
func TestAddRemoteRefusesNamesGitRefuses(t *testing.T) {
	repo := newGoGitRepo(t)
	for _, name := range []string{"", ".", "..", "a b", "-fork", "a..b"} {
		if err := repo.AddRemote(name, "got::got1example"); err == nil || !strings.Contains(err.Error(), "not a valid remote name") {
			t.Errorf("AddRemote(%q) error = %v, want a remote name refusal", name, err)
		}
	}
	if err := repo.AddRemote("fork", "got::got1example"); err != nil {
		t.Fatalf("AddRemote(fork): %v", err)
	}
}

// TestSetRemoteURLReplacesOnlyTheFirstURL keeps every URL after the first and
// every push URL, the way `git remote set-url NAME URL` does without --all,
// and leaves the first fetch URL first: a pull reads that one.
func TestSetRemoteURLReplacesOnlyTheFirstURL(t *testing.T) {
	repo := newGoGitRepo(t)
	dir := repo.Path()
	gittest.Git(t, dir, "remote", "add", "two", "got::got1first")
	gittest.Git(t, dir, "config", "--add", "remote.two.url", "got::got1second")
	gittest.Git(t, dir, "config", "--add", "remote.two.pushurl", "got::got1push")
	if err := repo.SetRemoteURL("two", "got::got1new"); err != nil {
		t.Fatalf("set remote URL: %v", err)
	}
	got := strings.Fields(gittest.Git(t, dir, "config", "--get-all", "remote.two.url"))
	if len(got) != 2 || got[0] != "got::got1new" || got[1] != "got::got1second" {
		t.Fatalf("remote.two.url = %q, want the first URL replaced in place and the second kept", got)
	}
	if push := strings.Fields(gittest.Git(t, dir, "config", "--get-all", "remote.two.pushurl")); len(push) != 1 || push[0] != "got::got1push" {
		t.Fatalf("remote.two.pushurl = %q, want the push URL untouched and never copied into the fetch URLs", push)
	}
	remotes, err := repo.Remotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(remotes) != 1 || len(remotes[0].URLs) < 2 || remotes[0].URLs[0] != "got::got1new" {
		t.Fatalf("go-git reads URLs %q after set-url, want the new first", remotes[0].URLs)
	}
	gittest.Git(t, dir, "fsck", "--strict")
}
