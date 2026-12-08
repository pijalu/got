// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/gitlocal"
)

// This file is the last step of a lifecycle that starts with `got clone`: bringing
// an existing working copy up to a snapshot that has already been fetched and
// verified. It is deliberately separate from the verification path — nothing here
// decides what is trustworthy, it only moves bytes that passed every check into the
// repository the user works in.
//
// The alternative, re-running `got clone`, cannot do this: cloning into an existing
// directory fails, which is the behaviour canonical git has too. So an update needs
// its own verb, and it has to work with no `git` binary, because a clone made by got
// must stay usable without one.

// applyResult describes what an update did to a working copy.
type applyResult struct {
	// Ref is the branch that moved, e.g. "refs/heads/main".
	Ref string
	// From and To are the commit ids before and after; equal when nothing moved.
	From string
	To   string
	// Merged reports that the update created a merge commit instead of
	// fast-forwarding (pull --merge).
	Merged bool
	// UpToDate reports that the working copy already had this snapshot.
	UpToDate bool
}

// applyMirror brings the working copy at worktreeDir up to the verified mirror at
// mirrorDir, fast-forwarding the checked-out branch — or, with merge set,
// creating a merge commit when the histories have diverged.
//
// The objects travel as one pack built from the mirror and installed into the
// working repository — the same primitives the mirror itself is assembled with.
// A fast-forward keeps the merge-commit-free shape a plain pull has always had;
// a divergent branch without merge set is refused with the remedies named, and
// with merge set it becomes a merge commit the next publish distributes.
func applyMirror(ctx context.Context, mirrorDir, worktreeDir, remote string, merge bool) (applyResult, error) {
	runner, err := gitengine.Open(ctx)
	if err != nil {
		return applyResult{}, err
	}
	repo, err := gitlocal.Open(worktreeDir)
	if err != nil {
		return applyResult{}, err
	}
	branch, wantRef, target, from, mirrorRefs, err := snapshotTarget(ctx, runner, repo, mirrorDir, worktreeDir)
	if err != nil {
		return applyResult{}, err
	}
	revs := make([]string, 0, len(mirrorRefs))
	for _, oid := range mirrorRefs {
		revs = append(revs, oid)
	}
	sort.Strings(revs)
	if err := installObjects(ctx, runner, mirrorDir, repo.Path(), revs); err != nil {
		return applyResult{}, err
	}
	// Synchronize every published head and tag before deciding whether the
	// checked-out branch can move. Even an up-to-date or divergent main must not
	// hide a new branch or tag, and the rebase remedy needs its selected tip now.
	if err := repo.RecordRemoteRefs(remote, mirrorRefs); err != nil {
		return applyResult{}, err
	}
	if from == target {
		return applyResult{Ref: wantRef, From: from, To: target, UpToDate: true}, nil
	}
	if merge {
		return mergeSnapshot(repo, remote, branch, wantRef, from)
	}
	return fastForwardSnapshot(repo, remote, target, wantRef, from)
}

// snapshotTarget locates what an update moves the working copy to: the branch
// checked out, its ref name, the snapshot's tip for that branch, and where the
// branch is now. A detached HEAD or a snapshot without the branch is refused
// before anything moves.
func snapshotTarget(ctx context.Context, runner *gitengine.Engine, repo *gitlocal.Repo, mirrorDir, worktreeDir string) (branch, wantRef, target, from string, mirrorRefs map[string]string, err error) {
	branch, err = repo.CurrentBranch()
	if err != nil {
		return "", "", "", "", nil, err
	}
	if branch == "" {
		return "", "", "", "", nil, fmt.Errorf("update %s: HEAD is detached; check out the branch to update", worktreeDir)
	}
	wantRef = "refs/heads/" + branch
	mirrorRefs, err = runner.CurrentRefs(ctx, mirrorDir)
	if err != nil {
		return "", "", "", "", nil, err
	}
	var ok bool
	target, ok = mirrorRefs[wantRef]
	if !ok {
		return "", "", "", "", nil, fmt.Errorf("update %s: the snapshot has no %s (it publishes %s)",
			worktreeDir, wantRef, refNames(mirrorRefs))
	}
	from, err = repo.BranchCommit(branch)
	if err != nil {
		return "", "", "", "", nil, err
	}
	return branch, wantRef, target, from, mirrorRefs, nil
}

// mergeSnapshot merges the selected remote tip into the branch, the way `git
// pull --merge` does. The remote-tracking ref was recorded by the caller, so
// the merge resolves it like git does and the commit message names the selected
// remote's branch.
func mergeSnapshot(repo *gitlocal.Repo, remote, branch, wantRef, from string) (applyResult, error) {
	result, err := repo.Merge("refs/remotes/" + remote + "/" + branch)
	if err != nil {
		return applyResult{}, err
	}
	if result.UpToDate {
		return applyResult{Ref: wantRef, From: from, To: result.To, UpToDate: true}, nil
	}
	return applyResult{Ref: wantRef, From: from, To: result.To, Merged: !result.FastForward}, nil
}

// fastForwardSnapshot moves the branch to the snapshot's tip when that move
// only adds commits, and refuses a diverged branch with the remedies a pull
// can offer: --merge here, or a rebase against the tip the refusal recorded.
func fastForwardSnapshot(repo *gitlocal.Repo, remote, target, wantRef, from string) (applyResult, error) {
	result, err := repo.MergeFastForward(target)
	if err != nil {
		var diverged *gitlocal.NotFastForwardError
		if errors.As(err, &diverged) {
			return applyResult{}, divergenceError(remote, diverged.Branch)
		}
		return applyResult{}, err
	}
	if result.UpToDate {
		// The snapshot tip is already contained in the local branch — the
		// shape a `got pull --merge` leaves behind — so nothing moves and
		// the report must say up to date, not pretend a fast-forward happened.
		return applyResult{Ref: wantRef, From: from, To: from, UpToDate: true}, nil
	}
	return applyResult{Ref: wantRef, From: from, To: result.To}, nil
}

func divergenceError(remote, branch string) error {
	if remote == "origin" {
		return fmt.Errorf("%s and the snapshot have diverged; run 'got pull --merge' to create a merge commit, or 'got rebase' to replay %s onto it", branch, branch)
	}
	return fmt.Errorf("%s and the snapshot have diverged; run 'got pull %s --merge' to create a merge commit, or 'got rebase refs/remotes/%s/%s' to replay %s onto it",
		branch, remote, remote, branch, branch)
}

// installObjects copies every object reachable from the published refs into
// the working repository's object database. Objects already present are
// rewritten by git's own index-pack path, which is idempotent by content address.
func installObjects(ctx context.Context, runner *gitengine.Engine, mirrorDir, worktreeDir string, revs []string) error {
	ids, err := runner.ReachableObjects(ctx, mirrorDir, revs)
	if err != nil {
		return err
	}
	pack, err := os.CreateTemp("", "got-update-*.pack")
	if err != nil {
		return fmt.Errorf("create pack for the update: %w", err)
	}
	path := pack.Name()
	defer func() { _ = os.Remove(path) }()
	if err := runner.PackObjects(ctx, mirrorDir, pack, ids); err != nil {
		_ = pack.Close()
		return err
	}
	if err := pack.Close(); err != nil {
		return fmt.Errorf("close pack for the update: %w", err)
	}
	if err := runner.IndexPack(ctx, worktreeDir, path); err != nil {
		return fmt.Errorf("install the snapshot's objects into %s: %w", worktreeDir, err)
	}
	return nil
}

// refNames lists refs for an error that has to say what the snapshot does publish.
func refNames(refs map[string]string) string {
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	if len(names) == 0 {
		return "no refs"
	}
	return fmt.Sprintf("%v", names)
}
