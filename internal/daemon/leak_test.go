// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// These tests guard the test harness itself: a daemon spawned by a test that
// then fails (t.Fatalf runs t.Cleanup) or restarts a detached daemon before
// returning must never outlive the test process that created it.

// TestDaemonLeakFatalHelper is only active in a child test-binary process.
// It starts a real daemon through runGot, records its PID outside the daemon's
// state root, and then fails with t.Fatalf — without registering any cleanup
// of its own. The outer test requires inner exit code 1 AND a dead PID.
func TestDaemonLeakFatalHelper(t *testing.T) {
	mode := os.Getenv("GOT_DAEMON_LEAK_HELPER")
	if mode == "" {
		t.Skip("subprocess helper for TestRunGotCleansDaemonWhenTestFailsFatally")
	}
	bin := buildGot(t)
	stateDir := os.Getenv("GOT_DAEMON_LEAK_STATE_DIR")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	args := []string{"daemon", "start"}
	if mode == "init" {
		args = []string{"init", "--repo", filepath.Join(stateDir, "repo"), "--bare"}
	}
	if out, err := runGot(t, bin, stateDir, args...); err != nil {
		t.Fatalf("helper %v: %v\n%s", args, err, out)
	}
	pid, err := ReadPID(stateDir)
	if err != nil {
		t.Fatalf("helper ReadPID: %v", err)
	}
	if _, err := tryHealth(stateDir); err != nil {
		t.Fatalf("helper daemon not healthy at %s: %v", stateDir, err)
	}
	pidFile := os.Getenv("GOT_DAEMON_LEAK_PID_FILE")
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		t.Fatalf("helper write pid file: %v", err)
	}
	t.Fatalf("simulated test failure after daemon start (mode=%s)", mode)
}

func TestRunGotCleansDaemonWhenTestFailsFatally(t *testing.T) {
	for _, mode := range []string{"init", "start"} {
		t.Run(mode, func(t *testing.T) {
			tmpRoot, stateDir, pidFile := shortTempLayout(t)
			t.Cleanup(func() {
				cleanupLeakedHelperDaemons(tmpRoot, pidFile)
				_ = os.RemoveAll(tmpRoot)
			})

			cmd := exec.Command(os.Args[0], "-test.run=^TestDaemonLeakFatalHelper$", "-test.v", "-test.timeout=90s")
			cmd.Env = replaceTestEnv(os.Environ(), map[string]string{
				"TMPDIR":                    tmpRoot,
				"GOT_DAEMON_LEAK_HELPER":    mode,
				"GOT_DAEMON_LEAK_PID_FILE":  pidFile,
				"GOT_DAEMON_LEAK_STATE_DIR": stateDir,
			})
			out, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("helper exit = %v, want exit status 1 from simulated t.Fatalf\n%s", err, out)
			}
			pidBytes, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatalf("read helper pid file: %v\n%s", err, out)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
			if err != nil || pid <= 0 {
				t.Fatalf("bad helper pid %q", string(pidBytes))
			}
			if !waitTestPIDGone(pid, 10*time.Second) {
				t.Errorf("daemon pid %d leaked after inner t.Fatalf (mode=%s)", pid, mode)
			}
		})
	}
}

// TestForegroundSignalDrainLeavesNoDaemonOrTempBins runs the real acceptance
// test in an isolated TMPDIR subprocess and checks that once the test binary
// exits, no daemon it started still runs and its temp binary root is gone.
func TestForegroundSignalDrainLeavesNoDaemonOrTempBins(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("foreground drain is unix-only")
	}
	if testing.Short() {
		t.Skip("subprocess daemon drain check needs real processes")
	}
	tmpRoot, _, _ := shortTempLayout(t)
	t.Cleanup(func() {
		cleanupLeakedHelperDaemons(tmpRoot, "")
		_ = os.RemoveAll(tmpRoot)
	})

	cmd := exec.Command(os.Args[0], "-test.run=^TestForegroundSignalDrainReleasesState$", "-test.v", "-test.timeout=90s")
	cmd.Env = replaceTestEnv(os.Environ(), map[string]string{"TMPDIR": tmpRoot})
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("inner TestForegroundSignalDrainReleasesState failed: %v\n%s", err, out)
	}

	leaked := daemonPIDsWithStateUnder(tmpRoot)
	if len(leaked) > 0 {
		t.Errorf("daemons still running after test binary exited: pids %v\n%s", leaked, out)
	}
	binDirs, err := filepath.Glob(filepath.Join(tmpRoot, "got-*-bin-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(binDirs) > 0 {
		t.Errorf("temporary binary directories leaked after test binary exited: %v", binDirs)
	}
}

// shortTempLayout picks a short root so macOS sun_path (~104 bytes) never
// overflows on the daemon socket inside deeply nested test state dirs.
func shortTempLayout(t *testing.T) (tmpRoot, stateDir, pidFile string) {
	t.Helper()
	baseDir := ""
	if runtime.GOOS != "windows" {
		baseDir = "/tmp"
	}
	tmpRoot, err := os.MkdirTemp(baseDir, "g1t-")
	if err != nil {
		t.Fatal(err)
	}
	return tmpRoot, filepath.Join(tmpRoot, "s"), filepath.Join(tmpRoot, "pid")
}

func replaceTestEnv(base []string, kv map[string]string) []string {
	out := make([]string, 0, len(base)+len(kv))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, drop := kv[name]; !drop {
			out = append(out, entry)
		}
	}
	for k, v := range kv {
		out = append(out, k+"="+v)
	}
	return out
}

func waitTestPIDGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !pidAlive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// daemonPIDsWithStateUnder lists foreground/daemon got processes whose
// GOT_DAEMON_STATE_DIR lies inside root, using the kernel environment.
func daemonPIDsWithStateUnder(root string) []int {
	if runtime.GOOS == "windows" {
		return nil
	}
	out, err := exec.Command("ps", "eww", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil
	}
	prefixes := rootStatePrefixes(root)
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		pid, sd, ok := pidAndStateDirFromPSLine(line)
		if ok && pid != os.Getpid() && underAnyPrefix(sd, prefixes) {
			pids = append(pids, pid)
		}
	}
	return pids
}

func rootStatePrefixes(root string) []string {
	clean := filepath.Clean(root) + string(os.PathSeparator)
	if strings.HasPrefix(filepath.Clean(root), "/private") {
		return []string{clean}
	}
	return []string{clean, "/private" + clean}
}

func pidAndStateDirFromPSLine(line string) (int, string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, "", false
	}
	pid, err := strconv.Atoi(fields[0])
	if err != nil || pid <= 0 {
		return 0, "", false
	}
	for _, f := range fields[1:] {
		if sd, ok := strings.CutPrefix(f, "GOT_DAEMON_STATE_DIR="); ok {
			return pid, filepath.Clean(sd), true
		}
	}
	return 0, "", false
}

func underAnyPrefix(path string, prefixes []string) bool {
	candidate := path + string(os.PathSeparator)
	for _, p := range prefixes {
		if strings.HasPrefix(candidate, p) {
			return true
		}
	}
	return false
}

func cleanupLeakedHelperDaemons(tmpRoot, pidFile string) {
	pids := daemonPIDsWithStateUnder(tmpRoot)
	if pidFile != "" {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
				pids = append(pids, pid)
			}
		}
	}
	for _, pid := range pids {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}
	_ = waitAllTestPIDsGone(pids, 5*time.Second)
}

func waitAllTestPIDsGone(pids []int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		anyAlive := false
		for _, pid := range pids {
			if pidAlive(pid) {
				anyAlive = true
				break
			}
		}
		if !anyAlive {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}
