// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLandingShowsBothWorkflowsAndExplainsPublicationOutput(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	landing := readGeneratedPage(t, root, "docs/index.html")
	for _, want := range []string{
		"<h2>Publish the current checkout</h2>",
		"<h2>Consume a publication</h2>",
		`data-terminal-id="consumer-clone"`,
		"<code>beacon got1</code>",
		"<code>sequence</code>",
		"public DHT routers",
		"public trackers",
		"private test network",
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("landing page lacks %q", want)
		}
	}
	// The excerpt keeps only the fields a beginner sends or watches; the
	// page must say so instead of annotating fields the terminal omits.
	fields := betweenTestMarkup(t, landing, "<h3>Which output fields matter</h3>", "</section>")
	for _, omitted := range []string{
		`<code>packed gotp1:</code>`,
		`<code>seeders</code> —`,
		`<code>tracker</code> —`,
	} {
		if strings.Contains(fields, omitted) {
			t.Errorf("landing annotates %q, a field its terminal excerpt omits", omitted)
		}
	}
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

func TestLandingCollapsesRecordingNote(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	assertCollapsedRecordingNote(t, readGeneratedPage(t, root, "docs/index.html"))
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

func TestLandingConsumerExplainsVerificationAndUpdates(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	landing := readGeneratedPage(t, root, "docs/index.html")
	consume := betweenTestMarkup(t, landing, "<h2>Consume a publication</h2>", "</section>")
	for _, want := range []string{
		"verifies",
		"signed repository name",
		"<code>got pull</code>",
		"outbound",
		"reachable seeder",
	} {
		if !strings.Contains(consume, want) {
			t.Errorf("consumer section lacks %q", want)
		}
	}
}
