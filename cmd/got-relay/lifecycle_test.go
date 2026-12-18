// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDetachedDefaultCreatesLog(t *testing.T) {
	testDetachedLog(t, "")
}

func TestDetachedCustomLog(t *testing.T) {
	testDetachedLog(t, "custom-relay.log")
}

func testDetachedLog(t *testing.T, logName string) {
	t.Helper()
	binary := buildRelayBinary(t)
	work := t.TempDir()
	args := []string{"-listen", "127.0.0.1:0"}
	if logName != "" {
		args = append(args, "-log-file", logName)
	} else {
		logName = "got-relay.log"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = work
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("detached start failed: %v\n%s", err, output)
	}
	pid := relayPID(output)
	if pid == 0 {
		t.Fatalf("detached start omitted its child pid:\n%s", output)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Kill() })

	logPath := filepath.Join(work, logName)
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read detached log: %v\nparent output:\n%s", err, output)
	}
	address := relayListenAddress(string(data))
	if address == "" {
		t.Fatalf("detached log omitted its listen address:\n%s", data)
	}
	connection, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		t.Fatalf("detached child is not accepting connections at %s: %v", address, err)
	}
	_ = connection.Close()
	if !strings.Contains(string(output), "log file "+logName) {
		t.Fatalf("detached output omitted log path %q:\n%s", logName, output)
	}
}

func TestDetachedStartupFailureUsesLog(t *testing.T) {
	binary := buildRelayBinary(t)
	work := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "-listen", "invalid-listen-address")
	command.Dir = work
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatal("invalid listener started successfully")
	}
	data, readErr := os.ReadFile(filepath.Join(work, "got-relay.log"))
	if readErr != nil {
		t.Fatalf("startup failure left no diagnostic log: %v\n%s", readErr, output)
	}
	if !bytes.Contains(data, []byte("got-relay:")) || !bytes.Contains(output, []byte("startup")) {
		t.Fatalf("startup failure was not actionable:\nlog: %s\noutput: %s", data, output)
	}
}

func TestForegroundDoesNotCreateDetachedLog(t *testing.T) {
	binary := buildRelayBinary(t)
	work := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	output := &syncBuffer{}
	command := exec.CommandContext(ctx, binary, "-foreground", "-listen", "127.0.0.1:0")
	command.Dir = work
	command.Stdout = output
	command.Stderr = output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waitForListenerLine(t, output)
	if _, err := os.Stat(filepath.Join(work, "got-relay.log")); !os.IsNotExist(err) {
		t.Fatalf("foreground relay created a detached log: %v", err)
	}
	cancel()
	if err := command.Wait(); err == nil {
		t.Fatal("foreground relay returned after its context was killed")
	}
}

func buildRelayBinary(t *testing.T) string {
	t.Helper()
	name := "got-relay-test"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(t.TempDir(), name)
	command := exec.Command("go", "build", "-o", path, "github.com/pijalu/got/cmd/got-relay")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build relay test binary: %v\n%s", err, output)
	}
	return path
}

func relayPID(output []byte) int {
	for line := range strings.Lines(string(output)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "pid="); ok {
			pid, _ := strconv.Atoi(value)
			return pid
		}
	}
	return 0
}

func relayListenAddress(log string) string {
	for line := range strings.Lines(log) {
		if _, address, ok := strings.Cut(line, "listening on "); ok {
			return strings.TrimSpace(address)
		}
	}
	return ""
}
