// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"strings"
	"testing"
)

func TestTerminalMarkerSelectsRealOutputFields(t *testing.T) {
	recording := TerminalRecording{Events: []TerminalEvent{{
		ID: "publisher-publish", Argv: []string{"got", "publish"},
		Output: "share got1abc\npacked gotp1:token\nrepository got1abc\nsequence 1\n" +
			"magnet magnet:?x.pe=192.168.0.137:65343\n" +
			"seeders [192.168.0.137:65343]\ntracker http://127.0.0.1:65339/announce\n",
	}}}
	source := "<!-- GOT_TERMINAL:publisher-publish#share+repository+sequence -->\n<!-- /GOT_TERMINAL -->"
	rendered, err := regenerateTerminalDocument("docs/index.html", source, recording)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"share got1abc", "repository got1abc", "sequence 1"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("excerpt lacks recorded output %q", want)
		}
	}
	for _, omitted := range []string{"magnet ", "seeders ", "tracker ", "192.168.", "127.0.0.1"} {
		if strings.Contains(rendered, omitted) {
			t.Errorf("excerpt retains omitted output %q:\n%s", omitted, rendered)
		}
	}
}

func TestTerminalMarkerRejectsMissingExcerptField(t *testing.T) {
	recording := TerminalRecording{Events: []TerminalEvent{{
		ID: "publisher-publish", Argv: []string{"got", "publish"}, Output: "share got1abc\n",
	}}}
	source := "<!-- GOT_TERMINAL:publisher-publish#share+sequence -->\n<!-- /GOT_TERMINAL -->"
	if _, err := regenerateTerminalDocument("docs/index.html", source, recording); err == nil || !strings.Contains(err.Error(), "sequence") {
		t.Fatalf("missing excerpt field error = %v", err)
	}
}
