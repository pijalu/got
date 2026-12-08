// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"fmt"
	"sort"
	"strings"

	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"

	"github.com/pijalu/got/internal/refs"
)

// Remote is one configured remote with its URLs and fetch refspecs.
type Remote struct {
	Name string
	URLs []string
	// Fetch is the fetch refspec list, e.g. +refs/heads/*:refs/remotes/origin/*.
	Fetch []string
}

// Remotes lists the configured remotes, sorted by name.
func (r *Repo) Remotes() ([]Remote, error) {
	remotes, err := r.repo.Remotes()
	if err != nil {
		return nil, fmt.Errorf("remotes of %s: %w", r.path, err)
	}
	out := make([]Remote, 0, len(remotes))
	for _, remote := range remotes {
		cfg := remote.Config()
		fetch := make([]string, 0, len(cfg.Fetch))
		for _, refspec := range cfg.Fetch {
			fetch = append(fetch, refspec.String())
		}
		out = append(out, Remote{Name: cfg.Name, URLs: cfg.URLs, Fetch: fetch})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// RecordRemoteRefs records every published head under the selected remote and
// every published tag in the ordinary tag namespace, and forgets the heads that
// remote no longer publishes. Local branches and refs of other remotes are left
// untouched, and a tag another remote's history holds is never moved; all
// objects must be installed before calling.
//
// A tag is also mirrored under the remote's own namespace, as
// refs/remotes/REMOTE/tags/NAME. The ordinary tag is what checkout, describe and
// git tag read, and it is the one namespace all sources share; the mirrored copy
// is read-only bookkeeping that names which remote published the tag, so the
// owner is a ref lookup rather than an inference from history. Like the heads,
// a mirrored tag the publication no longer carries is forgotten.
func (r *Repo) RecordRemoteRefs(remote string, published map[string]string) error {
	if err := r.refuseForeignTags(remote, published); err != nil {
		return err
	}
	names := make([]string, 0, len(published))
	for name := range published {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !refs.IsPublic(name) {
			return fmt.Errorf("record remote refs in %s: %q is outside the published namespaces", r.path, name)
		}
		if err := r.recordPublishedRef(remote, name, published[name]); err != nil {
			return err
		}
	}
	return r.pruneRemoteHeads(remote, published)
}

// recordPublishedRef writes one published name: a head under the remote's
// namespace, a tag in the ordinary tag namespace and its mirror under
// refs/remotes/REMOTE/tags/, anything else where it already lives.
func (r *Repo) recordPublishedRef(remote, name, oid string) error {
	targets := []plumbing.ReferenceName{plumbing.ReferenceName(name)}
	switch {
	case strings.HasPrefix(name, "refs/heads/"):
		targets[0] = plumbing.NewRemoteReferenceName(remote, strings.TrimPrefix(name, "refs/heads/"))
	case strings.HasPrefix(name, "refs/tags/"):
		// The ordinary tag stays where every Git reads it; the mirror names the
		// publishing remote.
		targets = append(targets, plumbing.NewRemoteReferenceName(remote, "tags/"+strings.TrimPrefix(name, "refs/tags/")))
	}
	hash, ok := plumbing.FromHex(oid)
	if !ok {
		return fmt.Errorf("record remote ref %q in %s: %q is not an object id", targets[0], r.path, oid)
	}
	for _, target := range targets {
		if err := target.Validate(); err != nil {
			return fmt.Errorf("record remote ref %q in %s: %w", target, r.path, err)
		}
		if err := r.repo.Storer.SetReference(plumbing.NewHashReference(target, hash)); err != nil {
			return fmt.Errorf("record remote ref %q in %s: %w", target, r.path, err)
		}
	}
	return nil
}

// AddRemote configures a remote with the same fetch refspec `git remote add`
// writes, so a repository go-git configured fetches like any other. The name
// is held to git's own nickname rules before anything is written.
func (r *Repo) AddRemote(name, url string) error {
	if err := ValidateRemoteName(name); err != nil {
		return fmt.Errorf("add remote to %s: %w", r.path, err)
	}
	cfg := &config.RemoteConfig{
		Name:  name,
		URLs:  []string{url},
		Fetch: []config.RefSpec{config.RefSpec(fmt.Sprintf("+refs/heads/*:refs/remotes/%s/*", name))},
	}
	if _, err := r.repo.CreateRemote(cfg); err != nil {
		return fmt.Errorf("add remote %q to %s: %w", name, r.path, err)
	}
	return nil
}

// ValidateRemoteName holds a remote nickname to the rules `git remote add`
// applies: not empty, "." or "..", not a leading "-" (it would be read as a
// flag), and a valid remote-tracking ref namespace. It is exported so a pull
// can refuse a hand-edited name before it resolves anything.
func ValidateRemoteName(name string) error {
	invalid := fmt.Errorf("%q is not a valid remote name", name)
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "-") {
		return invalid
	}
	if err := plumbing.NewRemoteReferenceName(name, "HEAD").Validate(); err != nil {
		return invalid
	}
	return nil
}

// RemoveRemote deletes a configured remote.
func (r *Repo) RemoveRemote(name string) error {
	if err := r.repo.DeleteRemote(name); err != nil {
		return fmt.Errorf("remove remote %q from %s: %w", name, r.path, err)
	}
	return nil
}
