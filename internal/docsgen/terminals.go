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
	"regexp"
	"sort"
	"strings"
)

var terminalSourceDocuments = []string{
	"README.md", "docs/index.html", "docs/quickstart.md", "docs/quickstart/new-repository.md",
	"docs/quickstart/existing-git.md", "docs/quickstart/consumer.md",
	"docs/quickstart/push.md", "docs/quickstart-transcript.md",
}

// requiredTerminalExamples pins which task pages must carry which named
// recordings. The auto-generated transcript hosts every event already, so it
// imposes no requirements; these entries additionally require the loopback
// local/test variants to appear on the same task pages as the Internet
// workflows they contrast with (bugs.md item 12).
var requiredTerminalExamples = map[string][]string{
	"README.md":                         {"publisher-publish", "consumer-clone"},
	"docs/index.html":                   {"publisher-publish#beacon+sequence+chunks+pointer", "consumer-clone"},
	"docs/quickstart/new-repository.md": {"publisher-init", "publisher-commit", "publisher-publish", "publisher-publish-outside", "local-publisher-publish"},
	"docs/quickstart/existing-git.md":   {"existing-git-init", "existing-git-publish", "existing-git-publish-outside"},
	"docs/quickstart/consumer.md": {"consumer-clone", "consumer-pull", "consumer-pull-outside", "consumer-diverged", "local-consumer-clone", "local-consumer-pull",
		"consumer-fork-init", "consumer-fork-add", "consumer-fork-commit", "consumer-fork-publish", "consumer-fork-reader-clone",
		"consumer-fork-remote-add", "consumer-fork-remotes", "consumer-fork-fetch", "consumer-fork-pull"},
}

// requiredTabsExamples pins tabs where comparing two forms is itself the
// advanced task. Ordinary task pages use requiredTerminalExamples instead:
// their basic command comes first and their outside-checkout form follows in
// an explicitly labelled advanced section.
var requiredTabsExamples = map[string]string{
	"docs/quickstart.md":      "publish-route",
	"docs/quickstart/push.md": "push-context",
}

func ReadTerminalRecording(path string) (TerminalRecording, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return TerminalRecording{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var recording TerminalRecording
	if err := decoder.Decode(&recording); err != nil {
		return TerminalRecording{}, fmt.Errorf("parse terminal recording: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return TerminalRecording{}, fmt.Errorf("parse terminal recording: multiple JSON values")
	}
	if err := validateTerminalRecording(recording); err != nil {
		return TerminalRecording{}, err
	}
	return recording, nil
}

func CompareTerminalRecordings(recorded, replayed TerminalRecording) error {
	if err := validateTerminalRecording(recorded); err != nil {
		return fmt.Errorf("recorded terminals: %w", err)
	}
	if err := validateTerminalRecording(replayed); err != nil {
		return fmt.Errorf("replayed terminals: %w", err)
	}
	if recorded.Schema != replayed.Schema || recorded.Name != replayed.Name || len(recorded.Events) != len(replayed.Events) {
		return fmt.Errorf("terminal replay schema/name/event count differs")
	}
	for i, want := range recorded.Events {
		got := replayed.Events[i]
		if want.ID != got.ID || want.Title != got.Title || want.Directory != got.Directory {
			return fmt.Errorf("terminal replay event %d is %s, expected %s with the same title and directory", i, got.ID, want.ID)
		}
		if want.Fingerprint != got.Fingerprint {
			return fmt.Errorf("terminal replay %s differs after documented dynamic-value normalization", want.ID)
		}
	}
	return nil
}

func WriteTerminalRecording(path string, recording TerminalRecording) error {
	replacements, err := publicTerminalAddressReplacements()
	if err != nil {
		return fmt.Errorf("discover public addresses for documentation redaction: %w", err)
	}
	for i := range recording.Events {
		event := &recording.Events[i]
		for arg := range event.Argv {
			event.Argv[arg] = redactTerminalPublicAddresses(event.Argv[arg], replacements)
		}
		event.Stdout = redactTerminalPublicAddresses(event.Stdout, replacements)
		event.Stderr = redactTerminalPublicAddresses(event.Stderr, replacements)
		event.Output = redactTerminalPublicAddresses(event.Output, replacements)
		event.Fingerprint = terminalFingerprint(*event)
	}
	if err := validateTerminalRecording(recording); err != nil {
		return err
	}
	data, err := json.MarshalIndent(recording, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func RegenerateTerminalDocuments(root string, check bool) error {
	path := filepath.Join(root, "docs", "terminal-recording.json")
	recording, err := ReadTerminalRecording(path)
	if err != nil {
		return fmt.Errorf("read terminal recording: %w", err)
	}
	var stale []string
	for _, name := range terminalSourceDocuments {
		isStale, err := regenerateTerminalSource(root, name, recording, check)
		if err != nil {
			return err
		}
		if isStale {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		return fmt.Errorf("stale terminal documentation %v; run 'make terminals'", stale)
	}
	return checkTerminalCoverageManifest(root)
}

func regenerateTerminalSource(root, name string, recording TerminalRecording, check bool) (bool, error) {
	path := filepath.Join(root, filepath.FromSlash(name))
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Text checkouts may use CRLF on Windows. Compare the same document text
	// without treating checkout line endings as generated terminal drift.
	source := strings.ReplaceAll(string(data), "\r\n", "\n")
	rendered, err := regenerateTerminalDocument(name, source, recording)
	if err != nil || rendered == source {
		return false, err
	}
	if check {
		return true, nil
	}
	return false, os.WriteFile(path, []byte(rendered), 0o644)
}

func checkTerminalCoverageManifest(root string) error {
	_, err := os.Stat(filepath.Join(root, "docs", "navigation.json"))
	if err == nil {
		return requireTerminalExampleCoverage(root)
	}
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func regenerateTerminalDocument(name, source string, recording TerminalRecording) (string, error) {
	if name == "docs/quickstart-transcript.md" {
		return regenerateTranscript(source, recording)
	}
	source, err := regenerateTerminalMarkers(source, recording)
	if err != nil {
		return "", err
	}
	return regenerateTabsDocument(source, recording)
}

var terminalMarker = regexp.MustCompile(`(?s)<!-- GOT_TERMINAL:([a-z0-9,+#-]+) -->.*?<!-- /GOT_TERMINAL -->`)

var terminalOpenMarker = regexp.MustCompile(`<!-- GOT_TERMINAL:[a-z0-9,+#-]+ -->`)

func regenerateTerminalMarkers(source string, recording TerminalRecording) (string, error) {
	matches := terminalMarker.FindAllStringSubmatchIndex(source, -1)
	openers := len(terminalOpenMarker.FindAllString(source, -1))
	closers := strings.Count(source, "<!-- /GOT_TERMINAL -->")
	if openers != closers || len(matches) != closers {
		return "", fmt.Errorf("unpaired GOT_TERMINAL marker")
	}
	var out strings.Builder
	last := 0
	for _, match := range matches {
		out.WriteString(source[last:match[0]])
		references := source[match[2]:match[3]]
		out.WriteString("<!-- GOT_TERMINAL:" + references + " -->\n")
		for _, reference := range strings.Split(references, ",") {
			rendered, err := renderTerminalReference(recording, reference)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
		}
		out.WriteString("<!-- /GOT_TERMINAL -->")
		last = match[1]
	}
	out.WriteString(source[last:])
	return out.String(), nil
}

// renderTerminalReference renders a complete recording, or an excerpt selected
// with #field+field. Excerpts copy whole lines from the same recorded combined
// output; they never synthesize replacement endpoints or command results.
func renderTerminalReference(recording TerminalRecording, reference string) (string, error) {
	id, selector, excerpt := strings.Cut(reference, "#")
	event, ok := recording.Event(id)
	if !ok {
		return "", fmt.Errorf("terminal marker names unknown event %q", id)
	}
	if !excerpt {
		return RenderTerminalEvent(event), nil
	}
	output, err := selectTerminalOutputFields(event.Output, strings.Split(selector, "+"))
	if err != nil {
		return "", fmt.Errorf("terminal excerpt %s: %w", id, err)
	}
	event.Output = output
	return RenderTerminalEvent(event), nil
}

func selectTerminalOutputFields(output string, fields []string) (string, error) {
	wanted := make(map[string]bool, len(fields))
	for _, field := range fields {
		if field == "" {
			return "", fmt.Errorf("empty output field selector")
		}
		wanted[field] = false
	}
	var selected strings.Builder
	for _, line := range strings.SplitAfter(output, "\n") {
		lineFields := strings.Fields(line)
		if len(lineFields) == 0 {
			continue
		}
		field := lineFields[0]
		if _, ok := wanted[field]; ok {
			selected.WriteString(line)
			wanted[field] = true
		}
	}
	for _, field := range fields {
		if !wanted[field] {
			return "", fmt.Errorf("recorded output lacks field %q", field)
		}
	}
	return selected.String(), nil
}

func regenerateTranscript(source string, recording TerminalRecording) (string, error) {
	const begin = "<!-- GOT_TERMINAL_TRANSCRIPT -->"
	const end = "<!-- /GOT_TERMINAL_TRANSCRIPT -->"
	start := strings.Index(source, begin)
	finish := strings.Index(source, end)
	if start < 0 || finish < start {
		return "", fmt.Errorf("quickstart transcript needs paired GOT_TERMINAL_TRANSCRIPT markers")
	}
	var out strings.Builder
	out.WriteString(source[:start+len(begin)])
	out.WriteString("\n")
	current := "\x00none"
	for _, event := range recording.Events {
		if event.Capture != current {
			current = event.Capture
			out.WriteString("\n\n## Captures: " + captureHeading(current) + "\n\n")
			out.WriteString(captureDisclosure(current))
		}
		out.WriteString("\n### " + event.Title + "\n\n")
		out.WriteString("Working-directory role: `" + event.Directory + "`.\n\n")
		out.WriteString(RenderTerminalEvent(event))
	}
	out.WriteString("\n\n" + end)
	out.WriteString(source[finish+len(end):])
	return out.String(), nil
}

// captureHeading and captureDisclosure keep the transcript honest about which
// substitution produced each section (bugs.md item 12): a private-DHT capture
// is labeled as such and never presented as a public-Internet capture, and the
// loopback/offline executions are the explicitly named local/test variant.
func captureHeading(capture string) string {
	if capture == CaptureLoopback {
		return "loopback (local test)"
	}
	if capture == "" {
		return "unlabeled"
	}
	return capture
}

func captureDisclosure(capture string) string {
	if capture == CaptureLoopback {
		return "Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.\n"
	}
	return "Recorded with the public-capable default argv while discovery and announces resolved through a private in-process DHT bootstrap node and a private HTTP tracker — disclosed test-only substitutions for the public routers and tracker lists. This is not a public-Internet capture; swarm addresses are the recording host's LAN address.\n"
}

func requireTerminalExampleCoverage(root string) error {
	for name, ids := range requiredTerminalExamples {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		for _, id := range ids {
			if !strings.Contains(string(data), "<!-- GOT_TERMINAL:"+id+" -->") {
				return fmt.Errorf("%s lacks named terminal example %s", name, id)
			}
		}
	}
	for name, id := range requiredTabsExamples {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), "<!-- GOT_TABS:"+id+"=") {
			return fmt.Errorf("%s lacks the repository-context tabs %s", name, id)
		}
	}
	return nil
}
