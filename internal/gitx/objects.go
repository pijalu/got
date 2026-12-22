// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitx

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/refs"
)

// WalkSmallBlobs visits every blob object reachable from revs whose uncompressed
// size is > 0 and <= maxBytes. ObjectSizes metadata selects candidates before any
// body is read, and cat-file's own type header skips non-blobs (trees, commits,
// annotated tags) by discarding their bounded bytes without allocating for them.
func (r *Runner) WalkSmallBlobs(ctx context.Context, repoDir string, revs []string,
	maxBytes int64, visit func(string, []byte) error,
) error {
	if maxBytes <= 0 || len(revs) == 0 {
		return nil
	}
	ids, err := smallObjectsBySize(ctx, r, repoDir, revs, maxBytes)
	if err != nil || len(ids) == 0 {
		return err
	}
	cmd := exec.CommandContext(ctx, r.Git, "cat-file", "--batch")
	cmd.Dir = repoDir
	cmd.Env = Env()
	cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open cat-file batch output: %w", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start cat-file batch: %w", err)
	}
	if walkErr := consumeCatBatch(bufio.NewReaderSize(stdout, 64<<10), len(ids), maxBytes, visit); walkErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return walkErr
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("read small blobs: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// smallObjectsBySize lists sorted, deduplicated object ids whose metadata size
// is > 0 and <= maxBytes. Both engines share the same selection rule.
func smallObjectsBySize(ctx context.Context, ops gitops.Ops, repoDir string, revs []string, maxBytes int64) ([]string, error) {
	objects, err := ops.ReachableObjects(ctx, repoDir, revs)
	if err != nil {
		return nil, err
	}
	sizes, err := ops.ObjectSizes(ctx, repoDir, objects)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var ids []string
	for _, id := range objects {
		size, ok := sizes[id]
		if !ok || size <= 0 || size > maxBytes || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

func consumeCatBatch(br *bufio.Reader, count int, maxBytes int64, visit func(string, []byte) error) error {
	for i := 0; i < count; i++ {
		if err := consumeOneCatEntry(br, maxBytes, visit); err != nil {
			return err
		}
	}
	return nil
}

func consumeOneCatEntry(br *bufio.Reader, maxBytes int64, visit func(string, []byte) error) error {
	header, err := br.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read cat-file batch header: %w", err)
	}
	fields := strings.Fields(header)
	if len(fields) != 3 || !refs.ValidOID(fields[0]) {
		return fmt.Errorf("unexpected cat-file batch header %q", strings.TrimRight(header, "\n"))
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size < 0 {
		return fmt.Errorf("invalid object size in cat-file header %q", strings.TrimRight(header, "\n"))
	}
	if fields[1] != "blob" || size == 0 || size > maxBytes {
		if _, err := io.CopyN(io.Discard, br, size+1); err != nil {
			return fmt.Errorf("skip non-blob object %s: %w", fields[0], err)
		}
		return nil
	}
	raw := make([]byte, size+1)
	if _, err := io.ReadFull(br, raw); err != nil {
		return fmt.Errorf("read blob %s body: %w", fields[0], err)
	}
	if raw[size] != '\n' {
		return fmt.Errorf("blob %s body not followed by newline", fields[0])
	}
	return visit(fields[0], raw[:size])
}

// BlobPaths maps each blob object id in the trees named by revs to its sorted,
// unique slash-separated paths. Submodule gitlinks (type commit) are skipped.
func (r *Runner) BlobPaths(ctx context.Context, repoDir string, revs []string) (map[string][]string, error) {
	sets := make(map[string]map[string]bool)
	seenRev := make(map[string]bool)
	for _, rev := range revs {
		if rev == "" || strings.HasPrefix(rev, "-") {
			return nil, fmt.Errorf("blob paths: invalid revision %q", rev)
		}
		if seenRev[rev] {
			continue
		}
		seenRev[rev] = true
		out, err := r.Output(ctx, repoDir, "ls-tree", "-r", "-z", "--full-tree", rev)
		if err != nil {
			return nil, err
		}
		if err := collectLSTreePaths(out, sets); err != nil {
			return nil, err
		}
	}
	return sortedBlobPaths(sets), nil
}

func collectLSTreePaths(out []byte, sets map[string]map[string]bool) error {
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok {
			return fmt.Errorf("unexpected ls-tree entry %q", rec)
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 || !refs.ValidOID(fields[2]) {
			return fmt.Errorf("unexpected ls-tree header %q", meta)
		}
		if fields[1] != "blob" {
			continue
		}
		addBlobPath(sets, fields[2], path)
	}
	return nil
}

func addBlobPath(sets map[string]map[string]bool, oid, path string) {
	if sets[oid] == nil {
		sets[oid] = make(map[string]bool)
	}
	sets[oid][path] = true
}

func sortedBlobPaths(sets map[string]map[string]bool) map[string][]string {
	out := make(map[string][]string, len(sets))
	for oid, set := range sets {
		paths := make([]string, 0, len(set))
		for p := range set {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		out[oid] = paths
	}
	return out
}
