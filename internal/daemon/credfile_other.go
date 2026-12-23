// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import "os"

// openCredentialFile opens a credential file for reading. Unix rename never
// blocks on open reader handles, so plain os.Open is sufficient.
func openCredentialFile(path string) (*os.File, error) {
	return os.Open(path)
}

// renameSharingError is always false off Windows: POSIX rename never fails
// because another process holds the destination open.
func renameSharingError(err error) bool {
	_ = err
	return false
}
