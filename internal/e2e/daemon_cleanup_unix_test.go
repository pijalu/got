// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e && !windows

package e2e

import (
	"errors"
	"syscall"
)

func cleanupPIDAlive(pid int) bool {
	if n, _ := syscall.Wait4(pid, nil, syscall.WNOHANG, nil); n == pid {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func cleanupTermPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func cleanupKillPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}
