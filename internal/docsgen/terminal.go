// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/pijalu/got/internal/torrentx"
)

const TerminalPrompt = "jon@thewall:~/myproject $"

type terminalAddressReplacement struct{ actual, replacement string }

func publicTerminalAddressReplacements() ([]terminalAddressReplacement, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	var replacements []terminalAddressReplacement
	for _, address := range addresses {
		var ip net.IP
		switch value := address.(type) {
		case *net.IPNet:
			ip = value.IP
		case *net.IPAddr:
			ip = value.IP
		}
		if ip == nil || !torrentx.PublicRoutableAddr(net.JoinHostPort(ip.String(), "0")) {
			continue
		}
		actual := ip.String()
		if _, duplicate := seen[actual]; duplicate {
			continue
		}
		seen[actual] = struct{}{}
		replacement := "2001:db8::1"
		if ip.To4() != nil {
			replacement = "192.0.2.1"
		}
		replacements = append(replacements, terminalAddressReplacement{actual: actual, replacement: replacement})
	}
	sort.Slice(replacements, func(i, j int) bool {
		if len(replacements[i].actual) != len(replacements[j].actual) {
			return len(replacements[i].actual) > len(replacements[j].actual)
		}
		return replacements[i].actual < replacements[j].actual
	})
	return replacements, nil
}

func redactTerminalPublicAddresses(text string, replacements []terminalAddressReplacement) string {
	for _, replacement := range replacements {
		text = strings.ReplaceAll(text, replacement.actual, replacement.replacement)
		text = strings.ReplaceAll(text, url.QueryEscape(replacement.actual), url.QueryEscape(replacement.replacement))
	}
	return text
}

type TerminalRecording struct {
	Schema         int             `json:"schema"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Environment    []string        `json:"environment"`
	Normalizations []string        `json:"normalizations"`
	Events         []TerminalEvent `json:"events"`
}

type TerminalEvent struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Directory      string   `json:"directory"`
	Argv           []string `json:"argv"`
	ExitStatus     int      `json:"exit_status"`
	ExpectedStatus int      `json:"expected_status"`
	Stdout         string   `json:"stdout"`
	Stderr         string   `json:"stderr"`
	Output         string   `json:"output"`
	Capture        string   `json:"capture"`
	Fingerprint    string   `json:"fingerprint"`
}

// Capture labels distinguish the disclosed test substitutions from ordinary
// recorded workflows. A private-DHT capture is never presented as a
// public-Internet capture (bugs.md item 12), and loopback/offline executions
// are always labeled as the local/test variant they are.
const (
	CapturePrivateDHT = "private DHT + private tracker"
	CaptureLoopback   = "loopback (local test)"
)

func (r TerminalRecording) Event(id string) (TerminalEvent, bool) {
	for _, event := range r.Events {
		if event.ID == id {
			return event, true
		}
	}
	return TerminalEvent{}, false
}

func validateTerminalRecording(recording TerminalRecording) error {
	if recording.Schema != 1 || recording.Name == "" || len(recording.Events) == 0 {
		return fmt.Errorf("terminal recording must use schema 1, have a name, and contain events")
	}
	seen := make(map[string]bool)
	for _, event := range recording.Events {
		if event.ID == "" || seen[event.ID] || event.Directory == "" || len(event.Argv) == 0 {
			return fmt.Errorf("terminal event %q has a duplicate ID or missing directory/argv", event.ID)
		}
		seen[event.ID] = true
		if event.ExitStatus != event.ExpectedStatus {
			return fmt.Errorf("terminal event %s exited %d, expected %d", event.ID, event.ExitStatus, event.ExpectedStatus)
		}
		if event.Fingerprint != terminalFingerprint(event) {
			return fmt.Errorf("terminal event %s output does not match its recorded command", event.ID)
		}
	}
	return nil
}

func terminalFingerprint(event TerminalEvent) string {
	event.Fingerprint = ""
	// Output is the display-only merge of stdout and stderr. os/exec copies those
	// pipes concurrently, so their relative order can differ between identical
	// runs. Compare each stream exactly and ignore only the redundant merge.
	event.Output = ""
	// Transfer lines must be normalized before JSON escaping; the final marshal
	// still normalizes dynamic values in every other event field.
	event.Stdout = normalizeTerminalComparison(event.Stdout)
	event.Stderr = normalizeTerminalComparison(event.Stderr)
	data, _ := json.Marshal(event)
	normalized := normalizeTerminalComparison(string(data))
	return fmt.Sprintf("%x", sha256.Sum256([]byte(normalized)))
}

var terminalComparisonPatterns = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`gotp1:[A-Za-z0-9_-]+`), "<packed>"},
	{regexp.MustCompile(`got1[a-z0-9]+`), "<repository>"},
	{regexp.MustCompile(`magnet:\S+`), "<magnet>"},
	// Announced and dialable addresses are host-dependent, including whether a
	// direct public IPv6 address or a router mapping adds another hint. Rendered
	// excerpts retain the captured values; replay compares the output label.
	{regexp.MustCompile(`(?m)^seeders \[[^\n]*$`), "seeders <addrs>"},
	{regexp.MustCompile(`(?m)^swarm: announced at [^\n]+$`), "swarm: announced at <addrs>"},
	// Whether this explanatory line exists depends on the recording host's
	// router and public interfaces. Focused CLI tests pin its exact guidance.
	{regexp.MustCompile(`(?m)^swarm reachability: [^\n]*(?:\n|$)`), ""},
	{regexp.MustCompile(`\[[0-9A-Fa-f:.]+\]:\d+`), "<addr>"},
	{regexp.MustCompile(`(?:\d{1,3}\.){3}\d{1,3}:\d+`), "<addr>"},
	{regexp.MustCompile(`127\.0\.0\.1:[0-9]+`), "127.0.0.1:<port>"},
	{regexp.MustCompile(`got (v[^\\"\n]+|[0-9a-f]{7,64})`), "got <version>"},
	{regexp.MustCompile(`\b[0-9a-f]{7,64}\b`), "<hash>"},
	// Foreground and daemon seeders can split the same transfer between ticks.
	// The recorder waits for reports to settle; comparison ignores that
	// scheduler-dependent report set while the real excerpt retains every line.
	{regexp.MustCompile(`upload <hash> [0-9]+(\\n|\n)?`), ""},
	{regexp.MustCompile(`pid [0-9]+`), "pid <pid>"},
	{regexp.MustCompile(`version [^,\n]+`), "version <version>"},
	{regexp.MustCompile(`uptime [^,\n]+`), "uptime <uptime>"},
	{regexp.MustCompile(`packs [0-9]+ bytes`), "packs <cache-bytes>"},
	{regexp.MustCompile(`total [0-9]+ bytes`), "total <cache-bytes>"},
	{regexp.MustCompile(` {2}bytes [0-9]+`), "  bytes <cache-bytes>"},
	{regexp.MustCompile(`verified downloaded [^;]+; repositories [0-9]+, torrents [0-9]+, peers [0-9]+, announces [0-9]+ \(live [0-9]+\), tracker_announcing [0-9]+`), "verified <transfer-totals>"},
	{regexp.MustCompile(`verified downloaded [0-9]+ bytes, uploaded [0-9]+ bytes`), "verified <repository-transfer-totals>"},
	{regexp.MustCompile(`active peers [0-9]+`), "active peers <count>"},
	// The relay reports how many infohashes it currently routes for this
	// publisher, which grows as the daemon mounts more artifacts.
	{regexp.MustCompile(`registered routes [0-9]+`), "registered routes <count>"},
	// The observability lines report the artifact set the daemon happens to mount,
	// whose chunk archive differs by a byte or two between runs (a stored header,
	// not a behavior): the shape of each line is compared and the counters are
	// not, the same rule the transfer totals above follow.
	{regexp.MustCompile(`(?m)^torrents: [0-9]+ mounted$`), "torrents: <count> mounted"},
	{regexp.MustCompile(`(?m)^  \S+ [^\n]*: [0-9]+/[0-9]+ pieces verified, [0-9]+/[0-9]+ bytes, ([^;\n]*); [0-9]+ peers \([0-9]+ seeders\); up [0-9]+ B, down [0-9]+ B$`), "  <torrent>: <progress>, $1; <peers>; <transfer>"},
	{regexp.MustCompile(`(?m)^    peer [^\n]*$`), "    peer <peer>"},
	{regexp.MustCompile(`(?m)^pieces [0-9]+/[0-9]+ verified`), "pieces <progress> verified"},
}

func normalizeTerminalComparison(text string) string {
	for _, normalization := range terminalComparisonPatterns {
		text = normalization.pattern.ReplaceAllString(text, normalization.replacement)
	}
	return normalizeTransferLines(text)
}

// Transfer cadence is scheduler-dependent. Keep the phase and artifact/source
// label, normalize real counters, and collapse only identical adjacent samples.
func normalizeTransferLines(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	lastTransfer := ""
	for _, line := range lines {
		normalized, transfer := normalizeTransferLine(line)
		if !transfer {
			lastTransfer = ""
			out = append(out, line)
			continue
		}
		if normalized == lastTransfer {
			continue
		}
		lastTransfer = normalized
		out = append(out, normalized)
	}
	return strings.Join(out, "\n")
}

func normalizeTransferLine(line string) (string, bool) {
	artifact := strings.HasPrefix(line, "downloading artifact ")
	tracker := strings.HasPrefix(line, "downloading tracker list ")
	if !artifact && !tracker {
		return line, false
	}
	if index := strings.LastIndex(line, " peers="); index >= 0 {
		line = line[:index]
	}
	if start := strings.LastIndex(line, " ("); start >= 0 {
		if end := strings.Index(line[start:], ")"); end >= 0 && strings.Contains(line[start:start+end], "/") {
			line = line[:start]
		}
	}
	line += " (bytes normalized)"
	if artifact {
		line += " peers=N"
	}
	return line, true
}

func RenderTerminalEvent(event TerminalEvent) string {
	class := "terminal"
	if event.ExpectedStatus != 0 {
		class += " expected-failure"
	}
	var out strings.Builder
	out.WriteString(`<div class="` + class + `" data-terminal-id="` + template.HTMLEscapeString(event.ID) + `" data-expected-status="` + fmt.Sprint(event.ExpectedStatus) + `">`)
	var capture string
	if event.Capture != "" {
		capture = ` · <span class="terminal-capture">capture: ` + template.HTMLEscapeString(event.Capture) + `</span>`
	}
	out.WriteString(`<div class="terminal-meta"><span><strong>` + template.HTMLEscapeString(event.Title) + `</strong> · <code>` + template.HTMLEscapeString(event.ID) + `</code> · ` + template.HTMLEscapeString(event.Directory) + capture + `</span>`)
	out.WriteString(`<button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for ` + template.HTMLEscapeString(event.ID) + `">Copy command</button></div>`)
	out.WriteString(`<pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal ` + template.HTMLEscapeString(event.ID) + `"><code>`)
	renderTerminalCommand(&out, shellCommand(event.Argv))
	renderTerminalOutput(&out, event.Output)
	out.WriteString(`</code></pre>`)
	status := "Expected and actual exit status: " + fmt.Sprint(event.ExitStatus)
	if event.ExpectedStatus != 0 {
		status = "Expected failure; actual exit status: " + fmt.Sprint(event.ExitStatus)
	}
	out.WriteString(`<p class="terminal-status">` + status + `; <span class="terminal-copy-status" aria-live="polite"></span></p>`)
	out.WriteString(`</div>` + "\n")
	return out.String()
}

func renderTerminalCommand(out *strings.Builder, command string) {
	out.WriteString(`<span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">` + TerminalPrompt + `</span> <span class="terminal-command-text">` + template.HTMLEscapeString(command) + `</span></span>` + "\n")
}

func renderTerminalOutput(out *strings.Builder, output string) {
	if output == "" {
		return
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	for _, line := range lines {
		out.WriteString(`<span class="terminal-line terminal-output">` + template.HTMLEscapeString(line) + `</span>` + "\n")
	}
}

// consolePromptCommand reports a line written with a prompt other than the
// POSIX shell one: a PowerShell step. A recorded excerpt never carries those
// prompts, so only console fences and command examples reach it.
func consolePromptCommand(line string) bool {
	for _, prompt := range consolePrompts[1:] {
		if strings.HasPrefix(line, prompt.written) {
			return true
		}
	}
	return false
}

func renderPromptedCommand(out *strings.Builder, line string) {
	prompt, command := splitConsolePrompt(line)
	out.WriteString(`<span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">` + template.HTMLEscapeString(prompt) + `</span> <span class="terminal-command-text">` + template.HTMLEscapeString(command) + `</span></span>` + "\n")
}

func shellCommand(argv []string) string {
	quoted := make([]string, len(argv))
	for i, argument := range argv {
		quoted[i] = shellQuote(argument)
	}
	return strings.Join(quoted, " ")
}

func shellQuote(argument string) string {
	if argument != "" {
		safe := true
		for _, r := range argument {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./:=,@%+-", r) {
				safe = false
				break
			}
		}
		if safe {
			return argument
		}
	}
	return "'" + strings.ReplaceAll(argument, "'", `'"'"'`) + "'"
}

// consolePrompts are the prompt markers a console fence or a literal command
// example may use: a POSIX shell and PowerShell, the two shells got documents.
var consolePrompts = []struct{ written, shown string }{
	{"$ ", "$"},
	{"PS> ", "PS>"},
}

// renderConsoleExample renders one literal command as the command-example
// component an ordinary console fence produces. Tabs use it for steps no
// recording can include — the one-line installers download a release, which the
// hermetic recorder must not do — so the panel still shows a copyable command
// and never invents output for it.
func renderConsoleExample(line string) string {
	prompt, command := splitConsolePrompt(line)
	var out strings.Builder
	out.WriteString(`<div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div>`)
	out.WriteString(`<pre class="terminal-screen" tabindex="0" aria-label="Terminal command example"><code>`)
	out.WriteString(`<span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">` + template.HTMLEscapeString(prompt) + `</span> <span class="terminal-command-text">` + template.HTMLEscapeString(command) + `</span></span>` + "\n")
	out.WriteString(`</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>`)
	return out.String()
}

// splitConsolePrompt separates the prompt an author wrote ahead of a command
// from the command itself, so a PowerShell step shows PS> rather than a shell
// prompt a Windows reader does not type. A line without a written prompt gets
// the ordinary shell prompt.
func splitConsolePrompt(line string) (string, string) {
	trimmed := strings.TrimSpace(line)
	for _, prompt := range consolePrompts {
		if rest, ok := strings.CutPrefix(trimmed, prompt.written); ok {
			return prompt.shown, strings.TrimSpace(rest)
		}
	}
	return "$", trimmed
}

func renderLegacyConsole(console string) string {
	var out strings.Builder
	out.WriteString(`<div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div>`)
	out.WriteString(`<pre class="terminal-screen" tabindex="0" aria-label="Historical terminal excerpt"><code>`)
	continuation := false
	for _, line := range strings.Split(strings.TrimSuffix(console, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "$ "):
			renderTerminalCommand(&out, strings.TrimPrefix(line, "$ "))
			continuation = strings.HasSuffix(line, `\`)
		case consolePromptCommand(line):
			renderPromptedCommand(&out, line)
			continuation = strings.HasSuffix(line, `\`)
		case continuation:
			out.WriteString(`<span class="terminal-line terminal-command terminal-continuation"><span class="terminal-command-text">` + template.HTMLEscapeString(line) + `</span></span>` + "\n")
			continuation = strings.HasSuffix(line, `\`)
		case strings.HasPrefix(strings.TrimSpace(line), "#"):
			out.WriteString(`<span class="terminal-line terminal-comment">` + template.HTMLEscapeString(line) + `</span>` + "\n")
		default:
			out.WriteString(`<span class="terminal-line terminal-output">` + template.HTMLEscapeString(line) + `</span>` + "\n")
		}
	}
	out.WriteString(`</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>` + "\n")
	return out.String()
}
