// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var interactiveCommandLine = regexp.MustCompile(`^(?:(?:GOBIN|GOMODCACHE|GOWORK|GOT_[A-Z_]+)=\S+\s+)*(?:got|git|go|make|gh|docker|curl|mkdir|cd|printf|export|command|sh)\s`)

// validateTerminalCodeBlock keeps interactive sessions in the shared terminal
// component without pretending that scripts, output, or command synopses are
// terminal sessions. Shell scripts carry a shebang; synopses use a text fence.
func validateTerminalCodeBlock(pre *html.Node) error {
	if hasHTMLClass(pre, "terminal-screen") {
		return nil
	}
	code := firstHTMLElement(pre, "code")
	if code == nil {
		return nil
	}
	language := htmlClassWithPrefix(code, "language-")
	text := nodeText(code)
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "$ ") {
			return fmt.Errorf("interactive command %q is outside a terminal component", strings.TrimSpace(line))
		}
	}
	if !shellFenceLanguage(language) || strings.Contains(text, "#!") {
		return nil
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if interactiveCommandLine.MatchString(line) {
			return fmt.Errorf("shell command %q must use a console fence and the terminal component", line)
		}
	}
	return nil
}

func shellFenceLanguage(language string) bool {
	switch language {
	case "sh", "bash", "shell", "zsh":
		return true
	default:
		return false
	}
}

func firstHTMLElement(node *html.Node, name string) *html.Node {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == name {
			return child
		}
	}
	return nil
}

func findHTMLElement(node *html.Node, name string) *html.Node {
	if node.Type == html.ElementNode && node.Data == name {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findHTMLElement(child, name); found != nil {
			return found
		}
	}
	return nil
}

func hasHTMLClass(node *html.Node, class string) bool {
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			for _, value := range strings.Fields(attr.Val) {
				if value == class {
					return true
				}
			}
		}
	}
	return false
}

func htmlClassWithPrefix(node *html.Node, prefix string) string {
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			for _, value := range strings.Fields(attr.Val) {
				if strings.HasPrefix(value, prefix) {
					return strings.TrimPrefix(value, prefix)
				}
			}
		}
	}
	return ""
}

func nodeText(node *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			text.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return text.String()
}
