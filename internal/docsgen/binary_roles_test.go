// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentationExplainsBinaryRolesAndRequirements(t *testing.T) {
	tests := []struct {
		name    string
		want    []string
		notWant []string
	}{
		{
			name: "docs/install.md",
			want: []string{
				"`got` is the main command-line interface",
				"`git-remote-got` is Git's remote helper",
				"normally do not run it directly",
				"not both required for every workflow",
				"matching versions of both",
				"| Workflow | Programs required |",
				"`got clone` with no `git` on `PATH`",
				"`got` only; its built-in engine",
				"`got clone` when `git` is available",
				"otherwise its built-in engine",
				"`got` is optional for this client",
				"beside `got` first, then on `PATH`",
				"plain Git finds the helper only on `PATH`",
			},
			notWant: []string{
				"Install both `got` and `git-remote-got` before you begin",
				"The `got clone` command uses the remote helper",
			},
		},
		{
			name: "README.md",
			want: []string{
				"Got-only workflows and clones without Git need only `got`",
				"plain Git needs Git and `git-remote-got`, not the `got` CLI",
				"[Install](docs/install.md)",
			},
		},
		{
			name: "skills/got/SKILL.md",
			want: []string{
				"Git-backed `got clone`, `got push`, and plain Git",
				"got-only local, publish, serve, pull, push, and no-Git clone operations need only `got`",
				"plain Git needs Git and the helper on `PATH`, not the `got` CLI",
			},
			notWant: []string{"Both executables must be installed"},
		},
		{
			name: "docs/git.md",
			want: []string{
				"Plain Git needs Git and `git-remote-got` on `PATH`; it does not need the `got` CLI",
				"If Git is absent, `got clone` uses the built-in engine and needs neither Git nor the helper",
				"missing or cannot start", "Git-backed push retains its helper requirement",
			},
			notWant: []string{"both binaries must be installed"},
		},
		{
			name: "docs/seeding.md",
			want: []string{
				"Only Git-backed `got clone` and `got push` use `git-remote-got`",
				"falls back to the built-in verified checkout",
				"the helper remains mandatory for those routes",
			},
			notWant: []string{"`got` also needs `git-remote-got` next to it", "This error applies to `got clone` when Git is available"},
		},
		{
			name: "docs/quickstart/push.md",
			want: []string{"`git-remote-got` beside `got` or on `PATH` on the pushing machine"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertDocumentationSnippets(t, test.name, test.want, test.notWant)
		})
	}
}

func assertDocumentationSnippets(t *testing.T, name string, wants, notWants []string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s omits %q", name, want)
		}
	}
	for _, notWant := range notWants {
		if strings.Contains(text, notWant) {
			t.Errorf("%s retains unconditional or inaccurate requirement %q", name, notWant)
		}
	}
}
