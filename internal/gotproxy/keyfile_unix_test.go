//go:build !windows

// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadKeyFileRejectsGroupOrWorldAccess(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o666} {
		path := filepath.Join(t.TempDir(), "proxy.key")
		if err := os.WriteFile(path, make([]byte, KeySize), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeyFile(path); err == nil {
			t.Fatalf("accepted key mode %04o", mode)
		}
	}
}
