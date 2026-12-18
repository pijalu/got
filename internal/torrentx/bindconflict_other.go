// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package torrentx

// bindConflictPlatform adds nothing outside Windows: the generic errno checks
// in bindConflict already name every code a POSIX host returns.
func bindConflictPlatform(error) bool { return false }
