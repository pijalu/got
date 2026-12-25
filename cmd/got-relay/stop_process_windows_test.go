// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import "os"

func stopProcess(process *os.Process) {
	_ = process.Kill()
}
