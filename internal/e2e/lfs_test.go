// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestE2ELFSRefusalAndExplicitOptIn(t *testing.T) {
	h := newHarness(t)
	daemonState := filepath.Join(h.root, "daemon-state")
	trackDaemonDir(t, daemonState)
	publisherEnv := envWith(h.gitEnv(),
		"GOT_DAEMON_STATE_DIR="+daemonState,
		"GOT_NO_DAEMON=1",
		"GOT_DHT=off",
		"GOT_NO_TRACKER=1",
	)
	// Never let an inherited remote endpoint redirect the CLI to the user's daemon.
	publisherEnv = envWith(publisherEnv, "GOT_DAEMON_ENDPOINT=")

	pointer := e2eLFSPointer()
	if err := os.WriteFile(filepath.Join(h.repoDir, ".gitattributes"), []byte("*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.repoDir, "big.bin"), []byte(pointer), 0o600); err != nil {
		t.Fatal(err)
	}
	h.mustGit(h.repoDir, "add", ".gitattributes", "big.bin")
	h.mustGit(h.repoDir, "commit", "-m", "add lfs pointer")
	gitDir := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "--absolute-git-dir"))

	// Default `got publish` must refuse loudly on both engines, leave stdout clean,
	// and create neither pointer.json nor state.json.
	for _, noGit := range []string{"0", "1"} {
		env := envWith(publisherEnv, "GOT_NO_GIT="+noGit)
		out, errOut, exitCode := runGotSplit(t, env, h.repoDir, 60*time.Second,
			"publish", "--repo", h.repoDir, "--pointer", h.pointer,
			"--listen", "127.0.0.1:0", "--offline", "--no-tracker")
		if exitCode == 0 {
			t.Fatalf("got publish with GOT_NO_GIT=%s succeeded on LFS pointers (stdout=%q stderr=%q)", noGit, out, errOut)
		}
		for _, want := range []string{"LFS", "big.bin", "--allow-lfs-pointers"} {
			if !strings.Contains(errOut, want) {
				t.Fatalf("refusal stderr (GOT_NO_GIT=%s) lacks %q:\n%s", noGit, want, errOut)
			}
		}
		if strings.Contains(out, "beacon ") || strings.Contains(out, "magnet ") {
			t.Fatalf("refused publish printed publication locators on stdout (GOT_NO_GIT=%s): %q", noGit, out)
		}
		for _, path := range []string{h.pointer, filepath.Join(gitDir, "got", "state.json")} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("refused publish created %s (stat err=%v)", path, err)
			}
		}
	}

	// Explicit opt-in publishes pointer stubs with a stderr warning, never stdout.
	var stdout, stderr lockedBuffer
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(binaries, "got"),
		"publish", "--allow-lfs-pointers", "--repo", h.repoDir, "--pointer", h.pointer,
		"--listen", "127.0.0.1:0", "--offline", "--no-tracker")
	cmd.Dir = h.repoDir
	cmd.Env = envWith(publisherEnv, "GOT_NO_GIT=0")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start opt-in got publish: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})

	waitForLFSPublisherServing(t, &stdout, done)
	if !strings.Contains(strings.ToLower(stderr.String()), "warning") || !strings.Contains(stderr.String(), "big.bin") {
		t.Fatalf("opt-in stderr lacks LFS pointer warning with path:\n%s", stderr.String())
	}
	if strings.Contains(strings.ToLower(stdout.String()), "warning") {
		t.Fatalf("opt-in warning leaked to stdout:\n%s", stdout.String())
	}

	// A real loopback `got clone` receives the pointer stub, not the LFS payload.
	consumerEnv := envWith(h.gitEnv(),
		"GOT_CACHE="+filepath.Join(h.root, "consumer-cache"),
		"GOT_DAEMON_STATE_DIR="+daemonState,
	)
	cloneDir := filepath.Join(h.root, "clone")
	if out, err := runGotDir(t, consumerEnv, h.root, "clone", "got::"+h.pointer, cloneDir); err != nil {
		t.Fatalf("got clone of --allow-lfs-pointers publication failed: %v\n%s", err, out)
	}
	gotBlob, err := os.ReadFile(filepath.Join(cloneDir, "big.bin"))
	if err != nil {
		t.Fatalf("read cloned big.bin: %v", err)
	}
	if string(gotBlob) != pointer {
		t.Fatalf("cloned big.bin = %q, want LFS pointer stub %q", gotBlob, pointer)
	}

	// Graceful shutdown so the seeder releases its sockets and lock files.
	_ = cmd.Process.Signal(os.Interrupt)
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

func e2eLFSPointer() string {
	return "version https://git-lfs.github.com/spec/v1\n" +
		"oid sha256:" + strings.Repeat("0123456789abcdef", 4) + "\n" +
		"size 10485760\n"
}

func runGotSplit(t *testing.T, env []string, dir string, timeout time.Duration, args ...string) (string, string, int) {
	t.Helper()
	trackDaemonEnv(t, env, args...)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(binaries, "got"), args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("got %v timed out after %s\nstdout:\n%s\nstderr:\n%s", args, timeout, stdout.String(), stderr.String())
	}
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run got %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func waitForLFSPublisherServing(t *testing.T, stdout *lockedBuffer, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(stdout.String(), "serving; press ctrl-c to stop") {
			return
		}
		select {
		case err := <-done:
			t.Fatalf("opt-in got publish exited early: %v", err)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("opt-in got publish never started serving:\n%s", stdout.String())
}
