// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/fetch"
)

// TestWebseedFlagIsRepeatable is gate H4's flag half: --webseed may be given more
// than once, every occurrence is kept in order, and the values reach the child
// processes a clone spawns through GOT_WEBSEED.
func TestWebseedFlagIsRepeatable(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	var values webseedFlags
	values.register(fs)
	err := fs.Parse([]string{
		"--webseed", "https://one.example/payload",
		"--webseed", "http://127.0.0.1:8080/dir/",
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !values.given() {
		t.Fatal("--webseed was parsed but not recorded")
	}
	if err := values.validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	urls, err := values.urls()
	if err != nil {
		t.Fatalf("urls: %v", err)
	}
	want := []string{"https://one.example/payload", "http://127.0.0.1:8080/dir/"}
	if len(urls) != len(want) {
		t.Fatalf("urls = %v, want %v", urls, want)
	}
	for i := range want {
		if urls[i] != want[i] {
			t.Fatalf("url %d = %q, want %q", i, urls[i], want[i])
		}
	}
	value, given := values.env()
	if !given {
		t.Fatal("env reports no value for a given --webseed")
	}
	wantEnv := fetch.EnvWebseed + "=" + strings.Join(want, ",")
	if value != wantEnv {
		t.Fatalf("env = %q, want %q", value, wantEnv)
	}
	if err := values.apply(); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := os.Getenv(fetch.EnvWebseed); got != strings.Join(want, ",") {
		t.Fatalf("GOT_WEBSEED = %q, want %q", got, strings.Join(want, ","))
	}
}

// TestWebseedFlagRejectsUndialableOrigins keeps a typo from being silently dropped:
// an origin got cannot dial is a usage error, not a hint.
func TestWebseedFlagRejectsUndialableOrigins(t *testing.T) {
	for name, value := range map[string]string{
		"no scheme":   "example.invalid/payload",
		"ftp":         "ftp://example.invalid/payload",
		"webtorrent":  "ws://example.invalid/payload",
		"credentials": "https://user:pass@example.invalid/payload",
		"fragment":    "https://example.invalid/payload#frag",
		"empty":       " ",
	} {
		t.Run(name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			var values webseedFlags
			values.register(fs)
			if err := fs.Parse([]string{"--webseed", value}); err != nil {
				t.Fatalf("parse: %v", err)
			}
			if _, err := values.urls(); err == nil {
				t.Fatalf("--webseed %q was accepted", value)
			}
		})
	}
}

// TestWebseedFlagRespectsTheAuthoredBound keeps one command line from fanning out
// past what a published url-list may name.
func TestWebseedFlagRespectsTheAuthoredBound(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	var values webseedFlags
	values.register(fs)
	args := make([]string, 0, 2*(maxWebseedFlagValues+1))
	for i := 0; i <= maxWebseedFlagValues; i++ {
		args = append(args, "--webseed", "https://example.invalid/x")
	}
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := values.validate(); err == nil {
		t.Fatalf("%d --webseed values were accepted", len(args)/2)
	}
}

// TestWebseedFlagsAreRegisteredOnFetchingCommands proves the flag exists where a
// consumer would look for it, rather than only in this file's unit tests.
func TestWebseedFlagsAreRegisteredOnFetchingCommands(t *testing.T) {
	for _, name := range []string{"clone", "pull"} {
		entry, ok := helpTopics[name]
		if !ok {
			continue
		}
		found := false
		for _, line := range entry.flags {
			if strings.Contains(line, "--webseed") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("got %s help does not document --webseed", name)
		}
	}
}
