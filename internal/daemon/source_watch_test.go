// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

func TestRegisteredPublisherFollowsCommitBranchAndTagChanges(t *testing.T) {
	t.Setenv("GOT_SOURCE_POLL_INTERVAL", "25ms")
	root := serveForTestWithOptions(t)
	gitDir, _ := pushFixture(t, root, "watched")
	worktree := filepath.Join(root, "watched")
	client := dialForTest(t, root)
	addPublisherSource(t, client, gitDir)

	head := gittest.Commit(t, worktree, "second.txt", "second\n", "second commit")
	second := waitForCurrentPublication(t, gitDir, 2)
	if second.HeadOID != head || second.Refs["refs/heads/main"] != head {
		t.Fatalf("automatic second publication = head %s refs %v, want main at %s", second.HeadOID, second.Refs, head)
	}

	// Neither a branch nor a tag moves main. A watcher that compares only HEAD
	// misses this publication even though consumers need both new refs.
	gittest.Git(t, worktree, "branch", "feature")
	gittest.Git(t, worktree, "tag", "-a", "v1", "-m", "release one")
	third := waitForCurrentPublication(t, gitDir, 3)
	if third.Refs["refs/tags/v1"] == "" {
		// The poller may legitimately observe the branch update before Git
		// creates the annotated tag ref; the tag is then sequence four.
		third = waitForCurrentPublication(t, gitDir, third.Sequence+1)
	}
	if third.HeadOID != head {
		t.Fatalf("ref-only publication moved HEAD to %s, want %s", third.HeadOID, head)
	}
	if third.Refs["refs/heads/feature"] != head {
		t.Errorf("automatic publication omitted feature: %v", third.Refs)
	}
	if third.Refs["refs/tags/v1"] == "" {
		t.Errorf("automatic publication omitted v1: %v", third.Refs)
	}
}

func TestSourceWatcherDoesNotMintInitialOrConsumerPublications(t *testing.T) {
	t.Setenv("GOT_SOURCE_POLL_INTERVAL", "25ms")
	root := serveForTestWithOptions(t)
	worktree := filepath.Join(root, "init-only")
	gittest.InitWorktree(t, worktree, "main")
	gitDir := strings.TrimSpace(gittest.Git(t, worktree, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatal(err)
	}
	client := dialForTest(t, root)
	addPublisherSource(t, client, gitDir)
	time.Sleep(200 * time.Millisecond)
	record, err := state.LoadPublisher(state.PublisherDir(gitDir))
	if err != nil || record != nil {
		t.Fatalf("init-only registration minted a publication: record = %+v, error = %v", record, err)
	}

	// Passive caches and disabled sources are rejected before opening a path;
	// even a nonexistent source therefore cannot acquire a key or publish.
	for _, rec := range []Repository{
		{Kind: KindCache, Enabled: true, Source: filepath.Join(root, "missing-cache")},
		{Kind: KindPublisher, Enabled: false, Source: filepath.Join(root, "disabled")},
	} {
		changed, err := (&server{}).refreshPublisher(context.Background(), &rec)
		if err != nil || changed {
			t.Errorf("refreshPublisher(%s, enabled=%v) = (%v, %v), want a no-op", rec.Kind, rec.Enabled, changed, err)
		}
	}
}

func waitForCurrentPublication(t *testing.T, gitDir string, sequence int64) *state.Publisher {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		record, err := state.LoadPublisher(state.PublisherDir(gitDir))
		if err == nil && record != nil && record.Sequence >= sequence {
			return record
		}
		time.Sleep(25 * time.Millisecond)
	}
	record, err := state.LoadPublisher(state.PublisherDir(gitDir))
	t.Fatalf("publisher never reached sequence %d; current record = %+v, error = %v", sequence, record, err)
	return nil
}
