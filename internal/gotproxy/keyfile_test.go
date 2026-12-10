// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGenerateAndLoadKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.key")
	if err := GenerateKeyFile(path); err != nil {
		t.Fatalf("generate: %v", err)
	}
	key, err := LoadKeyFile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(key) != KeySize || bytes.Equal(key, make([]byte, KeySize)) {
		t.Fatalf("generated key has length %d or zero content", len(key))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	if err := GenerateKeyFile(path); err == nil {
		t.Fatal("keygen overwrote an existing key")
	}
	reloaded, err := LoadKeyFile(path)
	if err != nil || !bytes.Equal(reloaded, key) {
		t.Fatal("refused overwrite changed the key")
	}
}

func TestLoadKeyFileRejectsInvalidSize(t *testing.T) {
	for _, size := range []int{0, 1, KeySize - 1, KeySize + 1, 4096} {
		path := filepath.Join(t.TempDir(), "proxy.key")
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeyFile(path); err == nil {
			t.Fatalf("accepted %d-byte key", size)
		}
	}
}
