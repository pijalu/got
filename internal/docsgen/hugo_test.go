// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHugoSiteLeadsWithInstallAndCollapsesSidebar(t *testing.T) {
	_, out := generateProjectSite(t)
	landing := readGeneratedPage(t, out, "index.html")
	actions := betweenTestMarkup(t, landing, `<div class="actions">`, `</div>`)
	firstAction := betweenTestMarkup(t, actions, `<a `, `</a>`)
	if !strings.Contains(firstAction, `href="docs/install.html"`) || !strings.Contains(firstAction, ">Install<") {
		t.Fatalf("landing actions do not lead with Install:\n%s", actions)
	}
	// The landing page carries the same documentation table of contents as
	// the guide pages, so the FIRST data-topic="getting-started" marker is
	// the sidebar's; the topic-index section further down must still lead
	// with the focused Install page.
	gettingStarted := betweenTestMarkup(t, landing[strings.Index(landing, "landing-topics"):], `data-topic="getting-started"`, `</section>`)
	firstItem := betweenTestMarkup(t, gettingStarted, `<ul class="topic-links">`, `</ul>`)
	if !strings.Contains(firstItem, `href="docs/install.html"`) || !strings.Contains(firstItem, ">Install<") {
		t.Fatalf("Get started does not lead with focused Install page:\n%s", firstItem)
	}

	// The landing page carries the same documentation table of contents as
	// the guide pages; only the self-referential "Project home" link is
	// suppressed there (TestDocumentationSidebarLinksLandingPage).
	if !strings.Contains(landing, `<aside class="document-index" id="documentation-sidebar"`) {
		t.Error("landing page lacks the documentation table of contents sidebar")
	}
	if strings.Contains(landing, `class="sidebar-toggle"`) {
		t.Error("landing page must not render a sidebar trigger without a documentation sidebar")
	}
	document := readGeneratedPage(t, out, "README.html")
	header := betweenTestMarkup(t, document, `<header class="site">`, `</header>`)
	for _, want := range []string{
		`<button class="sidebar-toggle"`,
		`aria-label="Open documentation table of contents"`,
		`aria-expanded="true" aria-controls="documentation-sidebar"`,
		`<svg class="sidebar-toggle-icon"`,
		`aria-hidden="true" focusable="false"`,
		`<aside class="document-index" id="documentation-sidebar"`,
		`class="sidebar-close"`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("document sidebar lacks %q", want)
		}
	}
	for _, want := range []string{`<button class="sidebar-toggle"`, `<svg class="sidebar-toggle-icon"`} {
		if !strings.Contains(header, want) {
			t.Errorf("site title bar lacks table-of-contents trigger markup %q", want)
		}
	}
	if strings.Contains(document, "Browse documentation") {
		t.Error("sidebar trigger must use an icon instead of visible Browse documentation text")
	}
}

func TestFocusedInstallPageAndHugoConfiguration(t *testing.T) {
	root, out := generateProjectSite(t)
	install := readGeneratedPage(t, out, "docs/install.html")
	for _, want := range []string{
		">Install</h1>",
		"go install github.com/pijalu/got/cmd/got@latest",
		"go install github.com/pijalu/got/cmd/git-remote-got@latest",
	} {
		if !strings.Contains(install, want) {
			t.Errorf("focused installation page lacks %q", want)
		}
	}
	config, err := os.ReadFile(filepath.Join(root, "docs", "hugo.yml"))
	if err != nil {
		t.Fatalf("Hugo configuration: %v", err)
	}
	for _, want := range []string{"relativeURLs: true", "uglyURLs: true", "disablePathToLower: true"} {
		if !strings.Contains(string(config), want) {
			t.Errorf("Hugo configuration lacks %q", want)
		}
	}
}

func TestMobileSidebarInteractionContracts(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "docs", "assets", "terminal.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`window.matchMedia("(max-width: 64rem)")`,
		"sidebar.inert = !open",
		`event.key === "Escape"`,
		"sidebarBackdrop.addEventListener",
		"returnFocus.focus()",
	} {
		if !strings.Contains(string(script), want) {
			t.Errorf("sidebar script lacks %q", want)
		}
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"transform: translateX(-105%)",
		".js .document-index.is-open { transform: translateX(0); visibility: visible; }",
		".js .sidebar-backdrop:not([hidden])",
		".sidebar-toggle:focus-visible",
	} {
		if !strings.Contains(string(css), want) {
			t.Errorf("sidebar styles lack %q", want)
		}
	}
	toggleRule := betweenTestMarkup(t, string(css), ".js .sidebar-toggle {", "}")
	for _, want := range []string{"align-items: center", "justify-content: center", "width: 2.5rem", "height: 2.5rem", "flex: 0 0 auto"} {
		if !strings.Contains(toggleRule, want) {
			t.Errorf("title-bar table-of-contents button lacks %q", want)
		}
	}
	for _, unwanted := range []string{"position: sticky", "position: fixed", "float:"} {
		if strings.Contains(toggleRule, unwanted) {
			t.Errorf("title-bar table-of-contents button must not use %q", unwanted)
		}
	}
}

func generateProjectSite(t *testing.T) (string, string) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return root, out
}

func betweenTestMarkup(t *testing.T, text, start, end string) string {
	t.Helper()
	startAt := strings.Index(text, start)
	if startAt < 0 {
		t.Fatalf("markup lacks start %q", start)
	}
	fragment := text[startAt:]
	endAt := strings.Index(fragment, end)
	if endAt < 0 {
		t.Fatalf("markup after %q lacks end %q", start, end)
	}
	return fragment[:endAt+len(end)]
}
