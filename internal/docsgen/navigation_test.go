// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestNavigationManifestClassifiesEveryDocument(t *testing.T) {
	_, bySource, sections := loadProjectNavigation(t)
	classified := make(map[string]bool)
	var classify func([]navigationSection)
	classify = func(topics []navigationSection) {
		for _, topic := range topics {
			for _, item := range topic.Items {
				if !item.Secondary {
					classified[item.Source] = true
				}
			}
			classify(topic.Topics)
		}
	}
	classify(sections)
	for source := range bySource {
		if !classified[source] {
			t.Errorf("navigation manifest has no canonical owner for %s", source)
		}
	}
}

// TestNavigationAllowsSecondaryCrossLinks pins the ownership rule: a document
// may appear once as a secondary cross-link elsewhere without losing its
// canonical owner, while a second primary listing is rejected.
func TestNavigationAllowsSecondaryCrossLinks(t *testing.T) {
	bySource := map[string]document{
		"docs/a.md": {Source: "docs/a.md", Output: "docs/a.html"},
		"docs/b.md": {Source: "docs/b.md", Output: "docs/b.html"},
	}
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "docs", "navigation.json"), `{
		"topics":[
			{"id":"one","title":"One","items":[{"label":"A","source":"docs/a.md"}]},
			{"id":"two","title":"Two","items":[
				{"label":"B","source":"docs/b.md"},
				{"label":"A again","source":"docs/a.md","secondary":true}
			]}
		]
	}`)
	sections, err := loadNavigation(root, bySource)
	if err != nil {
		t.Fatalf("loadNavigation: %v", err)
	}
	owned := document{Source: "docs/a.md", Output: "docs/a.html"}
	topic, _ := topicFor(owned, sections)
	if topic == nil || topic.ID != "one" {
		t.Fatalf("secondary listing changed ownership: got %+v, want topic one", topic)
	}
}

func TestGeneratedTopicPagesAndBreadcrumbs(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, id := range []string{
		"getting-started", "guides", "operations", "concepts-security", "reference", "agents",
	} {
		page, err := os.ReadFile(filepath.Join(out, "topics", id+".html"))
		if err != nil {
			t.Errorf("read generated %s topic: %v", id, err)
			continue
		}
		if !strings.Contains(string(page), `class="breadcrumbs"`) {
			t.Errorf("topic %s has no breadcrumb navigation", id)
		}
	}
	agents := readGeneratedPage(t, out, "topics/agents.html")
	for _, want := range []string{"Reference", "Agents &amp; automation", "../AGENTS.html", "../skills/got/SKILL.html"} {
		if !strings.Contains(agents, want) {
			t.Errorf("agent topic lacks %q", want)
		}
	}
	readme := readGeneratedPage(t, out, "README.html")
	if !strings.Contains(readme, `href="topics/getting-started.html"`) || !strings.Contains(readme, `class="breadcrumbs"`) {
		t.Fatalf("ordinary document lacks common topic navigation and breadcrumbs:\n%s", readme)
	}
	css := readGeneratedPage(t, out, "assets/site.css")
	if !strings.Contains(css, "@media (max-width: 32rem)") || !strings.Contains(css, ".document-index") {
		t.Error("topic navigation has no narrow-screen layout")
	}
}

// TestDocumentationSidebarLinksLandingPage keeps exactly one clearly labelled
// landing-page link inside the shared documentation sidebar, ahead of the topic
// list, on every page that renders the sidebar; the landing page renders the
// same sidebar but must not link to itself.
func TestDocumentationSidebarLinksLandingPage(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	brandLink := regexp.MustCompile(`<a class="brand" href="([^"]+)"`)
	for _, name := range []string{
		"docs/install.html", "docs/quickstart.html", "docs/reference.html",
		"README.html", "topics/agents.html",
	} {
		page := readGeneratedPage(t, out, name)
		brand := brandLink.FindStringSubmatch(page)
		if brand == nil {
			t.Errorf("%s has no header brand link to measure the landing URL against", name)
			continue
		}
		aside := betweenTestMarkup(t, page, `<aside class="document-index" id="documentation-sidebar"`, `</aside>`)
		link := `<a class="nav-landing" href="` + brand[1] + `">Project home</a>`
		if !strings.Contains(aside, link) {
			t.Errorf("the sidebar of %s lacks the landing-page link %q", name, link)
			continue
		}
		if got := strings.Count(aside, `href="`+brand[1]+`"`); got != 1 {
			t.Errorf("the sidebar of %s holds %d links to the landing page, want exactly one", name, got)
		}
		home, firstTopic := strings.Index(aside, link), strings.Index(aside, `data-topic="getting-started"`)
		if home > firstTopic {
			t.Errorf("the landing-page link in %s follows the topic list; it must lead the sidebar", name)
		}
	}
	if landing := readGeneratedPage(t, out, "index.html"); strings.Contains(landing, "nav-landing") {
		t.Error("the landing page renders a link to itself")
	}
}

// TestSidebarTableOfContentsPutsEachPageOnItsOwnLine proves the sidebar table
// of contents is readable: the per-topic page links are bare anchors, so
// without a block-level rule for them every page of a topic ran together on a
// single line ("InstallQuick startCreate a new repository…").
func TestSidebarTableOfContentsPutsEachPageOnItsOwnLine(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	stylesheet := string(css)
	rule := regexp.MustCompile(`(?m)^\.nav-topic a\.nav-child \{[^}]*display: block;`)
	if !rule.MatchString(stylesheet) {
		t.Error("site.css has no block-level rule for sidebar table-of-contents children; the pages of one topic render on a single line")
	}
	// The generated sidebar must keep the class the rule targets, and must not
	// separate its children with run-together inline markup.
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	page := readGeneratedPage(t, out, "docs/quickstart.html")
	aside := betweenTestMarkup(t, page, `<aside class="document-index" id="documentation-sidebar"`, `</aside>`)
	children := regexp.MustCompile(`<a class="nav-child" href="[^"]+">([^<]+)</a>`).FindAllStringSubmatch(aside, -1)
	if len(children) < 2 {
		t.Fatalf("sidebar carries %d page links, want at least the ones of the Get started topic", len(children))
	}
	for _, child := range children {
		if strings.TrimSpace(child[1]) == "" {
			t.Errorf("sidebar page link %q has no label", child[0])
		}
	}
}

func TestAgentDocumentsAreConfinedToContributorRoutes(t *testing.T) {
	root, _, sections := loadProjectNavigation(t)
	agentTopic, ok := findTestTopic(sections, "agents")
	if !ok || !agentTopic.Contributor {
		t.Fatal("navigation has no contributor/agent topic")
	}
	allowed := contributorRouteOutputs(sections)
	for _, want := range []string{agentTopic.Output, "AGENTS.html", "skills/got/SKILL.html", "bugs.html"} {
		if !allowed[want] {
			t.Fatalf("contributor route set %v lacks expected output %q", allowed, want)
		}
	}
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	hub := readGeneratedPage(t, out, agentTopic.Output)
	for _, item := range agentTopic.Items {
		if len(pageHrefsResolvingTo(t, out, agentTopic.Output, hub, item.Output)) == 0 {
			t.Errorf("contributor hub %s does not link its own contributor item %s", agentTopic.Output, item.Output)
		}
	}
	err := filepath.WalkDir(out, func(path string, entry fs.DirEntry, err error) error {
		return checkAgentRoute(t, out, allowed, path, entry, err)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNavigationRejectsInvalidOrIncompleteRoutes(t *testing.T) {
	bySource := map[string]document{
		"docs/a.md": {Source: "docs/a.md", Output: "docs/a.html"},
		"docs/b.md": {Source: "docs/b.md", Output: "docs/b.html"},
	}
	tests := []struct {
		name     string
		manifest string
		want     string
	}{
		{"duplicate topic", `{"topics":[{"id":"same","title":"One","items":[{"label":"A","source":"docs/a.md"}]},{"id":"same","title":"Two","items":[{"label":"B","source":"docs/b.md"}]}]}`, "duplicate"},
		{"duplicate owner", `{"topics":[{"id":"one","title":"One","items":[{"label":"A","source":"docs/a.md"}]},{"id":"two","title":"Two","items":[{"label":"A2","source":"docs/a.md"},{"label":"B","source":"docs/b.md"}]}]}`, "duplicate owner"},
		{"unsafe topic", `{"topics":[{"id":"../escape","title":"Escape","items":[{"label":"A","source":"docs/a.md"},{"label":"B","source":"docs/b.md"}]}]}`, "invalid"},
		{"unknown source", `{"topics":[{"id":"known","title":"Known","items":[{"label":"A","source":"docs/missing.md"}]}]}`, "unknown document"},
		{"unknown secondary source", `{"topics":[{"id":"known","title":"Known","items":[{"label":"A","source":"docs/a.md"},{"label":"X","source":"docs/missing.md","secondary":true}]}]}`, "unknown document"},
		{"unclassified source", `{"topics":[{"id":"known","title":"Known","items":[{"label":"A","source":"docs/a.md"}]}]}`, "docs/b.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, "docs", "navigation.json"), tc.manifest)
			_, err := loadNavigation(root, bySource)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("loadNavigation error = %v, want text %q", err, tc.want)
			}
		})
	}
}

func checkAgentRoute(t *testing.T, out string, allowed map[string]bool, file string, entry fs.DirEntry, walkErr error) error {
	t.Helper()
	if walkErr != nil || entry.IsDir() || filepath.Ext(file) != ".html" {
		return walkErr
	}
	rel, err := filepath.Rel(out, file)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	page := readGeneratedPage(t, out, rel)
	assertRouteConfined(t, out, rel, page, allowed)
	return nil
}

func loadProjectNavigation(t *testing.T) (string, map[string]document, []navigationSection) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	_, bySource, err := loadDocuments(root)
	if err != nil {
		t.Fatal(err)
	}
	sections, err := loadNavigation(root, bySource)
	if err != nil {
		t.Fatalf("loadNavigation: %v", err)
	}
	return root, bySource, sections
}

func generatedNavigationRoute(name, page string) string {
	if name == "index.html" || strings.HasPrefix(name, "topics/") {
		return page
	}
	start := strings.Index(page, `class="document-index"`)
	if start < 0 {
		return ""
	}
	route := page[start:]
	if end := strings.Index(route, "</nav>"); end >= 0 {
		route = route[:end]
	}
	return route
}

func findTestTopic(sections []navigationSection, id string) (navigationSection, bool) {
	for _, section := range sections {
		if section.ID == id {
			return section, true
		}
		if topic, ok := findTestTopic(section.Topics, id); ok {
			return topic, true
		}
	}
	return navigationSection{}, false
}

func readGeneratedPage(t *testing.T, out, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func TestNavigationTopicIDsAreStable(t *testing.T) {
	_, _, sections := loadProjectNavigation(t)
	ids := make([]string, 0, len(sections))
	for _, section := range sections {
		ids = append(ids, section.ID)
	}
	want := []string{"getting-started", "guides", "operations", "concepts-security", "reference"}
	if !slices.Equal(ids, want) {
		t.Fatalf("primary topics = %q, want %q", ids, want)
	}
}
