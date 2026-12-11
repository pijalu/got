//go:build windows

// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import "io/fs"

// Windows ACLs are not represented by fs.FileMode permission bits. The
// operator's ACL remains authoritative instead of inventing a numeric-mode check.
func checkKeyPermissions(fs.FileInfo) error { return nil }
