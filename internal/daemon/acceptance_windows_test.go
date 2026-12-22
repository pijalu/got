// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package daemon

// Windows process-liveness helper and rlimit skip stub for cross-platform
// acceptance tests. The SIGKILL crash soak lives in acceptance_unix_test.go.

import (
	"testing"

	"golang.org/x/sys/windows"
)

// pidAlive reports whether pid is a live process right now. Windows has no
// signal 0: a handle that still reports STILL_ACTIVE (259) is the equivalent.
func pidAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259
}

// serveUnderFileDescriptorBudget has no unix rlimit to constrain on Windows;
// the caller skips on GOOS=windows before reaching here.
func serveUnderFileDescriptorBudget(t *testing.T, budget uint64) {
	t.Skipf("RLIMIT_NOFILE is a unix resource; budget %d not applied", budget)
}
