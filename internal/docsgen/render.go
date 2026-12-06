// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

type pageData struct {
	DocumentTitle string
	Description   string
	Source        string
	Kind          string
	HomeURL       string
	IndexURL      string
	StyleURL      string
	ScriptURL     string
	IconURL       string
	Navigation    []navigationSection
	Topic         *navigationSection
	Breadcrumbs   []breadcrumb
	QuickstartURL string
	ReferenceURL  string
	Content       template.HTML
	Prev          *breadcrumb
	Next          *breadcrumb
	Landing       bool
	Social        *socialMeta
	FooterContent template.HTML
}

// socialMeta carries the landing page's social preview metadata through the
// same head builder every other page uses.
type socialMeta struct {
	Title       string
	Description string
	Image       string
	ImageType   string
	ImageAlt    string
	TwitterCard string
}

var pageTemplate = template.Must(template.New("document").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.DocumentTitle}}</title>
{{if .Description}}<meta name="description" content="{{.Description}}">
{{end}}{{if .Social}}<meta property="og:title" content="{{.Social.Title}}">
<meta property="og:description" content="{{.Social.Description}}">
<meta property="og:image" content="{{.Social.Image}}">
<meta property="og:image:type" content="{{.Social.ImageType}}">
<meta property="og:image:alt" content="{{.Social.ImageAlt}}">
<meta name="twitter:card" content="{{.Social.TwitterCard}}">
{{end}}<meta name="color-scheme" content="dark light">
<link rel="icon" type="image/svg+xml" href="{{.IconURL}}">
<link rel="stylesheet" href="{{.StyleURL}}">
<script defer src="{{.ScriptURL}}"></script>
</head>
<body>
<header class="site"><div class="wrap"><a class="brand" href="{{.HomeURL}}"><img class="brand-mark" src="{{.IconURL}}" alt="" width="32" height="28">got<span>_</span></a>
<nav class="site" aria-label="Documentation"><a href="{{.HomeURL}}">Home</a><a href="{{.QuickstartURL}}">Quick start</a><a href="{{.ReferenceURL}}">Reference</a><a href="{{.IndexURL}}">Source catalogue</a></nav></div></header>
{{if .Landing}}<main>{{.Content}}</main>{{else}}<div class="document-layout">
<nav class="document-index" aria-label="Documentation topics">
{{range .Navigation}}<div class="nav-topic" data-topic="{{.ID}}"><h2><a href="{{.URL}}"{{if .Current}} aria-current="location"{{end}}>{{.Title}}</a></h2><p>{{.Audience}}</p></div>{{end}}
{{with .Topic}}<div class="nav-topic nav-current-topic" data-topic="{{.ID}}"><h2>In this topic</h2>
<ul>{{range .Items}}<li><a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a></li>{{end}}</ul></div>{{end}}
<p class="source-catalogue"><a href="{{.IndexURL}}">Complete source catalogue</a></p></nav>
<main class="document-main">
<nav class="breadcrumbs" aria-label="Breadcrumb"><ol>{{range .Breadcrumbs}}<li>{{if .Current}}<span aria-current="page">{{.Title}}</span>{{else}}<a href="{{.URL}}">{{.Title}}</a>{{end}}</li>{{end}}</ol></nav>
<p class="document-provenance">{{.Kind}}<br>Source: <code>{{.Source}}</code></p>
<article class="document-content">{{.Content}}</article>
{{if or .Prev .Next}}<nav class="pagination" aria-label="Reading order">{{if .Prev}}<a rel="prev" href="{{.Prev.URL}}">← {{.Prev.Title}}</a>{{end}}{{if .Next}}<a rel="next" href="{{.Next.URL}}">{{.Next.Title}} →</a>{{end}}</nav>{{end}}
</main>
</div>{{end}}
<footer class="site"><div class="wrap"><p>Rendered locally from the canonical project source. <a href="{{.IndexURL}}">Complete document index</a>.</p>{{if .FooterContent}}{{.FooterContent}}{{end}}</div></footer>
</body>
</html>`))

func renderDocument(root string, doc document, bySource map[string]document, navigation []navigationSection) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(doc.Source)))
	if err != nil {
		return nil, err
	}
	var content string
	if doc.Source == "LICENSE" {
		content = `<pre class="license-text">` + html.EscapeString(string(data)) + `</pre>`
	} else {
		content, err = markdownHTML(stripFrontMatter(string(data)))
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", doc.Source, err)
		}
	}
	page, err := renderPage(doc, bySource, navigation, template.HTML(content))
	if err != nil {
		return nil, err
	}
	return rewritePageLinks(page, doc.Source, doc.Output, bySource)
}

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

func renderPage(current document, bySource map[string]document, navigation []navigationSection, content template.HTML) ([]byte, error) {
	topic, _ := topicFor(current, navigation)
	data := pageData{
		DocumentTitle: current.Title + " — got documentation", Source: current.Source, Kind: current.Kind,
		HomeURL:       relativePath(current.Output, "index.html"),
		IndexURL:      relativePath(current.Output, "documents.html"),
		StyleURL:      relativePath(current.Output, "assets/site.css"),
		ScriptURL:     relativePath(current.Output, "assets/terminal.js"),
		IconURL:       relativePath(current.Output, "assets/raven.svg"),
		QuickstartURL: relativePath(current.Output, bySource["docs/quickstart.md"].Output),
		ReferenceURL:  relativePath(current.Output, bySource["docs/reference.md"].Output),
		Navigation:    navigationFor(current, navigation), Topic: topicNavigation(current, topic),
		Breadcrumbs: breadcrumbsFor(current, navigation), Content: content,
	}
	data.Prev, data.Next = readingNeighbors(current, navigation)
	var output bytes.Buffer
	if err := pageTemplate.Execute(&output, data); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func renderCatalogue(documents []document) (document, template.HTML) {
	var content strings.Builder
	content.WriteString("<h1>Complete project document index</h1>\n")
	content.WriteString("<p>Every canonical project document is rendered locally. Planning and research entries carry their provenance labels.</p>\n<dl>\n")
	for _, doc := range documents {
		content.WriteString(`<dt><a href="` + template.HTMLEscapeString(doc.Output) + `"><code>` + template.HTMLEscapeString(doc.Source) + `</code></a></dt>`)
		content.WriteString(`<dd><strong>` + template.HTMLEscapeString(doc.Title) + `</strong> — ` + template.HTMLEscapeString(doc.Kind) + `</dd>` + "\n")
	}
	content.WriteString("</dl>\n")
	return document{Source: "documents.html", Output: "documents.html", Title: "All project documents", Kind: "Generated local catalogue"}, template.HTML(content.String())
}

// renderLanding renders the landing content fragment through the shared page
// shell, so the landing page gets the exact header, brand, metadata helpers,
// stylesheet, and footer as every document page.
func renderLanding(landing document, bySource map[string]document, content template.HTML) ([]byte, error) {
	data := pageData{
		Landing:       true,
		DocumentTitle: "got — Git Over Torrent",
		Description:   "Publish public Git repositories as signed snapshots and distribute them through a peer-to-peer swarm.",
		HomeURL:       relativePath(landing.Output, "index.html"),
		IndexURL:      relativePath(landing.Output, "documents.html"),
		StyleURL:      relativePath(landing.Output, "assets/site.css"),
		ScriptURL:     relativePath(landing.Output, "assets/terminal.js"),
		IconURL:       relativePath(landing.Output, "assets/raven.svg"),
		QuickstartURL: relativePath(landing.Output, bySource["docs/quickstart.md"].Output),
		ReferenceURL:  relativePath(landing.Output, bySource["docs/reference.md"].Output),
		Content:       content,
		Social: &socialMeta{
			Title:       "got — Git Over Torrent",
			Description: "Signed public Git snapshots, distributed peer to peer.",
			Image:       "https://pijalu.github.io/got/assets/raven.svg",
			ImageType:   "image/svg+xml",
			ImageAlt:    "got raven messenger logo",
			TwitterCard: "summary",
		},
		FooterContent: template.HTML("<p><strong>got</strong> — Git Over Torrent. Public snapshots; no account, forge, or central server.</p>\n<p><a href=\"../README.md#install\">Install</a> · <a href=\"concepts.md#security-model\">Security model</a> ·\n<a href=\"production-readiness.md\">Support boundaries</a> · <a href=\"topics/agents.html\">Contributor &amp; agent reference</a></p>"),
	}
	var output bytes.Buffer
	if err := pageTemplate.Execute(&output, data); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func relativePath(fromOutput, toOutput string) string {
	rel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(fromOutput)), filepath.FromSlash(toOutput))
	if err != nil {
		return toOutput
	}
	return filepath.ToSlash(rel)
}
