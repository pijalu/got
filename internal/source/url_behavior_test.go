// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package source_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/source"
)

// fileURL builds a canonical file:// URI for path, percent-encoding spaces and
// other reserved characters the way a caller's URL formatter does. On Windows
// the drive path gets a leading slash so the URL is file:///D:/... and url.Parse
// never mistakes D: for a URL authority (Host).
func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// nativeURLOutcome converts an expected slash-separated path to the platform's
// separator convention for assertions that run on the host OS.
func nativeURLOutcome(slashPath string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(slashPath, "/", `\`)
	}
	return slashPath
}

func writePointerFixture(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir pointer dir: %v", err)
	}
	document := fmt.Sprintf(`{"format":%d,"repository":%q,"sequence":2,`+
		`"snapshot":"snapshot.json","snapshotSha256":%q,`+
		`"artifacts":[{"infoHash":%q,"torrent":"artifact.torrent"}],`+
		`"peers":["192.168.0.137:58540"]}`,
		pointer.Format, testRepository(),
		strings.Repeat("a", 64), "b73d4b9215cf138fc16d56bae909f494df863696")
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatalf("write pointer: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte(`{"fixture":true}`), 0o600); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	return path
}

func TestForFileURIRouting(t *testing.T) {
	t.Setenv("GOT_DHT", "off")
	cases := []struct {
		name    string
		target  string
		want    string
		errPart string
	}{
		{name: "percent encoded space", target: "file:///tmp/a%20b.json", want: nativeURLOutcome("/tmp/a b.json")},
		{name: "localhost authority", target: "file://localhost/tmp/x", want: nativeURLOutcome("/tmp/x")},
		{name: "uppercase localhost authority", target: "file://LOCALHOST/tmp/x", want: nativeURLOutcome("/tmp/x")},
		{name: "uppercase scheme", target: "FILE:///tmp/x.json", want: nativeURLOutcome("/tmp/x.json")},
		{name: "single slash absolute", target: "file:/tmp/x", want: nativeURLOutcome("/tmp/x")},
		{name: "opaque relative", target: "file:rel/p.json", want: nativeURLOutcome("rel/p.json")},
		{name: "opaque percent encoded", target: "file:rel%20dir/p.json", want: nativeURLOutcome("rel dir/p.json")},
		{name: "no double decode", target: "file:///tmp/100%2525.json", want: nativeURLOutcome("/tmp/100%25.json")},
		{name: "remote authority refused", target: "file://remotehost/share/x", errPart: "is not local"},
		{name: "localhost with port refused", target: "file://localhost:8080/tmp/x", errPart: "is not local"},
		{name: "invalid path escape", target: "file:///tmp/%zz", errPart: "file"},
		{name: "invalid opaque escape", target: "file:rel%zz.json", errPart: "file"},
		{name: "empty file uri", target: "file://", errPart: "file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.errPart != "" {
				checkFileURIError(t, tc.target, tc.errPart)
				return
			}
			checkFileURIPath(t, tc.target, tc.want)
		})
	}
}

func checkFileURIError(t *testing.T, target, errPart string) {
	t.Helper()
	src, err := source.For(target, t.TempDir(), time.Minute, nil)
	if err == nil {
		releaseSource(t, src)
		t.Fatalf("For(%q) = (%#v, nil), want error containing %q", target, src, errPart)
	}
	if !strings.Contains(strings.ToLower(err.Error()), errPart) {
		t.Fatalf("For(%q) error = %v, want substring %q", target, err, errPart)
	}
}

func checkFileURIPath(t *testing.T, target, want string) {
	t.Helper()
	src, err := source.For(target, t.TempDir(), time.Minute, nil)
	if err != nil {
		t.Fatalf("For(%q): %v", target, err)
	}
	defer releaseSource(t, src)
	fs, ok := src.(pointer.FileResolver)
	if !ok {
		t.Fatalf("For(%q) source type = %T, want pointer.FileResolver", target, src)
	}
	if fs.Path != want {
		t.Fatalf("For(%q) pointer path = %q, want %q", target, fs.Path, want)
	}
}

func TestForFileURITorrentDecodesPath(t *testing.T) {
	withoutDiscovery(t)
	srcTorrent := peerlessTorrentFile(t)
	dir := filepath.Join(t.TempDir(), "torrent dir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(srcTorrent)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out doc.torrent")
	if err := os.WriteFile(dst, body, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, locator := range []string{fileURL(dst), "got::" + fileURL(dst), "got://" + fileURL(dst)} {
		src, err := source.For(locator, t.TempDir(), time.Minute, nil)
		releaseSource(t, src)
		// A peer-less .torrent with discovery off reaches ErrDiscoveryOff only if
		// file: URI decoding produced the real path and routed it to fileSource.
		if !errors.Is(err, dhtx.ErrDiscoveryOff) {
			t.Errorf("For(%q) error = %v, want ErrDiscoveryOff from torrent routing", locator, err)
		}
	}
}

func TestForGotSlashSlashLocatorsResolve(t *testing.T) {
	withoutDiscovery(t)
	ptrPath := writePointerFixture(t, filepath.Join(t.TempDir(), "ptr dir"), "pointer.json")
	cases := []struct {
		name string
		url  string
	}{
		{name: "got slash slash file URI", url: "got://" + fileURL(ptrPath)},
		{name: "got slash slash triple slash path", url: "got://" + filepath.ToSlash(ptrPath)},
		{name: "got double colon file URI", url: "got::" + fileURL(ptrPath)},
		{name: "canonical got double colon path", url: "got::" + ptrPath},
		{name: "bare file URL", url: fileURL(ptrPath)},
		{name: "file localhost URL", url: "file://localhost" + strings.TrimPrefix(fileURL(ptrPath), "file://")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, err := source.For(tc.url, t.TempDir(), time.Minute, nil)
			if err != nil {
				t.Fatalf("For(%q): %v", tc.url, err)
			}
			defer releaseSource(t, src)
			fs, ok := src.(pointer.FileResolver)
			if !ok || fs.Path != ptrPath {
				t.Fatalf("For(%q) = %#v, want pointer.FileResolver{Path: %q}", tc.url, src, ptrPath)
			}
			resolved, err := fs.Resolve(context.Background())
			if err != nil {
				t.Fatalf("Resolve for %q: %v", tc.url, err)
			}
			if string(resolved.Bytes) != `{"fixture":true}` {
				t.Fatalf("resolved bytes = %q, want local snapshot bytes", resolved.Bytes)
			}
		})
	}
}

func TestForGotSlashSlashRepoIDAndErrors(t *testing.T) {
	withoutDiscovery(t)
	repoID := testRepository()

	_, bareErr := source.For(repoID, t.TempDir(), time.Minute, nil)
	_, gotURLErr := source.For("got://"+repoID, t.TempDir(), time.Minute, nil)
	if !errors.Is(bareErr, dhtx.ErrDiscoveryOff) || !errors.Is(gotURLErr, dhtx.ErrDiscoveryOff) {
		t.Fatalf("DHT routing with discovery off: bare err = %v, got:// err = %v, want ErrDiscoveryOff for both", bareErr, gotURLErr)
	}

	_, badBareErr := source.For("got1notanid", t.TempDir(), time.Minute, nil)
	_, badURLErr := source.For("got://got1notanid", t.TempDir(), time.Minute, nil)
	for label, err := range map[string]error{"bare": badBareErr, "got://": badURLErr} {
		if err == nil || !strings.Contains(err.Error(), "not a repository id") {
			t.Fatalf("%s malformed got1 error = %v, want repository id refusal", label, err)
		}
	}

	_, emptyURLErr := source.For("got://", t.TempDir(), time.Minute, nil)
	if emptyURLErr == nil || !strings.Contains(emptyURLErr.Error(), "empty") || strings.Contains(emptyURLErr.Error(), "stat") {
		t.Fatalf("For(got://) error = %v, want clean empty-locator error without stat", emptyURLErr)
	}
	if _, err := source.For("got::", t.TempDir(), time.Minute, nil); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("For(got::) error = %v, want existing empty-locator refusal", err)
	}
}

func TestRepositoryAndPeersOfURLLocators(t *testing.T) {
	repoID := testRepository()
	ptrPath := writePointerFixture(t, filepath.Join(t.TempDir(), "ptr dir"), "pointer.json")
	relDir := t.TempDir()
	writePointerFixture(t, filepath.Join(relDir, "rel"), "pointer.json")
	t.Chdir(relDir)

	locators := []string{
		ptrPath,
		fileURL(ptrPath),
		"file://localhost" + strings.TrimPrefix(fileURL(ptrPath), "file://"),
		"got://" + filepath.ToSlash(ptrPath),
		"got://" + fileURL(ptrPath),
		"got::" + fileURL(ptrPath),
		"file:rel/pointer.json",
	}
	for _, locator := range locators {
		if got := source.RepositoryOf(locator); got != repoID {
			t.Errorf("RepositoryOf(%q) = %q, want %q", locator, got, repoID)
		}
		if peers := source.PeersOf(locator); len(peers) != 1 {
			t.Errorf("PeersOf(%q) = %v, want one peer hint", locator, peers)
		}
	}
}
