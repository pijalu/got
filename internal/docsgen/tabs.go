// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"
)

// Tabs present one task in the two shapes a reader can meet it in: the ordinary
// local command and the form that needs extra infrastructure (an authenticated
// got-relay exit, an outside-the-checkout invocation). The authoring form is one
// HTML comment listing recorded terminal events, so regeneration is deterministic
// and the checked-in pages never drift from the recording:
//
//	<!-- GOT_TABS:publish-route=Direct@publisher-publish | Behind a relay@relay-publish#beacon+sequence+chunks -->
//	[generated markup]
//	<!-- /GOT_TABS -->
//
// A variant names a terminal id, optionally with the same #field+field excerpt
// selector a GOT_TERMINAL marker uses, so a compact panel quotes whole recorded
// lines instead of inventing a summary.
//
// HTML comments cannot contain "--", so labels and tab IDs must not use it.
// Panels embed the recorded terminals verbatim, which keeps command-only
// copy, capture disclosure, and expected-failure styling per variant. The
// generated markup ships every panel visible: without JavaScript all
// variants stay readable, and docs/assets/terminal.js hides the inactive
// panels on load, drives roving tabindex, and handles Arrow/Home/End.

var tabsMarker = regexp.MustCompile(`(?s)<!-- GOT_TABS:([^\n]*?) -->\n.*?<!-- /GOT_TABS -->`)

var tabsOpenMarker = regexp.MustCompile(`<!-- GOT_TABS:[^\n]*? -->`)

type tabVariant struct {
	label      string
	terminalID string
	excerpt    string
	rendered   string
}

func parseTabsSpec(spec string) ([]tabVariant, string, error) {
	equals := strings.Index(spec, "=")
	if equals < 0 {
		return nil, "", fmt.Errorf("tabs spec needs <id>=<variants>: %q", spec)
	}
	id := strings.TrimSpace(spec[:equals])
	if id == "" || strings.ContainsAny(id, "|@ \t") {
		return nil, "", fmt.Errorf("tabs id %q must be a bare token without spaces, |, or @", id)
	}
	if strings.Contains(spec, "--") {
		return nil, "", fmt.Errorf("tabs spec %q contains --, which HTML comments cannot carry", spec)
	}
	var variants []tabVariant
	for _, part := range strings.Split(spec[equals+1:], "|") {
		variant, err := parseTabsVariant(part)
		if err != nil {
			return nil, "", err
		}
		variants = append(variants, variant)
	}
	if len(variants) < 2 {
		return nil, "", fmt.Errorf("tabs %s needs at least two variants", id)
	}
	return variants, id, nil
}

// parseTabsVariant reads one label@terminal-id[#field+field] panel entry.
func parseTabsVariant(part string) (tabVariant, error) {
	at := strings.LastIndex(part, "@")
	if at < 0 {
		return tabVariant{}, fmt.Errorf("tabs variant %q needs the form label@terminal-id", strings.TrimSpace(part))
	}
	label := strings.TrimSpace(part[:at])
	reference := strings.TrimSpace(part[at+1:])
	terminalID, excerpt, _ := strings.Cut(reference, "#")
	if label == "" || terminalID == "" || strings.ContainsAny(label, "@|") {
		return tabVariant{}, fmt.Errorf("tabs variant %q needs a label and a terminal id", strings.TrimSpace(part))
	}
	if strings.Contains(excerpt, "#") || excerpt == "#" {
		return tabVariant{}, fmt.Errorf("tabs variant %q has a malformed excerpt selector", strings.TrimSpace(part))
	}
	return tabVariant{label: label, terminalID: terminalID, excerpt: excerpt}, nil
}

func regenerateTabsDocument(source string, recording TerminalRecording) (string, error) {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	matches := tabsMarker.FindAllStringSubmatchIndex(source, -1)
	openers := len(tabsOpenMarker.FindAllString(source, -1))
	closers := strings.Count(source, "<!-- /GOT_TABS -->")
	if openers != closers || len(matches) != closers {
		return "", fmt.Errorf("unpaired GOT_TABS marker")
	}
	var out strings.Builder
	last := 0
	for _, match := range matches {
		out.WriteString(source[last:match[0]])
		spec := source[match[2]:match[3]]
		rendered, err := renderTabs(spec, recording)
		if err != nil {
			return "", err
		}
		out.WriteString(rendered)
		last = match[1]
	}
	out.WriteString(source[last:])
	return out.String(), nil
}

func renderTabs(spec string, recording TerminalRecording) (string, error) {
	variants, id, err := parseTabsSpec(spec)
	if err != nil {
		return "", err
	}
	for i := range variants {
		reference := variants[i].terminalID
		if variants[i].excerpt != "" {
			reference += "#" + variants[i].excerpt
		}
		rendered, err := renderTerminalReference(recording, reference)
		if err != nil {
			return "", fmt.Errorf("tabs %s: %w", id, err)
		}
		variants[i].rendered = rendered
	}
	var out strings.Builder
	out.WriteString(`<!-- GOT_TABS:` + spec + " -->\n")
	out.WriteString(`<div class="tabs" data-tabs="` + template.HTMLEscapeString(id) + `">`)
	out.WriteString(`<div class="tablist" role="tablist" aria-label="` + template.HTMLEscapeString(id) + `">`)
	for i, variant := range variants {
		slot := fmt.Sprint(i + 1)
		selected := "false"
		tabindex := "-1"
		if i == 0 {
			selected = "true"
			tabindex = "0"
		}
		out.WriteString(`<button type="button" class="tab" id="` + id + `-tab-` + slot + `" role="tab" aria-selected="` + selected + `" aria-controls="` + id + `-panel-` + slot + `" tabindex="` + tabindex + `">` + template.HTMLEscapeString(variant.label) + `</button>`)
	}
	out.WriteString(`</div>`)
	for i, variant := range variants {
		slot := fmt.Sprint(i + 1)
		out.WriteString(`<div class="tabpanel" id="` + id + `-panel-` + slot + `" role="tabpanel" aria-labelledby="` + id + `-tab-` + slot + `" data-tab-label="` + template.HTMLEscapeString(variant.label) + `">`)
		out.WriteString(variant.rendered)
		out.WriteString(`</div>`)
	}
	out.WriteString(`</div>` + "\n")
	out.WriteString(`<!-- /GOT_TABS -->`)
	return out.String(), nil
}
