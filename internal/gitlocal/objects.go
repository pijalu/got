// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/storer"
	"github.com/pijalu/got/internal/gitops"
)

// WalkSmallBlobs visits every blob object reachable from revs whose uncompressed
// size is > 0 and <= maxBytes. Size metadata is checked before opening a reader.
func (b *Backend) WalkSmallBlobs(ctx context.Context, repoDir string, revs []string,
	maxBytes int64, visit func(string, []byte) error,
) error {
	if maxBytes <= 0 || len(revs) == 0 {
		return nil
	}
	ids, err := smallObjectsBySize(ctx, b, repoDir, revs, maxBytes)
	if err != nil {
		return err
	}
	repo, err := openRepository(repoDir)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		content, ok, err := readSmallLocalBlob(repo.Storer, id, maxBytes)
		if err != nil {
			return err
		}
		if ok {
			if err := visit(id, content); err != nil {
				return err
			}
		}
	}
	return nil
}

// smallObjectsBySize filters ReachableObjects through ObjectSizes metadata to
// unique sorted object ids with size > 0 and <= maxBytes.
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

func readSmallLocalBlob(st storer.Storer, id string, maxBytes int64) ([]byte, bool, error) {
	obj, err := st.EncodedObject(plumbing.AnyObject, plumbing.NewHash(id))
	if err != nil {
		return nil, false, fmt.Errorf("read object %s: %w", id, err)
	}
	if obj.Type() != plumbing.BlobObject || obj.Size() <= 0 || obj.Size() > maxBytes {
		return nil, false, nil
	}
	r, err := obj.Reader()
	if err != nil {
		return nil, false, fmt.Errorf("open blob %s: %w", id, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(r, obj.Size()))
	closeErr := r.Close()
	if readErr != nil {
		return nil, false, fmt.Errorf("read blob %s: %w", id, readErr)
	}
	if closeErr != nil {
		return nil, false, fmt.Errorf("close blob %s: %w", id, closeErr)
	}
	if int64(len(data)) != obj.Size() {
		return nil, false, fmt.Errorf("blob %s yielded %d bytes, expected %d", id, len(data), obj.Size())
	}
	return data, true, nil
}

// BlobPaths maps each blob object id in the trees named by revs to its sorted,
// unique slash-separated paths. Submodule gitlinks are skipped.
func (b *Backend) BlobPaths(ctx context.Context, repoDir string, revs []string) (map[string][]string, error) {
	if len(revs) == 0 {
		return map[string][]string{}, nil
	}
	repo, err := openRepository(repoDir)
	if err != nil {
		return nil, err
	}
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
		hash, err := resolveObject(repo.Storer, rev)
		if err != nil {
			return nil, fmt.Errorf("resolve revision %q for blob paths: %w", rev, err)
		}
		treeHash, err := resolveTreeHash(ctx, repo.Storer, hash, 0)
		if err != nil {
			return nil, err
		}
		if err := collectLocalTreePaths(ctx, repo.Storer, treeHash, "", sets); err != nil {
			return nil, err
		}
	}
	return sortedLocalBlobPaths(sets), nil
}

func resolveTreeHash(ctx context.Context, st storer.Storer, hash plumbing.Hash, depth int) (plumbing.Hash, error) {
	if err := ctx.Err(); err != nil {
		return plumbing.ZeroHash, err
	}
	if depth > 16 {
		return plumbing.ZeroHash, fmt.Errorf("tag chain too deep resolving tree from %s", hash)
	}
	obj, err := st.EncodedObject(plumbing.AnyObject, hash)
	if err != nil {
		return plumbing.ZeroHash, fmt.Errorf("read object %s: %w", hash, err)
	}
	switch obj.Type() {
	case plumbing.TreeObject:
		return hash, nil
	case plumbing.CommitObject:
		commit, err := object.GetCommit(st, hash)
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("decode commit %s: %w", hash, err)
		}
		return commit.TreeHash, nil
	case plumbing.TagObject:
		tag, err := object.GetTag(st, hash)
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("decode tag %s: %w", hash, err)
		}
		return resolveTreeHash(ctx, st, tag.Target, depth+1)
	default:
		return plumbing.ZeroHash, fmt.Errorf("object %s is %s, not a tree, commit or tag", hash, obj.Type())
	}
}

func collectLocalTreePaths(ctx context.Context, st storer.Storer, treeHash plumbing.Hash, prefix string,
	sets map[string]map[string]bool,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tree, err := object.GetTree(st, treeHash)
	if err != nil {
		return fmt.Errorf("decode tree %s: %w", treeHash, err)
	}
	for _, entry := range tree.Entries {
		if entry.Mode == filemode.Submodule {
			continue
		}
		entryPath := path.Join(prefix, entry.Name)
		if entry.Mode == filemode.Dir {
			if err := collectLocalTreePaths(ctx, st, entry.Hash, entryPath, sets); err != nil {
				return err
			}
			continue
		}
		oid := entry.Hash.String()
		if sets[oid] == nil {
			sets[oid] = make(map[string]bool)
		}
		sets[oid][entryPath] = true
	}
	return nil
}

func sortedLocalBlobPaths(sets map[string]map[string]bool) map[string][]string {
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
