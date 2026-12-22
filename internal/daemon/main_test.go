// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"os"
	"testing"
)

// testBinRoot is the single temporary directory holding every binary this
// test binary builds. TestMain removes it on every m.Run return path, so CLI
// and helper builds never leak got-daemon-bin-* directories.
var testBinRoot string

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "got-testbin-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create daemon test binary root: %v\n", err)
		os.Exit(1)
	}
	testBinRoot = root
	code := m.Run()
	if err := os.RemoveAll(root); err != nil {
		fmt.Fprintf(os.Stderr, "remove daemon test binary root %s: %v\n", root, err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
