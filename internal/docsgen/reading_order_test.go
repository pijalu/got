// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type basicWorkflowPage struct {
	name         string
	primary      string
	advanced     string
	advancedWant []string
}

func TestDocumentationLeadsWithBasicWorkflows(t *testing.T) {
	tests := []basicWorkflowPage{
		{name: "docs/quickstart.md", primary: `data-terminal-id="publisher-publish"`},
		{name: "README.md", primary: "$ got publish", advanced: "### Push, recovery, and advanced controls", advancedWant: []string{"--repo", "--user", "got commit --author"}},
		{name: "skills/got/SKILL.md", primary: "$ got publish", advanced: "## Advanced repository and identity overrides", advancedWant: []string{"--repo", "--user"}},
		{name: "docs/quickstart/new-repository.md", primary: `data-terminal-id="publisher-publish"`, advanced: "## Advanced: repository and identity overrides", advancedWant: []string{"--repo", "--user", `data-terminal-id="publisher-publish-outside"`}},
		{name: "docs/quickstart/existing-git.md", primary: `data-terminal-id="existing-git-publish"`, advanced: "## Advanced: publish from another directory", advancedWant: []string{"--repo", `data-terminal-id="existing-git-publish-outside"`}},
		{name: "docs/quickstart/consumer.md", primary: `data-terminal-id="consumer-pull"`, advanced: "## Advanced: pull from another directory", advancedWant: []string{"--repo", `data-terminal-id="consumer-pull-outside"`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertBasicWorkflowOrder(t, test)
		})
	}
}

func assertBasicWorkflowOrder(t *testing.T, test basicWorkflowPage) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(test.name)))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	primary := strings.Index(text, test.primary)
	if primary < 0 {
		t.Fatalf("basic workflow marker %q is missing", test.primary)
	}
	if test.advanced == "" {
		assertNoAdvancedModifiers(t, text)
		return
	}
	advanced := strings.Index(text, test.advanced)
	if advanced < 0 {
		t.Fatalf("advanced section %q is missing", test.advanced)
	}
	if advanced < primary {
		t.Errorf("advanced section precedes the basic workflow")
	}
	assertNoAdvancedModifiers(t, text[:advanced])
	assertAdvancedContent(t, text[advanced:], test.advancedWant)
}

func assertNoAdvancedModifiers(t *testing.T, text string) {
	t.Helper()
	for _, flag := range []string{"--repo", "--user"} {
		if strings.Contains(text, flag) {
			t.Errorf("basic workflow contains advanced modifier %q", flag)
		}
	}
}

func assertAdvancedContent(t *testing.T, text string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("advanced section no longer documents %q", want)
		}
	}
}
