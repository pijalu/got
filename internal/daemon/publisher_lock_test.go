// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

// These tests pin the update-lock behavior a keyed push meets at §12.3 step 4:
// a short-lived holder (the automatic source-refresh poll on its 2 s cadence,
// or a recovery scan) is waited out, while a holder that outlasts the bound
// still refuses the push with ResourceExhausted instead of blocking the
// session indefinitely.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/gittest"
)

// TestReceivePackWaitsOutShortUpdateLock proves a push succeeds when the
// per-repository update lock is held briefly at begin time — the automatic
// publisher refresh poll's shape — instead of being refused on sight.
func TestReceivePackWaitsOutShortUpdateLock(t *testing.T) {
	root := t.TempDir()
	gitDir, repoID := pushFixture(t, root, "repo")
	worktree := filepath.Dir(gitDir)
	serveForTestAt(t, root)
	c := dialForTest(t, root)
	addSource(t, c, gitDir)
	awaitTorrents(t, c, 2)

	lockPath := pushLockFile(root, repoID)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatalf("create the transactions directory: %v", err)
	}
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatalf("create the transient update lock: %v", err)
	}
	// A refresh-poll-shaped holder: releases well inside pushLockWait.
	release := time.After(600 * time.Millisecond)

	clientDir := filepath.Join(root, "client")
	gittest.Clone(t, worktree, clientDir)
	gittest.Commit(t, clientDir, "pushed.txt", "waited for the lock\n", "pushed during refresh")
	newOID := gittest.Head(t, clientDir)
	oldOID := strings.TrimSpace(gittest.Git(t, clientDir, "rev-parse", "main~1"))

	go func() {
		<-release
		_ = os.Remove(lockPath)
	}()

	started := time.Now()
	p := pushFromClient(t, c, repoID, clientDir, oldOID, newOID)
	if waited := time.Since(started); waited < 550*time.Millisecond {
		t.Fatalf("push returned after %s; it did not wait out the lock holder", waited)
	}
	requirePushAccepted(t, p, "refs/heads/main")
	if got := refOID(t, worktree, "refs/heads/main"); got != newOID {
		t.Fatalf("source ref after the wait = %s, want %s", got, newOID)
	}
}

// TestReceivePackRefusedAfterLockWaitBound proves a holder that outlasts
// pushLockWait still refuses the push promptly with ResourceExhausted and
// moves no ref (§12.3 step 4).
func TestReceivePackRefusedAfterLockWaitBound(t *testing.T) {
	srv, gitDir, repoID := preparePushServer(t)
	srv.pushLockWait = 100 * time.Millisecond
	worktree := filepath.Dir(gitDir)
	oldOID := strings.TrimSpace(gittest.Git(t, worktree, "rev-parse", "main"))

	lockPath := pushLockFile(srv.root, repoID)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatalf("create the transactions directory: %v", err)
	}
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatalf("create the stuck update lock: %v", err)
	}

	clientDir := filepath.Join(t.TempDir(), "client")
	gittest.Clone(t, worktree, clientDir)
	gittest.Commit(t, clientDir, "pushed.txt", "refused after the bound\n", "pushed against a stuck lock")
	newOID := gittest.Head(t, clientDir)
	packBytes := buildClientPack(t, os.Environ(), clientDir,
		[]string{newOID, "--not", oldOID}, filepath.Join(t.TempDir(), "push.pack"))

	stream := newFakeStream(context.Background(), []*gotdv1.ReceiveFrame{
		headerFrame(repoID, "stuck-lock"),
		dataFrame(commandSection([]string{oldOID + " " + newOID + " refs/heads/main"},
			"report-status side-band-64k atomic")),
		dataFrame(packBytes),
	})
	stream.eof = true
	if err := srv.ReceivePack(stream); err != nil {
		t.Fatalf("push session with a stuck lock: %v", err)
	}
	if code := statusOf(t, stream).GetCode(); code != gotdv1.ErrorCode_ERROR_CODE_RESOURCE_EXHAUSTED {
		t.Fatalf("push past the lock-wait bound = %v, want RESOURCE_EXHAUSTED", code)
	}
	if got := refOID(t, worktree, "refs/heads/main"); got != oldOID {
		t.Fatalf("ref moved to %s during a lock-bound refusal", got)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("the stuck holder's lock vanished: %v", err)
	}
}
