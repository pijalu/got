// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"bytes"
	"html"
	"path/filepath"
	"regexp"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// markdownHTML remains a small unit-test seam for legacy console parsing.
// Production pages are rendered by Hugo; legacy console conversion runs on the
// completed HTML so named recordings and interactive fences share one component.
func markdownHTML(source string) (string, error) {
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
	)
	var output bytes.Buffer
	if err := markdown.Convert([]byte(source), &output); err != nil {
		return "", err
	}
	return renderLegacyConsoleBlocks(output.String()), nil
}

var legacyConsoleBlock = regexp.MustCompile(`(?s)<pre><code class="language-console">(.*?)</code></pre>`)

func renderLegacyConsoleBlocks(rendered string) string {
	return legacyConsoleBlock.ReplaceAllStringFunc(rendered, func(block string) string {
		match := legacyConsoleBlock.FindStringSubmatch(block)
		return renderLegacyConsole(html.UnescapeString(match[1]))
	})
}

func relativePath(fromOutput, toOutput string) string {
	rel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(fromOutput)), filepath.FromSlash(toOutput))
	if err != nil {
		return toOutput
	}
	return filepath.ToSlash(rel)
}
