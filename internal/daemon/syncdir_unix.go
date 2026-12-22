// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import "os"

// syncDir fsyncs a directory descriptor so a rename's directory entry survives
// a crash. Built only for non-Windows targets (see AGENTS.md syscall rules).
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}
