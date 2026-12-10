// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCurrentOutputDocumentationMatchesReplayedFields(t *testing.T) {
	root := filepath.Clean("../..")
	tests := []struct {
		name    string
		want    []string
		notWant []string
	}{
		{
			name: "docs/reference.md",
			want: []string{
				"signed source directory name",
				"preparing publication", "resolving trackers", "packing repository",
				"preparing clone", "downloading artifact", "verified artifact", "clone complete",
				"`beacon`", "`packed`", "`chunks`", "`infohash`", "`magnet`",
				"`pointer`", "`seeders`", "`tracker`", "`upload`",
			},
		},
		{
			name:    "docs/quickstart-transcript.md",
			want:    []string{"exact `got1", "actual tracker, packing, verification"},
			notWant: []string{"exact `gotp1:"},
		},
		{
			name:    "docs/troubleshooting.md",
			want:    []string{"signed source directory name", "preparing clone", "active peers", "verified cache reuse", "registered only", "mounted snapshot/chunk/other breakdown", "dial requested", "private-only"},
			notWant: []string{"inferred `got1` destination"},
		},
		{
			name:    "docs/seeding.md",
			want:    []string{"preparing publication", "actual current operation", "`upload <info-hash> <bytes>`", "repositories 1 registered, 1 serving", "snapshots 1, chunks 3", "DHT announcements", "public IPv4/IPv6", "no default ipify-style third-party request", "swarmReachability"},
			notWant: []string{"historical `repository` corresponds to current `beacon`", "historical `share` corresponds to current `packed`", "those labels name this same key", "historical protocol-v1 development captures"},
		},
		{
			name: "docs/install.md",
			want: []string{"`got clone` when `git` is available", "otherwise its built-in engine", "For Git-backed `got clone` and `got push`"},
		},
		{
			name: "skills/got/SKILL.md",
			want: []string{
				"preparing publication", "resolving trackers", "packing repository",
				"preparing clone", "active-peer counts", "clone complete",
				"`packed`", "`tracker`", "`upload <info-hash> <bytes>`",
				"registered-only", "Mounted snapshot and chunk counts", "DHT desired/live",
				"swarmReachability: private-only", "dial-requested", "public-IP response",
			},
		},
	}
	for _, test := range tests {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(test.name)))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, want := range test.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks current-output explanation %q", test.name, want)
			}
		}
		for _, notWant := range test.notWant {
			if strings.Contains(text, notWant) {
				t.Errorf("%s retains stale output explanation %q", test.name, notWant)
			}
		}
	}
}
