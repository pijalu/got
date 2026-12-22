// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

type breadcrumb struct {
	Title   string
	URL     string
	Current bool
}

func topicFor(current document, sections []navigationSection) (*navigationSection, *navigationSection) {
	return findTopicFor(current, sections, nil)
}

func findTopicFor(current document, sections []navigationSection, parent *navigationSection) (*navigationSection, *navigationSection) {
	for i := range sections {
		if topicMatches(sections[i], current) {
			return &sections[i], parent
		}
	}
	for i := range sections {
		if topic, owner := findTopicFor(current, sections[i].Topics, &sections[i]); topic != nil {
			return topic, owner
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

func primaryItems(items []navigationItem) []navigationItem {
	out := make([]navigationItem, 0, len(items))
	for _, item := range items {
		if !item.Secondary {
			out = append(out, item)
		}
	}
	return out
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
	contribOutputs := contributorOutputs(sections, false)
	isContribPage := contribOutputs[current.Output]
	if current.Output == topic.Output {
		return topicPageNeighbors(current, topic, parent, sections, contribOutputs, isContribPage)
	}
	return itemPageNeighbors(current, topic, contribOutputs, isContribPage)
}

func neighborFor(current document, b breadcrumb) *breadcrumb {
	b.URL = relativePath(current.Output, b.URL)
	return &b
}

func topicPageNeighbors(current document, topic, parent *navigationSection, sections []navigationSection, contribOutputs map[string]bool, isContribPage bool) (*breadcrumb, *breadcrumb) {
	list := sections
	if parent != nil {
		list = parent.Topics
	}
	if !isContribPage {
		list = ordinarySections(list, contribOutputs)
	}
	var prev, next *breadcrumb
	selfIndex := sectionIndexByID(list, topic.ID)
	if selfIndex < 0 {
		return nil, nil
	}
	if selfIndex > 0 {
		prev = neighborFor(current, breadcrumb{Title: list[selfIndex-1].Title, URL: list[selfIndex-1].Output})
	}
	if selfIndex+1 < len(list) {
		next = neighborFor(current, breadcrumb{Title: list[selfIndex+1].Title, URL: list[selfIndex+1].Output})
	}
	return prev, next
}

func itemPageNeighbors(current document, topic *navigationSection, contribOutputs map[string]bool, isContribPage bool) (*breadcrumb, *breadcrumb) {
	stops := []breadcrumb{{Title: topic.Title, URL: topic.Output}}
	for _, item := range primaryItems(topic.Items) {
		stops = append(stops, breadcrumb{Title: item.Label, URL: item.Output})
	}
	if !isContribPage {
		stops = ordinaryStops(stops, contribOutputs)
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

func ordinarySections(list []navigationSection, contribOutputs map[string]bool) []navigationSection {
	out := make([]navigationSection, 0, len(list))
	for _, section := range list {
		if !section.Contributor && !contribOutputs[section.Output] {
			out = append(out, section)
		}
	}
	return out
}

func ordinaryStops(stops []breadcrumb, contribOutputs map[string]bool) []breadcrumb {
	out := make([]breadcrumb, 0, len(stops))
	for _, stop := range stops {
		if !contribOutputs[stop.URL] {
			out = append(out, stop)
		}
	}
	return out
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
