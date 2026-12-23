// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/transfer"
)

type daemonLFSFixture struct {
	root        string
	repoID      string
	gitDir      string
	statePath   string
	pointerPath string
	stateBefore []byte
	ptrBefore   []byte
	srv         *server
}

func TestRefreshPublisherRefusesLFSPointersBeforeCommit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		noGit string
	}{
		{"canonical-git", "0"},
		{"builtin-go-git", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOT_NO_GIT", tc.noGit)
			f := setupDaemonLFSFixture(t)
			assertRefreshPublisherRefusesLFS(t, f)
		})
	}
}

func setupDaemonLFSFixture(t *testing.T) *daemonLFSFixture {
	t.Helper()
	root := t.TempDir()
	worktree := filepath.Join(root, "lfs-source")
	gittest.InitWorktree(t, worktree, "main")
	gitDir := strings.TrimSpace(gittest.Git(t, worktree, "rev-parse", "--absolute-git-dir"))
	repoID, err := publish.Init(gitDir)
	if err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	pointerPath := filepath.Join(root, "pointer.json")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	first, err := publish.Publish(ctx, publish.Options{
		RepoPath:    worktree,
		PointerPath: pointerPath,
		ListenAddr:  "127.0.0.1:0",
		NoTrackers:  true,
		NoAnnounce:  true,
	})
	if err != nil {
		t.Fatalf("initial publish: %v", err)
	}
	t.Cleanup(first.Seeder.Close)

	statePath := filepath.Join(state.PublisherDir(gitDir), state.PublisherFile)
	stateBefore, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	pointerBefore, err := os.ReadFile(pointerPath)
	if err != nil {
		t.Fatalf("read pointer.json: %v", err)
	}

	// Commit an LFS-tracked pointer blob after sequence 1.
	if err := os.WriteFile(filepath.Join(worktree, ".gitattributes"), []byte("*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pointer := "version https://git-lfs.github.com/spec/v1\n" +
		"oid sha256:" + strings.Repeat("0123456789abcdef", 4) + "\nsize 10485760\n"
	if err := os.WriteFile(filepath.Join(worktree, "big.bin"), []byte(pointer), 0o600); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, worktree, "add", "--", ".gitattributes", "big.bin")
	gittest.Git(t, worktree, "commit", "-q", "-m", "add lfs pointer")

	engine, err := transfer.New(transfer.Config{
		DataDir:    filepath.Join(root, "daemon-engine"),
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("transfer.New: %v", err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return &daemonLFSFixture{
		root: root, repoID: repoID, gitDir: gitDir, statePath: statePath,
		pointerPath: pointerPath, stateBefore: stateBefore, ptrBefore: pointerBefore,
		srv: &server{root: root, engine: engine},
	}
}

func assertRefreshPublisherRefusesLFS(t *testing.T, f *daemonLFSFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rec := &Repository{Kind: KindPublisher, Enabled: true, ID: f.repoID, Source: f.gitDir}
	changed, err := f.srv.refreshPublisher(ctx, rec)
	if changed {
		t.Fatal("refreshPublisher reported a new publication despite LFS pointers")
	}
	if !errors.Is(err, publish.ErrLFSPointers) {
		t.Fatalf("refreshPublisher error = %v, want ErrLFSPointers", err)
	}
	if !strings.Contains(err.Error(), "big.bin") || !strings.Contains(err.Error(), "got publish --allow-lfs-pointers") {
		t.Fatalf("refreshPublisher error %q must name big.bin and the got publish --allow-lfs-pointers remedy", err)
	}
	requireDaemonFileBytes(t, f.statePath, f.stateBefore)
	requireDaemonFileBytes(t, f.pointerPath, f.ptrBefore)

	// Source-watch error logging records the same refusal without advancing state.
	lastErrors := map[string]string{}
	f.srv.refreshSource(ctx, rec, lastErrors)
	if !strings.Contains(lastErrors[f.repoID], "LFS") || !strings.Contains(lastErrors[f.repoID], "big.bin") {
		t.Fatalf("refreshSource recorded error %q, want LFS refusal naming big.bin", lastErrors[f.repoID])
	}
	requireDaemonFileBytes(t, f.statePath, f.stateBefore)
	requireDaemonFileBytes(t, f.pointerPath, f.ptrBefore)
}

func requireDaemonFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s changed (%d bytes before, %d bytes after)", path, len(want), len(got))
	}
}
