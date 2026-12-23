// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package daemon

// syncDir is a no-op on Windows: os.Rename maps to MoveFileEx with
// MOVEFILE_REPLACE_EXISTING, and directory handles cannot be fsynced via os.Open.
func syncDir(string) error { return nil }
