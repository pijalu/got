// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"bytes"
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
	if err := writeHugoCatalogue(stage, navigation); err != nil {
		return err
	}
	return writeHugoData(stage, documents, navigation)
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

func writeHugoLanding(root, stage string) error {
	fragment, err := os.ReadFile(filepath.Join(root, "docs", "index.html"))
	if err != nil {
		return fmt.Errorf("read landing page: %w", err)
	}
	marker := []byte("<!-- GOT_TOPIC_NAVIGATION -->")
	if bytes.Count(fragment, marker) != 1 {
		return fmt.Errorf("landing page must contain exactly one GOT_TOPIC_NAVIGATION marker")
	}
	body := bytes.Replace(fragment, marker, []byte("{{< topic-index >}}"), 1)
	doc := document{
		Source: "docs/index.html", Output: "index.html", Title: "got — Git Over Torrent",
		Kind: "Project landing page",
	}
	fields := hugoPageFields(doc)
	fields["description"] = "Publish public Git repositories as signed snapshots and distribute them through a peer-to-peer swarm."
	return writeHugoContent(stage, "_index.md", string(body), fields)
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

func writeHugoCatalogue(stage string, navigation []navigationSection) error {
	doc := document{
		Source: "documents.html", Output: "documents.html",
		Title: "All project documents", Kind: "Generated local catalogue",
	}
	fields := hugoPageFields(doc)
	fields["catalogue"] = true
	addHugoNavigationFields(fields, doc, navigation)
	return writeHugoContent(stage, "documents.md", "", fields)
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

func writeHugoData(stage string, documents []document, navigation []navigationSection) error {
	for name, value := range map[string]any{
		"documents.json":  documents,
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
		page, err := rewritePageLinks([]byte(rendered), doc.Source, output, bySource)
		if err != nil {
			return fmt.Errorf("post-process Hugo page %s: %w", output, err)
		}
		return os.WriteFile(file, page, 0o644)
	})
}

func generatedHugoDocument(output string) document {
	doc := document{Source: "docs/navigation.json", Output: output, Title: output}
	switch {
	case output == "index.html":
		doc.Source = "docs/index.html"
	case output == "documents.html":
		doc.Source = "documents.html"
	}
	return doc
}
