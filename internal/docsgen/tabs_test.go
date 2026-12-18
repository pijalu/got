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

func sampleTabsRecording() TerminalRecording {
	return TerminalRecording{
		Schema: 1, Name: "sample", Description: "sample recording",
		Events: []TerminalEvent{
			{ID: "inside-event", Title: "Inside", Directory: "publisher", Argv: []string{"got", "publish"}, ExitStatus: 0, ExpectedStatus: 0, Output: "serving\nsequence 1\n"},
			{ID: "outside-event", Title: "Outside", Directory: "work root", Argv: []string{"got", "publish", "--repo", "demo"}, ExitStatus: 0, ExpectedStatus: 0, Output: "serving\n"},
		},
	}
}

const sampleTabsSpec = "publish-context=Inside a repository@inside-event | Outside a repository@outside-event"

func TestTabsSpecParsing(t *testing.T) {
	variants, id, err := parseTabsSpec(sampleTabsSpec)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id != "publish-context" || len(variants) != 2 {
		t.Fatalf("got id %q with %d variants", id, len(variants))
	}
	if variants[0].label != "Inside a repository" || variants[0].terminalID != "inside-event" {
		t.Fatalf("first variant %+v", variants[0])
	}
	if variants[1].label != "Outside a repository" || variants[1].terminalID != "outside-event" {
		t.Fatalf("second variant %+v", variants[1])
	}
	for name, spec := range map[string]string{
		"missing equals":   "publish-context Inside a repository@inside-event",
		"spaced id":        "publish context=Inside@inside-event",
		"double dash":      "publish-context=Inside a repository@inside-event -- Outside@outside-event",
		"missing terminal": "publish-context=Inside | Outside@outside-event",
		"one variant":      "publish-context=Inside@inside-event",
		"empty label":      "publish-context=@inside-event | Outside@outside-event",
	} {
		if _, _, err := parseTabsSpec(spec); err == nil {
			t.Errorf("%s: expected rejection of %q", name, spec)
		}
	}
}

// A variant may name an excerpt selector so a quickstart panel quotes only the
// recorded lines a reader acts on, without inventing a summary.
func TestTabsVariantSelectsRecordedExcerpt(t *testing.T) {
	spec := "publish-route=Direct@inside-event#serving | Behind a relay@outside-event"
	rendered, err := renderTabs(spec, sampleTabsRecording())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{`data-terminal-id="inside-event"`, `data-terminal-id="outside-event"`, `terminal-output">serving`, "got publish --repo demo"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered tabs miss %q", want)
		}
	}
	if strings.Contains(rendered, `terminal-output">sequence 1`) {
		t.Errorf("the excerpt kept a recorded line its selector did not name")
	}
	if _, _, err := parseTabsSpec("x=A@inside-event#serving#other | B@outside-event"); err == nil {
		t.Error("a malformed excerpt selector was accepted")
	}
	if _, err := renderTabs("x=A@inside-event#missing | B@outside-event", sampleTabsRecording()); err == nil {
		t.Error("an excerpt naming an absent output field was rendered")
	}
}

func TestRenderTabsMarkupAccessibility(t *testing.T) {
	rendered, err := renderTabs(sampleTabsSpec, sampleTabsRecording())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		`<div class="tabs" data-tabs="publish-context">`,
		`<div class="tablist" role="tablist" aria-label="publish-context">`,
		`<button type="button" class="tab" id="publish-context-tab-1" role="tab" aria-selected="true" aria-controls="publish-context-panel-1" tabindex="0">Inside a repository</button>`,
		`<button type="button" class="tab" id="publish-context-tab-2" role="tab" aria-selected="false" aria-controls="publish-context-panel-2" tabindex="-1">Outside a repository</button>`,
		`<div class="tabpanel" id="publish-context-panel-1" role="tabpanel" aria-labelledby="publish-context-tab-1" data-tab-label="Inside a repository">`,
		`<div class="tabpanel" id="publish-context-panel-2" role="tabpanel" aria-labelledby="publish-context-tab-2" data-tab-label="Outside a repository">`,
		`data-terminal-id="inside-event"`,
		`data-terminal-id="outside-event"`,
		`<!-- /GOT_TABS -->`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered tabs miss %q", want)
		}
	}
	if regexp.MustCompile(`role="tabpanel"[^>]*\shidden`).MatchString(rendered) {
		t.Errorf("generated tabs must ship visible panels for no-JavaScript readers; got %q", rendered)
	}
}

// A variant may carry its own command for steps no recording can produce: the
// one-line installers download a release, which the hermetic recorder must not
// do. The panel renders the command a reader types, with the prompt they type
// it at, and no output.
func TestTabsLiteralCommandVariant(t *testing.T) {
	spec := `installer=macOS and Linux@=$ curl -fsSL https://example.test/install.sh \| bash | Windows@=PS> irm https://example.test/install.ps1 \| iex`
	variants, id, err := parseTabsSpec(spec)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id != "installer" || len(variants) != 2 {
		t.Fatalf("got id %q with %d variants", id, len(variants))
	}
	if variants[0].command != "$ curl -fsSL https://example.test/install.sh | bash" {
		t.Errorf("first variant command = %q", variants[0].command)
	}
	if variants[1].command != "PS> irm https://example.test/install.ps1 | iex" {
		t.Errorf("second variant command = %q", variants[1].command)
	}
	rendered, err := renderTabs(spec, sampleTabsRecording())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		`<div class="tabs" data-tabs="installer">`,
		`>macOS and Linux</button>`,
		`>Windows</button>`,
		`<span class="terminal-prompt" aria-hidden="true">$</span> <span class="terminal-command-text">curl -fsSL https://example.test/install.sh | bash</span>`,
		`<span class="terminal-prompt" aria-hidden="true">PS&gt;</span> <span class="terminal-command-text">irm https://example.test/install.ps1 | iex</span>`,
		`<!-- /GOT_TABS -->`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered literal tabs miss %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, `terminal-output`) {
		t.Error("a literal command variant invented output lines")
	}
}

// The spec is written back verbatim, so regeneration keeps the escaped pipes the
// source uses instead of a pipe that would split the variant.
func TestTabsLiteralCommandRegeneration(t *testing.T) {
	spec := `installer=macOS and Linux@=$ curl -fsSL https://example.test/install.sh \| bash | Windows@=PS> irm https://example.test/install.ps1 \| iex`
	block := "<!-- GOT_TABS:" + spec + " -->\n<!-- /GOT_TABS -->\n"
	once, err := regenerateTabsDocument(block, sampleTabsRecording())
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	twice, err := regenerateTabsDocument(once, sampleTabsRecording())
	if err != nil {
		t.Fatalf("regenerate twice: %v", err)
	}
	if once != twice {
		t.Error("literal tabs regeneration is not idempotent")
	}
	if !strings.Contains(once, spec) {
		t.Error("regeneration lost the literal spec")
	}
}

// A literal variant cannot express a pipe in its label or an HTML comment's
// double dash in its command, and an empty command is not a variant at all.
func TestTabsLiteralCommandRejects(t *testing.T) {
	for name, bad := range map[string]string{
		"empty command":              "installer=macOS@= | Windows@=PS> irm https://example.test/install.ps1",
		"pipe in the label":          "installer=mac|OS@=$ curl https://example.test \\| bash | Windows@=PS> iex",
		"double dash in the command": "installer=macOS@=$ curl --fail https://example.test \\| bash | Windows@=PS> iex",
	} {
		if _, _, err := parseTabsSpec(bad); err == nil {
			t.Errorf("%s: expected rejection of %q", name, bad)
		}
	}
}

func TestTabsRegenerationIsIdempotentAndFillsEmptyMarkers(t *testing.T) {
	recording := sampleTabsRecording()
	block := "<!-- GOT_TABS:" + sampleTabsSpec + " -->\n<!-- /GOT_TABS -->\n"
	source := "# Page\n\n" + block + "\nTrailing text.\n"
	once, err := regenerateTabsDocument(source, recording)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	twice, err := regenerateTabsDocument(once, recording)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if once != twice {
		t.Errorf("tabs regeneration is not idempotent")
	}
	if !strings.Contains(once, `data-terminal-id="inside-event"`) {
		t.Errorf("empty marker body was not filled: %q", once)
	}
	if !strings.HasPrefix(strings.TrimSpace(once), "# Page") || !strings.HasSuffix(strings.TrimSpace(once), "Trailing text.") {
		t.Errorf("regeneration disturbed surrounding text: %q", once)
	}
}

func TestTabsRegenerationCanonicalizesCRLFCheckout(t *testing.T) {
	recording := sampleTabsRecording()
	source := "<!-- GOT_TABS:" + sampleTabsSpec + " -->\n<!-- /GOT_TABS -->\n"
	canonical, err := regenerateTabsDocument(source, recording)
	if err != nil {
		t.Fatal(err)
	}
	checkout := strings.ReplaceAll(canonical, "\n", "\r\n")
	got, err := regenerateTabsDocument(checkout, recording)
	if err != nil {
		t.Fatalf("CRLF checkout: %v", err)
	}
	if got != canonical {
		t.Fatal("CRLF checkout did not produce LF-canonical tabs")
	}
}

func TestTabsRegenerationRejectsUnknownEventsAndUnpairedMarkers(t *testing.T) {
	recording := sampleTabsRecording()
	source := "<!-- GOT_TABS:pull-context=Inside@missing-event | Outside@outside-event -->\n<!-- /GOT_TABS -->"
	if _, err := regenerateTabsDocument(source, recording); err == nil {
		t.Errorf("unknown event id accepted")
	}
	unpaired := "# Page\n\n<!-- GOT_TABS:" + sampleTabsSpec + " -->\n\nText after the unclosed tabs block."
	if _, err := regenerateTabsDocument(unpaired, recording); err == nil {
		t.Errorf("unpaired /GOT_TABS accepted")
	}
}

// The checked-in assets must implement the tab contract themselves: panels
// hidden only by script, keyboard operation, visible focus, and print
// exposure of every variant with a visible label (bugs.md item 12 point 5).
func TestTabsAssetsImplementAccessibilityContract(t *testing.T) {
	root := filepath.Clean("../..")
	js, err := os.ReadFile(filepath.Join(root, "docs", "assets", "terminal.js"))
	if err != nil {
		t.Fatalf("read terminal.js: %v", err)
	}
	script := string(js)
	for _, want := range []string{
		`querySelectorAll("[data-tabs]")`,
		`role='tab'`,
		`role='tabpanel'`,
		`"aria-selected"`,
		`"tabindex"`,
		`"ArrowRight"`, `"ArrowLeft"`, `"Home"`, `"End"`,
		".focus()",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("terminal.js misses tabs contract piece %q", want)
		}
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatalf("read site.css: %v", err)
	}
	stylesheet := string(css)
	for _, want := range []string{
		".tabpanel[hidden] { display: none; }",
		".tab:focus-visible { outline: 3px solid var(--accent); outline-offset: 2px; }",
		".tabs .tabpanel[hidden] { display: block; }",
		".tabs .tabpanel::before { content: attr(data-tab-label);",
	} {
		if !strings.Contains(stylesheet, want) {
			t.Errorf("site.css misses tabs contract piece %q", want)
		}
	}
}

// Every tabs block checked into the project sources must resolve against the
// recording and satisfy the tab aria invariants after regeneration.
func TestProjectTabsBlocksAreCurrentAndAccessible(t *testing.T) {
	root := filepath.Clean("../..")
	recording, err := ReadTerminalRecording(filepath.Join(root, "docs", "terminal-recording.json"))
	if err != nil {
		t.Fatalf("read recording: %v", err)
	}
	for _, name := range terminalSourceDocuments {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		// Match regenerateTerminalSource: Git for Windows may check text out
		// with CRLF, while generated terminal markup remains LF-canonical.
		source := strings.ReplaceAll(string(data), "\r\n", "\n")
		rendered, err := regenerateTabsDocument(source, recording)
		if err != nil {
			t.Errorf("%s: tabs regeneration: %v", name, err)
			continue
		}
		if rendered != source {
			t.Errorf("%s: tabs block stale; run 'make terminals'", name)
			continue
		}
		for _, block := range tabsBlocks(source) {
			verifyTabsBlock(t, name, block)
		}
	}
}

var tabsBlockPattern = regexp.MustCompile(`(?s)<!-- GOT_TABS:([^\n]*?) -->\n(.*?)<!-- /GOT_TABS -->`)

func tabsBlocks(source string) [][]string {
	matches := tabsBlockPattern.FindAllStringSubmatch(source, -1)
	blocks := make([][]string, 0, len(matches))
	for _, match := range matches {
		blocks = append(blocks, []string{match[1], match[2]})
	}
	return blocks
}

func verifyTabsBlock(t *testing.T, name string, block []string) {
	t.Helper()
	spec, body := block[0], block[1]
	variants, _, err := parseTabsSpec(spec)
	if err != nil {
		t.Errorf("%s: tabs spec %q: %v", name, spec, err)
		return
	}
	if len(variants) < 2 {
		t.Errorf("%s: tabs %q has fewer than two variants", name, spec)
	}
	selected := strings.Count(body, `aria-selected="true"`)
	if selected != 1 {
		t.Errorf("%s: tabs %q has %d selected tabs, want exactly 1", name, spec, selected)
	}
	roving := regexp.MustCompile(`<button[^>]*tabindex="0"`).FindAllStringIndex(body, -1)
	if len(roving) != 1 {
		t.Errorf("%s: tabs %q has %d roving tabs, want exactly 1", name, spec, len(roving))
	}
	if strings.Contains(spec, "--") {
		t.Errorf("%s: tabs %q carries --, invalid inside an HTML comment", name, spec)
	}
	controls := regexp.MustCompile(`aria-controls="([^"]+)"`).FindAllStringSubmatch(body, -1)
	panelIDs := map[string]bool{}
	for _, id := range regexp.MustCompile(`id="([^"]+-panel-[0-9]+)"`).FindAllStringSubmatch(body, -1) {
		panelIDs[id[1]] = true
	}
	if len(controls) != len(variants) {
		t.Errorf("%s: tabs %q has %d aria-controls for %d variants", name, spec, len(controls), len(variants))
	}
	for _, control := range controls {
		if !panelIDs[control[1]] {
			t.Errorf("%s: tabs %q aria-controls %q has no matching panel", name, spec, control[1])
		}
	}
}
