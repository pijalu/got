// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gitx"
)

// scpLikeURL matches Git's scp-like ssh syntax, user@host:path, which carries
// no scheme to route on.
var scpLikeURL = regexp.MustCompile(`^[A-Za-z0-9._~-]+@[A-Za-z0-9._-]+:`)

// plainGitURL reports whether a locator is a URL Git itself fetches — an
// https, ssh, git or file:// remote, or the scp-like user@host:path form. Such
// a remote carries no beacon, so the pull goes through canonical Git's own
// fetch; every beacon locator (pointer, magnet, packed link, torrent file,
// repository id) resolves through the disk-first rules of the beacon path
// instead. A bare path is never a Git URL here: the disk wins, and a path that
// names no pointer fails there with the remedy.
func plainGitURL(locator string) bool {
	if scpLikeURL.MatchString(locator) {
		return true
	}
	for _, scheme := range []string{"http://", "https://", "ssh://", "git://", "file://"} {
		if strings.HasPrefix(locator, scheme) {
			return true
		}
	}
	return false
}

// pullFromGitURL brings the working copy up to date from a remote whose URL is
// an ordinary Git URL, the way `git pull` does: canonical Git fetches with the
// remote's own refspec — tracking heads under refs/remotes/REMOTE/, tags
// auto-followed into the shared tag namespace, deleted heads pruned — and the
// checked-out branch fast-forwards, or merges with --merge. Got adds one
// thing on top: the remote's tags are also mirrored under
// refs/remotes/REMOTE/tags/, so which remote published a tag stays a ref
// lookup rather than an inference.
//
// Canonical Git does the transfer because the URL is its contract: credentials,
// ssh configuration and proxies behave exactly as they do for git fetch. On a
// machine without a git binary the pull is refused with the beacon remedy,
// since the beacon path is the one that works without Git.
func pullFromGitURL(ctx context.Context, repo *gitlocal.Repo, remote string, merge bool) error {
	runner, err := gitx.New(ctx)
	if err != nil {
		return fmt.Errorf("pull %s: its URL is an ordinary Git remote, which needs git on PATH (%v); "+
			"or point the remote at a got beacon: got remote set-url %s got::<locator>", remote, err, remote)
	}
	if err := runner.Run(ctx, repo.Path(), "fetch", "--prune", remote); err != nil {
		return fmt.Errorf("pull %s: %w", remote, err)
	}
	tags, err := remoteTags(ctx, runner, repo.Path(), remote)
	if err != nil {
		return err
	}
	if err := repo.MirrorRemoteTags(remote, tags); err != nil {
		return err
	}
	branch, err := repo.CurrentBranch()
	if err != nil {
		return err
	}
	if branch == "" {
		return fmt.Errorf("pull %s: HEAD is detached; check out the branch to update", remote)
	}
	target := "refs/remotes/" + remote + "/" + branch
	if _, err := repo.ResolveCommit(target); err != nil {
		return fmt.Errorf("pull %s: the remote has no %s branch", remote, branch)
	}
	from, err := repo.BranchCommit(branch)
	if err != nil {
		return err
	}
	wantRef := "refs/heads/" + branch
	var applied applyResult
	if merge {
		applied, err = mergeSnapshot(repo, remote, branch, wantRef, from)
	} else {
		applied, err = fastForwardSnapshot(repo, remote, target, wantRef, from)
	}
	if err != nil {
		return err
	}
	reportPull(applied)
	return nil
}

// remoteTags lists the tags the remote publishes, as the refs/tags/ name and
// the object id Git records for it. The peeled ^{} entries ls-remote adds for
// annotated tags are skipped: the mirror must hold the same id as the shared
// tag Git's fetch wrote, which is the tag object itself.
func remoteTags(ctx context.Context, runner *gitx.Runner, dir, remote string) (map[string]string, error) {
	out, err := runner.Output(ctx, dir, "ls-remote", "--tags", remote)
	if err != nil {
		return nil, fmt.Errorf("pull %s: list its tags: %w", remote, err)
	}
	tags := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		hash, name, ok := strings.Cut(line, "\t")
		if !ok || strings.HasSuffix(name, "^{}") {
			continue
		}
		tags[name] = hash
	}
	return tags, nil
}
