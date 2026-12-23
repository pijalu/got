// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package source_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/source"
)

func TestFileURIPathForOS(t *testing.T) {
	cases := []struct {
		name    string
		uri     string
		goos    string
		want    string
		errPart string
	}{
		{name: "unix space linux", uri: "file:///tmp/a%20b.json", goos: "linux", want: "/tmp/a b.json"},
		{name: "unix space darwin", uri: "file:///tmp/a%20b.json", goos: "darwin", want: "/tmp/a b.json"},
		{name: "windows space", uri: "file:///tmp/a%20b.json", goos: "windows", want: `\tmp\a b.json`},
		{name: "windows drive", uri: "file:///C:/Users/test/p.json", goos: "windows", want: `C:\Users\test\p.json`},
		{name: "windows two-slash drive authority", uri: "file://D:/Users/test/p.json", goos: "windows", want: `D:\Users\test\p.json`},
		{name: "windows two-slash drive authority space", uri: "file://d:/my%20docs/p.json", goos: "windows", want: `d:\my docs\p.json`},
		{name: "two-slash drive authority refused on linux", uri: "file://D:/Users/test/p.json", goos: "linux", errPart: `file URI host "D:" is not local`},
		{name: "two-slash drive authority refused on darwin", uri: "file://C:/Users/test/p.json", goos: "darwin", errPart: `file URI host "C:" is not local`},
		{name: "two-slash drive authority without path refused", uri: "file://D:", goos: "windows", errPart: "file URI path is empty"},
		{name: "localhost drive windows", uri: "file://localhost/D:/Users/test/p.json", goos: "windows", want: `D:\Users\test\p.json`},
		{name: "windows lowercase drive", uri: "file:///c:/Users/test/p.json", goos: "windows", want: `c:\Users\test\p.json`},
		{name: "unix keeps literal drive-looking path", uri: "file:///C:/Users/test/p.json", goos: "linux", want: "/C:/Users/test/p.json"},
		{name: "windows drive space", uri: "file:///C:/my%20docs/p.json", goos: "windows", want: `C:\my docs\p.json`},
		{name: "localhost unix", uri: "file://localhost/tmp/x", goos: "linux", want: "/tmp/x"},
		{name: "localhost windows", uri: "file://localhost/tmp/x", goos: "windows", want: `\tmp\x`},
		{name: "localhost case insensitive", uri: "file://LOCALHOST/tmp/x", goos: "darwin", want: "/tmp/x"},
		{name: "remote host unix", uri: "file://remotehost/share/x", goos: "linux", errPart: `file URI host "remotehost" is not local`},
		{name: "remote host windows never UNC", uri: "file://remotehost/share/x", goos: "windows", errPart: `file URI host "remotehost" is not local`},
		{name: "four slash UNC in path windows", uri: "file:////server/share/x", goos: "windows", errPart: "double-slash"},
		{name: "four slash network root unix", uri: "file:////server/share/x", goos: "linux", errPart: "double-slash"},
		{name: "opaque relative unix", uri: "file:rel/p.json", goos: "linux", want: "rel/p.json"},
		{name: "opaque relative windows", uri: "file:rel/p.json", goos: "windows", want: `rel\p.json`},
		{name: "opaque percent unix", uri: "file:rel%20a/p.json", goos: "linux", want: "rel a/p.json"},
		{name: "invalid path escape", uri: "file:///tmp/%zz", goos: "linux", errPart: "invalid URL escape"},
		{name: "invalid opaque escape", uri: "file:rel%zz", goos: "windows", errPart: "invalid URL escape"},
		{name: "encoded percent not double decoded", uri: "file:///tmp/a%2520b", goos: "linux", want: "/tmp/a%20b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkFileURIPathForOS(t, tc.uri, tc.goos, tc.want, tc.errPart)
		})
	}
}

func checkFileURIPathForOS(t *testing.T, uri, goos, want, errPart string) {
	t.Helper()
	got, err := source.FileURIPathForOS(uri, goos)
	if errPart != "" {
		if err == nil || !strings.Contains(err.Error(), errPart) || got != "" {
			t.Fatalf("FileURIPathForOS(%q, %q) = (%q, %v), want only error containing %q", uri, goos, got, err, errPart)
		}
		return
	}
	if err != nil || got != want {
		t.Fatalf("FileURIPathForOS(%q, %q) = (%q, %v), want (%q, nil)", uri, goos, got, err, want)
	}
}

func TestFileURIPathUsesRuntimeGOOS(t *testing.T) {
	const target = "file:///tmp/a%20b.json"
	got, err := source.FileURIPath(target)
	if err != nil {
		t.Fatalf("FileURIPath: %v", err)
	}
	want, err := source.FileURIPathForOS(target, runtime.GOOS)
	if err != nil || got != want {
		t.Fatalf("FileURIPath = %q (err %v), FileURIPathForOS(runtime.GOOS) = %q (err %v)", got, err, want, err)
	}
}
