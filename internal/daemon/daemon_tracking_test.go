// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// trackDaemonStateDir registers an idempotent cleanup that stops whatever
// local daemon runs (or may still be starting) against stateDir, before
// t.TempDir's removal runs. Cleanups run LIFO and stateDir is named after its
// enclosing t.TempDir, so registering now always runs before RemoveAll.
func trackDaemonStateDir(t *testing.T, stateDir string) {
	t.Helper()
	if stateDir == "" || protectedStateDir(stateDir) {
		return
	}
	clean := cleanTrackedPath(stateDir)
	t.Cleanup(func() { stopTestDaemonDir(t, clean) })
}

// trackCommandStateDirs registers every state dir a got invocation could use:
// the stateDir argument, an environment override in extra, or a
// --daemon-state-dir flag on the command line.
func trackCommandStateDirs(t *testing.T, stateDir string, extra map[string]string, args []string) {
	t.Helper()
	seen := make(map[string]bool)
	candidates := []string{stateDir, extra[EnvStateDir]}
	candidates = append(candidates, stateDirFlagValues(args)...)
	for _, dir := range candidates {
		if dir == "" || protectedStateDir(dir) {
			continue
		}
		clean := cleanTrackedPath(dir)
		if !seen[clean] {
			seen[clean] = true
			trackDaemonStateDir(t, clean)
		}
	}
}

func stateDirFlagValues(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if v, ok := strings.CutPrefix(args[i], "--daemon-state-dir="); ok && v != "" {
			out = append(out, v)
			continue
		}
		if args[i] == "--daemon-state-dir" && i+1 < len(args) {
			out = append(out, args[i+1])
			i++
		}
	}
	return out
}

// protectedStateDir refuses the developer's real default daemon state root:
// a test cleanup must never stop a daemon outside an isolated test root.
func protectedStateDir(dir string) bool {
	clean := cleanTrackedPath(dir)
	def := cleanTrackedPath(DefaultStateDir())
	return clean == def || clean == string(filepath.Separator) || clean == cleanTrackedPath(os.TempDir())
}

func cleanTrackedPath(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	return abs
}

// stopTestDaemonDir drains through the control protocol and falls back to
// signals on the recorded PID so a mid-startup or unhealthy daemon cannot
// survive t.Fatalf. Never calls helpers that register new cleanups.
func stopTestDaemonDir(t *testing.T, stateDir string) {
	t.Helper()
	l := NewLayout(stateDir)
	_, statErr := os.Stat(l.Socket)
	_, pidErr := ReadPID(stateDir)
	if statErr != nil && pidErr != nil {
		return // no socket and no PID record: nothing to drain
	}
	_ = StopLocal(stateDir, 10*time.Second)
	pid, err := ReadPID(stateDir)
	if err != nil || pid <= 0 {
		// The drain removes the PID file before the process exits; StopLocal
		// already waited on the recorded PID and health endpoint.
		return
	}
	if !daemonTestProcAlive(pid) {
		_ = ClearPID(stateDir)
		return
	}
	signalDaemonTermAndWait(pid, 3*time.Second)
	if daemonTestProcAlive(pid) {
		_ = killDaemonHard(pid)
		waitDaemonProcGone(pid, 5*time.Second)
	}
	if daemonTestProcAlive(pid) {
		t.Errorf("daemon pid %d at %s is still running after cleanup", pid, stateDir)
		return
	}
	_ = ClearPID(stateDir)
}

func signalDaemonTermAndWait(pid int, grace time.Duration) {
	_ = signalDaemonTerm(pid)
	waitDaemonProcGone(pid, grace)
}

func waitDaemonProcGone(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for daemonTestProcAlive(pid) {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
