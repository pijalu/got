// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

// M25 operational acceptance (docs/archive/plan/daemon.md §11 M25.1–M25.2): the
// service-wrapper foreground unit drains on its termination signal, an
// unwritable state root fails startup cleanly instead of leaving debris, and
// a low file-descriptor budget still yields a working daemon. The SIGKILL
// crash-recovery soak lives in acceptance_unix_test.go.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// TestForegroundSignalDrainReleasesState is the service-wrapper contract:
// `got daemon start --foreground` is the unit launchd/systemd/Windows service
// managers run, and the termination signal they send must produce the same
// clean drain an explicit stop does — PID file gone, state reusable.
func TestForegroundSignalDrainReleasesState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("signal delivery is managed by the service manager on Windows")
	}
	if testing.Short() {
		t.Skip("foreground drain needs the real binary and a live serve")
	}
	bin := buildGot(t)
	root := stateDirForTest(t)
	waitDaemonExitAt(t, root)

	cmd := exec.Command(bin, "daemon", "start", "--foreground")
	cmd.Env = append(os.Environ(), "GOT_DAEMON_STATE_DIR="+root, "GOT_DHT=off")
	if err := cmd.Start(); err != nil {
		t.Fatalf("foreground start: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})

	waitHealthy(t, root)
	pid, err := ReadPID(root)
	if err != nil {
		t.Fatalf("ReadPID while foreground daemon serves: %v", err)
	}
	if pid != cmd.Process.Pid {
		t.Fatalf("PID file says %d, foreground process is %d", pid, cmd.Process.Pid)
	}

	// The signal a service manager sends: the drain is the graceful path.
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("foreground daemon did not exit within 15s of SIGTERM")
	}
	waitDaemonExitAt(t, root)

	// The drained state must be startable again without human cleanup. Stop it
	// before returning so no replacement daemon outlives the test; stateDirForTest
	// also tracks root so a failure above still stops the replacement.
	if out, err := runGot(t, bin, root, "daemon", "start"); err != nil {
		t.Fatalf("restart after foreground drain: %v\n%s", err, out)
	}
	if err := StopLocal(root, 10*time.Second); err != nil {
		t.Fatalf("stop restarted daemon: %v", err)
	}
	waitDaemonExitAt(t, root)
}

// TestServeStartupFailsCleanWhenStateUnwritable is the disk-full relay: a
// state root that cannot be written fails startup with its underlying cause,
// leaving no half-written config or PID file (§10: recovery rejects partial
// staging; a failed start never claims a daemon it could not persist).
func TestServeStartupFailsCleanWhenStateUnwritable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only directory enforcement is the unix write-failure model")
	}
	if testing.Short() {
		t.Skip("startup failure needs a live serve")
	}
	root := stateDirForTest(t)
	// PrepareState already created the layout; make every subsequent write
	// fail the way an ENOSPC write does: the directory refuses them.
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatalf("chmod read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), root) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Serve on a read-only state root succeeded; want a named failure")
		}
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) && !errors.Is(err, os.ErrPermission) {
			t.Fatalf("Serve error %v does not name the write failure", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Serve on a read-only state root neither failed nor became ready within 20s")
	}
	// No daemon was persisted, so no PID debris may claim otherwise.
	if _, err := ReadPID(root); err == nil {
		t.Fatal("failed startup left a PID file behind")
	}
}

// TestLowFileDescriptorStartupRecovers proves the daemon starts and serves
// under a constrained fd budget (M25.1 low file-descriptor failure) and that
// the budget is restored afterwards. The serve body lives in the unix file:
// Windows has no rlimit, so the scenario has nothing to apply and skips
// there via the platform guard below.
func TestLowFileDescriptorStartupRecovers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("RLIMIT_NOFILE is a unix resource")
	}
	if testing.Short() {
		t.Skip("fd-budget serve needs a live serve")
	}
	serveUnderFileDescriptorBudget(t, 64)
}
