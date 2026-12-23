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

type lfsOptInPublisher struct {
	cmd    *exec.Cmd
	done   chan error
	stdout *lockedBuffer
	stderr *lockedBuffer
}

func TestE2ELFSRefusalAndExplicitOptIn(t *testing.T) {
	h := newHarness(t)
	daemonState := filepath.Join(h.root, "daemon-state")
	trackDaemonDir(t, daemonState)
	publisherEnv := lfsPublisherEnv(h, daemonState)
	gitDir := commitE2ELFSFixture(t, h)

	assertDefaultLFSRefused(t, h, publisherEnv, gitDir)

	srv := startLFSOptInPublish(t, h, publisherEnv)
	waitForLFSPublisherServing(t, srv.stdout, srv.done)
	assertLFSWarningStreams(t, srv.stdout, srv.stderr)
	assertCloneHasLFSStub(t, h, daemonState)
	stopLFSOptInPublish(t, srv)
}

func lfsPublisherEnv(h *harness, daemonState string) []string {
	env := envWith(h.gitEnv(),
		"GOT_DAEMON_STATE_DIR="+daemonState,
		"GOT_NO_DAEMON=1",
		"GOT_DHT=off",
		"GOT_NO_TRACKER=1",
	)
	// Never let an inherited remote endpoint redirect the CLI to the user's daemon.
	return envWith(env, "GOT_DAEMON_ENDPOINT=")
}

func commitE2ELFSFixture(t *testing.T, h *harness) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.repoDir, ".gitattributes"), []byte("*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.repoDir, "big.bin"), []byte(e2eLFSPointer()), 0o600); err != nil {
		t.Fatal(err)
	}
	h.mustGit(h.repoDir, "add", ".gitattributes", "big.bin")
	h.mustGit(h.repoDir, "commit", "-m", "add lfs pointer")
	return strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "--absolute-git-dir"))
}

// Default `got publish` must refuse loudly on both engines, leave stdout clean,
// and create neither pointer.json nor state.json.
func assertDefaultLFSRefused(t *testing.T, h *harness, publisherEnv []string, gitDir string) {
	t.Helper()
	for _, noGit := range []string{"0", "1"} {
		assertOneDefaultLFSRefusal(t, h, publisherEnv, gitDir, noGit)
	}
}

func assertOneDefaultLFSRefusal(t *testing.T, h *harness, publisherEnv []string, gitDir, noGit string) {
	t.Helper()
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

func startLFSOptInPublish(t *testing.T, h *harness, publisherEnv []string) *lfsOptInPublisher {
	t.Helper()
	srv := &lfsOptInPublisher{stdout: &lockedBuffer{}, stderr: &lockedBuffer{}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, filepath.Join(binaries, "got"),
		"publish", "--allow-lfs-pointers", "--repo", h.repoDir, "--pointer", h.pointer,
		"--listen", "127.0.0.1:0", "--offline", "--no-tracker")
	cmd.Dir = h.repoDir
	cmd.Env = envWith(publisherEnv, "GOT_NO_GIT=0")
	cmd.Stdout = srv.stdout
	cmd.Stderr = srv.stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start opt-in got publish: %v", err)
	}
	srv.cmd = cmd
	srv.done = make(chan error, 1)
	go func() {
		srv.done <- cmd.Wait()
		close(srv.done)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-srv.done
	})
	return srv
}

func assertLFSWarningStreams(t *testing.T, stdout, stderr *lockedBuffer) {
	t.Helper()
	if !strings.Contains(strings.ToLower(stderr.String()), "warning") || !strings.Contains(stderr.String(), "big.bin") {
		t.Fatalf("opt-in stderr lacks LFS pointer warning with path:\n%s", stderr.String())
	}
	if strings.Contains(strings.ToLower(stdout.String()), "warning") {
		t.Fatalf("opt-in warning leaked to stdout:\n%s", stdout.String())
	}
}

func assertCloneHasLFSStub(t *testing.T, h *harness, daemonState string) {
	t.Helper()
	consumerEnv := envWith(h.gitEnv(),
		"GOT_CACHE="+filepath.Join(h.root, "consumer-cache"),
		"GOT_DAEMON_STATE_DIR="+daemonState,
		// GitHub runners preinstall git-lfs and its global filter-process config,
		// which otherwise smudges big.bin from got::...git/info/lfs (not an HTTP
		// LFS server) and fails checkout. Skip smudge so checkout writes the LFS
		// pointer stub itself — the exact bytes this test asserts below — and
		// behave identically whether or not git-lfs is installed.
		"GIT_LFS_SKIP_SMUDGE=1",
	)
	cloneDir := filepath.Join(h.root, "clone")
	if out, err := runGotDir(t, consumerEnv, h.root, "clone", "--pointer", h.pointer, cloneDir); err != nil {
		t.Fatalf("got clone of --allow-lfs-pointers publication failed: %v\n%s", err, out)
	}
	gotBlob, err := os.ReadFile(filepath.Join(cloneDir, "big.bin"))
	if err != nil {
		t.Fatalf("read cloned big.bin: %v", err)
	}
	if string(gotBlob) != e2eLFSPointer() {
		t.Fatalf("cloned big.bin = %q, want LFS pointer stub %q", gotBlob, e2eLFSPointer())
	}
}

// Graceful shutdown so the seeder releases its sockets and lock files.
func stopLFSOptInPublish(t *testing.T, srv *lfsOptInPublisher) {
	t.Helper()
	_ = srv.cmd.Process.Signal(os.Interrupt)
	select {
	case <-srv.done:
	case <-time.After(15 * time.Second):
		_ = srv.cmd.Process.Kill()
		<-srv.done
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
