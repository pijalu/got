// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"html/template"
	"strings"
)

type breadcrumb struct {
	Title   string
	URL     string
	Current bool
}

func navigationFor(current document, sections []navigationSection) []navigationSection {
	out := make([]navigationSection, len(sections))
	for i, section := range sections {
		out[i] = section
		out[i].URL = relativePath(current.Output, section.Output)
		match, _ := topicFor(current, []navigationSection{section})
		out[i].Current = match != nil
	}
	return out
}

func topicFor(current document, sections []navigationSection) (*navigationSection, *navigationSection) {
	for i := range sections {
		topic := &sections[i]
		if topicMatches(*topic, current) {
			return topic, nil
		}
		for j := range topic.Topics {
			child := &topic.Topics[j]
			if topicMatches(*child, current) {
				return child, topic
			}
		}
	}
	if current.Output == "documents.html" {
		for i := range sections {
			if sections[i].ID == "reference" {
				return &sections[i], nil
			}
		}
	}
	return nil, nil
}

func topicMatches(topic navigationSection, current document) bool {
	if current.Output == topic.Output {
		return true
	}
	for _, item := range topic.Items {
		if !item.Secondary && item.Output == current.Output {
			return true
		}
	}
	return false
}

func topicNavigation(current document, topic *navigationSection) *navigationSection {
	if topic == nil {
		return nil
	}
	copy := *topic
	copy.Items = nil
	for _, item := range topic.Items {
		if item.Secondary {
			// Ownership lists only canonical items; cross-links render
			// through the related list instead.
			continue
		}
		item.URL = navigationURL(current.Output, item)
		item.Current = item.Output == current.Output
		copy.Items = append(copy.Items, item)
	}
	return &copy
}

func breadcrumbsFor(current document, sections []navigationSection) []breadcrumb {
	crumbs := []breadcrumb{{Title: "Home", URL: relativePath(current.Output, "index.html")}}
	topic, parent := topicFor(current, sections)
	if parent != nil {
		crumbs = append(crumbs, breadcrumb{Title: parent.Title, URL: relativePath(current.Output, parent.Output)})
	}
	if topic != nil {
		crumbs = append(crumbs, breadcrumb{
			Title: topic.Title, URL: relativePath(current.Output, topic.Output), Current: current.Output == topic.Output,
		})
	}
	if topic == nil || current.Output != topic.Output {
		crumbs = append(crumbs, breadcrumb{Title: current.Title, Current: true})
	}
	return crumbs
}

func writeTopics(out string, documents map[string]document, sections []navigationSection) error {
	return writeTopicPages(out, documents, sections, sections)
}

func writeTopicPages(out string, documents map[string]document, topics, roots []navigationSection) error {
	for _, topic := range topics {
		current := document{
			Source: "docs/navigation.json", Output: topic.Output,
			Title: topic.Title, Kind: "Generated topic index",
		}
		page, err := renderPage(current, documents, roots, renderTopicContent(current, topic))
		if err != nil {
			return err
		}
		if err := writePage(out, topic.Output, page); err != nil {
			return err
		}
		if err := writeTopicPages(out, documents, topic.Topics, roots); err != nil {
			return err
		}
	}
	return nil
}

// renderLandingNavigation renders the full topic tree for the landing page.
// On narrow screens the list becomes an accessible disclosure: the toggle is
// a real button (keyboard operable) carrying aria-expanded/aria-controls, and
// the default markup keeps the list visible so a no-JavaScript visit still
// gets the whole tree.
func renderLandingNavigation(sections []navigationSection) string {
	var out strings.Builder
	out.WriteString(`<section class="topic-index"><div class="wrap">`)
	out.WriteString(`<h2>Browse by topic</h2>`)
	out.WriteString(`<button class="topics-toggle" type="button" aria-expanded="true" aria-controls="landing-topics-list">Toggle topic list</button>`)
	out.WriteString(`</div></section>` + "\n")
	out.WriteString(`<div class="landing-topics" id="landing-topics-list">` + "\n")
	for _, section := range sections {
		out.WriteString(`<section class="topic" data-topic="` + template.HTMLEscapeString(section.ID) + `"><div class="wrap">`)
		out.WriteString(`<p class="topic-audience">` + template.HTMLEscapeString(section.Audience) + `</p>`)
		out.WriteString(`<h2><a href="` + template.HTMLEscapeString(section.Output) + `">` + template.HTMLEscapeString(section.Title) + `</a></h2>`)
		out.WriteString(`<p>` + template.HTMLEscapeString(section.Description) + `</p>`)
		renderLandingItems(&out, primaryItems(section.Items))
		renderSecondaryItems(&out, secondaryItems(section.Items))
		renderChildTopicLinks(&out, section.Topics)
		out.WriteString(`</div></section>` + "\n")
	}
	out.WriteString(`</div>` + "\n")
	return out.String()
}

func primaryItems(items []navigationItem) []navigationItem {
	out := make([]navigationItem, 0, len(items))
	for _, item := range items {
		if !item.Secondary {
			out = append(out, item)
		}
	}
	return out
}

func secondaryItems(items []navigationItem) []navigationItem {
	out := make([]navigationItem, 0, len(items))
	for _, item := range items {
		if item.Secondary {
			out = append(out, item)
		}
	}
	return out
}

func renderLandingItems(out *strings.Builder, items []navigationItem) {
	out.WriteString(`<ul class="topic-links">`)
	for _, item := range items {
		out.WriteString(`<li><a href="` + template.HTMLEscapeString(navigationURL("index.html", item)) + `">` + template.HTMLEscapeString(item.Label) + `</a></li>`)
	}
	out.WriteString(`</ul>`)
}

// renderSecondaryItems lists cross-links into a topic the document is not
// owned by; the canonical owner still drives breadcrumbs and current state.
func renderSecondaryItems(out *strings.Builder, items []navigationItem) {
	if len(items) == 0 {
		return
	}
	out.WriteString(`<p class="topic-related">Related elsewhere:</p>`)
	out.WriteString(`<ul class="topic-links topic-secondary">`)
	for _, item := range items {
		out.WriteString(`<li><a href="` + template.HTMLEscapeString(navigationURL("index.html", item)) + `">` + template.HTMLEscapeString(item.Label) + `</a> — ` + template.HTMLEscapeString(item.Description) + `</li>`)
	}
	out.WriteString(`</ul>`)
}

func renderChildTopicLinks(out *strings.Builder, topics []navigationSection) {
	if len(topics) == 0 {
		return
	}
	out.WriteString(`<ul class="topic-links topic-children">`)
	for _, topic := range topics {
		class := ""
		if topic.Contributor {
			class = ` class="contributor"`
		}
		out.WriteString(`<li` + class + `><a href="` + template.HTMLEscapeString(topic.Output) + `">` + template.HTMLEscapeString(topic.Title) + `</a> — ` + template.HTMLEscapeString(topic.Description) + `</li>`)
	}
	out.WriteString(`</ul>`)
}

func renderTopicContent(current document, topic navigationSection) template.HTML {
	var out strings.Builder
	out.WriteString(`<p class="topic-audience">` + template.HTMLEscapeString(topic.Audience) + `</p>`)
	out.WriteString(`<h1>` + template.HTMLEscapeString(topic.Title) + `</h1>`)
	out.WriteString(`<p class="lead">` + template.HTMLEscapeString(topic.Description) + `</p>`)
	out.WriteString(`<ul class="topic-detail-list">`)
	for _, item := range primaryItems(topic.Items) {
		out.WriteString(`<li><a href="` + template.HTMLEscapeString(navigationURL(current.Output, item)) + `">` + template.HTMLEscapeString(item.Label) + `</a>`)
		if item.Description != "" {
			out.WriteString(`<p>` + template.HTMLEscapeString(item.Description) + `</p>`)
		}
		out.WriteString(`</li>`)
	}
	out.WriteString(`</ul>`)
	if related := secondaryItems(topic.Items); len(related) > 0 {
		out.WriteString(`<h2>Related elsewhere</h2>`)
		out.WriteString(`<ul class="topic-detail-list topic-secondary">`)
		for _, item := range related {
			out.WriteString(`<li><a href="` + template.HTMLEscapeString(navigationURL(current.Output, item)) + `">` + template.HTMLEscapeString(item.Label) + `</a>`)
			if item.Description != "" {
				out.WriteString(`<p>` + template.HTMLEscapeString(item.Description) + `</p>`)
			}
			out.WriteString(`</li>`)
		}
		out.WriteString(`</ul>`)
	}
	renderTopicChildren(&out, current, topic.Topics)
	if topic.ID == "reference" {
		out.WriteString(`<p><a href="` + relativePath(current.Output, "documents.html") + `">Open the complete secondary source catalogue</a>.</p>`)
	}
	return template.HTML(out.String())
}

func renderTopicChildren(out *strings.Builder, current document, topics []navigationSection) {
	for _, child := range topics {
		out.WriteString(`<section class="subtopic" data-topic="` + template.HTMLEscapeString(child.ID) + `">`)
		out.WriteString(`<p class="topic-audience">` + template.HTMLEscapeString(child.Audience) + `</p>`)
		out.WriteString(`<h2><a href="` + relativePath(current.Output, child.Output) + `">` + template.HTMLEscapeString(child.Title) + `</a></h2>`)
		out.WriteString(`<p>` + template.HTMLEscapeString(child.Description) + `</p></section>`)
	}
}

// readingNeighbors returns the previous and next stops for the reading-order
// navigation, strictly confined to the declared topic order: a document moves
// between the primary items of its owning topic (the topic page itself marks
// the start of the sequence), and a topic page moves between its declared
// sibling topics. No stop ever crosses into another topic.
func readingNeighbors(current document, sections []navigationSection) (*breadcrumb, *breadcrumb) {
	topic, parent := topicFor(current, sections)
	if topic == nil {
		return nil, nil
	}
	if current.Output == topic.Output {
		return topicPageNeighbors(current, topic, parent, sections)
	}
	return itemPageNeighbors(current, topic)
}

func neighborFor(current document, b breadcrumb) *breadcrumb {
	b.URL = relativePath(current.Output, b.URL)
	return &b
}

// topicPageNeighbors navigates a topic page's siblings: the neighbouring topic
// pages in the same section (or, for a child topic, in its parent section).
func topicPageNeighbors(current document, topic, parent *navigationSection, sections []navigationSection) (*breadcrumb, *breadcrumb) {
	list := sections
	if parent != nil {
		list = parent.Topics
	}
	var prev, next *breadcrumb
	selfIndex := sectionIndexByID(list, topic.ID)
	if selfIndex > 0 {
		prev = neighborFor(current, breadcrumb{Title: list[selfIndex-1].Title, URL: list[selfIndex-1].Output})
	}
	if selfIndex >= 0 && selfIndex+1 < len(list) {
		next = neighborFor(current, breadcrumb{Title: list[selfIndex+1].Title, URL: list[selfIndex+1].Output})
	}
	return prev, next
}

// itemPageNeighbors navigates a topic's declared reading order: the topic page
// itself followed by its primary items.
func itemPageNeighbors(current document, topic *navigationSection) (*breadcrumb, *breadcrumb) {
	stops := []breadcrumb{{Title: topic.Title, URL: topic.Output}}
	for _, item := range primaryItems(topic.Items) {
		stops = append(stops, breadcrumb{Title: item.Label, URL: item.Output})
	}
	var prev, next *breadcrumb
	index := breadcrumbIndexByURL(stops, current.Output)
	if index < 0 {
		return nil, nil
	}
	if index > 0 {
		prev = neighborFor(current, stops[index-1])
	}
	if index+1 < len(stops) {
		next = neighborFor(current, stops[index+1])
	}
	return prev, next
}

func sectionIndexByID(list []navigationSection, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

func breadcrumbIndexByURL(stops []breadcrumb, output string) int {
	for i, stop := range stops {
		if stop.URL == output {
			return i
		}
	}
	return -1
}
