// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The documentation audit (docs/archive/documentation-audit.md) proves each documented
// surface against this tree: every `got` flag, every GOT_* environment variable,
// and every progress phase a reader is told to expect. These checks stay in the
// gate so a renamed flag, a dropped variable or a reworded phase line fails the
// build instead of leaving a page that describes a binary nobody ships.

// userFacingDocuments are the pages a reader is expected to act on. Design
// provenance (docs/archive/plan.md, docs/archive/feasibility.md, docs/archive/bugs-archive.md)
// and the
// generated transcript are excluded: they quote history and must not be
// rewritten to match today's flag table.
var userFacingDocuments = []string{
	"README.md",
	"skills/got/SKILL.md",
	"docs/hero.html",
	"docs/install.md",
	"docs/quickstart.md",
	"docs/quickstart/new-repository.md",
	"docs/quickstart/existing-git.md",
	"docs/quickstart/push.md",
	"docs/quickstart/consumer.md",
	"docs/quickstart/relay.md",
	"docs/quickstart/remote-daemon.md",
	"docs/reference.md",
	"docs/cheat-sheet.md",
	"docs/seeding.md",
	"docs/git.md",
	"docs/concepts.md",
	"docs/decentralization.md",
	"docs/platforms.md",
	"docs/bittorrent-v2.md",
	"docs/relay.md",
	"docs/router-port-mapping.md",
	"docs/production-readiness.md",
	"docs/troubleshooting.md",
	"docs/decisions.md",
	"AGENTS.md",
	"docs/licensing.md",
	"bugs.md",
}

// goSources reads every non-test Go source and the protobuf definitions under
// cmd/ and internal/: the audit judges the compiled surface, not a copy of it.
func goSources(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Clean("../..")
	sources := make(map[string]string)
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			sources[path] = string(data)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	return sources
}

var (
	// flagRegister matches Go's flag package registrations, which name a flag
	// without dashes, and the long-form literals the hand-rolled parsers match.
	flagRegister = regexp.MustCompile(`\.(?:BoolVar|StringVar|IntVar|Int64Var|DurationVar|UintVar|Float64Var|Var|Bool|String|Int|Int64|Duration|Uint|Func)\(\s*(?:&[\w.]+\s*,\s*)?"([a-z][a-z0-9-]*)"`)
	longFlag     = regexp.MustCompile(`"(--[a-z][a-z0-9-]*)"`)
)

func registeredFlags(sources map[string]string) map[string]bool {
	flags := make(map[string]bool)
	for _, text := range sources {
		for _, name := range flagRegister.FindAllStringSubmatch(text, -1) {
			flags[name[1]] = true
		}
		for _, name := range longFlag.FindAllStringSubmatch(text, -1) {
			flags[strings.TrimPrefix(name[1], "--")] = true
		}
	}
	return flags
}

// gotInvocations collects the `got …` command text a reader can copy: console
// lines starting with a prompt, their backslash continuations, and inline code
// spans that begin with the binary name. A flag is only judged inside such an
// invocation, so `git push --force` and prose about other programs are not
// mistaken for got's own surface.
func gotInvocations(text string) []string {
	var invocations []string
	text = strings.ReplaceAll(text, "\r\n", "\n")
	block := regexp.MustCompile("(?ms)^" + "```" + "[a-z]*\n(.*?)^" + "```")
	for _, match := range block.FindAllStringSubmatch(text, -1) {
		joined := strings.ReplaceAll(match[1], "\\\n", " ")
		for _, line := range strings.Split(joined, "\n") {
			command := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "$ "))
			if strings.HasPrefix(line, "$ ") && isGotCommand(command) {
				invocations = append(invocations, command)
			}
		}
	}
	for _, span := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(text, -1) {
		for _, part := range regexp.MustCompile(`[|;]`).Split(span[1], -1) {
			if isGotCommand(strings.TrimSpace(part)) {
				invocations = append(invocations, strings.TrimSpace(part))
			}
		}
	}
	return invocations
}

func isGotCommand(command string) bool {
	return regexp.MustCompile(`^got\s`).MatchString(command)
}

func TestDocumentedGotFlagsAreRegistered(t *testing.T) {
	root := filepath.Clean("../..")
	flags := registeredFlags(goSources(t))
	for _, name := range userFacingDocuments {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, invocation := range gotInvocations(string(data)) {
			for _, flag := range regexp.MustCompile(`(?:^|\s)--([a-z][a-z0-9-]*)`).FindAllStringSubmatch(invocation, -1) {
				if !flags[flag[1]] {
					t.Errorf("%s documents --%s, which no got command registers:\n\t%s", name, flag[1], invocation)
				}
			}
		}
	}
}

// docsgenMarkers are HTML-comment directives the documentation generator reads;
// they are not environment variables any got binary consumes.
var docsgenMarkers = map[string]bool{
	"GOT_TABS": true, "GOT_TERMINAL": true, "GOT_TOPIC_NAVIGATION": true,
}

func TestDocumentedEnvironmentVariablesExist(t *testing.T) {
	root := filepath.Clean("../..")
	sources := goSources(t)
	declared := make(map[string]bool)
	for _, text := range sources {
		for _, name := range regexp.MustCompile(`"(GOT_[A-Z][A-Z0-9_]*)"`).FindAllStringSubmatch(text, -1) {
			declared[name[1]] = true
		}
	}
	// Installer variables are consumed by executable first-party scripts rather
	// than a got binary. Read those scripts directly so documentation still
	// fails when an advertised override has no implementation behind it.
	environmentPattern := regexp.MustCompile(`\bGOT_[A-Z][A-Z0-9_]*\b`)
	declareInstallerEnvironment(t, root, declared, environmentPattern)
	for _, name := range userFacingDocuments {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, env := range environmentPattern.FindAllString(string(data), -1) {
			if docsgenMarkers[env] || declared[env] || declaresPrefix(declared, env) {
				continue
			}
			t.Errorf("%s documents %s, which no got source or installer reads", name, env)
		}
	}
}

func declareInstallerEnvironment(t *testing.T, root string, declared map[string]bool, pattern *regexp.Regexp) {
	t.Helper()
	for _, name := range []string{"install.sh", "install.ps1"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, env := range pattern.FindAllString(string(data), -1) {
			declared[env] = true
		}
	}
}

// declaresPrefix accepts the glob spelling the guides use for a variable family
// (`GOT_MAX_*`): the prefix itself is not a variable, so at least one declared
// name must carry it.
func declaresPrefix(declared map[string]bool, env string) bool {
	if !strings.HasSuffix(env, "_") {
		return false
	}
	for name := range declared {
		if strings.HasPrefix(name, env) {
			return true
		}
	}
	return false
}

// progressPhases are the phase strings the CLI reports. A page that tells a
// reader which line to expect must quote one of these: the audit replaced two
// stale "still preparing …"/"still resolving …" claims that no binary printed.
func progressPhases(sources map[string]string) map[string]bool {
	phases := make(map[string]bool)
	report := regexp.MustCompile(`progress\.Report\(ctx, "([^"]+)"`)
	swarm := regexp.MustCompile(`progress\.Swarm\(ctx, [^,]+, [^,]+, [^,]+, [^)]*\)`)
	for _, text := range sources {
		for _, phase := range report.FindAllStringSubmatch(text, -1) {
			phases[phase[1]] = true
		}
		for range swarm.FindAllString(text, -1) {
			phases["downloading artifact"] = true
		}
	}
	return phases
}

// documentedPhases pairs a page's quoted progress line with the code that emits it.
func documentedPhases(t *testing.T) {
	t.Helper()
	root := filepath.Clean("../..")
	phases := progressPhases(goSources(t))
	for _, name := range []string{"README.md", "docs/quickstart.md", "docs/reference.md", "docs/troubleshooting.md", "skills/got/SKILL.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(data)
		for _, quoted := range regexp.MustCompile("(?:`|<code>)((?:still )?[a-z][a-z ]{3,60}?)(?:`|</code>)").FindAllStringSubmatch(text, -1) {
			line := quoted[1]
			if !strings.HasPrefix(line, "still ") && !phases[line] {
				continue
			}
			if !phases[line] {
				t.Errorf("%s tells the reader to expect the progress line %q, which the binary never reports", name, line)
			}
		}
	}
}

func TestDocumentedProgressPhasesAreReported(t *testing.T) {
	documentedPhases(t)
}

// TestDocsDoNotContainRemovedClaims pins a narrow set of historical claims that
// were proven false against executable behaviour and must never return to
// user-facing pages (see AGENTS.md ground rules and docs/decisions.md).
func TestDocsDoNotContainRemovedClaims(t *testing.T) {
	root := filepath.Clean("../..")
	forbidden := []string{
		"got push needs a canonical git on PATH",
		"7,424,690",
		"Webseeds stay out",
	}
	for _, name := range userFacingDocuments {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, phrase := range forbidden {
			if strings.Contains(text, phrase) {
				t.Errorf("%s retains removed false claim %q", name, phrase)
			}
		}
	}
}

// TestTroubleshootingErrorLiteralsMatchSource checks backticked error-message
// literals in troubleshooting/error tables (and troubleshooting prose) against
// non-test Go and proto source, so renamed or invented error strings fail the gate.
func TestTroubleshootingErrorLiteralsMatchSource(t *testing.T) {
	root := filepath.Clean("../..")
	idx := buildErrorSourceIndex(t)
	for _, name := range []string{"docs/git.md", "docs/seeding.md", "docs/troubleshooting.md", "skills/got/SKILL.md", "docs/cheat-sheet.md"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			lits := docErrorLiterals(name, string(data))
			if len(lits) == 0 {
				t.Fatalf("%s: error-literal extractor found no literals; audit would be vacuous", name)
			}
			if err := checkErrorLiterals(name, lits, idx); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestErrorLiteralAuditRejectsBogusLiterals proves the extractor and matcher are
// non-vacuous: synthetic bogus error strings fail with an error naming the bogus
// literal, command invocations are not mistaken for errors, and a real source
// error string passes.
func TestErrorLiteralAuditRejectsBogusLiterals(t *testing.T) {
	idx := buildErrorSourceIndex(t)
	tableDoc := func(cells ...string) string {
		return "| Symptom | Cause / fix |\n| --- | --- |\n| " + strings.Join(cells, " | ") + " |\n"
	}
	cases := []errorLiteralCase{
		{
			name:    "bogus git-on-PATH push refusal in table",
			docName: "docs/synthetic.md",
			doc:     tableDoc("`got push needs a canonical git on PATH`", "install git"),
			wantLit: "got push needs a canonical git on PATH",
			inLits:  true,
			wantErr: "got push needs a canonical git on PATH",
		},
		{
			name:    "bogus literal in troubleshooting prose",
			docName: "docs/troubleshooting.md",
			doc:     "## Push fails\n\nIt fails with `definitely fake got error that never exists 12345: failed` every time.\n",
			wantLit: "definitely fake got error that never exists 12345: failed",
			inLits:  true,
			wantErr: "definitely fake got error that never exists 12345: failed",
		},
		{
			name:    "command invocation skipped but bogus error caught",
			docName: "docs/synthetic.md",
			doc:     tableDoc("`got clone 'gotp1:…'` / `got push needs a canonical git on PATH`", "check locator"),
			wantLit: "got push needs a canonical git on PATH",
			inLits:  true,
			wantErr: "got push needs a canonical git on PATH",
		},
		{
			name:    "invented text hidden after placeholder in table",
			docName: "docs/synthetic.md",
			doc:     tableDoc("`cannot follow … made up bogus suffix that is not in any format`", "bogus"),
			wantLit: "cannot follow … made up bogus suffix that is not in any format",
			inLits:  true,
			wantErr: "made up bogus suffix that is not in any format",
		},
		{
			name:    "invented words after real prefix in troubleshooting prose",
			docName: "docs/troubleshooting.md",
			doc:     "## Fallback\n\nIt warns `beacon unavailable (…); using completely made up words for fallback` now.\n",
			wantLit: "beacon unavailable (…); using completely made up words for fallback",
			inLits:  true,
			wantErr: "completely made up words for fallback",
		},
		{
			name:    "real receive-pack canonical git error passes",
			docName: "docs/synthetic.md",
			doc:     tableDoc("`receive-pack requires canonical git; this host has only the built-in engine`", "install git >= 2.40"),
			wantLit: "receive-pack requires canonical git; this host has only the built-in engine",
			inLits:  true,
			wantErr: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, idx)
		})
	}
}

type errorLiteralCase struct {
	name    string
	docName string
	doc     string
	wantLit string
	inLits  bool
	wantErr string
}

func (tc errorLiteralCase) check(t *testing.T, idx errorSourceIndex) {
	t.Helper()
	lits := docErrorLiterals(tc.docName, tc.doc)
	if got := slices.Contains(lits, tc.wantLit); got != tc.inLits {
		t.Fatalf("extracted literals %q: contains %q = %v, want %v", lits, tc.wantLit, got, tc.inLits)
	}
	if tc.inLits && strings.Contains(tc.name, "skipped") && slices.Contains(lits, "got clone 'gotp1:…'") {
		t.Errorf("extractor treated command invocation as an error literal: %q", lits)
	}
	if err := checkErrorLiterals(tc.docName, lits, idx); tc.wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("checkErrorLiterals error = %v, want error naming %q", err, tc.wantErr)
		}
	} else if err != nil {
		t.Fatalf("expected real error literal to pass, got %v", err)
	}
}
