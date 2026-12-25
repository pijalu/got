// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package main

import (
	"os"
	"syscall"
)

func stopProcess(process *os.Process) {
	if err := process.Signal(syscall.SIGTERM); err != nil {
		_ = process.Kill()
	}
}
