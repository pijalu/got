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
				"still preparing publication: resolving trackers or packing repository",
				"still resolving repository or fetching snapshot",
				"`beacon`", "`packed`", "`chunks`", "`infohash`", "`magnet`",
				"`pointer`", "`seeders`", "`tracker`", "`upload`",
			},
		},
		{
			name:    "docs/quickstart-transcript.md",
			want:    []string{"exact `got1", "250 ms"},
			notWant: []string{"exact `gotp1:"},
		},
		{
			name:    "docs/troubleshooting.md",
			want:    []string{"signed source directory name", "still resolving repository or fetching snapshot"},
			notWant: []string{"inferred `got1` destination"},
		},
		{
			name:    "docs/seeding.md",
			want:    []string{"still preparing publication: resolving trackers or packing repository", "`upload <info-hash> <bytes>`"},
			notWant: []string{"historical `repository` corresponds to current `beacon`", "historical `share` corresponds to current `packed`", "those labels name this same key", "historical protocol-v1 development captures"},
		},
		{
			name: "skills/got/SKILL.md",
			want: []string{
				"still preparing publication: resolving trackers or packing repository",
				"still resolving repository or fetching snapshot",
				"`packed`", "`tracker`", "`upload <info-hash> <bytes>`",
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
