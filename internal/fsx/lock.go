// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fsx

import (
	"fmt"
	"os"
	"path/filepath"
)

// LockExclusive takes an exclusive advisory lock on the file at path, creating
// it when it is not there, and returns the release function. It blocks until the
// lock is held, so two processes that write the same state file in one directory
// take turns instead of interleaving read-modify-write cycles.
//
// The advisory primitive has no portable Go equivalent, so it lives behind build
// tags: flock(2) on unix, LockFileEx on Windows. The lock file has no content and
// is never read.
func LockExclusive(path string) (func(), error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create lock directory %s: %w", dir, err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", path, err)
	}
	if err := lockFileExclusive(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() {
		_ = unlockFile(f)
		_ = f.Close()
	}, nil
}
