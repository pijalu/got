// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package helper_test

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

// gitClient drives one real canonical git binary with the freshly built
// git-remote-got first on PATH and an isolated cache, no DHT and no daemon.
type gitClient struct {
	gitBin string
	env    []string
}

func (g gitClient) run(dir string, args ...string) (string, error) {
	cmd := exec.Command(g.gitBin, args...)
	cmd.Dir = dir
	cmd.Env = g.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (g gitClient) must(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := g.run(dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func buildHelperDir(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go toolchain not on PATH: %v", err)
	}
	dir := t.TempDir()
	name := "git-remote-got"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("module root: %v", err)
	}
	cmd := exec.Command(goBin, "build", "-o", filepath.Join(dir, name), "./cmd/git-remote-got")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build git-remote-got: %v\n%s", err, out)
	}
	return dir
}

func newGitClient(t *testing.T) gitClient {
	t.Helper()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("canonical git not on PATH: %v", err)
	}
	gitBin, err = filepath.Abs(gitBin)
	if err != nil {
		t.Fatalf("abs git path: %v", err)
	}
	helperDir := buildHelperDir(t)
	pathEnv := helperDir + string(os.PathListSeparator) + filepath.Dir(gitBin) +
		string(os.PathListSeparator) + os.Getenv("PATH")
	return gitClient{
		gitBin: gitBin,
		env: []string{
			"PATH=" + pathEnv,
			"GOT_CACHE=" + filepath.Join(t.TempDir(), "cache"),
			"GOT_DHT=off",
			"GOT_NO_DAEMON=1",
			"GOT_NO_TRACKER=1",
			"GIT_TERMINAL_PROMPT=0",
			"LC_ALL=C",
			"GIT_CONFIG_GLOBAL=" + os.DevNull,
			"GIT_CONFIG_SYSTEM=" + os.DevNull,
			"HOME=" + t.TempDir(),
		},
	}
}

func publishGitSource(t *testing.T, repoDir, pointerPath string) *publish.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := publish.Publish(ctx, publish.Options{
		RepoPath:    repoDir,
		PointerPath: pointerPath,
		ListenAddr:  "127.0.0.1:0",
		Now:         func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	t.Cleanup(res.Seeder.Close)
	return res
}

func setupPublishedPointer(t *testing.T) (repoDir, ptrPath, head string) {
	t.Helper()
	root := t.TempDir()
	repoDir = filepath.Join(root, "source")
	gittest.InitWorktree(t, repoDir, "main")
	gittest.Commit(t, repoDir, "two.txt", "second\n", "second commit")
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	ptrDir := filepath.Join(root, "pointer dir")
	if err := os.MkdirAll(ptrDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ptrPath = filepath.Join(ptrDir, "pointer.json")
	publishGitSource(t, repoDir, ptrPath)
	return repoDir, ptrPath, gittest.Head(t, repoDir)
}

func assertClonedHead(t *testing.T, c gitClient, dir, wantHead string) {
	t.Helper()
	if got := strings.TrimSpace(c.must(t, dir, "rev-parse", "HEAD")); got != wantHead {
		t.Fatalf("clone HEAD = %s, want %s", got, wantHead)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
		t.Fatalf("clone missing README.md: %v", err)
	}
	c.must(t, dir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func TestRealGitHelperLSRemoteAndCloneURLs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds git-remote-got and serves loopback torrents")
	}
	repoDir, ptrPath, head := setupPublishedPointer(t)
	c := newGitClient(t)
	fileURI := (&url.URL{Scheme: "file", Path: filepath.ToSlash(ptrPath)}).String()
	remotes := []string{
		"got::" + ptrPath,
		"got::" + fileURI,
		"got://" + fileURI,
		"got://" + filepath.ToSlash(ptrPath),
	}

	t.Run("ls-remote", func(t *testing.T) {
		for _, remote := range remotes {
			checkGitLsRemote(t, c, repoDir, remote, head)
		}
	})
	t.Run("clone", func(t *testing.T) {
		for _, remote := range remotes {
			checkGitClone(t, c, remote, head)
		}
	})
	t.Run("shallow clone --depth 1", func(t *testing.T) {
		for _, remote := range []string{"got::" + ptrPath, "got://" + fileURI} {
			checkGitShallowClone(t, c, remote)
		}
	})
}

func checkGitLsRemote(t *testing.T, c gitClient, dir, remote, head string) {
	t.Helper()
	out, err := c.run(dir, "-c", "protocol.ext.allow=never", "ls-remote", remote)
	if err != nil {
		t.Errorf("git ls-remote %q: %v\n%s", remote, err, out)
		return
	}
	if !strings.Contains(out, head) || !strings.Contains(out, "refs/heads/main") {
		t.Errorf("ls-remote %q output %q does not list main at %s", remote, out, head)
	}
}

func checkGitClone(t *testing.T, c gitClient, remote, head string) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "clone")
	if out, err := c.run("", "clone", remote, dest); err != nil {
		t.Errorf("git clone %q: %v\n%s", remote, err, out)
		return
	}
	assertClonedHead(t, c, dest, head)
}

func checkGitShallowClone(t *testing.T, c gitClient, remote string) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "shallow")
	if out, err := c.run("", "clone", "--depth", "1", remote, dest); err != nil {
		t.Fatalf("git clone --depth 1 %q: %v\n%s", remote, err, out)
	}
	if shallow := strings.TrimSpace(c.must(t, dest, "rev-parse", "--is-shallow-repository")); shallow != "true" {
		t.Fatalf("clone %q shallow = %q, want true", remote, shallow)
	}
	if count := strings.TrimSpace(c.must(t, dest, "rev-list", "--count", "HEAD")); count != "1" {
		t.Fatalf("clone %q commit count = %q, want 1", remote, count)
	}
}

func TestRealGitHelperFetchPullAndRefusals(t *testing.T) {
	if testing.Short() {
		t.Skip("builds git-remote-got and serves loopback torrents")
	}
	repoDir, ptrPath, _ := setupPublishedPointer(t)
	c := newGitClient(t)
	fileURI := (&url.URL{Scheme: "file", Path: filepath.ToSlash(ptrPath)}).String()

	t.Run("fetch and pull from recorded got:// origin", func(t *testing.T) {
		checkGitFetchPullFromGotURL(t, c, repoDir, fileURI, ptrPath)
	})
	t.Run("clean URL refusals", func(t *testing.T) {
		checkGitURLRefusals(t, c)
	})
	t.Run("push options reach receive-pack", func(t *testing.T) {
		out, err := c.run(repoDir, "push", "got::"+ptrPath, "main")
		if err == nil || !strings.Contains(out, "git push needs a running daemon") {
			t.Fatalf("git push without daemon output = %q err = %v, want daemon requirement after option negotiation", out, err)
		}
	})
}

func checkGitFetchPullFromGotURL(t *testing.T, c gitClient, repoDir, fileURI, ptrPath string) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "follower")
	c.must(t, "", "clone", "got://"+fileURI, dest)
	newHead := gittest.Commit(t, repoDir, "three.txt", "third\n", "third commit")
	publishGitSource(t, repoDir, ptrPath)
	c.must(t, dest, "fetch", "origin")
	if got := strings.TrimSpace(c.must(t, dest, "rev-parse", "refs/remotes/origin/main")); got != newHead {
		t.Fatalf("after git fetch origin/main = %s, want %s", got, newHead)
	}
	c.must(t, dest, "pull", "--ff-only")
	if got := strings.TrimSpace(c.must(t, dest, "rev-parse", "HEAD")); got != newHead {
		t.Fatalf("after git pull HEAD = %s, want %s", got, newHead)
	}
}

func checkGitURLRefusals(t *testing.T, c gitClient) {
	t.Helper()
	out, err := c.run("", "ls-remote", "got://")
	if err == nil || !strings.Contains(out, "empty") || strings.Contains(out, "stat got://") {
		t.Errorf("git ls-remote got:// output = %q err = %v, want clean empty-locator error", out, err)
	}
	out, err = c.run("", "ls-remote", "got://file://remotehost/share/x.json")
	if err == nil || !strings.Contains(out, "is not local") || strings.Contains(out, "stat") {
		t.Errorf("git ls-remote remote host output = %q err = %v, want non-local refusal", out, err)
	}
}
