// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package torrentx

import (
	"errors"
	"syscall"
)

// Winsock's codes for the two failures the probe repairs. Go's Windows syscall
// package invents POSIX names (EADDRINUSE, EACCES) as unrelated numbers, and
// its Errno.Is maps only permission/exist/not-exist/unsupported — so
// errors.Is(err, syscall.EADDRINUSE) never matched a socket error the OS really
// returned and the probe-plus-start retry was dead code on Windows. The
// observable shape is "start torrent peer: first listen: listen tcp4
// 127.0.0.1:57764: bind: Only one usage of each socket address", where another
// prober took the port between the probe's close and the library's bind.
const (
	wsaErrAddrInUse = syscall.Errno(10048) // WSAEADDRINUSE
	wsaErrAccess    = syscall.Errno(10013) // WSAEACCES: reserved port range
)

// bindConflictPlatform recognizes the failures Windows names itself.
func bindConflictPlatform(err error) bool {
	return errors.Is(err, wsaErrAddrInUse) || errors.Is(err, wsaErrAccess)
}
