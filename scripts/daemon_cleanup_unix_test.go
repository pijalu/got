// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestQuickstartCleanupStopsDaemonsOnFailureWithoutEndpoint runs
// documentation-quickstart.sh with a fake got binary whose first `init`
// spawns a stand-in daemon process, records its PID in daemon.pid, and exits
// non-zero — before the script ever reaches its normal trailing stops. The
// script's EXIT trap must still stop both state dirs and reap every leftover
// daemon PID, ignoring GOT_DAEMON_ENDPOINT and preserving the failure status.
func TestQuickstartCleanupStopsDaemonsOnFailureWithoutEndpoint(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(root, "got.log")
	script := `#!/bin/sh
{
  printf 'args=%s state=%s endpoint=%s\n' "$*" "${GOT_DAEMON_STATE_DIR:-}" "${GOT_DAEMON_ENDPOINT:-}" >> "$FAKE_LOG"
}
if [ "${1:-}" = "init" ]; then
  mkdir -p "$GOT_DAEMON_STATE_DIR"
  sleep 300 </dev/null >/dev/null 2>&1 &
  echo $! > "$GOT_DAEMON_STATE_DIR/daemon.pid"
  exit 3
fi
if [ "${1:-}" = "daemon" ] && [ "${2:-}" = "stop" ]; then
  # Real got daemon stop refuses a non-empty GOT_DAEMON_ENDPOINT.
  if [ -n "${GOT_DAEMON_ENDPOINT:-}" ]; then
    exit 9
  fi
  exit 0
fi
exit 0
`
	fakeGot := filepath.Join(binDir, "got")
	if err := os.WriteFile(fakeGot, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("sh", "documentation-quickstart.sh", work, binDir)
	cmd.Env = append(os.Environ(),
		"FAKE_LOG="+logFile,
		"GOT_DAEMON_ENDPOINT=127.0.0.1:59999",
		"GOT_DAEMON=",
		"GOT_NO_DAEMON=",
		"LC_ALL=C",
	)
	out, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 3 {
		t.Fatalf("quickstart exit = %v, want exit status 3 from init failure preserved\n%s", err, out)
	}

	logData, _ := os.ReadFile(logFile)
	logText := string(logData)
	for _, state := range []string{filepath.Join(work, "publisher-state"), filepath.Join(work, "consumer-state")} {
		wantStop := "args=daemon stop state=" + state + " endpoint=\n"
		if !strings.Contains(logText, wantStop) {
			t.Errorf("cleanup did not call local daemon stop for %s:\n%s", state, logText)
		}
	}
	assertFakeDaemonExited(t, work, logText)
}

func assertFakeDaemonExited(t *testing.T, work, logText string) {
	t.Helper()
	pidPath := filepath.Join(work, "publisher-state", "daemon.pid")
	pidBytes, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("fake daemon pid file missing: %v\nlog:\n%s", err, logText)
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if convErr != nil || pid <= 0 {
		t.Fatalf("bad fake daemon pid %q", string(pidBytes))
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return // daemon process is gone: PASS
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("cleanup left stand-in daemon pid %d running after early failure", pid)
}
