// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/daemon"
)

// E2E handoff, seed, and daemon tests deliberately leave detached daemons
// serving after the foreground CLI exits. Every such state root must be
// drained before the test's TempDir is removed and before TestMain removes
// the got binary a leaked daemon is executing.

func trackDaemonDir(t *testing.T, stateDir string) {
	t.Helper()
	if stateDir == "" || protectedDaemonDir(stateDir) {
		return
	}
	abs, err := filepath.Abs(stateDir)
	clean := filepath.Clean(stateDir)
	if err == nil {
		clean = abs
	}
	t.Cleanup(func() { stopTrackedDaemonDir(t, clean) })
}

// trackDaemonEnv tracks state dirs named by GOT_DAEMON_STATE_DIR in env or by
// --daemon-state-dir on args. Only explicit non-empty state dirs are tracked,
// so the suite never stops a daemon in the developer's default state root.
func trackDaemonEnv(t *testing.T, env []string, args ...string) {
	t.Helper()
	if sd := lastEnvValue(env, "GOT_DAEMON_STATE_DIR"); sd != "" {
		trackDaemonDir(t, sd)
	}
	for i := 0; i < len(args); i++ {
		if v, ok := strings.CutPrefix(args[i], "--daemon-state-dir="); ok && v != "" {
			trackDaemonDir(t, v)
		} else if args[i] == "--daemon-state-dir" && i+1 < len(args) {
			trackDaemonDir(t, args[i+1])
			i++
		}
	}
}

func lastEnvValue(env []string, key string) string {
	prefix := key + "="
	val := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			val = strings.TrimPrefix(entry, prefix)
		}
	}
	return val
}

func protectedDaemonDir(dir string) bool {
	clean := filepath.Clean(dir)
	abs, err := filepath.Abs(clean)
	if err == nil {
		clean = abs
	}
	def := filepath.Clean(daemon.DefaultStateDir())
	tmp := filepath.Clean(os.TempDir())
	return clean == def || clean == string(filepath.Separator) || clean == tmp
}

func stopTrackedDaemonDir(t *testing.T, stateDir string) {
	t.Helper()
	// daemon.StopLocal speaks local IPC directly to stateDir and ignores
	// client policy env such as GOT_NO_DAEMON or GOT_DAEMON_ENDPOINT.
	_ = daemon.StopLocal(stateDir, 10*time.Second)
	pid, err := daemon.ReadPID(stateDir)
	if err != nil || pid <= 0 {
		return
	}
	if !cleanupPIDAlive(pid) {
		_ = daemon.ClearPID(stateDir)
		return
	}
	_ = cleanupTermPID(pid)
	waitCleanupPIDGone(pid, 3*time.Second)
	if cleanupPIDAlive(pid) {
		_ = cleanupKillPID(pid)
		waitCleanupPIDGone(pid, 5*time.Second)
	}
	if cleanupPIDAlive(pid) {
		t.Errorf("e2e daemon pid %d at %s still running after cleanup", pid, stateDir)
		return
	}
	_ = daemon.ClearPID(stateDir)
}

func waitCleanupPIDGone(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for cleanupPIDAlive(pid) {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
