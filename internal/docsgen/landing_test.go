// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"path/filepath"
	"strings"
	"testing"
)

// generatedLanding builds the site once and returns the page served at the site
// root. The landing is composed by the generator, so it can only be read from a
// built site — there is no single source file to grep.
var generatedLandingPage = func(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return readGeneratedPage(t, out, "index.html")
}

// The site lands on the Quick start. A reader arrives with a repository and
// wants the four steps, so the landing page is the assembly sheet, what got
// is, the steps, and the topic index — in that order, with the brand band on
// top. Each assertion names one thing the order has to keep.
func TestLandingIsTheQuickStart(t *testing.T) {
	landing := generatedLandingPage(t)
	sections := []struct {
		name string
		want string
	}{
		{"hero band", `<h1>Your repository, without a server.</h1>`},
		{"assembly sheet", `class="assembly-sheet"`},
		{"what got is", `<h2 id="what-is-got">What is got</h2>`},
		{"step 1", `<h2 id="1--install">1 · Install</h2>`},
		{"step 2", `<h2 id="2--have-a-repository">2 · Have a repository</h2>`},
		{"step 3", `<h2 id="3--share-it">3 · Share it</h2>`},
		{"step 4", `<h2 id="4--clone-it">4 · Clone it</h2>`},
		{"go deeper", `<h2 id="go-deeper">Go deeper</h2>`},
		{"topic index", `class="topic-links"`},
	}
	at := -1
	for _, section := range sections {
		index := strings.Index(landing, section.want)
		if index < 0 {
			t.Fatalf("landing page lacks the %s (%s)", section.name, section.want)
		}
		if index < at {
			t.Errorf("landing page puts the %s before the section above it", section.name)
		}
		at = index
	}
	// One page, one subject: the hero names it, so the Quick start's own title
	// is not rendered a second time.
	if count := strings.Count(landing, "<h1"); count != 1 {
		t.Errorf("landing page has %d h1 headings, want the hero's one", count)
	}
	if strings.Contains(landing, `<h1 id="quick-start">`) {
		t.Error("landing page repeats the Quick start title under the hero title")
	}
	// The illustration is the point of the page: it must resolve from the site
	// root, which is not the directory the Quick start's source is written for.
	if !strings.Contains(landing, `<p class="assembly-sheet"><img src="assets/quickstart-assembly.png"`) {
		t.Error("landing page does not load the assembly sheet from the site root")
	}
	for _, want := range []string{
		`<div class="tabs" data-tabs="installer">`,
		`>macOS and Linux</button>`,
		`>Windows</button>`,
		`data-tabs="publish-route"`,
		`data-terminal-id="publisher-publish"`,
		`<code>got1…</code>`,
		`<code>got pull</code>`,
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("landing page lacks %q", want)
		}
	}
}

// The landing quotes recorded publication output, so it owes the reader the
// same disclosure the recorded pages carry — collapsed, and naming the test
// network the capture ran on.
func TestLandingCollapsesRecordingNote(t *testing.T) {
	assertCollapsedRecordingNote(t, generatedLandingPage(t))
}

func TestLandingCollapsesRecordingNoteAcceptsCRLF(t *testing.T) {
	const landing = "<details>\r\n<summary>Note</summary>\r\n<p>private test network</p>\r\n</details>"
	assertCollapsedRecordingNote(t, landing)
}

func assertCollapsedRecordingNote(t *testing.T, landing string) {
	t.Helper()
	note := betweenTestMarkup(t, landing, "<details>", "</details>")
	note = strings.ReplaceAll(note, "\r\n", "\n")
	if !strings.HasPrefix(note, "<details>\n<summary>Note</summary>") {
		t.Fatalf("recording note is not collapsed behind the Note summary: %q", note)
	}
	if !strings.Contains(note, "private test network") {
		t.Error("collapsed note lacks the private-network disclosure")
	}
}

// The landing must not turn a captured loopback endpoint into an example a
// reader would copy: the recordings ran on a private test network.
func TestLandingHidesPrivateRecordingEndpoints(t *testing.T) {
	landing := generatedLandingPage(t)
	for _, privateEndpoint := range []string{
		"seeders [192.168.",
		"tracker http://127.0.0.1:",
		"x.pe=192.168.",
		"tr=http%3A%2F%2F127.0.0.1",
	} {
		if strings.Contains(landing, privateEndpoint) {
			t.Errorf("landing presents private recording endpoint as an example: %q", privateEndpoint)
		}
	}
}

// "What is got" has to carry the two promises a reader decides on: what
// arriving bytes are checked against, and that publishing is public.
func TestLandingExplainsWhatGotIs(t *testing.T) {
	landing := generatedLandingPage(t)
	whatIsGot := betweenTestMarkup(t, landing, `<h2 id="what-is-got">What is got</h2>`, `<h2 id="1--install">`)
	for _, want := range []string{
		"ML-DSA-87",
		"verifies",
		"Git integrity check",
		"beacon",
		"Publish public",
		"private signing key",
	} {
		if !strings.Contains(whatIsGot, want) {
			t.Errorf("the What is got section lacks %q", want)
		}
	}
}
