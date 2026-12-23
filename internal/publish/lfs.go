// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/gitops"
)

// MaxLFSPointerBytes bounds how large a Git blob may be to hold an LFS v1
// pointer. Real pointers are under 1024 bytes; size metadata bounds the scan.
const MaxLFSPointerBytes = 4096

// maxReportedLFSLabels caps how many offending labels appear inline.
const maxReportedLFSLabels = 20

const lfsPointerVersionLine = "version https://git-lfs.github.com/spec/v1"
const lfsOIDPrefix = "oid sha256:"

// ErrLFSPointers reports Git LFS pointer blobs reachable from published refs.
var ErrLFSPointers = errors.New("git lfs pointer blobs are not transferred by got")

// LFSPointerError describes a refused publication containing LFS pointer blobs.
// Paths holds offending repository paths (plus "oid <hex>" for blobs present
// only in older history, absent from current ref-tip trees). Total counts the
// distinct offending blob objects.
type LFSPointerError struct {
	Paths []string
	Total int
}

// Error formats the refusal with offending paths and the explicit remedy.
func (e *LFSPointerError) Error() string {
	return fmt.Sprintf("publish refused: repository contains Git LFS pointer blobs that got does not transfer (paths: %s); fetch LFS objects outside got or use got publish --allow-lfs-pointers if publishing pointer stubs is intentional",
		e.previewLabels())
}

// Unwrap matches ErrLFSPointers through errors.Is.
func (e *LFSPointerError) Unwrap() error { return ErrLFSPointers }

func (e *LFSPointerError) previewLabels() string {
	shown := e.Paths
	if len(shown) > maxReportedLFSLabels {
		shown = shown[:maxReportedLFSLabels]
	}
	joined := strings.Join(shown, ", ")
	if len(e.Paths) > maxReportedLFSLabels {
		joined += fmt.Sprintf(", and %d more", len(e.Paths)-maxReportedLFSLabels)
	}
	return joined
}

// ParsePointer reports whether b is a canonical Git LFS v1 pointer blob and
// returns its declared size. The strict three-line header is required:
// line 1 exact spec URL, line 2 "oid sha256:" + 64 lowercase hex digits,
// line 3 "size " + non-negative decimal integer; LF or CRLF line endings and
// an optional trailing newline are accepted, and only non-empty "ext-..."
// extension lines may follow. Blobs larger than MaxLFSPointerBytes are rejected
// without parsing.
func ParsePointer(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > MaxLFSPointerBytes {
		return 0, false
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	if len(lines) < 3 || lines[0] != lfsPointerVersionLine || !validLFSOIDLine(lines[1]) {
		return 0, false
	}
	size, ok := parseLFSSizeLine(lines[2])
	if !ok {
		return 0, false
	}
	for _, line := range lines[3:] {
		if !strings.HasPrefix(line, "ext-") || len(line) <= len("ext-") {
			return 0, false
		}
	}
	return size, true
}

func validLFSOIDLine(line string) bool {
	if !strings.HasPrefix(line, lfsOIDPrefix) || len(line) != len(lfsOIDPrefix)+64 {
		return false
	}
	for i := len(lfsOIDPrefix); i < len(line); i++ {
		c := line[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func parseLFSSizeLine(line string) (int64, bool) {
	digits, ok := strings.CutPrefix(line, "size ")
	if !ok || digits == "" {
		return 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}
	size, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || size < 0 {
		return 0, false
	}
	return size, true
}

// checkLFSPointers scans blobs reachable from published refs (the object set
// packed into published chunks) through the engine-independent gitops.Ops
// contract. Default mode returns *LFSPointerError before staging; allow=true
// proceeds and emits a warning on the caller's warning callback or stderr.
func checkLFSPointers(ctx context.Context, runner gitops.Ops, repoDir string, publishedRefs map[string]string,
	opts Options,
) error {
	revs := lfsSortedRefNames(publishedRefs)
	if len(revs) == 0 {
		return nil
	}
	hits := make(map[string]bool)
	err := runner.WalkSmallBlobs(ctx, repoDir, revs, MaxLFSPointerBytes, func(oid string, content []byte) error {
		if _, ok := ParsePointer(content); ok {
			hits[oid] = true
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("scan published blobs for git lfs pointers: %w", err)
	}
	if len(hits) == 0 {
		return nil
	}
	lfsErr, err := buildLFSPointerError(ctx, runner, repoDir, revs, hits)
	if err != nil {
		return err
	}
	if opts.AllowLFSPointers {
		emitLFSOptInWarning(lfsErr, opts.Warn)
		return nil
	}
	return lfsErr
}

func buildLFSPointerError(ctx context.Context, runner gitops.Ops, repoDir string, revs []string,
	hits map[string]bool,
) (*LFSPointerError, error) {
	pathsByOID, err := runner.BlobPaths(ctx, repoDir, revs)
	if err != nil {
		return nil, fmt.Errorf("map lfs pointer blobs to paths: %w", err)
	}
	labelSet := make(map[string]bool)
	for oid := range hits {
		paths := pathsByOID[oid]
		if len(paths) == 0 {
			labelSet["oid "+oid] = true
			continue
		}
		for _, p := range paths {
			labelSet[p] = true
		}
	}
	labels := make([]string, 0, len(labelSet))
	for label := range labelSet {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	return &LFSPointerError{Paths: labels, Total: len(hits)}, nil
}

func emitLFSOptInWarning(lfsErr *LFSPointerError, warn func(string)) {
	msg := fmt.Sprintf("warning: publishing %d Git LFS pointer blob(s) as pointer stubs without their LFS payloads (paths: %s); got does not transfer LFS objects and clones receive pointer files",
		lfsErr.Total, lfsErr.previewLabels())
	if warn != nil {
		warn(msg)
		return
	}
	fmt.Fprintf(os.Stderr, "got: %s\n", msg)
}

func lfsSortedRefNames(refsMap map[string]string) []string {
	names := make([]string, 0, len(refsMap))
	for name := range refsMap {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
