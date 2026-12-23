// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestSourcesIncludesEveryProjectOwnedMarkdownFile(t *testing.T) {
	root := t.TempDir()
	included := []string{
		"README.md", "AGENTS.md", "bugs.md", "docs/guide.md",
		"internal/example/README.md", "skills/got/SKILL.md",
	}
	for _, name := range append(included, "LICENSE") {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(name)), "# "+name+"\n")
	}
	for _, name := range []string{
		".git/README.md", ".goa/session.md", "research/vendor/README.md",
		"bin/generated.md", "dist/site/generated.md", "third_party/vendor/README.md",
		// Retired planning records stay in the repository, unpublished.
		"docs/archive/plan.md", "docs/archive/plan/documentation.md",
	} {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(name)), "not project documentation\n")
	}

	got, err := Sources(root)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	want := append(included, "LICENSE")
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Sources = %q, want complete project-owned inventory %q", got, want)
	}
}

func TestGeneratedProjectSiteIncludesEveryDocument(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	report, err := Generate(root, out)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	documents := projectDocuments(t, root)
	if report.Documents != len(documents) {
		t.Fatalf("rendered %d documents, inventory has %d", report.Documents, len(documents))
	}
	if report.Pages < len(documents)+1 { // landing page plus generated topic routes
		t.Fatalf("rendered %d HTML pages for %d documents", report.Pages, len(documents))
	}
	if report.Links == 0 {
		t.Fatal("link crawler checked no links")
	}
	assertGeneratedDocuments(t, out, documents)
	assertCatalogueRemovedAndRepositoryLinked(t, out)
}

func assertGeneratedDocuments(t *testing.T, out string, documents []string) {
	t.Helper()
	for _, source := range documents {
		target := strings.TrimSuffix(source, filepath.Ext(source)) + ".html"
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(target)))
		if err != nil {
			t.Errorf("read rendered %s: %v", source, err)
			continue
		}
		text := string(data)
		if !strings.Contains(text, `class="document-index"`) || !strings.Contains(text, "Source: <code>"+source+"</code>") {
			t.Errorf("%s lacks local navigation or its source label", target)
		}
	}
}

const suppliedGitHubIconPath = "M10.226 17.284c-2.965-.36-5.054-2.493-5.054-5.256 0-1.123.404-2.336 1.078-3.144-.292-.741-.247-2.314.09-2.965.898-.112 2.111.36 2.83 1.01.853-.269 1.752-.404 2.853-.404 1.1 0 1.999.135 2.807.382.696-.629 1.932-1.1 2.83-.988.315.606.36 2.179.067 2.942.72.854 1.101 2 1.101 3.167 0 2.763-2.089 4.852-5.098 5.234.763.494 1.28 1.572 1.28 2.807v2.336c0 .674.561 1.056 1.235.786 4.066-1.55 7.255-5.615 7.255-10.646C23.5 6.188 18.334 1 11.978 1 5.62 1 .5 6.188.5 12.545c0 4.986 3.167 9.12 7.435 10.669.606.225 1.19-.18 1.19-.786V20.63a2.9 2.9 0 0 1-1.078.224c-1.483 0-2.359-.808-2.987-2.313-.247-.607-.517-.966-1.034-1.033-.27-.023-.359-.135-.359-.27 0-.27.45-.471.898-.471.652 0 1.213.404 1.797 1.235.45.651.921.943 1.483.943.561 0 .92-.202 1.437-.719.382-.381.674-.718.944-.943"

func assertCatalogueRemovedAndRepositoryLinked(t *testing.T, out string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(out, "documents.html")); !os.IsNotExist(err) {
		t.Errorf("generated source catalogue still exists or could not be checked: %v", err)
	}
	for _, name := range []string{"index.html", "README.html", "docs/install.html", "topics/reference.html"} {
		page := readGeneratedPage(t, out, name)
		if strings.Contains(page, "documents.html") || strings.Contains(page, "Source catalogue") || strings.Contains(page, "Complete document index") {
			t.Errorf("%s still links the source catalogue", name)
		}
		link := regexp.MustCompile(`(?s)<a\b[^>]*class="github-repository"[^>]*>.*?</a>`).FindString(page)
		if link == "" {
			t.Errorf("%s has no GitHub repository link", name)
			continue
		}
		for _, want := range []string{
			`href="https://github.com/pijalu/got"`,
			`aria-label="got repository on GitHub"`,
			`title="got repository on GitHub"`,
			`class="github-icon"`, `viewBox="0 0 24 24"`,
			`width="20"`, `height="20"`, `aria-hidden="true"`, `focusable="false"`,
			`d="` + suppliedGitHubIconPath + `"`, ">GitHub</span>",
		} {
			if !strings.Contains(link, want) {
				t.Errorf("%s GitHub repository link lacks %q: %s", name, want, link)
			}
		}
	}
}

func TestPagesWorkflowChecksCurrentSiteInventory(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "pages.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(workflow), "documents.html") {
		t.Error("Pages deployment still requires the removed source catalogue")
	}
	if !strings.Contains(string(workflow), "test -s dist/site/docs/install.html") {
		t.Error("Pages deployment does not verify the focused Install page")
	}
}

func TestGeneratedSiteUsesTopicLedNavigation(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	page, err := os.ReadFile(filepath.Join(out, "README.html"))
	if err != nil {
		t.Fatal(err)
	}
	assertTopicNavigation(t, string(page))
	landing, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	assertLandingTasks(t, string(landing))
}

func assertTopicNavigation(t *testing.T, text string) {
	t.Helper()
	for _, want := range []string{
		"Get started", "Guides", "Operate", "Concepts &amp; security", "Reference",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("topic navigation lacks %q", want)
		}
	}
	navigation := generatedNavigationRoute("README.html", text)
	if strings.Contains(navigation, ">AGENTS.md<") || strings.Contains(navigation, ">docs/archive/plan.md<") {
		t.Fatalf("primary topic navigation still exposes filenames as its structure:\n%s", navigation)
	}
}

func assertLandingTasks(t *testing.T, landing string) {
	t.Helper()
	for _, want := range []string{
		`data-topic="getting-started"`, `data-topic="guides"`, `data-topic="operations"`,
		"docs/quickstart/new-repository.html", "docs/quickstart/existing-git.html",
		"docs/quickstart/consumer.html", "docs/reference.html", "topics/reference.html",
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("landing page lacks %q", want)
		}
	}
	if strings.Contains(landing, "topics/agents.html") {
		t.Error("landing page links the contributor topic hub topics/agents.html")
	}
	assertLandingDisclosure(t, landing)
}

// assertLandingDisclosure pins the narrow-screen topic disclosure: a real
// button with aria-expanded/aria-controls, a matching container id, and a
// default expanded state so the topic tree is fully present without
// JavaScript. The collapsible behavior itself is asserted in site.css and
// terminal.js below.
func assertLandingDisclosure(t *testing.T, landing string) {
	t.Helper()
	for _, want := range []string{
		`<button class="topics-toggle" type="button" aria-expanded="true" aria-controls="landing-topics-list">`,
		`<div class="landing-topics" id="landing-topics-list">`,
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("landing disclosure lacks %q", want)
		}
	}
}

// TestLandingDisclosureCollapsesOnlyWithScript pins the disclosure support
// system: the toggle stays hidden on wide screens, appears with keyboard
// focus treatment on narrow screens, the hidden state hides the list, and the
// script ships expanded and only collapses on narrow viewports.
func TestLandingDisclosureCollapsesOnlyWithScript(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(css), "\r\n", "\n")
	for _, want := range []string{
		".topics-toggle { display: none; }",
		".landing-topics[hidden] { display: none; }",
		".topics-toggle:focus-visible",
		"@media (max-width: 48rem) {\n  .topics-toggle {",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("site.css lacks disclosure support %q", want)
		}
	}
	script, err := os.ReadFile(filepath.Join(root, "docs", "assets", "terminal.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(script)
	for _, want := range []string{
		`.topics-toggle`,
		`aria-expanded`,
		`aria-controls`,
		`topicsList.hidden = !expanded`,
		`if (narrowViewport.matches)`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("terminal.js lacks disclosure behavior %q", want)
		}
	}
}

// TestReadingOrderIsConfinedToDeclaredTopics pins the previous/next links:
// a document moves between the primary items of its owning topic, the topic
// page itself starts its own sequence, and the last item of a topic has no
// next link that would cross into another topic.
func TestReadingOrderIsConfinedToDeclaredTopics(t *testing.T) {
	sections := []navigationSection{
		{ID: "one", Title: "One", Output: "topics/one.html", Items: []navigationItem{
			{Label: "A", Output: "docs/a.html"},
			{Label: "B", Output: "docs/b.html"},
		}},
		{ID: "two", Title: "Two", Output: "topics/two.html", Items: []navigationItem{
			{Label: "C", Output: "docs/c.html"},
		}},
	}
	firstTopicPage := document{Source: "docs/one.md", Output: "topics/one.html"}
	prev, next := readingNeighbors(firstTopicPage, sections)
	assertNeighbors(t, "first topic page", prev, next, "", "Two")
	firstDoc := document{Source: "docs/a.md", Output: "docs/a.html"}
	prev, next = readingNeighbors(firstDoc, sections)
	assertNeighbors(t, "first document", prev, next, "One", "B")
	lastDoc := document{Source: "docs/b.md", Output: "docs/b.html"}
	prev, next = readingNeighbors(lastDoc, sections)
	assertNeighbors(t, "last document", prev, next, "A", "")
	secondary := document{Source: "docs/c.md", Output: "docs/c.html"}
	prev, _ = readingNeighbors(secondary, sections)
	assertNeighbors(t, "second topic document", prev, nil, "Two", "")
	if prev != nil && prev.URL != "../topics/two.html" {
		t.Errorf("neighbor URL = %q; want ../topics/two.html", prev.URL)
	}
}

// assertNeighbors checks one readingNeighbors result: an empty want means no
// link at all, otherwise the neighbouring title must match.
func assertNeighbors(t *testing.T, what string, prev, next *breadcrumb, wantPrev, wantNext string) {
	t.Helper()
	if wantPrev == "" {
		if prev != nil {
			t.Errorf("%s: prev = %v, want none", what, prev)
		}
	} else if prev == nil || prev.Title != wantPrev {
		t.Errorf("%s: prev = %v, want %q", what, prev, wantPrev)
	}
	if wantNext == "" {
		if next != nil {
			t.Errorf("%s: next = %v, want none", what, next)
		}
	} else if next == nil || next.Title != wantNext {
		t.Errorf("%s: next = %v, want %q", what, next, wantNext)
	}
}

func TestProjectQuickstartsUseCurrentDirectoryDefaults(t *testing.T) {
	root := filepath.Clean("../..")
	for _, name := range []string{"README.md", "skills/got/SKILL.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range []string{
			"Publisher quickstart", "Consumer quickstart", "got init", "got commit",
			"got push", "beacon got1", "got daemon statistics", "got clone",
			"got pull", "got rebase", "got daemon jobs list", "got cache info", "got seed",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not contain %q", name, want)
			}
		}
		assertCurrentDirectoryQuickstart(t, name, text)
	}

	for _, name := range []string{
		"docs/quickstart/new-repository.md", "docs/quickstart/existing-git.md",
		"docs/quickstart/consumer.md", "docs/quickstart/push.md",
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		assertCurrentDirectoryQuickstart(t, name, string(data))
	}
}

func assertCurrentDirectoryQuickstart(t *testing.T, name, text string) {
	t.Helper()
	// Git for Windows commonly checks Markdown out with CRLF line endings.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	blocks := regexp.MustCompile("(?ms)^```console\\n(.*?)^```").FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		t.Errorf("%s has no executable terminal procedures", name)
	}
	for _, block := range blocks {
		for _, flag := range []string{"--repo", "--user"} {
			if strings.Contains(block[1], flag) {
				t.Errorf("%s ordinary shell procedure contains advanced %s override:\n%s", name, flag, block[1])
			}
		}
	}
}

func TestCurrentDirectoryQuickstartAcceptsCRLF(t *testing.T) {
	assertCurrentDirectoryQuickstart(t, "CRLF checkout", "```console\r\n$ got init\r\n$ got add .\r\n```\r\n")
}

// TestQuickstartIsAConciseTaskIndex keeps the Quick start an index instead of
// a manual. The budget covers the two parts the landing page renders from it
// as well — the assembly sheet with its caption, and "What is got" with the
// recording note — so a procedure that belongs in a focused guide still fails
// here: those run to dozens of lines each.
func TestQuickstartIsAConciseTaskIndex(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "quickstart.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if lines := strings.Count(text, "\n"); lines > 80 {
		t.Errorf("quickstart index has %d lines; focused procedures leaked back into the index", lines)
	}
	for _, destination := range []string{
		"quickstart/new-repository.md", "quickstart/existing-git.md",
		"quickstart/consumer.md", "quickstart/push.md", "troubleshooting.md",
	} {
		if !strings.Contains(text, destination) {
			t.Errorf("quickstart index omits %s", destination)
		}
	}
	for _, formerProcedure := range []string{"## 1. Initialise", "## Publisher quickstart", "## Consumer quickstart"} {
		if strings.Contains(text, formerProcedure) {
			t.Errorf("quickstart index still contains long procedure heading %q", formerProcedure)
		}
	}
}

func TestValidateRejectsBrokenLinksAndGitHubDocumentContent(t *testing.T) {
	out := t.TempDir()
	writeTestFile(t, filepath.Join(out, "index.html"), `<!doctype html><html><body>
<a href="missing.html">missing</a>
<a href="https://github.com/pijalu/got/blob/main/docs/concepts.md">external document</a>
</body></html>`)
	_, err := Validate(out)
	if err == nil {
		t.Fatal("Validate accepted a missing local target and a GitHub document-content link")
	}
	for _, want := range []string{"missing.html", "GitHub document-content"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate error %q does not contain %q", err, want)
		}
	}
}

func TestGenerateRewritesRelativeLinksAndChecksFragments(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"AGENTS.md", "LICENSE", "skills/got/SKILL.md", "docs/quickstart.md", "docs/reference.md"} {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(name)), "# Placeholder\n")
	}
	writeTestFile(t, filepath.Join(root, "README.md"), "# Project title\n\n## Install\n\n[Guide](docs/guide.md#second-heading)\n")
	writeTestFile(t, filepath.Join(root, "docs/guide.md"), "# Guide\n\n[Home](../README.md#project-title)\n\n## Second heading\n")
	writeTestFile(t, filepath.Join(root, "docs/concepts.md"), "# Concepts\n\n## Security model\n")
	writeTestFile(t, filepath.Join(root, "docs/production-readiness.md"), "# Production readiness\n")
	writeTestFile(t, filepath.Join(root, "docs/hero.html"), `<a href="https://github.com/pijalu/got/blob/main/docs/guide.md#second-heading">Guide</a>`)
	writeTestFile(t, filepath.Join(root, "docs/hugo.yml"), "baseURL: https://pijalu.github.io/got/\ndisablePathToLower: true\nrelativeURLs: true\nuglyURLs: true\ndisableKinds: [RSS, taxonomy, term, section]\nmarkup:\n  goldmark:\n    renderer:\n      unsafe: true\n  highlight:\n    codeFences: false\n")
	writeTestFile(t, filepath.Join(root, "docs/layouts/_default/baseof.html"), `<!doctype html><html><body>{{ block "main" . }}{{ end }}</body></html>`)
	writeTestFile(t, filepath.Join(root, "docs/layouts/_default/single.html"), `{{ define "main" }}{{ .Content }}{{ end }}`)
	writeTestFile(t, filepath.Join(root, "docs/layouts/index.html"), `{{ define "main" }}{{ .Content }}{{ end }}`)
	writeTestFile(t, filepath.Join(root, "docs/layouts/shortcodes/topic-index.html"), ``)
	writeTestFile(t, filepath.Join(root, "docs/navigation.json"), `{"topics":[{"id":"getting-started","title":"Getting started","items":[{"label":"Guide","source":"docs/guide.md"},{"label":"Quick start","source":"docs/quickstart.md"},{"label":"Readme","source":"README.md"},{"label":"Concepts","source":"docs/concepts.md"},{"label":"Production readiness","source":"docs/production-readiness.md"}]},{"id":"reference","title":"Reference","items":[{"label":"Reference","source":"docs/reference.md"},{"label":"License","source":"LICENSE"}],"topics":[{"id":"agents","title":"Agents","contributor":true,"items":[{"label":"Agent","source":"AGENTS.md"},{"label":"Skill","source":"skills/got/SKILL.md"}]}]}]}`)
	writeTestFile(t, filepath.Join(root, "docs/assets/site.css"), "body{}\n")
	writeTestFile(t, filepath.Join(root, "docs/assets/terminal.js"), "// terminal controls\n")
	writeTestFile(t, filepath.Join(root, "assets/raven.svg"), "<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>\n")
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	readme, err := os.ReadFile(filepath.Join(out, "README.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), `href="docs/guide.html#second-heading"`) {
		t.Fatalf("relative Markdown link was not rewritten:\n%s", readme)
	}
	landing, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(landing), `href="docs/guide.html#second-heading"`) {
		t.Fatalf("landing-page document redirect was not rewritten:\n%s", landing)
	}
}

func projectDocuments(t *testing.T, root string) []string {
	t.Helper()
	set := map[string]bool{"LICENSE": true}
	excluded := map[string]bool{
		".git": true, ".goa": true, "research": true,
		"bin": true, "dist": true, "third_party": true,
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if (!strings.Contains(rel, "/") && excluded[rel]) || rel == "docs/archive" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".md") {
			set[rel] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	documents := make([]string, 0, len(set))
	for source := range set {
		documents = append(documents, source)
	}
	sort.Strings(documents)
	return documents
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(fmt.Errorf("write %s: %w", path, err))
	}
}
