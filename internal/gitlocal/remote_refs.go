// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
)

const remotePrefix = "refs/remotes/"

// refuseForeignTags reports the first published tag whose current target lies
// inside another remote's recorded history. Tags share one namespace, so this
// is the one place a second source could overwrite what a first one signed;
// the pull stops before any ref is written and names the remedy. A target that
// is not a commit (a tag on a blob) cannot belong to a remote's history and is
// left to move as it always did.
func (r *Repo) refuseForeignTags(remote string, published map[string]string) error {
	moved, err := r.movedTags(published)
	if err != nil || len(moved) == 0 {
		return err
	}
	tips, err := r.otherRemoteTips(remote)
	if err != nil || len(tips) == 0 {
		return err
	}
	for _, tag := range moved {
		old, err := r.commit(tag.target.String())
		if err != nil {
			continue
		}
		owner, err := r.historyHolding(old, tips)
		if err != nil {
			return fmt.Errorf("record remote refs in %s: compare %s with %s: %w", r.path, tag.name, tag.target, err)
		}
		if owner == "" {
			continue
		}
		name := strings.TrimPrefix(tag.name, "refs/tags/")
		return fmt.Errorf("record remote refs in %s: %s points at %s inside the %s remote's history; a pull from %q must not move it — run 'got tag -d %s' to drop the local tag, then pull again",
			r.path, tag.name, tag.target, owner, remote, name)
	}
	return nil
}

// movedTag is a tag ref this publication would move to a different object.
type movedTag struct {
	name   string
	target plumbing.Hash
}

// movedTags lists the published tags that already exist locally with another
// target. A new tag, or one already at the published object, moves nothing.
func (r *Repo) movedTags(published map[string]string) ([]movedTag, error) {
	var moved []movedTag
	for name, want := range published {
		if !strings.HasPrefix(name, "refs/tags/") {
			continue
		}
		current, err := r.repo.Reference(plumbing.ReferenceName(name), false)
		if err != nil {
			if errors.Is(err, plumbing.ErrReferenceNotFound) {
				continue
			}
			return nil, fmt.Errorf("record remote refs in %s: read %s: %w", r.path, name, err)
		}
		if current.Hash().String() != want {
			moved = append(moved, movedTag{name: name, target: current.Hash()})
		}
	}
	sort.Slice(moved, func(i, j int) bool { return moved[i].name < moved[j].name })
	return moved, nil
}

// remoteTip is one commit another remote's recorded history reaches.
type remoteTip struct {
	remote string
	commit *object.Commit
}

// otherRemoteTips collects the commit tips recorded under every remote except
// the selected one, one entry per distinct commit.
func (r *Repo) otherRemoteTips(remote string) ([]remoteTip, error) {
	iter, err := r.repo.Storer.IterReferences()
	if err != nil {
		return nil, fmt.Errorf("record remote refs in %s: list refs: %w", r.path, err)
	}
	var tips []remoteTip
	seen := map[plumbing.Hash]bool{}
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().String()
		if ref.Type() != plumbing.HashReference || !strings.HasPrefix(name, remotePrefix) {
			return nil
		}
		owner, _, _ := strings.Cut(strings.TrimPrefix(name, remotePrefix), "/")
		if owner == remote || owner == "" || seen[ref.Hash()] {
			return nil
		}
		tip, err := r.commit(ref.Hash().String())
		if err != nil {
			return nil // a tip that is not a commit owns no history
		}
		seen[ref.Hash()] = true
		tips = append(tips, remoteTip{remote: owner, commit: tip})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("record remote refs in %s: list refs: %w", r.path, err)
	}
	return tips, nil
}

// historyHolding names the first remote whose recorded history contains the
// commit, or "" when no other remote reaches it.
func (r *Repo) historyHolding(old *object.Commit, tips []remoteTip) (string, error) {
	for _, tip := range tips {
		if tip.commit.Hash == old.Hash {
			return tip.remote, nil
		}
		inside, err := old.IsAncestor(tip.commit)
		if err != nil {
			return "", err
		}
		if inside {
			return tip.remote, nil
		}
	}
	return "", nil
}

// MirrorRemoteTags copies every published tag under the remote's own
// namespace, refs/remotes/REMOTE/tags/NAME, and forgets the mirrored tags that
// publication no longer carries. Tracking heads are not its business: a plain
// Git fetch has already written and pruned them by the time this runs. The
// ordinary tag in refs/tags/ is left as Git wrote it.
func (r *Repo) MirrorRemoteTags(remote string, published map[string]string) error {
	if err := ValidateRemoteName(remote); err != nil {
		return fmt.Errorf("mirror remote tags in %s: %w", r.path, err)
	}
	names := make([]string, 0, len(published))
	for name := range published {
		if strings.HasPrefix(name, "refs/tags/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		target := plumbing.NewRemoteReferenceName(remote, "tags/"+strings.TrimPrefix(name, "refs/tags/"))
		hash, ok := plumbing.FromHex(published[name])
		if !ok {
			return fmt.Errorf("mirror remote tag %q in %s: %q is not an object id", target, r.path, published[name])
		}
		if err := r.repo.Storer.SetReference(plumbing.NewHashReference(target, hash)); err != nil {
			return fmt.Errorf("mirror remote tag %q in %s: %w", target, r.path, err)
		}
	}
	return r.pruneRemoteTagMirrors(remote, published)
}

// pruneRemoteTagMirrors forgets the selected remote's mirrored tags that the
// publication no longer carries. Heads, the symbolic HEAD and every other
// remote stay untouched.
func (r *Repo) pruneRemoteTagMirrors(remote string, published map[string]string) error {
	prefix := remotePrefix + remote + "/tags/"
	iter, err := r.repo.Storer.IterReferences()
	if err != nil {
		return fmt.Errorf("mirror remote tags in %s: list refs: %w", r.path, err)
	}
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().String()
		if ref.Type() != plumbing.HashReference || !strings.HasPrefix(name, prefix) {
			return nil
		}
		if _, kept := published["refs/tags/"+strings.TrimPrefix(name, prefix)]; kept {
			return nil
		}
		if err := r.repo.Storer.RemoveReference(ref.Name()); err != nil {
			return fmt.Errorf("mirror remote tags in %s: prune %s: %w", r.path, name, err)
		}
		return nil
	})
	return err
}

// pruneRemoteHeads forgets the selected remote's tracking refs for heads, and
// mirrored tags, the publication no longer carries. A snapshot is the beacon's
// complete ref set, so a tracking ref outside it is stale rather than a hint.
// The symbolic HEAD and every other remote stay untouched.
func (r *Repo) pruneRemoteHeads(remote string, published map[string]string) error {
	prefix := remotePrefix + remote + "/"
	iter, err := r.repo.Storer.IterReferences()
	if err != nil {
		return fmt.Errorf("record remote refs in %s: list refs: %w", r.path, err)
	}
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().String()
		if ref.Type() != plumbing.HashReference || !strings.HasPrefix(name, prefix) {
			return nil
		}
		rest := strings.TrimPrefix(name, prefix)
		_, keptHead := published["refs/heads/"+rest]
		keptTag := false
		if strings.HasPrefix(rest, "tags/") {
			_, keptTag = published["refs/tags/"+strings.TrimPrefix(rest, "tags/")]
		}
		if keptHead || keptTag || rest == "" || strings.HasSuffix(rest, "/HEAD") {
			return nil
		}
		if err := r.repo.Storer.RemoveReference(ref.Name()); err != nil {
			return fmt.Errorf("record remote refs in %s: prune %s: %w", r.path, name, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}
