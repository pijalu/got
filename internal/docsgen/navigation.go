// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

type navigationManifest struct {
	Topics []navigationSection `json:"topics"`
}

type navigationSection struct {
	ID          string              `json:"id"`
	Title       string              `json:"title"`
	Audience    string              `json:"audience"`
	Description string              `json:"description"`
	Contributor bool                `json:"contributor"`
	Items       []navigationItem    `json:"items"`
	Topics      []navigationSection `json:"topics,omitempty"`
	Output      string              `json:"output"`
}

type navigationItem struct {
	Label       string `json:"label"`
	Source      string `json:"source"`
	Fragment    string `json:"fragment"`
	Description string `json:"description"`
	// Secondary marks a cross-link: the document keeps its canonical owner
	// elsewhere, and this listing never changes that ownership.
	Secondary bool `json:"secondary,omitempty"`
	// Contributor marks an item that belongs to a contributor topic or links to
	// a contributor-owned page, so ordinary routes never render a link to it.
	Contributor bool   `json:"contributor"`
	Output      string `json:"output"`
}

func loadNavigation(root string, bySource map[string]document) ([]navigationSection, error) {
	data, err := os.ReadFile(filepath.Join(root, "docs", "navigation.json"))
	if err != nil {
		return nil, fmt.Errorf("read topic navigation: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var manifest navigationManifest
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("parse topic navigation: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("parse topic navigation: multiple JSON values")
	}
	if len(manifest.Topics) == 0 {
		return nil, fmt.Errorf("topic navigation has no topics")
	}
	seenTopics := make(map[string]bool)
	classified := make(map[string]string)
	if err := prepareNavigation(manifest.Topics, bySource, seenTopics, classified); err != nil {
		return nil, err
	}
	if err := requireCompleteNavigation(bySource, classified); err != nil {
		return nil, err
	}
	markContributorSections(manifest.Topics, false)
	return manifest.Topics, nil
}

// markContributorSections propagates `contributor` inheritance down nested
// topics and marks items that live in a contributor topic or point at a
// contributor-owned output. Contributor hub pages and their listed items form
// the contributor route set.
func markContributorSections(topics []navigationSection, inherited bool) {
	contribOutputs := contributorOutputs(topics, inherited)
	applyContributorFlags(topics, inherited, contribOutputs)
}

func contributorOutputs(topics []navigationSection, inherited bool) map[string]bool {
	out := make(map[string]bool)
	collectContributorOutputs(topics, inherited, out)
	return out
}

func collectContributorOutputs(topics []navigationSection, inherited bool, out map[string]bool) {
	for _, section := range topics {
		isContrib := inherited || section.Contributor
		if isContrib {
			out[section.Output] = true
			for _, item := range section.Items {
				out[item.Output] = true
			}
		}
		collectContributorOutputs(section.Topics, isContrib, out)
	}
}

func applyContributorFlags(topics []navigationSection, inherited bool, contribOutputs map[string]bool) {
	for i := range topics {
		section := &topics[i]
		isContrib := inherited || section.Contributor
		section.Contributor = isContrib
		for j := range section.Items {
			item := &section.Items[j]
			item.Contributor = isContrib || contribOutputs[item.Output]
		}
		applyContributorFlags(section.Topics, isContrib, contribOutputs)
	}
}

// prepareNavigation validates the manifest and records each document's
// canonical owner. classified maps source → owning topic ID; extra listings
// inside the owning topic are allowed (same document, different fragments),
// while any listing in a second topic must be marked secondary.
func prepareNavigation(topics []navigationSection, documents map[string]document, seen map[string]bool, classified map[string]string) error {
	for i := range topics {
		topic := &topics[i]
		if !validTopicID(topic.ID) {
			return fmt.Errorf("topic navigation has invalid topic ID %q", topic.ID)
		}
		if seen[topic.ID] {
			return fmt.Errorf("topic navigation has duplicate topic ID %q", topic.ID)
		}
		seen[topic.ID] = true
		if topic.Title == "" {
			return fmt.Errorf("topic %s has an empty title", topic.ID)
		}
		topic.Output = "topics/" + topic.ID + ".html"
		if err := prepareNavigationItems(topic.Items, topic.ID, documents, classified); err != nil {
			return fmt.Errorf("topic %s: %w", topic.ID, err)
		}
		if err := prepareNavigation(topic.Topics, documents, seen, classified); err != nil {
			return err
		}
	}
	return nil
}

func prepareNavigationItems(items []navigationItem, owner string, documents map[string]document, classified map[string]string) error {
	for i := range items {
		item := &items[i]
		doc, ok := documents[item.Source]
		if item.Label == "" || !ok {
			return fmt.Errorf("unknown document %q", item.Source)
		}
		item.Output = doc.Output
		if item.Secondary {
			// Cross-link: the document keeps its canonical owner elsewhere.
			continue
		}
		if current, claimed := classified[item.Source]; claimed {
			if current != owner {
				return fmt.Errorf("duplicate owner for %q: already owned by topic %s; mark the other listing secondary", item.Source, current)
			}
			continue
		}
		classified[item.Source] = owner
	}
	return nil
}

func validTopicID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func requireCompleteNavigation(documents map[string]document, classified map[string]string) error {
	var missing []string
	for source := range documents {
		if _, owned := classified[source]; !owned {
			missing = append(missing, source)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("topic navigation has no classified route for %v", missing)
}
