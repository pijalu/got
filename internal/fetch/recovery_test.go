// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/chunk"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gittest"
)

func TestFetchRefetchesMissingOrCorruptCachedArtifacts(t *testing.T) {
	for _, test := range []struct {
		name    string
		corrupt func(string) error
	}{
		{name: "missing", corrupt: os.Remove},
		{name: "corrupt", corrupt: func(path string) error { return os.WriteFile(path, []byte("corrupt"), 0o600) }},
	} {
		t.Run(test.name, func(t *testing.T) { testArtifactRecovery(t, test.corrupt) })
	}
}

func testArtifactRecovery(t *testing.T, corrupt func(string) error) {
	t.Helper()
	f := newFixture(t)
	first, err := f.fetch(t)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	want := first.Snapshot.Artifacts[0]
	path := filepath.Join(fetch.ChunkDir(f.cacheRoot), chunk.Name(want.SHA256))
	first.Close()
	if err := corrupt(path); err != nil {
		t.Fatalf("damage cached artifact: %v", err)
	}
	again, err := f.fetch(t)
	if err != nil {
		t.Fatalf("recovery fetch: %v", err)
	}
	if again.UpToDate {
		t.Fatal("damaged cache was reported as up to date without refetching it")
	}
	digest, size, err := fsx.HashFile(path)
	if err != nil || digest != want.SHA256 || size != want.Size {
		t.Fatalf("recovered artifact = digest %s size %d, err %v; want signed digest %s size %d", digest, size, err, want.SHA256, want.Size)
	}
	gittest.Git(t, again.MirrorDir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func TestFetchRebuildsAMissingOrCorruptMirror(t *testing.T) {
	for _, test := range []struct {
		name    string
		corrupt func(*testing.T, string)
	}{
		{name: "missing ref", corrupt: func(t *testing.T, mirror string) {
			if err := os.Remove(filepath.Join(mirror, "refs", "heads", "main")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "wrong ref", corrupt: func(t *testing.T, mirror string) {
			if err := os.WriteFile(filepath.Join(mirror, "refs", "heads", "main"), []byte("0000000000000000000000000000000000000000\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "corrupt pack", corrupt: func(t *testing.T, mirror string) {
			packs, err := filepath.Glob(filepath.Join(mirror, "objects", "pack", "*.pack"))
			if err != nil || len(packs) == 0 {
				t.Fatalf("mirror packs = %v, err %v", packs, err)
			}
			if err := os.Chmod(packs[0], 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(packs[0], []byte("corrupt"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) { testMirrorRecovery(t, test.corrupt) })
	}
}

func testMirrorRecovery(t *testing.T, corrupt func(*testing.T, string)) {
	t.Helper()
	f := newFixture(t)
	first, err := f.fetch(t)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	mirror := first.MirrorDir
	first.Close()
	corrupt(t, mirror)
	again, err := f.fetch(t)
	if err != nil {
		t.Fatalf("mirror recovery fetch: %v", err)
	}
	if again.UpToDate {
		t.Fatal("damaged mirror was reported as up to date without rebuilding it")
	}
	if head := strings.TrimSpace(gittest.Git(t, mirror, "rev-parse", "HEAD")); head != f.head {
		t.Fatalf("recovered HEAD = %q, want %s", head, f.head)
	}
	gittest.Git(t, mirror, "fsck", "--strict", "--no-dangling", "--no-progress")
}
