//go:build !windows

// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"errors"
	"io/fs"
)

func checkKeyPermissions(info fs.FileInfo) error {
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("got-proxy key file must not be accessible by group or others; chmod 0600 it")
	}
	return nil
}
