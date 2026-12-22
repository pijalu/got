// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package daemon

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// openCredentialFile opens a credential file for reading with share flags that
// let concurrent writers rename or replace the file while this handle stays
// open. Go's os.Open omits FILE_SHARE_DELETE on Windows, so a reader using it
// pins basic.json against atomic rotation with "Access is denied". Errors keep
// os.Open's *os.PathError shape so os.IsNotExist callers behave identically.
func openCredentialFile(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(
		name,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, &os.PathError{Op: "open", Path: path, Err: syscall.EINVAL}
	}
	return f, nil
}

// renameSharingError reports whether a failed Windows rename came from handle
// sharing contention that can clear once the holder closes: a sharing violation,
// a delete-pending file, or Access is denied from an open handle without
// FILE_SHARE_DELETE.
func renameSharingError(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == windows.ERROR_SHARING_VIOLATION ||
		errno == windows.ERROR_DELETE_PENDING ||
		errno == windows.ERROR_ACCESS_DENIED
}
