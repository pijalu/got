// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gitops is the contract between got's publication pipeline and the
// engine that answers Git questions. It holds only types and interfaces, so
// both engines can implement it without importing each other:
//
//   - internal/gitx runs canonical `git` as a subprocess. When git is on PATH
//     it remains the authoritative engine: its bytes are what published
//     artifacts are named after and what interop tests compare against.
//   - internal/gitlocal implements the same operations on go-git, so publish,
//     resolve and clone work on a machine with no git installed at all.
//
// The interface exists because "git is optional" is only true if the code that
// packs, indexes and verifies a repository can be satisfied by something other
// than a `git` binary. See docs/archive/plan.md §3.4 and milestone M18.
package gitops

import (
	"context"
	"errors"
	"io"
)

// ErrNotARepository is the engine-independent missing-repository failure.
var ErrNotARepository = errors.New("not a git repository")

// Repo is a discovered Git repository.
type Repo interface {
	// GitDir is the absolute Git directory (the repository itself when bare).
	GitDir() string
	// Root is the worktree root, or the repository directory itself when bare.
	Root() string
	// Bare reports whether the repository has no worktree.
	Bare() bool
	// PublicRefs reads refs inside the published namespaces and resolves HEAD.
	PublicRefs(ctx context.Context) (*RefSet, error)
}

// RefSet is the published ref state of a repository.
type RefSet struct {
	Head string
	OID  string
	Refs map[string]string
}

// LoggedCommit is one commit plus the objects its first-parent diff introduced.
type LoggedCommit struct {
	// OID is the commit object id.
	OID string
	// Tree is the commit's root tree.
	Tree string
	// Objects lists the new-side object ids of the raw diff: trees along every
	// changed path (including subdirectories) and changed blobs.
	Objects []string
}

// Ops is the set of Git operations got needs, independent of who performs them.
//
// Every method takes explicit repository paths, exactly like the canonical
// runner does, so one engine value can serve a worktree, a staging mirror and a
// verification mirror in the same publication.
type Ops interface {
	// Open discovers the repository containing path and rejects unsupported
	// configurations.
	Open(ctx context.Context, path string) (Repo, error)

	// InitMirror creates an empty bare mirror suitable for installing chunk packs.
	InitMirror(ctx context.Context, dir string) error
	// IndexPack installs one self-contained pack file into repoDir's object
	// database, rejecting a thin pack.
	IndexPack(ctx context.Context, repoDir, packPath string) error
	// ReconcileRefs makes the mirror's published refs exactly match want and
	// points HEAD at headRef.
	ReconcileRefs(ctx context.Context, mirrorDir, headRef string, want map[string]string) error
	// CurrentRefs lists published refs in repoDir.
	CurrentRefs(ctx context.Context, repoDir string) (map[string]string, error)
	// Fsck verifies object and ref integrity of a repository.
	Fsck(ctx context.Context, repoDir string) error
	// IsAncestor reports whether ancestor is contained in descendant's
	// history in repoDir: true when the ref moved by adding commits only.
	IsAncestor(ctx context.Context, repoDir, ancestor, descendant string) (bool, error)

	// ReachableObjects lists every object reachable from revs.
	ReachableObjects(ctx context.Context, repoDir string, revs []string) ([]string, error)
	// LogIntroduced reports, per commit reachable from revs, the objects its
	// first-parent diff introduced, parents before children.
	LogIntroduced(ctx context.Context, repoDir string, revs []string) ([]LoggedCommit, error)
	// ObjectSizes maps object ids to their uncompressed sizes.
	ObjectSizes(ctx context.Context, repoDir string, ids []string) (map[string]int64, error)
	// WalkSmallBlobs visits each distinct blob object reachable from revs whose
	// uncompressed size is > 0 and <= maxBytes. Size metadata is checked before
	// reading any blob body, and non-blob objects are never passed to visit.
	// Returning an error from visit stops the walk and returns that error.
	WalkSmallBlobs(ctx context.Context, repoDir string, revs []string, maxBytes int64, visit func(oid string, content []byte) error) error
	// BlobPaths maps blob object ids to their sorted, deduplicated, slash-separated
	// file paths in the trees named by revs (peeling annotated tags as ls-tree does).
	BlobPaths(ctx context.Context, repoDir string, revs []string) (map[string][]string, error)
	// PackObjects writes a self-contained pack of exactly ids to out.
	PackObjects(ctx context.Context, repoDir string, out io.Writer, ids []string) error
}
