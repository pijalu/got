// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// detachedRelaySysProcAttr removes the inherited console and keeps the child
// outside the caller's Ctrl+C process group on Windows.
func detachedRelaySysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
	}
}
