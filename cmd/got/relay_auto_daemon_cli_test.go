// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestDaemonStartCLIRelayAutoLifecycle proves the real `got daemon start`
// command persists relayAuto in daemon.json, reloads it when omitted, refuses
// explicit mismatches on a running daemon, honors GOT_RELAY_AUTO on first start,
// and clears RelayAuto on `--relay=`.
func TestDaemonStartCLIRelayAutoLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("real daemon lifecycle subprocess test")
	}
	base, err := os.MkdirTemp("", "got-ra-cli-")
	if err != nil {
		t.Fatal(err)
	}
	// Registered before any daemon-stop cleanups so LIFO removes only after stop.
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	bin := buildGotForCLITest(t, base)

	s1 := newDaemonCLIStateDir(t, bin, base, "s1")
	testDaemonCLIFlagPersistReloadAndMismatch(t, bin, s1)
	testDaemonCLIClearRelayClearsSavedAuto(t, bin, s1)

	s2 := newDaemonCLIStateDir(t, bin, base, "s2")
	testDaemonCLIEnvFirstStart(t, bin, s2)
}

func buildGotForCLITest(t *testing.T, base string) string {
	t.Helper()
	bin := filepath.Join(base, "got")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build got binary: %v\n%s", err, out)
	}
	return bin
}

func testDaemonCLIFlagPersistReloadAndMismatch(t *testing.T, bin, s1 string) {
	t.Helper()
	mustDaemonStart(t, bin, s1, nil, "--relay-auto")
	if !readDaemonCLIPolicy(t, s1) {
		t.Fatal("daemon.json after --relay-auto lacks relayAuto:true")
	}

	// Explicit mismatch against the running daemon is refused.
	_, stderr, err := runDaemonCLICmd(bin, s1, nil, "start", "--relay-auto=false")
	if err == nil || !strings.Contains(stderr, "relay auto is on but this request disables it") {
		t.Fatalf("running auto daemon accepted --relay-auto=false: err=%v stderr=%q", err, stderr)
	}
	// Matching explicit override against running daemon is accepted.
	mustDaemonStart(t, bin, s1, nil, "--relay-auto")
	mustDaemonStop(t, bin, s1)

	// Later start with omitted flag reloads saved true even if env says false.
	mustDaemonStart(t, bin, s1, []string{"GOT_RELAY_AUTO=false"})
	if !readDaemonCLIPolicy(t, s1) {
		t.Fatal("later start with omitted --relay-auto did not reload saved true")
	}
	mustDaemonStop(t, bin, s1)

	// Explicit --relay-auto=false disables saved true; running mismatch flips side.
	mustDaemonStart(t, bin, s1, nil, "--relay-auto=false")
	if readDaemonCLIPolicy(t, s1) {
		t.Fatal("daemon.json after --relay-auto=false still has RelayAuto true")
	}
	_, stderr, err = runDaemonCLICmd(bin, s1, nil, "start", "--relay-auto")
	if err == nil || !strings.Contains(stderr, "relay auto is off but this request enables it") {
		t.Fatalf("running direct daemon accepted --relay-auto: err=%v stderr=%q", err, stderr)
	}
	mustDaemonStop(t, bin, s1)
}

func testDaemonCLIClearRelayClearsSavedAuto(t *testing.T, bin, s1 string) {
	t.Helper()
	mustDaemonStart(t, bin, s1, nil, "--relay-auto")
	mustDaemonStop(t, bin, s1)
	mustDaemonStart(t, bin, s1, nil, "--relay=")
	if readDaemonCLIPolicy(t, s1) {
		t.Fatal("--relay= did not clear saved RelayAuto")
	}
	mustDaemonStop(t, bin, s1)
}

func testDaemonCLIEnvFirstStart(t *testing.T, bin, s2 string) {
	t.Helper()
	mustDaemonStart(t, bin, s2, []string{"GOT_RELAY_AUTO=1"})
	if !readDaemonCLIPolicy(t, s2) {
		t.Fatal("GOT_RELAY_AUTO=1 on first start did not persist relayAuto:true")
	}
	mustDaemonStop(t, bin, s2)

	// --relay= combined with explicit --relay-auto=true is refused up front.
	_, stderr, err := runDaemonCLICmd(bin, s2, nil, "start", "--relay=", "--relay-auto=true")
	if err == nil || !strings.Contains(stderr, "explicit relay disable cannot be combined with --relay-auto") {
		t.Fatalf("daemon start accepted --relay= with --relay-auto=true: err=%v stderr=%q", err, stderr)
	}
}

type cliSavedNetwork struct {
	Network struct {
		RelayAuto bool `json:"relayAuto"`
	} `json:"network"`
}

func newDaemonCLIStateDir(t *testing.T, bin, base, name string) string {
	t.Helper()
	stateDir := filepath.Join(base, name)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "daemon", "stop")
		cmd.Env = daemonCLIEnv(stateDir, nil)
		_ = cmd.Run()
		// PID backstop only if daemon.json still names a live process.
		data, err := os.ReadFile(filepath.Join(stateDir, "daemon.json"))
		if err != nil {
			return
		}
		var doc struct {
			PID int `json:"pid"`
		}
		if json.Unmarshal(data, &doc) == nil && doc.PID > 0 {
			if proc, err := os.FindProcess(doc.PID); err == nil {
				_ = proc.Kill()
				_, _ = proc.Wait()
			}
		}
	})
	return stateDir
}

func daemonCLIEnv(stateDir string, extra []string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GOT_") {
			env = append(env, kv)
		}
	}
	env = append(env,
		"GOT_DAEMON_STATE_DIR="+stateDir,
		"GOT_DAEMON_ENDPOINT=",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP=127.0.0.1:1",
		"GOT_CACHE="+filepath.Join(stateDir, "cache"),
	)
	return append(env, extra...)
}

func runDaemonCLICmd(bin, stateDir string, extraEnv []string, sub string, args ...string) (string, string, error) {
	cliArgs := append([]string{"daemon", sub, "--no-tracker"}, args...)
	// `daemon stop` does not register network/tracker flags: pass bare stop.
	if sub == "stop" {
		cliArgs = []string{"daemon", "stop"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, cliArgs...)
	cmd.Env = daemonCLIEnv(stateDir, extraEnv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func mustDaemonStart(t *testing.T, bin, stateDir string, extraEnv []string, args ...string) {
	t.Helper()
	startArgs := append([]string{"--listen", "127.0.0.1:0"}, args...)
	stdout, stderr, err := runDaemonCLICmd(bin, stateDir, extraEnv, "start", startArgs...)
	if err != nil {
		startup, _ := os.ReadFile(filepath.Join(stateDir, "startup.log"))
		t.Fatalf("got daemon start %v failed: %v\nstdout=%s\nstderr=%s\nstartup.log=%s",
			args, err, stdout, stderr, startup)
	}
}

func mustDaemonStop(t *testing.T, bin, stateDir string) {
	t.Helper()
	_, stderr, err := runDaemonCLICmd(bin, stateDir, nil, "stop")
	if err != nil {
		t.Fatalf("got daemon stop failed: %v stderr=%s", err, stderr)
	}
}

func readDaemonCLIPolicy(t *testing.T, stateDir string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(stateDir, "daemon.json"))
	if err != nil {
		t.Fatalf("read daemon.json: %v", err)
	}
	var p cliSavedNetwork
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("parse daemon.json: %v", err)
	}
	return p.Network.RelayAuto
}
