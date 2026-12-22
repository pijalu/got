// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package docsgen

import "syscall"

func cleanupTestPIDAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func killCleanupTestPID(pid int) {
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
