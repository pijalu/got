// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

const projectGitHubPrefix = "/pijalu/got/"

func rewritePageLinks(page []byte, source, output string, documents map[string]document, exists func(string) bool) ([]byte, error) {
	root, err := html.Parse(strings.NewReader(string(page)))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", output, err)
	}
	err = walkHTMLNodes(root, func(node *html.Node) error {
		return rewriteElementLinks(node, source, output, documents, exists)
	})
	if err != nil {
		return nil, err
	}
	var rendered strings.Builder
	if err := html.Render(&rendered, root); err != nil {
		return nil, fmt.Errorf("render %s: %w", output, err)
	}
	return []byte(rendered.String()), nil
}

func walkHTMLNodes(root *html.Node, visit func(*html.Node) error) error {
	if err := visit(root); err != nil {
		return err
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if err := walkHTMLNodes(child, visit); err != nil {
			return err
		}
	}
	return nil
}

func rewriteElementLinks(node *html.Node, source, output string, documents map[string]document, exists func(string) bool) error {
	if node.Type != html.ElementNode {
		return nil
	}
	for i := range node.Attr {
		if err := rewriteAttribute(&node.Attr[i], source, output, documents, exists); err != nil {
			return err
		}
	}
	return nil
}

func rewriteAttribute(attr *html.Attribute, source, output string, documents map[string]document, exists func(string) bool) error {
	if attr.Key != "href" && attr.Key != "src" {
		return nil
	}
	value, err := rewriteLink(attr.Val, source, output, documents, exists)
	if err != nil {
		return err
	}
	attr.Val = value
	return nil
}

func rewriteLink(raw, source, output string, documents map[string]document, exists func(string) bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("link %q in %s: %w", raw, source, err)
	}
	if gitHubPath, ok := gitHubDocumentPath(u); ok {
		doc, exists := documents[gitHubPath]
		if !exists {
			return "", fmt.Errorf("GitHub document link %q in %s has no local source", raw, source)
		}
		return localDocumentURL(output, doc.Output, u), nil
	}
	if u.IsAbs() || u.Host != "" || u.Path == "" {
		return raw, nil
	}
	if target, ok := hugoLocalTarget(u.Path); ok {
		return localDocumentURL(output, target, u), nil
	}
	if strings.HasPrefix(u.Path, "/") {
		return raw, nil
	}
	candidate := path.Clean(path.Join(path.Dir(source), u.Path))
	if doc, ok := documents[candidate]; ok {
		return localDocumentURL(output, doc.Output, u), nil
	}
	// A local file that is not a page — an asset, a license text — is
	// re-expressed only when it exists where the source's directory says it is.
	// The landing renders the Quick start from docs/, so its
	// "../assets/quickstart-assembly.png" has to become an asset at the site
	// root, while the hero band's "assets/raven.svg" is already written for that
	// root and names nothing under docs/.
	if exists != nil && exists(candidate) {
		return localDocumentURL(output, candidate, u), nil
	}
	return raw, nil
}

func localDocumentURL(fromOutput, toOutput string, original *url.URL) string {
	rel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(fromOutput)), filepath.FromSlash(toOutput))
	if err != nil {
		return original.String()
	}
	local := &url.URL{Path: filepath.ToSlash(rel), RawQuery: original.RawQuery, Fragment: original.Fragment}
	return local.String()
}

// hugoLocalTarget converts Hugo's root-relative Pages URLs back to portable
// paths before the final artifact is validated. This keeps the same site
// usable from a local directory and from https://pijalu.github.io/got/.
func hugoLocalTarget(rawPath string) (string, bool) {
	// relURL may emit /got/x, ./got/x, or ../got/x depending on the
	// current page depth and Hugo version. Strip only traversal preceding the
	// configured Pages base, then calculate traversal afresh below.
	normalized := strings.TrimPrefix(rawPath, "/")
	for strings.HasPrefix(normalized, "./") || strings.HasPrefix(normalized, "../") {
		if strings.HasPrefix(normalized, "./") {
			normalized = strings.TrimPrefix(normalized, "./")
		} else {
			normalized = strings.TrimPrefix(normalized, "../")
		}
	}
	const prefix = "got/"
	if normalized == "got" || normalized == prefix {
		return "index.html", true
	}
	if strings.HasPrefix(normalized, prefix) {
		return strings.TrimPrefix(normalized, prefix), true
	}
	return "", false
}

func gitHubDocumentPath(u *url.URL) (string, bool) {
	if u == nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return "", false
	}
	for _, operation := range []string{"blob/", "raw/"} {
		prefix := projectGitHubPrefix + operation
		if !strings.HasPrefix(u.Path, prefix) {
			continue
		}
		remainder := strings.TrimPrefix(u.Path, prefix)
		parts := strings.SplitN(remainder, "/", 2)
		if len(parts) == 2 && looksLikeDocument(parts[1]) {
			return parts[1], true
		}
	}
	return "", false
}

func looksLikeDocument(source string) bool {
	if strings.HasPrefix(source, "docs/") || source == "LICENSE" || source == "AGENTS.md" {
		return true
	}
	for _, suffix := range []string{".md", ".markdown", ".txt", ".adoc", ".rst"} {
		if strings.HasSuffix(strings.ToLower(source), suffix) {
			return true
		}
	}
	return false
}
