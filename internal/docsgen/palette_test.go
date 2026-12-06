// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// loadTerminalPalette reads the scoped tokens defined on .terminal in
// docs/assets/site.css. The terminal palette must stay inside the component so
// it cannot flip with the page theme (bugs.md item 10).
func loadTerminalPalette(t *testing.T) map[string]string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(css)
	block := regexp.MustCompile(`\.terminal \{([^}]*)\}`).FindStringSubmatch(doc)
	if block == nil {
		t.Fatalf("no scoped .terminal token block in site.css:\n%s", doc)
	}
	tokens := map[string]string{}
	for _, match := range regexp.MustCompile(`(--terminal-[a-z-]+):\s*(#[0-9a-fA-F]{6})`).FindAllStringSubmatch(block[1], -1) {
		tokens[match[1]] = match[2]
	}
	return tokens
}

func TestTerminalPaletteTokensAreScopedAndDistinct(t *testing.T) {
	tokens := loadTerminalPalette(t)
	assertTerminalTokenValues(t, tokens)
	assertTerminalRolesDistinct(t, tokens)

	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(css)
	assertTerminalRoleRules(t, doc)
	assertTerminalPromptScope(t, doc)
	assertTerminalSectionIsDarkIsland(t, doc)
}

func assertTerminalTokenValues(t *testing.T, tokens map[string]string) {
	t.Helper()
	for token, want := range map[string]string{
		"--terminal-bg":      "#282a36",
		"--terminal-prompt":  "#50fa7b",
		"--terminal-command": "#f8f8f2",
		"--terminal-output":  "#c6c8d1",
	} {
		if tokens[token] != want {
			t.Errorf("token %s = %q, want %q", token, tokens[token], want)
		}
	}
}

func assertTerminalRolesDistinct(t *testing.T, tokens map[string]string) {
	t.Helper()
	role := map[string]string{"prompt": tokens["--terminal-prompt"], "command": tokens["--terminal-command"], "output": tokens["--terminal-output"]}
	if role["prompt"] == role["command"] || role["prompt"] == role["output"] || role["command"] == role["output"] {
		t.Fatalf("terminal roles are not three distinct colors: %v", role)
	}
}

func assertTerminalRoleRules(t *testing.T, doc string) {
	t.Helper()
	for _, rule := range []string{
		".terminal-command { color: var(--terminal-command); }",
		".terminal-prompt { color: var(--terminal-prompt); }",
		".terminal-output { color: var(--terminal-output); }",
	} {
		if !strings.Contains(doc, rule) {
			t.Errorf("site.css lacks role rule %q", rule)
		}
	}
}

func assertTerminalPromptScope(t *testing.T, doc string) {
	t.Helper()
	// The prompt token belongs to the prompt span alone: one definition plus one
	// role rule. Metadata, status, focus, and hover accents must not borrow it.
	if got := strings.Count(doc, "--terminal-prompt"); got != 2 {
		t.Errorf("--terminal-prompt used %d times, want exactly 2 (definition + prompt rule)", got)
	}
}

func assertTerminalSectionIsDarkIsland(t *testing.T, doc string) {
	t.Helper()
	// The terminal is an always-dark island: no page theme variable or
	// OS color-scheme query may recolor it.
	start := strings.Index(doc, ".terminal {")
	end := strings.Index(doc[start:], ".terminal.historical")
	if end < 0 {
		t.Fatal("could not locate the terminal component section")
	}
	section := doc[start : start+end]
	for _, theme := range []string{"prefers-color-scheme", "var(--bg)", "var(--fg)", "var(--code", "var(--accent)", "var(--muted", "var(--warn", "var(--line)"} {
		if strings.Contains(section, theme) {
			t.Errorf("terminal section depends on the page theme (%s); palette must stay scoped and dark", theme)
		}
	}
}

// TestTerminalRolesResolveToThreeDistinctColors inspects rendered HTML for
// every terminal surface: prompt, command, and output must all appear, mapped
// to three distinct palette colors, including a multiline command with output.
func TestTerminalRolesResolveToThreeDistinctColors(t *testing.T) {
	tokens := loadTerminalPalette(t)
	resolved := map[string]string{
		"prompt":  tokens["--terminal-prompt"],
		"command": tokens["--terminal-command"],
		"output":  tokens["--terminal-output"],
	}
	if resolved["prompt"] == resolved["command"] || resolved["prompt"] == resolved["output"] || resolved["command"] == resolved["output"] {
		t.Fatalf("rendered roles do not resolve to three distinct colors: %v", resolved)
	}

	recording := RenderTerminalEvent(TerminalEvent{
		ID: "palette-probe", Title: "Palette probe", Directory: "probe root",
		Argv:   []string{"got", "clone", "gotp1:seed"},
		Output: "repository ready\n",
	})
	legacy, err := markdownHTML("```console\n$ got clone --bare \\\n    gotp1:seed\nrepository ready\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	surfaces := map[string]string{"recording": recording, "legacy": legacy}
	for name, html := range surfaces {
		for role, class := range map[string]string{
			"prompt":  `class="terminal-prompt"`,
			"command": `class="terminal-command-text"`,
			"output":  `class="terminal-line terminal-output"`,
		} {
			if !strings.Contains(html, class) {
				t.Errorf("%s surface lacks the %s role (%s):\n%s", name, role, class, html)
			}
		}
	}
	// Multiline command: the continuation line stays a command, so a parent-rule
	// regression cannot repaint prompt and command identically.
	if got := strings.Count(legacy, `class="terminal-command-text"`); got < 2 {
		t.Errorf("legacy multiline command rendered %d command lines, want at least 2:\n%s", got, legacy)
	}
}
