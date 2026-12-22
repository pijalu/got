// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRecorderCleanupStopsEveryStateDir starts three real local daemons:
// one under pubEnv (the fixed set), one only ever seen through r.run under a
// relay-style state dir, and one whose conEnv later carries a remote
// GOT_DAEMON_ENDPOINT (which makes an unfiltered `got daemon stop` refuse).
// recorder.cleanup must stop all three and be safe to call twice.
func TestRecorderCleanupStopsEveryStateDir(t *testing.T) {
	if testing.Short() {
		t.Skip("recorder cleanup check starts real daemon processes")
	}
	binDir := t.TempDir()
	gotBin := filepath.Join(binDir, executableName("got"))
	build := exec.Command("go", "build", "-o", gotBin, "./cmd/got")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build got: %v\n%s", err, out)
	}

	root := t.TempDir()
	pubState := filepath.Join(root, "publisher-state")
	relayState := filepath.Join(root, "relay-state")
	conState := filepath.Join(root, "consumer-state")
	relayEnv := cleanLocalDaemonEnv(relayEnvPairs(), relayState)
	cleanCon := cleanLocalDaemonEnv(relayEnvPairs(), conState)

	r := &terminalRecorder{
		root: root, bin: binDir,
		running:  make(map[*recordedProcess]bool),
		pubEnv:   cleanLocalDaemonEnv(relayEnvPairs(), pubState),
		conEnv:   append(append([]string{}, cleanCon...), "GOT_DAEMON_ENDPOINT=127.0.0.1:59999"),
		localEnv: cleanLocalDaemonEnv(relayEnvPairs(), filepath.Join(root, "local-state")),
	}
	starts := []struct {
		env      []string
		stateDir string
		id       string
	}{
		{r.pubEnv, pubState, "cleanup-pub-start"},
		{relayEnv, relayState, "cleanup-relay-start"},
		{cleanCon, conState, "cleanup-con-start"},
	}
	pids := make(map[string]int, len(starts))
	t.Cleanup(func() {
		for _, pid := range pids {
			killCleanupTestPID(pid)
		}
	})
	for _, s := range starts {
		if err := r.run(s.env, CaptureLoopback, s.id, s.id, "cleanup test", root, 0, r.got(), "daemon", "start"); err != nil {
			t.Fatalf("start daemon at %s: %v", s.stateDir, err)
		}
		pid := readStateDaemonPID(t, s.stateDir)
		if !cleanupTestPIDAlive(pid) {
			t.Fatalf("daemon pid %d at %s not alive after start", pid, s.stateDir)
		}
		pids[s.stateDir] = pid
	}

	r.cleanup()

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if len(stillAliveCleanupPIDs(pids)) == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if alive := stillAliveCleanupPIDs(pids); len(alive) > 0 {
		t.Errorf("recorder cleanup left daemons running: %v", alive)
	}
	// Second call must be an idempotent no-op, never re-killing a reused PID.
	r.cleanup()
}

func TestDaemonStopEnvStripsEndpointAndPinsStateDir(t *testing.T) {
	base := []string{
		"PATH=/usr/bin:/bin",
		"GOT_DAEMON_ENDPOINT=remote.example:7073",
		"GOT_DAEMON=remote",
		"GOT_NO_DAEMON=1",
		"GOT_DAEMON_STATE_DIR=/wrong/one",
		"GOT_DAEMON_STATE_DIR=/wrong/two",
		"HOME=/tmp/home",
	}
	stateDir := filepath.Join(t.TempDir(), "relay-state")
	got := daemonStopEnv(base, stateDir)
	joined := strings.Join(got, "\n") + "\n"
	for _, forbidden := range []string{"GOT_DAEMON_ENDPOINT=", "GOT_DAEMON=", "GOT_NO_DAEMON=", "/wrong/"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("daemonStopEnv kept %q in %v", forbidden, got)
		}
	}
	if v := recorderEnvValue(got, "GOT_DAEMON_STATE_DIR"); v != stateDir {
		t.Errorf("GOT_DAEMON_STATE_DIR = %q, want %q", v, stateDir)
	}
	if n := strings.Count(joined, "GOT_DAEMON_STATE_DIR="); n != 1 {
		t.Errorf("GOT_DAEMON_STATE_DIR count = %d, want exactly 1 in %v", n, got)
	}
	if recorderEnvValue(got, "PATH") != "/usr/bin:/bin" || recorderEnvValue(got, "HOME") != "/tmp/home" {
		t.Errorf("daemonStopEnv dropped unrelated env vars: %v", got)
	}
}

func TestRecorderOwnsOnlyStateDirsInsideItsWorkRoot(t *testing.T) {
	root := t.TempDir()
	r := &terminalRecorder{root: root}
	inside := filepath.Join(root, "relay-state")
	if !r.ownsDaemonStateDir(inside) {
		t.Errorf("ownsDaemonStateDir rejected child %s", inside)
	}
	for _, outside := range []string{"", root, filepath.Dir(root), "/Users/muaddib/.local/state/got", filepath.Join(filepath.Dir(root), "relay-state-sibling")} {
		if r.ownsDaemonStateDir(outside) {
			t.Errorf("ownsDaemonStateDir accepted outside path %q", outside)
		}
	}
	r.trackDaemonStateDir("/Users/muaddib/.local/state/got")
	if dirs := r.trackedStateDirs(); len(dirs) != 0 {
		t.Errorf("trackedStateDirs admitted user state dir: %v", dirs)
	}
	emptyRoot := &terminalRecorder{}
	if emptyRoot.ownsDaemonStateDir(inside) {
		t.Error("recorder with empty root must never own any daemon state dir")
	}
}

func relayEnvPairs() map[string]string {
	return map[string]string{
		"GOT_DHT":            "off",
		"GOT_NO_TRACKER":     "1",
		"GOT_DAEMON_PROFILE": "loopback",
	}
}

func cleanLocalDaemonEnv(extra map[string]string, stateDir string) []string {
	drop := map[string]bool{
		"GOT_DAEMON_ENDPOINT":  true,
		"GOT_DAEMON_STATE_DIR": true,
		"GOT_NO_DAEMON":        true,
		"GOT_DAEMON":           true,
		"GOT_DHT":              true,
		"GOT_NO_TRACKER":       true,
		"GOT_DAEMON_PROFILE":   true,
	}
	out := make([]string, 0, len(extra)+len(stateDir)+16)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !drop[name] {
			out = append(out, entry)
		}
	}
	out = append(out, "GOT_DAEMON_STATE_DIR="+stateDir)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func readStateDaemonPID(t *testing.T, stateDir string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(stateDir, "daemon.pid"))
	if err != nil {
		t.Fatalf("read daemon.pid at %s: %v", stateDir, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		t.Fatalf("bad daemon.pid %q at %s", string(data), stateDir)
	}
	return pid
}

func stillAliveCleanupPIDs(pids map[string]int) map[string]int {
	alive := make(map[string]int)
	for sd, pid := range pids {
		if cleanupTestPIDAlive(pid) {
			alive[sd] = pid
		}
	}
	return alive
}
