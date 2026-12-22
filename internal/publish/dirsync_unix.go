// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package publish

import "os"

// syncDir best-effort fsyncs a directory after atomic renames so the directory
// entries reach stable storage. Filesystems that do not support directory fsync
// return an error, which is ignored because the renames already succeeded.
func syncDir(dir string) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = f.Sync()
	_ = f.Close()
}
