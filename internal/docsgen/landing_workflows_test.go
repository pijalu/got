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
		"<code>share gotp1:</code>",
		"<code>repository</code>",
		"<code>sequence</code>",
		"<code>seeders</code>",
		"<code>tracker</code>",
		"public DHT routers",
		"public trackers",
		"private test network",
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("landing page lacks %q", want)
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
