// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"
)

func TestPublishHelpDocumentsAllowLFSPointers(t *testing.T) {
	entry, ok := helpTopics["publish"]
	if !ok {
		t.Fatal("missing publish help topic")
	}
	usage := strings.Join(entry.usage, "\n")
	flags := strings.Join(entry.flags, "\n")
	notes := strings.Join(entry.notes, "\n")
	if !strings.Contains(usage, "--allow-lfs-pointers") {
		t.Errorf("publish help usage lacks --allow-lfs-pointers:\n%s", usage)
	}
	if !strings.Contains(flags, "--allow-lfs-pointers") {
		t.Errorf("publish help flags lack --allow-lfs-pointers:\n%s", flags)
	}
	for _, want := range []string{"--allow-lfs-pointers", "LFS", "stderr"} {
		if !strings.Contains(notes, want) {
			t.Errorf("publish help notes lack %q:\n%s", want, notes)
		}
	}
}

func TestPublishAllowLFSPointersFlagParsing(t *testing.T) {
	f, err := parseSeedFlags(newFlagSet("publish"), nil)
	if err != nil {
		t.Fatalf("parse defaults: %v", err)
	}
	if f.allowLFS {
		t.Fatal("allowLFS default = true, want false (fail closed)")
	}
	f, err = parseSeedFlags(newFlagSet("publish"), []string{"--allow-lfs-pointers"})
	if err != nil {
		t.Fatalf("parse --allow-lfs-pointers: %v", err)
	}
	if !f.allowLFS {
		t.Fatal("allowLFS after --allow-lfs-pointers = false, want true")
	}
}
