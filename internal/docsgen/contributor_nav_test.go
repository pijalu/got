// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// contributorRouteOutputs independently classifies contributor hubs and items
// by walking sections recursively: a section is contributor when it carries
// `contributor: true` or inherits it from any contributor ancestor topic. Every
// contributor section's hub page and listed items belong to the contributor set.
func contributorRouteOutputs(sections []navigationSection) map[string]bool {
	out := make(map[string]bool)
	var walk func([]navigationSection, bool)
	walk = func(list []navigationSection, inherited bool) {
		for _, section := range list {
			contributor := inherited || section.Contributor
			if contributor {
				out[section.Output] = true
				for _, item := range section.Items {
					out[item.Output] = true
				}
			}
			walk(section.Topics, contributor)
		}
	}
	walk(sections, false)
	return out
}

func assertRouteConfined(t *testing.T, out, rel, page string, allowed map[string]bool) {
	t.Helper()
	if allowed[rel] {
		return
	}
	aside, ok := testSidebarMarkup(page)
	if !ok {
		t.Errorf("ordinary route %s lacks the documentation sidebar", rel)
	} else {
		for _, link := range localPageHrefs(t, out, rel, aside) {
			if allowed[link.target] {
				t.Errorf("ordinary route %s sidebar links contributor document %s (href %q)", rel, link.target, link.href)
			}
		}
	}
	for _, link := range localPageHrefs(t, out, rel, page) {
		if allowed[link.target] {
			t.Errorf("ordinary route %s exposes contributor/agent document %s (href %q)", rel, link.target, link.href)
		}
	}
}

type hrefTarget struct {
	href   string
	target string
}

func pageHrefsResolvingTo(t *testing.T, out, fromRel, markup, target string) []string {
	t.Helper()
	var hrefs []string
	for _, link := range localPageHrefs(t, out, fromRel, markup) {
		if link.target == target {
			hrefs = append(hrefs, link.href)
		}
	}
	return hrefs
}

// localPageHrefs extracts every href through the HTML parser and resolves it
// against fromRel using the site's own localTarget resolver, so ../topics/agents.html
// from docs/install.html and topics/agents.html from index.html both normalize to
// the generated route path.
func localPageHrefs(t *testing.T, out, fromRel, markup string) []hrefTarget {
	t.Helper()
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatalf("parse HTML of %s: %v", fromRel, err)
	}
	var links []hrefTarget
	walkErr := walkHTMLNodes(root, func(node *html.Node) error {
		if node.Type != html.ElementNode || node.Data != "a" {
			return nil
		}
		for _, attr := range node.Attr {
			if attr.Key != "href" {
				continue
			}
			if target, ok := resolveTestHref(out, fromRel, attr.Val); ok {
				links = append(links, hrefTarget{href: attr.Val, target: target})
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk HTML of %s: %v", fromRel, walkErr)
	}
	return links
}

func resolveTestHref(out, fromRel, rawHref string) (string, bool) {
	u, err := url.Parse(rawHref)
	if err != nil || u.IsAbs() || u.Host != "" {
		return "", false
	}
	target := fromRel
	if u.Path != "" {
		local, err := localTarget(out, fromRel, u.Path)
		if err != nil {
			return "", false
		}
		rel, err := filepath.Rel(out, local)
		if err != nil {
			return "", false
		}
		target = filepath.ToSlash(rel)
	}
	return target, true
}

func testSidebarMarkup(page string) (string, bool) {
	const startTag = `<aside class="document-index" id="documentation-sidebar"`
	start := strings.Index(page, startTag)
	if start < 0 {
		return "", false
	}
	end := strings.Index(page[start:], "</aside>")
	if end < 0 {
		return "", false
	}
	return page[start : start+end+len("</aside>")], true
}

func TestContributorFlagConfinesNestedTopics(t *testing.T) {
	projectRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	copyContributorFixtureLayouts(t, projectRoot, root)
	sections := loadFixtureNavigation(t, root)
	allowed := contributorRouteOutputs(sections)
	wantAllowed := []string{
		"topics/top-contrib.html", "docs/extra-top.html",
		"topics/agents.html", "docs/contrib/intro.html", "docs/contrib/handbook.html", "bugs.html",
		"topics/inner.html", "docs/contrib/deep/nested.html",
	}
	gotAllowed := make([]string, 0, len(allowed))
	for output := range allowed {
		gotAllowed = append(gotAllowed, output)
	}
	slices.Sort(gotAllowed)
	slices.Sort(wantAllowed)
	if !slices.Equal(gotAllowed, wantAllowed) {
		t.Fatalf("contributor routes = %q, want %q", gotAllowed, wantAllowed)
	}

	out := filepath.Join(t.TempDir(), "site")
	if _, err := Generate(root, out); err != nil {
		t.Fatalf("Generate fixture: %v", err)
	}
	assertContributorPagesGeneratedAndCrossLinked(t, out)
	err = filepath.WalkDir(out, func(file string, entry os.DirEntry, walkErr error) error {
		return checkAgentRoute(t, out, allowed, file, entry, walkErr)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertContributorPagesGeneratedAndCrossLinked(t *testing.T, out string) {
	t.Helper()
	for _, output := range []string{
		"topics/top-contrib.html", "docs/extra-top.html",
		"topics/agents.html", "docs/contrib/intro.html", "docs/contrib/handbook.html", "bugs.html",
		"topics/inner.html", "docs/contrib/deep/nested.html",
	} {
		readGeneratedPage(t, out, output)
	}
	intro := readGeneratedPage(t, out, "docs/contrib/intro.html")
	for _, target := range []string{"docs/contrib/handbook.html", "docs/contrib/deep/nested.html"} {
		if len(pageHrefsResolvingTo(t, out, "docs/contrib/intro.html", intro, target)) == 0 {
			t.Errorf("contributor page intro does not link contributor target %s", target)
		}
	}
	ordinary := readGeneratedPage(t, out, "docs/guide.html")
	if len(pageHrefsResolvingTo(t, out, "docs/guide.html", ordinary, "docs/reference.html")) == 0 {
		t.Error("ordinary page lost its normal reference navigation")
	}
}

func copyContributorFixtureLayouts(t *testing.T, projectRoot, root string) {
	t.Helper()
	for _, dir := range []string{"docs/layouts", "docs/assets"} {
		if err := copyTree(projectRoot, root, dir, dir); err != nil {
			t.Fatalf("copy fixture %s: %v", dir, err)
		}
	}
	if err := copyFile(filepath.Join(projectRoot, "docs/hugo.yml"), filepath.Join(root, "docs/hugo.yml")); err != nil {
		t.Fatalf("copy fixture hugo.yml: %v", err)
	}
	writeTestFile(t, filepath.Join(root, "assets/raven.svg"), `<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
}

func loadFixtureNavigation(t *testing.T, root string) []navigationSection {
	t.Helper()
	writeContributorFixtureDocs(t, root)
	_, bySource, err := loadDocuments(root)
	if err != nil {
		t.Fatalf("loadDocuments fixture: %v", err)
	}
	sections, err := loadNavigation(root, bySource)
	if err != nil {
		t.Fatalf("loadNavigation fixture: %v", err)
	}
	return sections
}

func writeContributorFixtureDocs(t *testing.T, root string) {
	t.Helper()
	docs := map[string]string{
		"LICENSE":                      "Fixture license text.\n",
		"README.md":                    "# Fixture home\n\nOverview.\n",
		"docs/quickstart.md":           "# Quick start\n\nStart here.\n",
		"docs/install.md":              "# Install\n\nInstall body.\n",
		"docs/concepts.md":             "# Concepts\n\n## Security model\n\nSecurity body.\n",
		"docs/production-readiness.md": "# Production readiness\n\nReadiness body.\n",
		"docs/guide.md":                "# Guide\n\nGuide body.\n",
		"docs/reference.md":            "# Reference\n\nReference body.\n",
		"docs/sub.md":                  "# Sub\n\nSub body.\n",
		"docs/extra-top.md":            "# Extra contributor notes\n\n[Intro](contrib/intro.md).\n",
		"docs/contrib/intro.md":        "# Contributor intro\n\nSee [handbook](handbook.md) and [deep](deep/nested.md).\n",
		"docs/contrib/handbook.md":     "# Contributor handbook\n\nBack to [intro](intro.md).\n",
		"docs/contrib/deep/nested.md":  "# Deep contributor page\n\nSee [intro](../intro.md).\n",
		"bugs.md":                      "# Bugs\n\nResolved items 1–50 are archived under docs/archive/.\n",
	}
	for name, body := range docs {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(name)), body)
	}
	writeTestFile(t, filepath.Join(root, "docs/hero.html"), `<section class="hero"><h1>Fixture</h1></section>`)
	writeTestFile(t, filepath.Join(root, "docs/navigation.json"), `{
  "topics": [
    {"id":"getting-started","title":"Get started","items":[
      {"label":"Quick start","source":"docs/quickstart.md"},
      {"label":"Install","source":"docs/install.md"},
      {"label":"Concepts","source":"docs/concepts.md"},
      {"label":"Readiness","source":"docs/production-readiness.md"},
      {"label":"Guide","source":"docs/guide.md"},
      {"label":"Readme","source":"README.md"},
      {"label":"Handbook cross-link","source":"docs/contrib/handbook.md","secondary":true}
    ]},
    {"id":"top-contrib","title":"Top contributor","contributor":true,"items":[
      {"label":"Extra notes","source":"docs/extra-top.md"}
    ]},
    {"id":"reference","title":"Reference","items":[
      {"label":"Reference","source":"docs/reference.md"},
      {"label":"License","source":"LICENSE"}
    ],"topics":[
      {"id":"sub","title":"Sub topic","items":[
        {"label":"Sub","source":"docs/sub.md"}
      ]},
      {"id":"agents","title":"Agents","contributor":true,"items":[
        {"label":"Intro","source":"docs/contrib/intro.md"},
        {"label":"Handbook","source":"docs/contrib/handbook.md"},
        {"label":"Archived bugs","source":"bugs.md"}
      ],"topics":[
        {"id":"inner","title":"Inner inherited contributor topic","items":[
          {"label":"Deep","source":"docs/contrib/deep/nested.md"}
        ]}
      ]}
    ]}
  ]
}`)
}
