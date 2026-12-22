// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Error-literal audit rules (deterministic so docs authors know what passes):
//
//   - Corpus: every non-test .go file under cmd/ and internal/ plus every .proto
//     file under proto/. Indexed entries are each file's text, each unquoted AST
//     string literal (including constant `"a" + "b"` concatenations), and each
//     literal segment obtained by splitting those literals on printf `%` verbs
//     (so format fragments around `%s`/`%q`/`%d` are indexed individually).
//     Every entry is whitespace-collapsed and entries are joined with NUL, which
//     cannot occur in a doc literal, so a match can never span two unrelated
//     literals or files by accident.
//   - Extraction: pipe tables whose header row has a column containing `symptom`,
//     `error`, `message`, or `refusal` contribute backticked spans from those
//     columns; docs/troubleshooting.md (which has no tables) also contributes
//     multi-word error/warning spans in prose outside code fences. Flags and
//     command invocations (`got <subcommand>` / `git <subcommand>` without error
//     keywords) and explicitly named non-got shell/stdlib diagnostics are skipped.
//   - Matching: a literal (or the text after the CLI's stderr `got: ` prefix)
//     passes when it is an exact substring of a corpus entry, or when split on
//     `<...>`, `…`, or `...` placeholders every fixed fragment of at least 4
//     letters/digits appears in the corpus. `"(...)"` and `"…"` are treated as
//     placeholders. A fragment that starts with a real sentinel error message
//     (from `errors.New("...")`) followed by `:` is checked against the remainder
//     of that fragment too, matching `fmt.Errorf("%w: detail ...", err)` wrapping.
//     Docs should put `<name>` or `…` around variable values (`%s`, `%q`, `%d`)
//     rather than pasting one example value as if it were fixed message text.

var (
	formatVerbPattern    = regexp.MustCompile(`%[-+#0-9.]*[a-zA-Z]`)
	placeholderPattern   = regexp.MustCompile(`<[^<>]+>|…|\.\.\.`)
	backtickSpanPattern  = regexp.MustCompile("`([^`]+)`")
	commandErrorKeywords = []string{" needs ", " requires ", " refused", " cannot ", " failed"}
	proseErrorMarkers    = []string{": ", " needs ", " requires ", "refused", "failed", "rollback", "must not", "; "}
	// Diagnostics produced by a POSIX shell or by Go's os/exec for a missing git
	// binary / helper — emitted outside got's own source files.
	externalShellLiterals = map[string]bool{
		"git: command not found": true, // POSIX shell diagnostic quoted for plain git push
		"command not found: git": true, // shell diagnostic spelling
		// os/exec exec.Error for exec.LookPath("git-remote-got") failure:
		`exec: "git-remote-got": executable file not found in $PATH`: true,
	}
)

type errorSourceIndex struct {
	corpus    string
	sentinels []string
}

func buildErrorSourceIndex(t *testing.T) errorSourceIndex {
	t.Helper()
	var entries []string
	litSet := make(map[string]bool)
	sentSet := make(map[string]bool)
	collectSourceEntries(t, []string{"cmd", "internal"}, ".go", true, &entries, litSet, sentSet)
	collectSourceEntries(t, []string{"proto"}, ".proto", false, &entries, nil, nil)
	entries = appendLiteralSegments(entries, litSet)
	sentinels := make([]string, 0, len(sentSet))
	for s := range sentSet {
		sentinels = append(sentinels, s)
	}
	// Longest sentinel first so a shorter sentinel cannot cut a longer prefix.
	sort.Slice(sentinels, func(i, j int) bool { return len(sentinels[i]) > len(sentinels[j]) })
	return errorSourceIndex{corpus: strings.Join(entries, "\x00"), sentinels: sentinels}
}

func collectSourceEntries(t *testing.T, dirs []string, suffix string, skipTests bool, entries *[]string, litSet, sentSet map[string]bool) {
	t.Helper()
	for _, file := range collectAuditFiles(t, dirs, suffix, skipTests) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		*entries = append(*entries, collapseSpace(string(data)))
		if litSet == nil {
			continue
		}
		lits, sents := goSourceStrings(t, file)
		for _, lit := range lits {
			litSet[lit] = true
		}
		for _, s := range sents {
			sentSet[s] = true
		}
	}
}

func appendLiteralSegments(entries []string, litSet map[string]bool) []string {
	for lit := range litSet {
		entries = append(entries, lit)
		for _, seg := range formatVerbPattern.Split(lit, -1) {
			if s := collapseSpace(seg); s != "" {
				entries = append(entries, s)
			}
		}
	}
	return entries
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func collectAuditFiles(t *testing.T, dirs []string, suffix string, skipTests bool) []string {
	t.Helper()
	root := filepath.Clean("../..")
	var files []string
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				return walkErr
			}
			if !strings.HasSuffix(path, suffix) || (skipTests && strings.HasSuffix(path, "_test.go")) {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	return files
}

func goSourceStrings(t *testing.T, path string) (lits, sentinels []string) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		collectASTStrings(n, &lits, &sentinels)
		return true
	})
	return lits, sentinels
}

func collectASTStrings(n ast.Node, lits, sentinels *[]string) {
	if expr, ok := n.(ast.Expr); ok {
		if s, ok := constStringValue(expr); ok {
			clean := collapseSpace(s)
			if clean != "" && utf8.ValidString(clean) {
				*lits = append(*lits, clean)
			}
		}
	}
	if s, ok := errorsNewArg(n); ok {
		if clean := collapseSpace(s); clean != "" && utf8.ValidString(clean) {
			*sentinels = append(*sentinels, clean)
		}
	}
}

func errorsNewArg(n ast.Node) (string, bool) {
	ce, ok := n.(*ast.CallExpr)
	if !ok || len(ce.Args) != 1 {
		return "", false
	}
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "New" {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "errors" {
		return "", false
	}
	bl, ok := ce.Args[0].(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(bl.Value)
	return s, err == nil
}

func constStringValue(expr ast.Expr) (string, bool) {
	switch node := expr.(type) {
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			return "", false
		}
		value, err := strconv.Unquote(node.Value)
		return value, err == nil
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return "", false
		}
		left, okL := constStringValue(node.X)
		right, okR := constStringValue(node.Y)
		return left + right, okL && okR
	case *ast.ParenExpr:
		return constStringValue(node.X)
	default:
		return "", false
	}
}

func alnumCount(s string) int {
	count := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			count++
		}
	}
	return count
}

func (idx errorSourceIndex) contains(s string) bool {
	return s != "" && strings.Contains(idx.corpus, s)
}

func (idx errorSourceIndex) matches(literal string) bool {
	lit := collapseSpace(literal)
	lit = strings.ReplaceAll(lit, `"…"`, "…")
	lit = strings.ReplaceAll(lit, "(...)", "…")
	if externalShellLiterals[lit] {
		return true
	}
	candidates := []string{lit}
	if rest, ok := strings.CutPrefix(lit, "got: "); ok {
		candidates = append(candidates, rest)
	}
	for _, c := range candidates {
		if idx.matchesCandidate(c) {
			return true
		}
	}
	return false
}

func (idx errorSourceIndex) matchesCandidate(c string) bool {
	if idx.contains(c) {
		return true
	}
	var substantive []string
	for _, raw := range placeholderPattern.Split(c, -1) {
		if frag := collapseSpace(raw); alnumCount(frag) >= 4 {
			substantive = append(substantive, frag)
		}
	}
	if len(substantive) == 0 {
		return false
	}
	for _, frag := range substantive {
		if !idx.fragmentMatches(frag) {
			return false
		}
	}
	return true
}

func (idx errorSourceIndex) fragmentMatches(frag string) bool {
	for range 3 {
		if idx.contains(frag) {
			return true
		}
		rest, ok := idx.stripSentinelPrefix(frag)
		if !ok {
			return false
		}
		frag = rest
	}
	return idx.contains(frag)
}

func (idx errorSourceIndex) stripSentinelPrefix(frag string) (string, bool) {
	for _, s := range idx.sentinels {
		if rest, ok := strings.CutPrefix(frag, s+":"); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

func checkErrorLiterals(doc string, lits []string, idx errorSourceIndex) error {
	var missing []string
	for _, lit := range lits {
		if !idx.matches(lit) {
			missing = append(missing, strconv.Quote(lit))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s documents error literal(s) missing from non-test Go/proto source: %s", doc, strings.Join(missing, ", "))
	}
	return nil
}

func docErrorLiterals(name, text string) []string {
	lits := tableErrorLiterals(text)
	if name == "docs/troubleshooting.md" {
		lits = append(lits, proseErrorLiterals(text)...)
	}
	seen := make(map[string]bool)
	out := lits[:0]
	for _, lit := range lits {
		if !seen[lit] {
			seen[lit] = true
			out = append(out, lit)
		}
	}
	return out
}

func tableErrorLiterals(markdown string) []string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var lits []string
	for i := 0; i+1 < len(lines); {
		if !isMarkdownTableStart(lines[i], lines[i+1]) {
			i++
			continue
		}
		cols := errorTableColumns(splitMarkdownRow(lines[i]))
		j := i + 2
		for j < len(lines) && isMarkdownTableRow(lines[j]) {
			lits = appendRowErrorLiterals(lits, lines[j], cols)
			j++
		}
		i = j
	}
	return lits
}

func isMarkdownTableStart(line, next string) bool {
	return isMarkdownTableRow(line) && isTableDelimiter(next)
}

func isMarkdownTableRow(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "|")
}

func isTableDelimiter(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") || !strings.Contains(trimmed, "-") {
		return false
	}
	for _, cell := range splitMarkdownRow(trimmed) {
		if cell == "" || strings.Trim(cell, ":-") != "" {
			return false
		}
	}
	return true
}

func splitMarkdownRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	parts := strings.Split(trimmed, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func errorTableColumns(header []string) []int {
	var cols []int
	for i, h := range header {
		low := strings.ToLower(h)
		if containsAnyString(low, []string{"symptom", "error", "message", "refusal"}) {
			cols = append(cols, i)
		}
	}
	return cols
}

func appendRowErrorLiterals(lits []string, row string, cols []int) []string {
	cells := splitMarkdownRow(row)
	for _, col := range cols {
		if col >= len(cells) {
			continue
		}
		for _, match := range backtickSpanPattern.FindAllStringSubmatch(cells[col], -1) {
			span := collapseSpace(match[1])
			if span != "" && !skipErrorSpan(span) {
				lits = append(lits, span)
			}
		}
	}
	return lits
}

func skipErrorSpan(s string) bool {
	if strings.HasPrefix(s, "-") || externalShellLiterals[s] || strings.HasPrefix(s, "flag provided but not defined: -") {
		return true
	}
	return isCommandInvocationSpan(s)
}

func isCommandInvocationSpan(s string) bool {
	if !strings.HasPrefix(s, "got ") && !strings.HasPrefix(s, "git ") {
		return false
	}
	padded := " " + strings.ToLower(s) + " "
	return !containsAnyString(padded, commandErrorKeywords)
}

func proseErrorLiterals(markdown string) []string {
	text := withoutCodeFences(strings.ReplaceAll(markdown, "\r\n", "\n"))
	var lits []string
	for _, para := range strings.Split(text, "\n\n") {
		flat := collapseSpace(para)
		for _, match := range backtickSpanPattern.FindAllStringSubmatch(flat, -1) {
			span := strings.TrimSpace(match[1])
			if !skipProseErrorSpan(span) {
				lits = append(lits, span)
			}
		}
	}
	return lits
}

func withoutCodeFences(markdown string) string {
	var out strings.Builder
	inFence := false
	for _, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			out.WriteByte('\n')
			continue
		}
		if !inFence {
			out.WriteString(line)
		}
		out.WriteByte('\n')
	}
	return out.String()
}

func skipProseErrorSpan(s string) bool {
	if skipErrorSpan(s) || !strings.Contains(s, " ") || strings.HasPrefix(s, "got ") {
		return true
	}
	for _, prefix := range []string{"GOT_", "$", "~/", "./"} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return !containsAnyString(s, proseErrorMarkers)
}

func containsAnyString(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
