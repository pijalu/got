// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// TestPublishCLIExitHelper runs one `got publish` invocation in a child process
// so the parent test observes a real process exit status.
func TestPublishCLIExitHelper(t *testing.T) {
	if os.Getenv("GOT_PUBLISH_EXIT_HELPER") != "1" {
		t.Skip("helper process for TestFailedPublishCLIExitsNonZeroAndKeepsState")
	}
	sep := -1
	for i, arg := range os.Args {
		if arg == "--" {
			sep = i
			break
		}
	}
	args := []string{}
	if sep >= 0 {
		args = os.Args[sep+1:]
	}
	if err := run(args); err != nil {
		_, _ = os.Stderr.WriteString("got: " + err.Error() + "\n")
		os.Exit(1)
	}
	os.Exit(0)
}

func runPublishSubprocess(t *testing.T, args ...string) (int, string) {
	t.Helper()
	cmdArgs := append([]string{"-test.run=^TestPublishCLIExitHelper$", "--"}, args...)
	cmd := exec.Command(os.Args[0], cmdArgs...)
	cmd.Env = append(os.Environ(),
		"GOT_PUBLISH_EXIT_HELPER=1",
		"GOT_DAEMON_ENDPOINT=",
		"GOT_DAEMON_STATE_DIR="+filepath.Join(t.TempDir(), "isolated-daemon"),
		"GOT_DHT=off",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &bytes.Buffer{}
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run publish helper: %v (stderr %s)", err, stderr.String())
		}
		exitCode = exitErr.ExitCode()
	}
	return exitCode, stderr.String()
}

type publishBaseline struct {
	stateFile   string
	ptrFile     string
	stateBefore []byte
	ptrBefore   []byte
}

func setupPublishBaseline(t *testing.T) (string, publishBaseline) {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	gittest.InitWorktree(t, repoDir, "main")
	gittest.Commit(t, repoDir, "first.txt", "first\n", "initial commit")
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	first, err := publish.Publish(ctx, publish.Options{
		RepoPath: repoDir, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
	})
	if err != nil {
		t.Fatalf("initial publish: %v", err)
	}
	first.Seeder.Close()

	b := publishBaseline{
		stateFile: filepath.Join(state.PublisherDir(gitDir), state.PublisherFile),
		ptrFile:   filepath.Join(state.PublisherDir(gitDir), "pointer.json"),
	}
	if first.PointerPath != b.ptrFile {
		t.Fatalf("default pointer path = %s, want %s", first.PointerPath, b.ptrFile)
	}
	if b.stateBefore, err = os.ReadFile(b.stateFile); err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	if b.ptrBefore, err = os.ReadFile(b.ptrFile); err != nil {
		t.Fatalf("read pointer.json: %v", err)
	}
	return root, b
}

func requireBaselineUnchanged(t *testing.T, b publishBaseline) {
	t.Helper()
	gotState, err := os.ReadFile(b.stateFile)
	if err != nil {
		t.Fatalf("read state.json after failed CLI publish: %v", err)
	}
	if !bytes.Equal(gotState, b.stateBefore) {
		t.Fatalf("failed CLI publish advanced state.json (%d -> %d bytes)", len(b.stateBefore), len(gotState))
	}
	gotPtr, err := os.ReadFile(b.ptrFile)
	if err != nil {
		t.Fatalf("read pointer.json after failed CLI publish: %v", err)
	}
	if !bytes.Equal(gotPtr, b.ptrBefore) {
		t.Fatalf("failed CLI publish changed pointer.json (%d -> %d bytes)", len(b.ptrBefore), len(gotPtr))
	}
}

func TestFailedPublishCLIExitsNonZeroAndKeepsState(t *testing.T) {
	root, b := setupPublishBaseline(t)
	repoDir := filepath.Join(root, "repo")
	gittest.Commit(t, repoDir, "second.txt", "second\n", "second commit")

	pointerDirTarget := filepath.Join(root, "pointer-is-a-dir")
	if err := os.MkdirAll(pointerDirTarget, 0o700); err != nil {
		t.Fatalf("mkdir pointer dir target: %v", err)
	}
	regularParent := filepath.Join(root, "regular-file")
	if err := os.WriteFile(regularParent, []byte("file"), 0o600); err != nil {
		t.Fatalf("write regular parent: %v", err)
	}
	torOut := filepath.Join(root, "out.torrent")

	cases := []struct {
		name  string
		extra []string
	}{
		{
			name:  "--pointer existing directory",
			extra: []string{"--pointer", pointerDirTarget, "--torrent", torOut},
		},
		{
			name:  "--torrent regular-file parent",
			extra: []string{"--torrent", filepath.Join(regularParent, "out.torrent")},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"publish", "--repo", repoDir, "--offline", "--no-tracker", "--no-daemon",
				"--no-announce", "--listen", "127.0.0.1:0"}, tc.extra...)
			code, stderr := runPublishSubprocess(t, args...)
			if code == 0 {
				t.Fatalf("got publish exited 0 on invalid target %s", tc.name)
			}
			if strings.TrimSpace(stderr) == "" {
				t.Fatalf("failed got publish printed no error message on stderr")
			}
			requireBaselineUnchanged(t, b)
		})
	}

	if info, serr := os.Stat(pointerDirTarget); serr != nil || !info.IsDir() {
		t.Fatalf("--pointer directory target disturbed: info=%v err=%v", info, serr)
	}
	if _, serr := os.Stat(torOut); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("failed --pointer publish still wrote --torrent file %s (stat err %v)", torOut, serr)
	}
}
