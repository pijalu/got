// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// generateHugoSite stages canonical documents as Hugo content, lets Hugo own
// the site shell and Markdown rendering, then makes its Pages URLs portable
// and validates the completed artifact.
func generateHugoSite(root, out string, documents []document, bySource map[string]document, navigation []navigationSection) error {
	stage, err := os.MkdirTemp("", "gotdocs-hugo-")
	if err != nil {
		return fmt.Errorf("create Hugo staging directory: %w", err)
	}
	defer os.RemoveAll(stage)
	if err := prepareHugoSite(root, stage, documents, navigation); err != nil {
		return err
	}
	if err := runHugo(stage, out); err != nil {
		return err
	}
	return postProcessHugoSite(out, bySource)
}

func prepareHugoSite(root, stage string, documents []document, navigation []navigationSection) error {
	if err := copyFile(filepath.Join(root, "docs", "hugo.yml"), filepath.Join(stage, "hugo.yml")); err != nil {
		return fmt.Errorf("stage Hugo configuration: %w", err)
	}
	for _, tree := range []struct{ source, target string }{
		{"docs/layouts", "layouts"},
		{"docs/static", "static"},
		{"docs/assets", "static/assets"},
		{"assets", "static/assets"},
		{"third_party", "static/third_party"},
	} {
		if err := copyTree(root, stage, tree.source, tree.target); err != nil {
			return err
		}
	}
	marker := filepath.Join(root, "docs", ".nojekyll")
	if _, err := os.Stat(marker); err == nil {
		if err := copyFile(marker, filepath.Join(stage, "static", ".nojekyll")); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := writeHugoDocuments(root, stage, documents, navigation); err != nil {
		return err
	}
	if err := writeHugoLanding(root, stage); err != nil {
		return err
	}
	if err := writeHugoTopics(stage, navigation, navigation); err != nil {
		return err
	}
	return writeHugoData(stage, navigation)
}

func writeHugoDocuments(root, stage string, documents []document, navigation []navigationSection) error {
	for _, doc := range documents {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(doc.Source)))
		if err != nil {
			return fmt.Errorf("read %s: %w", doc.Source, err)
		}
		body := stripFrontMatter(string(data))
		contentName := doc.Source
		if doc.Source == "LICENSE" {
			body = `<pre class="license-text">` + html.EscapeString(body) + `</pre>`
			contentName = "LICENSE.md"
		}
		fields := hugoPageFields(doc)
		addHugoNavigationFields(fields, doc, navigation)
		if err := writeHugoContent(stage, contentName, body, fields); err != nil {
			return err
		}
	}
	return nil
}

// landingHeroSource is the brand band the landing page opens with. It carries
// the page's h1 and the raven, and nothing else: everything a reader acts on
// comes from the Quick start, which the landing renders in full.
const landingHeroSource = "docs/hero.html"

// landingQuickstartSource is the page the site lands on. Quick start is the
// landing because a got reader arrives with a repository and wants the four
// steps: install, have a repository, share one beacon, clone it.
const landingQuickstartSource = "docs/quickstart.md"

// writeHugoLanding assembles the landing page from its two sources instead of
// keeping a second copy of the steps in a landing-only file: the hero band,
// then the Quick start body without its own h1 (the hero carries the page
// title), then the topic index a reader uses to go deeper. Both fragments live
// under docs/, so the landing's relative links resolve against the same base
// directory and postProcessHugoSite rewrites them for the site root.
func writeHugoLanding(root, stage string) error {
	hero, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(landingHeroSource)))
	if err != nil {
		return fmt.Errorf("read landing hero: %w", err)
	}
	quickstart, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(landingQuickstartSource)))
	if err != nil {
		return fmt.Errorf("read landing quickstart: %w", err)
	}
	body := landingBody(string(hero), stripFrontMatter(string(quickstart)))
	doc := document{
		Source: landingHeroSource, Output: "index.html", Title: "got — Git Over Torrent",
		Kind: "Project landing page",
	}
	fields := hugoPageFields(doc)
	fields["description"] = "Publish public Git repositories as signed snapshots and distribute them through a peer-to-peer swarm."
	return writeHugoContent(stage, "_index.md", body, fields)
}

// landingBody joins the hero band and the quick start, then points at the topic
// index. The quick start's own h1 is dropped: the hero already set the page
// title, and two h1s on one page make the outline claim two subjects.
func landingBody(hero, quickstart string) string {
	var body strings.Builder
	body.WriteString(strings.TrimSpace(hero))
	body.WriteString("\n\n")
	body.WriteString(dropLeadingH1(quickstart))
	body.WriteString("\n{{< topic-index >}}\n")
	return body.String()
}

// dropLeadingH1 removes the Quick start title line the landing does not use.
// Only a leading heading is dropped: a later h1 in the body is an authoring
// mistake the other page checks already report, not something to hide here.
func dropLeadingH1(markdown string) string {
	trimmed := strings.TrimLeft(markdown, "\r\n")
	if !strings.HasPrefix(strings.TrimSpace(trimmed), "# ") {
		return trimmed
	}
	if _, rest, found := strings.Cut(trimmed, "\n"); found {
		return strings.TrimLeft(rest, "\r\n")
	}
	return ""
}

func writeHugoTopics(stage string, topics, roots []navigationSection) error {
	for _, topic := range topics {
		doc := document{
			Source: "docs/navigation.json", Output: topic.Output,
			Title: topic.Title, Kind: "Generated topic index",
		}
		fields := hugoPageFields(doc)
		fields["generatedtopic"] = true
		addHugoNavigationFields(fields, doc, roots)
		if err := writeHugoContent(stage, "topics/"+topic.ID+".md", "", fields); err != nil {
			return err
		}
		if err := writeHugoTopics(stage, topic.Topics, roots); err != nil {
			return err
		}
	}
	return nil
}

func hugoPageFields(doc document) map[string]any {
	return map[string]any{
		"title": doc.Title, "source": doc.Source, "documentkind": doc.Kind, "output": doc.Output,
	}
}

func addHugoNavigationFields(fields map[string]any, current document, navigation []navigationSection) {
	topic, parent := topicFor(current, navigation)
	if topic != nil {
		fields["topic"] = topic.ID
	}
	if parent != nil {
		fields["parenttopic"] = parent.ID
	}
	if contributorOutputs(navigation, false)[current.Output] {
		fields["contributor"] = true
	}
	prev, next := readingNeighbors(current, navigation)
	addHugoNeighbor(fields, "prev", current.Output, prev)
	addHugoNeighbor(fields, "next", current.Output, next)
}

func addHugoNeighbor(fields map[string]any, direction, currentOutput string, neighbor *breadcrumb) {
	if neighbor == nil {
		return
	}
	fields[direction+"title"] = neighbor.Title
	fields[direction+"url"] = path.Clean(path.Join(path.Dir(currentOutput), neighbor.URL))
}

func writeHugoContent(stage, name, body string, fields map[string]any) error {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var content strings.Builder
	content.WriteString("---\n")
	for _, key := range keys {
		encoded, err := json.Marshal(fields[key])
		if err != nil {
			return fmt.Errorf("encode Hugo front matter %s for %s: %w", key, name, err)
		}
		content.WriteString(key + ": " + string(encoded) + "\n")
	}
	content.WriteString("---\n")
	content.WriteString(body)
	return writePage(stage, filepath.Join("content", filepath.FromSlash(name)), []byte(content.String()))
}

func writeHugoData(stage string, navigation []navigationSection) error {
	for name, value := range map[string]any{
		"navigation.json": navigationManifest{Topics: navigation},
	} {
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return fmt.Errorf("encode Hugo data %s: %w", name, err)
		}
		if err := writePage(stage, filepath.Join("data", name), append(data, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func runHugo(stage, out string) error {
	binary := os.Getenv("GOT_HUGO")
	if binary == "" {
		binary = "hugo"
	}
	command := exec.Command(binary,
		"--source", stage,
		"--destination", out,
		"--cleanDestinationDir",
		"--panicOnWarning",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("hugo render failed: %w\n%s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func postProcessHugoSite(out string, bySource map[string]document) error {
	byOutput := make(map[string]document, len(bySource))
	for _, doc := range bySource {
		byOutput[doc.Output] = doc
	}
	return filepath.WalkDir(out, func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(entry.Name()) != ".html" {
			return walkErr
		}
		relative, err := filepath.Rel(out, file)
		if err != nil {
			return err
		}
		output := filepath.ToSlash(relative)
		doc, ok := byOutput[output]
		if !ok {
			doc = generatedHugoDocument(output)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rendered := renderLegacyConsoleBlocks(string(data))
		page, err := rewritePageLinks([]byte(rendered), doc.Source, output, bySource, publishedIn(out))
		if err != nil {
			return fmt.Errorf("post-process Hugo page %s: %w", output, err)
		}
		return os.WriteFile(file, page, 0o644)
	})
}

// publishedIn reports whether a path exists in the finished site, so link
// rewriting can tell an asset the source really points at from a path that is
// already written for the page's own output directory.
func publishedIn(out string) func(string) bool {
	return func(name string) bool {
		_, err := os.Stat(filepath.Join(out, filepath.FromSlash(name)))
		return err == nil
	}
}

func generatedHugoDocument(output string) document {
	doc := document{Source: "docs/navigation.json", Output: output, Title: output}
	if output == "index.html" {
		// The landing's links come from the hero band and the Quick start
		// body, both written relative to docs/; the hero is the same base
		// directory and carries the page's title, so it names the source.
		doc.Source = landingHeroSource
	}
	return doc
}
