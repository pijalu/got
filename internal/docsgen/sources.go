// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package docsgen builds and validates the complete local GitHub Pages manual.
package docsgen

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type document struct {
	Source string `json:"source"`
	Output string `json:"output"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
}

// Sources returns every project-owned Markdown document plus LICENSE. Only
// generated output, vendored material, Git internals, and agent state are excluded.
func Sources(root string) ([]string, error) {
	set := map[string]bool{"LICENSE": true}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		return inventorySource(root, path, entry, err, set)
	})
	if err != nil {
		return nil, fmt.Errorf("inventory documentation: %w", err)
	}
	sources := make([]string, 0, len(set))
	for source := range set {
		if err := requireRegularSource(root, source); err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	sort.Strings(sources)
	return sources, nil
}

func inventorySource(root, path string, entry fs.DirEntry, walkErr error, set map[string]bool) error {
	if walkErr != nil {
		return walkErr
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	if entry.IsDir() {
		if excludedSourceDirectory(rel) {
			return fs.SkipDir
		}
		return nil
	}
	if strings.HasSuffix(entry.Name(), ".md") {
		set[rel] = true
	}
	return nil
}

func requireRegularSource(root, source string) error {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(source)))
	if err != nil {
		return fmt.Errorf("document %s: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("document %s is not a regular file", source)
	}
	return nil
}

func excludedSourceDirectory(relative string) bool {
	// docs/archive holds retired planning and design records. They are kept in
	// the repository for provenance, not published: the manual describes how the
	// tool behaves, and why, without the work that produced it.
	if relative == "docs/archive" || strings.HasPrefix(relative, "docs/archive/") {
		return true
	}
	if strings.Contains(relative, "/") {
		return false
	}
	switch relative {
	case ".git", ".goa", "research", "bin", "dist", "third_party":
		return true
	default:
		return false
	}
}

func loadDocuments(root string) ([]document, map[string]document, error) {
	sources, err := Sources(root)
	if err != nil {
		return nil, nil, err
	}
	documents := make([]document, 0, len(sources))
	bySource := make(map[string]document, len(sources))
	for _, source := range sources {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(source)))
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", source, err)
		}
		doc := document{
			Source: source,
			Output: documentOutput(source),
			Title:  documentTitle(source, string(data)),
			Kind:   documentKind(source),
		}
		documents = append(documents, doc)
		bySource[source] = doc
	}
	return documents, bySource, nil
}

func documentOutput(source string) string {
	if strings.HasSuffix(source, ".md") {
		return strings.TrimSuffix(source, ".md") + ".html"
	}
	return source + ".html"
}

func documentTitle(source, content string) string {
	if source == "LICENSE" {
		return "GNU General Public License"
	}
	for _, line := range strings.Split(stripFrontMatter(content), "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}

func documentKind(source string) string {
	switch {
	case source == "docs/decisions.md":
		return "This is the architecture decision log: what was decided and why, not a task list."
	case source == "AGENTS.md":
		return "These are contributor operating instructions, not an ordinary user guide."
	case source == "skills/got/SKILL.md":
		return "This is the current operating manual for agents."
	case source == "bugs.md":
		return "This document records project defects and documentation acceptance requirements."
	case source == "LICENSE":
		return "This is the project license."
	default:
		return ""
	}
}

func stripFrontMatter(content string) string {
	if !strings.HasPrefix(content, "---\n") {
		return content
	}
	if end := strings.Index(content[4:], "\n---\n"); end >= 0 {
		return content[4+end+5:]
	}
	return content
}
