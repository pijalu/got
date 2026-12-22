// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

// Unix crash-model helpers for the M25.1 acceptance suite: SIGKILL delivery,
// liveness polling, and the constrained file-descriptor serve.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// killPID delivers SIGKILL to the daemon process.
func killPID(t *testing.T, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL %d: %v", pid, err)
	}
}

// TestCrashRecoverySoakAfterSigkill soaks the §10 crash contract: a daemon
// killed without any drain leaves socket and PID debris behind, and the next
// start recovers — registry intact, seeds re-verified and re-registered —
// over repeated cycles, not just one lucky restart.
func TestCrashRecoverySoakAfterSigkill(t *testing.T) {
	if testing.Short() {
		t.Skip("crash soak needs the real binary")
	}
	bin := buildGot(t)
	root := stateDirForTest(t)
	waitDaemonExitAt(t, root)

	gitDir := publisherFixture(t, root, "repo", "demo")
	dataDir := publishDataDir(gitDir)
	ingestArtifact(t, dataDir, "soak.pack", 8192)

	const cycles = 3
	for cycle := 1; cycle <= cycles; cycle++ {
		if out, err := runGot(t, bin, root, "daemon", "start"); err != nil {
			t.Fatalf("cycle %d: daemon start: %v\n%s", cycle, err, out)
		}
		c := dialForTest(t, root)
		if cycle == 1 {
			mustAddRepository(t, c, gitDir)
		}
		awaitTorrents(t, c, 1)
		st, err := c.Status(context.Background())
		if err != nil {
			t.Fatalf("cycle %d: status: %v", cycle, err)
		}
		_ = c.Close()
		if st.Registry.Repositories != 1 {
			t.Fatalf("cycle %d: registry shows %d repositories, want 1", cycle, st.Registry.Repositories)
		}

		// The crash: no stop, no drain, SIGKILL to the detached process.
		pid, err := ReadPID(root)
		if err != nil {
			t.Fatalf("cycle %d: ReadPID before crash: %v", cycle, err)
		}
		killPID(t, pid)
		waitProcessGone(t, pid)
		assertCrashDebrisPresent(t, root)

		// The restart must recover everything without human cleanup.
		if out, err := runGot(t, bin, root, "daemon", "start"); err != nil {
			t.Fatalf("cycle %d: restart after crash: %v\n%s", cycle, err, out)
		}
		c2 := dialForTest(t, root)
		awaitTorrents(t, c2, 1)
		_ = c2.Close()
	}

	// Cleanup runs the graceful drain over the recovered state.
	stopDaemon(t, bin, root)
}

// assertCrashDebrisPresent proves the crash was real: the debris a crash
// leaves behind is exactly what the next start must clean up.
func assertCrashDebrisPresent(t *testing.T, root string) {
	t.Helper()
	l := NewLayout(root)
	if _, err := os.Stat(l.PID); err != nil {
		t.Fatalf("crash left no PID debris: %v", err)
	}
}

// pidAlive reports whether pid is a live process right now, without
// waiting for anything: the daemon-stop contract test needs an instant
// answer, not a poll.
func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// waitProcessGone polls until pid is no longer a live process.
func waitProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("daemon pid %d did not die after SIGKILL", pid)
}

// serveUnderFileDescriptorBudget lowers RLIMIT_NOFILE to budget, serves a
// daemon, and requires it to answer status; the budget is restored on
// cleanup. This is the M25.1 low file-descriptor failure acceptance.
func serveUnderFileDescriptorBudget(t *testing.T, budget uint64) {
	t.Helper()
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Skipf("Getrlimit unsupported: %v", err)
	}
	if budget > limit.Max {
		t.Skipf("budget %d exceeds the hard limit %d", budget, limit.Max)
	}
	original := limit.Cur
	limit.Cur = budget
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Skipf("Setrlimit refused: %v", err)
	}
	t.Cleanup(func() {
		limit.Cur = original
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
	})

	root := filepath.Join(t.TempDir(), "state")
	serveForTestAt(t, root, WithCacheRoot(filepath.Join(t.TempDir(), "cache")))
	c := dialForTest(t, root)
	st, err := c.Status(context.Background())
	if err != nil {
		t.Fatalf("Status under %d-fd budget: %v", budget, err)
	}
	if !st.Running {
		t.Fatalf("status under fd budget: %+v, want running", st)
	}
	_ = c.Close()
	stopDaemonLocal(t, root)
}
