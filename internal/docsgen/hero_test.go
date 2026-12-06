// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHeroRavenHasOwnGridColumn pins the hero layout against regressions where
// the floated raven overlapped the title pill (bugs.md item 13): the raven sits
// in its own complete grid column, the title pill is content-sized, the SVG
// keeps its intrinsic aspect ratio without hiding or cropping, and the layout
// collapses to a single column on mobile.
func TestHeroRavenHasOwnGridColumn(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	landing := readGeneratedPage(t, root, "docs/index.html")
	assertHeroGridMarkup(t, landing)
	css, err := os.ReadFile(filepath.Join(root, "docs", "assets", "site.css"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(css)
	assertHeroGridCSS(t, text)
	assertHeroAvoidsFloats(t, text)
	assertHeroGridAreasAreDisjoint(t, landing)
	assertHeroRulesAvoidOverlapPrimitives(t, text)
	assertHeroRulesAreSchemeNeutral(t, text)
	assertSharedShellIntact(t, landing, text)
}

func assertHeroGridMarkup(t *testing.T, landing string) {
	t.Helper()
	for _, want := range []string{
		`<div class="wrap hero-grid">`,
		`<div class="hero-copy">`,
		`<p class="pill">Public · signed · peer-to-peer</p>`,
		`<div class="hero-raven-area">`,
		`class="hero-raven" src="assets/raven.svg"`,
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("hero markup lacks %q", want)
		}
	}
}

func assertHeroGridCSS(t *testing.T, text string) {
	t.Helper()
	for _, want := range []string{
		".hero-grid {",
		"grid-template-columns: minmax(0, 1fr) auto;",
		".hero-copy { min-width: 0; }",
		".hero .pill { width: fit-content; max-width: 100%; }",
		".hero-raven-area { display: grid; place-items: center; }",
		".hero-raven {",
		"height: auto;",
		"object-fit: contain;",
		"grid-template-columns: minmax(0, 1fr); row-gap: 1.25rem;",
		".hero-raven-area { order: -1; }",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("site.css lacks %q", want)
		}
	}
}

func assertHeroAvoidsFloats(t *testing.T, text string) {
	t.Helper()
	// No float may position the hero (floats caused the pill/raven overlap).
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "float") && strings.Contains(line, "hero") {
			t.Errorf("site.css still positions a hero element with a float: %s", strings.TrimSpace(line))
		}
	}
}

func assertHeroGridAreasAreDisjoint(t *testing.T, landing string) {
	t.Helper()
	// Non-intersecting bounding boxes by construction: the pill and the raven
	// image live in sibling grid areas.
	ravenAreaStart := strings.Index(landing, `<div class="hero-raven-area">`)
	copyEnd := ravenAreaStart
	pillStart := strings.Index(landing, `<p class="pill">Public · signed · peer-to-peer</p>`)
	imgStart := strings.Index(landing, `<img class="hero-raven"`)
	copyStart := strings.Index(landing, `<div class="hero-copy">`)
	imgEnd := strings.Index(landing[imgStart:], `</div>`) + imgStart
	ravenAreaEnd := strings.Index(landing[ravenAreaStart:], "</section>") + ravenAreaStart
	if ravenAreaStart < 0 || pillStart < 0 || imgStart < 0 || copyStart < 0 {
		t.Fatal("hero markup is missing its grid areas")
	}
	if !(copyStart < pillStart && pillStart < copyEnd && ravenAreaStart < imgStart && imgStart < imgEnd && imgEnd <= ravenAreaEnd) {
		t.Error("title pill and hero raven are not confined to their own grid areas")
	}
}

func assertHeroRulesAvoidOverlapPrimitives(t *testing.T, text string) {
	t.Helper()
	// No hero rule may re-introduce an overlap or clip primitive (absolute
	// positioning, stacking, masks).
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, "hero") {
			continue
		}
		for _, banned := range []string{"position: absolute", "position:fixed", "z-index", "overflow: hidden", "overflow:hidden", "clip-path", "mask"} {
			if strings.Contains(trimmed, banned) {
				t.Errorf("hero rule %q uses %q; the raven must not be overlapped, clipped, or masked", trimmed, banned)
			}
		}
	}
}

func assertHeroRulesAreSchemeNeutral(t *testing.T, text string) {
	t.Helper()
	// Both color schemes: hero rules stay token/scheme-neutral (no hardcoded
	// colors), and the raven asset carries its own dark-scheme handling (checked
	// by TestRavenAssetIsAccessibleAndSelfContained).
	heroBlock := text[strings.Index(text, ".hero {"):strings.Index(text, ".pillrow")]
	for _, schemeSpecific := range []string{"#", "rgb("} {
		if strings.Contains(heroBlock, schemeSpecific) {
			t.Errorf("hero block hardcodes colors (%s…); it must work in both color schemes", schemeSpecific)
		}
	}
}

func assertSharedShellIntact(t *testing.T, landing, text string) {
	t.Helper()
	// The shared shell is untouched: brand icon sizing keeps its exact rule,
	// and the landing source stays a content fragment rendered through the
	// shared page template (never a second hand-rolled shell).
	for _, want := range []string{
		".brand-mark { width: 2rem; height: 1.75rem; object-fit: contain; }",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("shared shell changed: lacks %q", want)
		}
	}
	for _, banned := range []string{"<html", "<head>", "<body", `<header class="site">`, "GOT_METADATA"} {
		if strings.Contains(landing, banned) {
			t.Errorf("landing source duplicates the shared shell or metadata helpers: contains %q", banned)
		}
	}
}
