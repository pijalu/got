// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/gitx"
)

func lfsOpsBlobFixture(t *testing.T) (repoDir, gitDir, head string, blobs map[string]string, paths map[string][]string) {
	t.Helper()
	repoDir = filepath.Join(t.TempDir(), "work")
	gittest.InitWorktree(t, repoDir, "main")
	shared := "shared blob content\n"
	files := map[string]string{
		"README.md":      "# test\n",
		"dir/a.bin":      shared,
		"dir/copy.bin":   shared,
		"top-copy.bin":   shared,
		"sub/deep/x.txt": "deep x contents\n",
		"big.txt":        strings.Repeat("B", 5000),
		".gitattributes": "*.bin filter=lfs diff=lfs merge=lfs -text\n",
	}
	for name, content := range files {
		full := filepath.Join(repoDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gittest.Git(t, repoDir, "add", "-A")
	gittest.Git(t, repoDir, "commit", "-q", "-m", "blob ops fixture")
	gittest.Git(t, repoDir, "tag", "-a", "v1", "-m", "annotated v1")
	gittest.Git(t, repoDir, "branch", "feature")
	head = strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "HEAD"))
	gitDir = strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))

	blobs = make(map[string]string)
	paths = make(map[string][]string)
	for name, content := range files {
		oid := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "HEAD:"+name))
		blobs[oid] = content
		paths[oid] = append(paths[oid], name)
	}
	for oid := range paths {
		slices.Sort(paths[oid])
	}
	return repoDir, gitDir, head, blobs, paths
}

func lfsGitLocalAuthoredFixture(t *testing.T) (repoDir, gitDir string, blobs map[string]string, paths map[string][]string) {
	t.Helper()
	repoDir = filepath.Join(t.TempDir(), "backend-work")
	repo := authorBackendRepo(t, repoDir)
	files := map[string]string{
		"README.md":      "# backend\n",
		"sub/nested.txt": "written by gitlocal porcelain\n",
		"sub/dup.txt":    "written by gitlocal porcelain\n",
	}
	for name, content := range files {
		full := filepath.Join(repoDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := repo.Add(filepath.ToSlash(name)); err != nil {
			t.Fatalf("backend Add %s: %v", name, err)
		}
	}
	if _, err := repo.Commit("backend second commit", CommitOptions{}); err != nil {
		t.Fatalf("backend Commit: %v", err)
	}
	gittest.Git(t, repoDir, "tag", "-a", "v1", "-m", "annotated on backend commit")
	gitDir = strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))

	// Canonical Git interop both ways: fsck --strict clean outbound, ls-tree agreement inbound.
	gittest.Git(t, repoDir, "fsck", "--strict", "--no-dangling")
	blobs = make(map[string]string)
	paths = make(map[string][]string)
	for name, content := range files {
		if got := gittest.Git(t, repoDir, "show", "HEAD:"+name); got != content {
			t.Fatalf("canonical git read %q for %s, want %q", got, name, content)
		}
		oid := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "HEAD:"+name))
		blobs[oid] = content
		paths[oid] = append(paths[oid], name)
	}
	for oid := range paths {
		slices.Sort(paths[oid])
	}
	return repoDir, gitDir, blobs, paths
}

func TestBlobReadAndPathOpsAcrossEngines(t *testing.T) {
	skipWithoutCanonicalGit(t)
	ctx := context.Background()
	_, gitDirA, headA, blobsA, pathsA := lfsOpsBlobFixture(t)
	_, gitDirB, blobsB, pathsB := lfsGitLocalAuthoredFixture(t)

	canonical, err := gitx.New(ctx)
	if err != nil {
		t.Fatalf("gitx.New: %v", err)
	}
	backend := NewBackend()
	engines := []struct {
		name string
		ops  gitops.Ops
	}{
		{"canonical", canonical},
		{"gitlocal", backend},
	}

	for _, fixture := range []struct {
		name   string
		gitDir string
		head   string
		blobs  map[string]string
		paths  map[string][]string
	}{
		{"git-authored", gitDirA, headA, blobsA, pathsA},
		{"backend-authored", gitDirB, strings.TrimSpace(gittest.Git(t, gitDirB, "rev-parse", "refs/heads/main")), blobsB, pathsB},
	} {
		for _, eng := range engines {
			t.Run(fixture.name+"/"+eng.name, func(t *testing.T) {
				checkBlobOpsContract(t, ctx, eng.ops, fixture.gitDir, fixture.head, fixture.blobs, fixture.paths)
			})
		}
	}
}

var errSentinelLFSOps = errors.New("stop blob walk")

func checkBlobOpsContract(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir, head string,
	wantBlobs map[string]string, wantPaths map[string][]string,
) {
	t.Helper()
	checkWalkSmallBlobsContract(t, ctx, ops, gitDir, wantBlobs, wantPaths)
	checkBlobPathsContract(t, ctx, ops, gitDir, head, wantPaths)
}

func checkWalkSmallBlobsContract(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir string,
	wantBlobs map[string]string, wantPaths map[string][]string,
) {
	t.Helper()
	assertWalkSmallBlobsAll(t, ctx, ops, gitDir, wantBlobs, wantPaths)
	assertWalkSmallBlobsCaps(t, ctx, ops, gitDir)
	assertWalkSmallBlobsStopsEarly(t, ctx, ops, gitDir)
}

func assertWalkSmallBlobsAll(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir string,
	wantBlobs map[string]string, wantPaths map[string][]string,
) {
	t.Helper()
	got := make(map[string]string)
	err := ops.WalkSmallBlobs(ctx, gitDir, []string{"refs/heads/main", "refs/tags/v1"}, 4096, func(oid string, content []byte) error {
		if _, dup := got[oid]; dup {
			t.Errorf("WalkSmallBlobs visited blob %s twice", oid)
		}
		got[oid] = string(content)
		return nil
	})
	if err != nil {
		t.Fatalf("WalkSmallBlobs: %v", err)
	}
	expected := 0
	for oid, content := range wantBlobs {
		if len(content) <= 4096 {
			expected++
			if got[oid] != content {
				t.Fatalf("WalkSmallBlobs content for %v = %q, want %q", wantPaths[oid], got[oid], content)
			}
		}
	}
	if len(got) != expected {
		t.Fatalf("WalkSmallBlobs visited %d blobs, want %d small blobs (non-blobs must be skipped)", len(got), expected)
	}
}

func assertWalkSmallBlobsCaps(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir string) {
	t.Helper()
	revs := []string{"refs/heads/main", "refs/tags/v1"}
	calls := 0
	if err := ops.WalkSmallBlobs(ctx, gitDir, revs, 4, func(string, []byte) error { calls++; return nil }); err != nil || calls != 0 {
		t.Fatalf("WalkSmallBlobs(maxBytes=4) = calls %d, err %v; want 0, nil", calls, err)
	}
	if err := ops.WalkSmallBlobs(ctx, gitDir, revs, 20, func(_ string, content []byte) error {
		calls++
		if len(content) > 20 {
			t.Errorf("WalkSmallBlobs(maxBytes=20) yielded %d bytes", len(content))
		}
		return nil
	}); err != nil || calls == 0 {
		t.Fatalf("WalkSmallBlobs(maxBytes=20) = calls %d, err %v; want positive count, nil", calls, err)
	}
}

func assertWalkSmallBlobsStopsEarly(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir string) {
	t.Helper()
	sentinel := errSentinelLFSOps
	seenBeforeStop := 0
	stopErr := ops.WalkSmallBlobs(ctx, gitDir, []string{"refs/heads/main", "refs/tags/v1"}, 4096, func(string, []byte) error {
		seenBeforeStop++
		return sentinel
	})
	if !errors.Is(stopErr, sentinel) || seenBeforeStop != 1 {
		t.Fatalf("WalkSmallBlobs early stop = (%v, visits %d), want (%v, 1)", stopErr, seenBeforeStop, sentinel)
	}
}

func checkBlobPathsContract(t *testing.T, ctx context.Context, ops gitops.Ops, gitDir, head string,
	wantPaths map[string][]string,
) {
	t.Helper()
	pathMap, err := ops.BlobPaths(ctx, gitDir, []string{"refs/heads/main", "refs/tags/v1"})
	if err != nil {
		t.Fatalf("BlobPaths: %v", err)
	}
	if len(pathMap) != len(wantPaths) {
		t.Fatalf("BlobPaths mapped %d blob ids, want %d (no trees/commits/submodules)", len(pathMap), len(wantPaths))
	}
	for oid, want := range wantPaths {
		if !slices.Equal(pathMap[oid], want) {
			t.Fatalf("BlobPaths[%s] = %v, want %v", oid, pathMap[oid], want)
		}
	}

	// Passing the commit oid directly as a rev resolves the same tree.
	byOID, err := ops.BlobPaths(ctx, gitDir, []string{head})
	if err != nil {
		t.Fatalf("BlobPaths by commit oid: %v", err)
	}
	for oid, want := range wantPaths {
		if !slices.Equal(byOID[oid], want) {
			t.Fatalf("BlobPaths(commit oid)[%s] = %v, want %v", oid, byOID[oid], want)
		}
	}
}
