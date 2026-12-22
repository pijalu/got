// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package docsgen

import (
	"os"
	"path/filepath"
	"syscall"
)

func daemonProcAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if n, _ := syscall.Wait4(pid, nil, syscall.WNOHANG, nil); n == pid {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func signalDaemonPIDTerm(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func signalDaemonPIDKill(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

func localSocketFileExists(stateDir string) bool {
	_, err := os.Stat(filepath.Join(stateDir, "daemon.sock"))
	return err == nil
}
