// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"os"
	"path/filepath"
	"regexp"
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
