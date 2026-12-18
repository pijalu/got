// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package main

import "syscall"

// detachedRelaySysProcAttr starts a new session so terminal signals and the
// caller's process-group lifetime do not terminate the background service.
func detachedRelaySysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
