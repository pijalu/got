// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDocsgenNaturalExitHelper(t *testing.T) {
	if os.Getenv("GO_DOC_SGEN_NATURAL_EXIT") != "1" {
		return
	}
	_, _ = os.Stdout.WriteString("daemon is seeding repository; publish complete\n")
	time.Sleep(250 * time.Millisecond)
	os.Exit(0)
}

func TestRecordedProcessNaturalExitDoesNotInterrupt(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestDocsgenNaturalExitHelper$")
	command.Env = append(os.Environ(), "GO_DOC_SGEN_NATURAL_EXIT=1")
	output := &terminalBuffer{}
	command.Stdout = output
	command.Stderr = output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	recorder := &terminalRecorder{
		events: make([]TerminalEvent, 1), running: make(map[*recordedProcess]bool),
	}
	process := &recordedProcess{
		recorder: recorder, command: command, event: TerminalEvent{ID: "publish"},
		stdout: output, stderr: output, output: output, done: make(chan error, 1),
	}
	recorder.running[process] = true
	go func() { process.done <- command.Wait() }()
	time.Sleep(50 * time.Millisecond)
	if err := process.finish(0, false); err != nil {
		t.Fatalf("natural daemon-backed exit was interrupted: %v", err)
	}
}
