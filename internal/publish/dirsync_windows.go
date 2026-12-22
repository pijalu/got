// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package publish

// syncDir is a no-op on Windows: directory handles do not support FlushFileBuffers
// and NTFS journals rename metadata atomically per file.
func syncDir(_ string) {}
