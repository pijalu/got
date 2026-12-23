// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd)
}

// readRepoText reads a repo text file with LF line endings normalized, so
// line/header slicing below works identically on CRLF checkouts (Windows
// core.autocrlf) and LF checkouts (macOS/Linux).
func readRepoText(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// yamlChildBlock returns the lines strictly indented more than indent that
// follow the exact line header, stopping at the next sibling or shallower line.
func yamlChildBlock(t *testing.T, content, header string, indent int) string {
	t.Helper()
	var out []string
	inside := false
	for _, line := range strings.Split(content, "\n") {
		if line == header {
			inside = true
			continue
		}
		if !inside {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(line)-len(strings.TrimLeft(line, " ")) <= indent {
			break
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func TestActionlintPinnedInMakefile(t *testing.T) {
	makefile := readRepoText(t, "Makefile")
	for _, want := range []string{
		"ACTIONLINT_MOD := github.com/rhysd/actionlint",
		"ACTIONLINT_VERSION ?= v1.7.12",
		"ACTIONLINT := $(GOBIN)/actionlint",
		`"$(ACTIONLINT) $(ACTIONLINT_MOD) $(ACTIONLINT_MOD)/cmd/actionlint $(ACTIONLINT_VERSION)"`,
		"$(ACTIONLINT) $(ACTIONLINT_MOD) $(ACTIONLINT_VERSION)",
	} {
		if !strings.Contains(makefile, want) {
			t.Errorf("Makefile missing pinned actionlint wiring %q", want)
		}
	}
	_, afterLint, ok := strings.Cut(makefile, "\nlint: loc\n")
	if !ok {
		t.Fatal("Makefile lint target not found")
	}
	lintBlock, _, _ := strings.Cut(afterLint, "\n\n")
	for _, tool := range []string{"$(ACTIONLINT)", "$(STATICCHECK)", "$(GOCCOGNIT)", "$(GOCYCLO)"} {
		if !strings.Contains(lintBlock, tool) {
			t.Errorf("lint target missing %s, got:\n%s", tool, lintBlock)
		}
	}
}

func TestNoLatestToolInstalls(t *testing.T) {
	for _, line := range strings.Split(readRepoText(t, "Makefile"), "\n") {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		if strings.Contains(line, "@latest") {
			t.Errorf("Makefile executable line uses @latest: %s", line)
		}
	}
	workflows, err := filepath.Glob(filepath.Join(repoRoot(t), ".github", "workflows", "*.yml"))
	if err != nil || len(workflows) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	for _, wf := range workflows {
		text := readRepoText(t, filepath.Join(".github", "workflows", filepath.Base(wf)))
		if strings.Contains(text, "@latest") {
			t.Errorf("%s uses @latest", wf)
		}
	}
	for _, line := range strings.Split(readRepoText(t, "AGENTS.md"), "\n") {
		if strings.Contains(line, "actionlint") && strings.Contains(line, "@latest") {
			t.Errorf("AGENTS.md documents @latest actionlint: %s", line)
		}
	}
}

func isImageEnvEntry(entry string) bool {
	prefixes := []string{"GOT_E2E_", "NAT_BOX_IMAGE=", "INTEROP_BOX_IMAGE=", "NETWORK_BOX_IMAGE="}
	for _, prefix := range prefixes {
		if strings.HasPrefix(entry, prefix) {
			return true
		}
	}
	return false
}

func runMakeDryRun(t *testing.T, envExtra []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("make", append([]string{"-n"}, args...)...)
	cmd.Dir = repoRoot(t)
	env := make([]string, 0, len(os.Environ())+len(envExtra))
	for _, entry := range os.Environ() {
		if !isImageEnvEntry(entry) {
			env = append(env, entry)
		}
	}
	cmd.Env = append(env, envExtra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

type networkImageCase struct {
	target string
	script string
	envVar string
	mkVar  string
	def    string
}

func networkImageCases() []networkImageCase {
	return []networkImageCase{
		{"e2e-nat", "e2e-nat.sh", "GOT_E2E_NAT_IMAGE", "NAT_BOX_IMAGE", "public.ecr.aws/docker/library/alpine:3.20"},
		{"e2e-interop", "e2e-interop.sh", "GOT_E2E_INTEROP_IMAGE", "INTEROP_BOX_IMAGE", "public.ecr.aws/docker/library/alpine:3.20"},
		{"e2e-network", "e2e-network.sh", "GOT_E2E_NETWORK_IMAGE", "NETWORK_BOX_IMAGE", "public.ecr.aws/docker/library/golang:1.27"},
	}
}

func TestMakefileNetworkImageMirrorDefaultsAndOverrides(t *testing.T) {
	for _, tc := range networkImageCases() {
		t.Run(tc.target, func(t *testing.T) {
			wantDefault := tc.envVar + `="` + tc.def + `"`
			if out := runMakeDryRun(t, nil, tc.target); !strings.Contains(out, wantDefault) {
				t.Errorf("default recipe missing %q:\n%s", wantDefault, out)
			}
			wantMkOverride := tc.envVar + `="alpine:3.20"`
			if out := runMakeDryRun(t, nil, tc.target, tc.mkVar+"=alpine:3.20"); !strings.Contains(out, wantMkOverride) {
				t.Errorf("make %s override not honored:\n%s", tc.mkVar, out)
			}
			wantEnvOverride := tc.envVar + `="custom.example/img:1"`
			if out := runMakeDryRun(t, []string{"GOT_E2E_IMAGE=custom.example/img:1"}, tc.target); !strings.Contains(out, wantEnvOverride) {
				t.Errorf("GOT_E2E_IMAGE override not honored:\n%s", out)
			}
		})
	}
}

func TestNetworkScriptsImagePrecedence(t *testing.T) {
	for _, tc := range networkImageCases() {
		t.Run(tc.script, func(t *testing.T) {
			assignment := scriptImageAssignment(t, tc.script)
			if got := evalImageWithEnv(t, assignment); got != tc.def {
				t.Errorf("default image = %q, want %q", got, tc.def)
			}
			if got := evalImageWithEnv(t, assignment, "GOT_E2E_IMAGE=alpine:3.20"); got != "alpine:3.20" {
				t.Errorf("GOT_E2E_IMAGE fallback = %q, want alpine:3.20", got)
			}
			specific := tc.envVar + "=example.test/custom:2"
			if got := evalImageWithEnv(t, assignment, "GOT_E2E_IMAGE=alpine:3.20", specific); got != "example.test/custom:2" {
				t.Errorf("%s specific override = %q", tc.envVar, got)
			}
		})
	}
}

func scriptImageAssignment(t *testing.T, script string) string {
	t.Helper()
	for _, line := range strings.Split(readRepoText(t, "scripts/"+script), "\n") {
		if strings.HasPrefix(line, "IMAGE=") {
			return line
		}
	}
	t.Fatalf("%s has no IMAGE= assignment", script)
	return ""
}

func evalImageWithEnv(t *testing.T, assignment string, extra ...string) string {
	t.Helper()
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOT_E2E_") {
			env = append(env, entry)
		}
	}
	cmd := exec.Command("sh", "-c", assignment+"\nprintf '%s' \"$IMAGE\"")
	cmd.Env = append(env, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("evaluating IMAGE assignment: %v\n%s", err, out)
	}
	return string(out)
}

func assertCINetworkJob(t *testing.T, ci string) {
	t.Helper()
	network := yamlChildBlock(t, ci, "  network:", 2)
	if network == "" || !strings.Contains(network, "name: network proofs (docker)") {
		t.Fatal("ci.yml network job missing or renamed")
	}
	if strings.Contains(network, "if: false") || strings.Contains(ci, "if: false") {
		t.Error("network job must not be disabled with if: false")
	}
	for _, want := range []string{"run: make e2e-nat", "run: make e2e-interop"} {
		if !strings.Contains(network, want) {
			t.Errorf("network job missing %q", want)
		}
	}
	pinRe := regexp.MustCompile(`(?m)uses:\s*docker/login-action@[0-9a-f]{40}(\s+#.*)?$`)
	if !pinRe.MatchString(network) {
		t.Error("docker/login-action must be pinned to a full 40-char commit SHA")
	}
	if !strings.Contains(network, "DOCKERHUB_USERNAME != ''") || !strings.Contains(network, "DOCKERHUB_TOKEN != ''") {
		t.Error("docker/login-action must be guarded on non-empty DOCKERHUB_USERNAME and DOCKERHUB_TOKEN")
	}
}

func assertCIWindowsJob(t *testing.T, windows string) {
	t.Helper()
	for _, want := range []string{
		"Build all packages natively",
		"run: go build ./...",
		"STATICCHECK_VERSION",
		"honnef.co/go/tools/cmd/staticcheck@$pin",
		"& $staticcheck ./...",
		"& $staticcheck -tags e2e ./...",
	} {
		if !strings.Contains(windows, want) {
			t.Errorf("windows job missing %q", want)
		}
	}
	if strings.Contains(windows, "Build both binaries natively") {
		t.Error("windows job still has misleading 'Build both binaries natively' step name")
	}
}

func TestCIWorkflowHardeningInvariants(t *testing.T) {
	ci := readRepoText(t, ".github/workflows/ci.yml")
	assertCINetworkJob(t, ci)
	assertCIWindowsJob(t, yamlChildBlock(t, ci, "  windows:", 2))
}

func TestReleaseWorkflowProvenanceInvariants(t *testing.T) {
	release := readRepoText(t, ".github/workflows/release.yml")
	if strings.Count(release, "id-token: write") != 1 || strings.Count(release, "attestations: write") != 1 {
		t.Fatal("release.yml must grant id-token: write and attestations: write exactly once")
	}
	publish := yamlChildBlock(t, release, "  publish:", 2)
	for _, want := range []string{
		"contents: write",
		"id-token: write",
		"attestations: write",
		"subject-checksums: dist/SHA256SUMS",
	} {
		if !strings.Contains(publish, want) {
			t.Errorf("publish job missing %q", want)
		}
	}
	pinRe := regexp.MustCompile(`uses:\s*actions/attest-build-provenance@[0-9a-f]{40}\s+# v\d+\.\d+\.\d+`)
	if !pinRe.MatchString(publish) {
		t.Error("attest-build-provenance must carry a full 40-char SHA pin and version comment")
	}
	checksums := strings.Index(publish, "- name: Aggregate checksums")
	attest := strings.Index(publish, "- name: Attest build provenance")
	upload := strings.Index(publish, "- name: Publish the GitHub release")
	if checksums < 0 || attest < 0 || upload < 0 || !(checksums < attest && attest < upload) {
		t.Fatalf("publish step order wrong: checksums=%d attest=%d upload=%d", checksums, attest, upload)
	}
	if !strings.Contains(publish[upload:], "dist/*.tar.gz dist/*.zip dist/SHA256SUMS") {
		t.Error("publish job no longer uploads the exact tar.gz/zip/SHA256SUMS assets")
	}
}
