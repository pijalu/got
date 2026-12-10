// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCloneFallsBackWhenRemoteHelperIsMissing(t *testing.T) {
	gitBin := requireGitBinary(t)
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	authorSourceRepository(t, sourceDir)
	seeded := publishSource(t, sourceDir, filepath.Join(root, "pointer.json"))
	t.Cleanup(seeded.Seeder.Close)

	// Canonical Git remains available, but neither PATH nor the test binary's
	// directory contains git-remote-got. The built-in route must still clone.
	t.Setenv("PATH", filepath.Dir(gitBin)+string(os.PathListSeparator)+t.TempDir())
	t.Setenv("GOT_CACHE", filepath.Join(root, "cache"))
	t.Setenv("GOT_NO_DAEMON", "1")
	target := filepath.Join(root, "clone")
	requireRun(t, "clone", seeded.Packed, target)
	requireCloneContents(t, target, seeded.Snapshot.Head.OID)
}

func TestCloneFallsBackWhenRemoteHelperCannotStart(t *testing.T) {
	gitBin := requireGitBinary(t)
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	authorSourceRepository(t, sourceDir)
	seeded := publishSource(t, sourceDir, filepath.Join(root, "pointer.json"))
	t.Cleanup(seeded.Seeder.Close)

	helperDir := filepath.Join(root, "helper")
	if err := os.Mkdir(helperDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "git-remote-got"
	contents := []byte("#!/bin/sh\necho 'helper: missing shared library' >&2\nexit 127\n")
	if runtime.GOOS == "windows" {
		// An invalid executable exercises the same unavailable-helper branch on
		// Windows without depending on cmd.exe script execution semantics.
		name += ".exe"
		contents = []byte("not a loadable executable")
	}
	if err := os.WriteFile(filepath.Join(helperDir, name), contents, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", helperDir+string(os.PathListSeparator)+filepath.Dir(gitBin))
	t.Setenv("GOT_CACHE", filepath.Join(root, "cache"))
	t.Setenv("GOT_NO_DAEMON", "1")
	target := filepath.Join(root, "clone")
	requireRun(t, "clone", seeded.Packed, target)
	requireCloneContents(t, target, seeded.Snapshot.Head.OID)
}
