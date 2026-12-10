// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"strings"
	"testing"
)

// TestEveryCommandHasAHelpTopic is the drift guard: every command run dispatches
// must have a help topic, and no topic may describe a command that no longer
// exists. A half-added command fails here instead of shipping undocumented.
func TestEveryCommandHasAHelpTopic(t *testing.T) {
	dispatched := map[string]bool{
		"init": true, "publish": true, "serve": true, "seed": true,
		"resolve": true, "info": true, "clone": true, "pull": true, "push": true,
		"cache": true, "daemon": true, "version": true, "help": true,
	}
	for name := range localCommands {
		dispatched[name] = true
	}
	for name := range dispatched {
		if _, ok := helpTopics[name]; !ok {
			t.Errorf("command %q has no help topic", name)
		}
		if !strings.Contains(usage, "got "+name) {
			t.Errorf("command %q is missing from the usage text", name)
		}
	}
	for name := range helpTopics {
		if !dispatched[name] {
			t.Errorf("help topic %q does not name a command run accepts", name)
		}
	}
	// Routing is a second switch in dispatch, one the maps above cannot see: a
	// command documented everywhere but missing from that switch answers with
	// "unknown command". Asking each command for its own topic exercises the
	// real route (`got COMMAND --help` goes through dispatch) and catches the
	// half-added command before a user does.
	for name := range dispatched {
		if _, ok := helpTopics[name]; !ok {
			continue
		}
		out := captureRun(t, name, "--help")
		if !strings.HasPrefix(out, "got "+name) {
			t.Errorf("got %s --help = %q, want the command's help topic — is %q routed in dispatch?", name, firstLine(out), name)
		}
	}
}

// TestHelpPrintsEveryTopic pins the content of each topic: the command name, a
// usage line, and either flags or nothing to flag.
func TestHelpPrintsEveryTopic(t *testing.T) {
	for name := range helpTopics {
		out := captureRun(t, "help", name)
		if !strings.HasPrefix(out, "got "+name+" — ") {
			t.Errorf("help %s = %q, want it to start with the command name", name, firstLine(out))
		}
		if !strings.Contains(out, "Usage:\n  got "+name) {
			t.Errorf("help %s does not show a usage line", name)
		}
	}
}

// TestCommandHelpEqualsHelpTopic proves the two spellings are one topic, not two
// texts that can drift apart.
func TestCommandHelpEqualsHelpTopic(t *testing.T) {
	for _, name := range []string{"add", "commit", "clone", "publish", "remote", "version", "daemon"} {
		viaTopic := captureRun(t, "help", name)
		viaFlag := captureRun(t, name, "--help")
		if viaTopic != viaFlag {
			t.Errorf("`got help %s` and `got %s --help` disagree:\n%s\n---\n%s",
				name, name, viaTopic, viaFlag)
		}
	}
}

// TestHelpShortFlagWorks keeps `-h` as useful as `--help`.
func TestHelpShortFlagWorks(t *testing.T) {
	if out := captureRun(t, "checkout", "-h"); !strings.Contains(out, "got checkout") {
		t.Fatalf("got checkout -h = %q, want its help topic", out)
	}
}

// TestGlobalHelpIsTheCommandList checks the entry point: `got help` and `got
// --help` both print the usage text and exit zero.
func TestGlobalHelpIsTheCommandList(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		if out := captureRun(t, args...); out != usage {
			t.Errorf("got %s printed %q, want the usage text", strings.Join(args, " "), firstLine(out))
		}
	}
}

// TestHelpRejectsUnknownTopic keeps a typo an error with a next step, not a
// silent success.
func TestHelpRejectsUnknownTopic(t *testing.T) {
	err := run([]string{"help", "nosuch"})
	if err == nil {
		t.Fatal("help nosuch succeeded")
	}
	if !strings.Contains(err.Error(), "no help topic") || !strings.Contains(err.Error(), "got help") {
		t.Fatalf("error = %v, want it to name the missing topic and the command list", err)
	}
}

// TestHelpRejectsTwoTopics refuses the ambiguous form rather than guessing.
func TestHelpRejectsTwoTopics(t *testing.T) {
	if err := run([]string{"help", "add", "commit"}); err == nil {
		t.Fatal("help with two command names succeeded")
	}
}

// TestUnknownCommandHintsAtHelp checks the message a user gets for a typo.
func TestUnknownCommandHintsAtHelp(t *testing.T) {
	err := run([]string{"nonsense"})
	if err == nil {
		t.Fatal("an unknown command succeeded")
	}
	if !strings.Contains(err.Error(), `unknown command "nonsense"`) || !strings.Contains(err.Error(), "got help") {
		t.Fatalf("error = %v, want the command name and the help hint", err)
	}
}

func TestHelpIndentsMultilineFlags(t *testing.T) {
	out := captureRun(t, "help", "publish")
	for _, option := range []string{"--tracker URL", "--tracker-list FILE_OR_URL", "--no-tracker"} {
		if !strings.Contains(out, "\n  "+option) {
			t.Errorf("help publish does not indent %s:\n%s", option, out)
		}
	}
}

// TestPullFollowHelpNamesTheSelectedRemote keeps `--follow` described in terms
// of the selected remote: it follows `got pull upstream` as much as origin, so
// a help text naming only the origin repository contradicts named sources.
func TestPullFollowHelpNamesTheSelectedRemote(t *testing.T) {
	for _, args := range [][]string{{"help", "pull"}, {"pull", "--help"}} {
		out := captureRun(t, args...)
		line := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "--follow") {
				line = l
			}
		}
		if !strings.Contains(line, "selected remote") || strings.Contains(line, "origin repository") {
			t.Errorf("got %s describes --follow as %q, want the selected remote", strings.Join(args, " "), strings.TrimSpace(line))
		}
	}
}

// TestNoAnnounceIsARealFlag covers the usage text that promised --no-announce
// while only --announce=false parsed.
func TestNoAnnounceIsARealFlag(t *testing.T) {
	var flags dhtFlags
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	flags.register(fs, true)
	if fs.Lookup("no-announce") == nil {
		t.Fatal("--no-announce is not registered")
	}
	if err := fs.Parse([]string{"--no-announce"}); err != nil {
		t.Fatalf("parse --no-announce: %v", err)
	}
	if !flags.announce {
		t.Fatalf("--no-announce changed the announce default to %t", flags.announce)
	}
	if flags.announcing() {
		t.Fatal("--no-announce still announces")
	}
	if !(dhtFlags{announce: true}).announcing() {
		t.Fatal("the default stopped announcing")
	}
	if (dhtFlags{announce: true, noAnnounce: true}).announcing() {
		t.Fatal("--no-announce lost against the default")
	}
}

func TestHelpExplainsWhenRemoteHelperIsNeeded(t *testing.T) {
	cloneHelp := captureRun(t, "help", "clone")
	for _, want := range []string{
		"clone a published repository with Git or the built-in engine",
		"With canonical Git available",
		"`git-remote-got` beside `got` or on `PATH`",
		"falls back to the built-in checkout",
		"Without Git, the built-in engine",
		"needs neither Git nor the helper",
	} {
		if !strings.Contains(cloneHelp, want) {
			t.Errorf("got help clone omits %q:\n%s", want, cloneHelp)
		}
	}
	if strings.Contains(cloneHelp, "clone a published repository through the got remote helper") {
		t.Errorf("clone help still makes the helper unconditional:\n%s", cloneHelp)
	}
	if !strings.Contains(usage, "Most got workflows need only this binary") ||
		!strings.Contains(usage, "Git-backed clone uses git-remote-got when usable, otherwise its built-in clone") ||
		!strings.Contains(usage, "Git-backed push needs the helper") {
		t.Errorf("global help does not qualify the helper requirement:\n%s", usage)
	}
}

func TestGlobalHelpDoesNotMakeCloneRequireTheHelper(t *testing.T) {
	if strings.Contains(usage, "Git-backed clone and push also need git-remote-got") {
		t.Fatalf("global help retains the unconditional clone requirement:\n%s", usage)
	}
}

// firstLine abbreviates output for a failure message.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}
