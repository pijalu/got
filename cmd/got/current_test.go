// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

func TestPublishReportPrintsSingleStableBeacon(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	authorSourceRepository(t, sourceDir)
	result := publishSource(t, sourceDir, filepath.Join(root, "pointer.json"))
	t.Cleanup(result.Seeder.Close)

	out := capturePublishReport(t, result)
	if want := "beacon " + result.Repository + "\n"; !strings.HasPrefix(out, want) {
		t.Fatalf("publish report starts %q, want the stable beacon %q", firstLine(out), want)
	}
	for _, duplicate := range []string{"share ", "repository "} {
		if strings.Contains(out, duplicate) {
			t.Fatalf("publish report retains duplicate %q label:\n%s", duplicate, out)
		}
	}
	if !strings.Contains(out, "packed "+result.Packed+"\n") {
		t.Fatalf("publish report does not retain the immutable packed link as a diagnostic:\n%s", out)
	}
}

func capturePublishReport(t *testing.T, result *publish.Result) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "publish-report")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = file
	reportPublishResult(result, nil)
	os.Stdout = original
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestApplyMirrorSynchronizesEveryPublishedRefBeforeRebase(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	gittest.InitWorktree(t, sourceDir, "main")
	cloneDir := filepath.Join(root, "clone")
	gittest.Clone(t, sourceDir, cloneDir)

	gittest.Commit(t, cloneDir, "local.txt", "local work\n", "local commit")
	upstream := gittest.Commit(t, sourceDir, "upstream.txt", "upstream work\n", "upstream commit")
	gittest.Git(t, sourceDir, "checkout", "-q", "-b", "feature")
	feature := gittest.Commit(t, sourceDir, "feature.txt", "feature work\n", "feature commit")
	gittest.Git(t, sourceDir, "tag", "-a", "v1", "-m", "release one")
	gittest.Git(t, sourceDir, "checkout", "-q", "main")
	gittest.Git(t, sourceDir, "tag", "baseline")

	mirrorDir := filepath.Join(root, "mirror.git")
	if out, err := gittest.GitOutput("", "clone", "-q", "--mirror", sourceDir, mirrorDir); err != nil {
		t.Fatalf("clone mirror: %v\n%s", err, out)
	}
	if _, err := applyMirror(context.Background(), mirrorDir, cloneDir, "origin", false); err == nil ||
		!strings.Contains(err.Error(), "diverged") {
		t.Fatalf("applyMirror error = %v, want the divergence remedy", err)
	}

	assertCurrentTestGitRefs(t, cloneDir, map[string]string{
		"refs/remotes/origin/main":    upstream,
		"refs/remotes/origin/feature": feature,
		"refs/tags/baseline":          upstream,
	})
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "refs/tags/v1^{}")); got != feature {
		t.Errorf("annotated tag peels to %s, want feature %s", got, feature)
	}
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "cat-file", "-t", "refs/tags/v1")); got != "tag" {
		t.Errorf("annotated tag object type = %q, want tag", got)
	}
	gittest.Git(t, cloneDir, "cat-file", "-e", "refs/remotes/origin/feature:feature.txt")

	repo, err := gitlocal.Open(cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Rebase("refs/remotes/origin/main"); err != nil {
		t.Fatalf("rebase onto the freshly synchronized origin tip: %v", err)
	}
	if got := strings.TrimSpace(gittest.Git(t, cloneDir, "rev-parse", "HEAD~1")); got != upstream {
		t.Fatalf("rebased parent = %s, want upstream %s", got, upstream)
	}
	assertCurrentTestFiles(t, cloneDir, "local.txt", "upstream.txt")
}

func assertCurrentTestGitRefs(t *testing.T, repoDir string, refs map[string]string) {
	t.Helper()
	for ref, want := range refs {
		if got := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", ref)); got != want {
			t.Errorf("%s = %s, want %s", ref, got, want)
		}
	}
}

func assertCurrentTestFiles(t *testing.T, repoDir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(repoDir, name)); err != nil {
			t.Errorf("rebased worktree is missing %s: %v", name, err)
		}
	}
}
