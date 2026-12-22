// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import (
	"os"
	"syscall"
)

// daemonTestProcAlive reports whether pid is still a running process. A
// non-blocking Wait4 first reaps an exited direct child of this test process
// (for example a foreground daemon) so zombie state never looks alive.
func daemonTestProcAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if n, _ := syscall.Wait4(pid, nil, syscall.WNOHANG, nil); n == pid {
		return false
	}
	return processAlive(pid)
}

func signalDaemonTerm(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}

func killDaemonHard(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
