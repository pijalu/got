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
// every published tag in the ordinary tag namespace. Local branches and refs of
// other remotes are left untouched; all objects must be installed before calling.
func (r *Repo) RecordRemoteRefs(remote string, published map[string]string) error {
	names := make([]string, 0, len(published))
	for name := range published {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !refs.IsPublic(name) {
			return fmt.Errorf("record origin refs in %s: %q is outside the published namespaces", r.path, name)
		}
		target := plumbing.ReferenceName(name)
		if strings.HasPrefix(name, "refs/heads/") {
			target = plumbing.NewRemoteReferenceName(remote, strings.TrimPrefix(name, "refs/heads/"))
		}
		if err := target.Validate(); err != nil {
			return fmt.Errorf("record remote ref %q in %s: %w", target, r.path, err)
		}
		hash, ok := plumbing.FromHex(published[name])
		if !ok {
			return fmt.Errorf("record remote ref %q in %s: %q is not an object id", target, r.path, published[name])
		}
		if err := r.repo.Storer.SetReference(plumbing.NewHashReference(target, hash)); err != nil {
			return fmt.Errorf("record remote ref %q in %s: %w", target, r.path, err)
		}
	}
	return nil
}

// AddRemote configures a remote with the same fetch refspec `git remote add`
// writes, so a repository go-git configured fetches like any other.
func (r *Repo) AddRemote(name, url string) error {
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

// SetRemoteURL replaces a configured remote's URLs while preserving its fetch
// refspecs and name. It is the got-only equivalent of git remote set-url.
func (r *Repo) SetRemoteURL(name, url string) error {
	cfg, err := r.repo.Config()
	if err != nil {
		return fmt.Errorf("read config of %s: %w", r.path, err)
	}
	remote, ok := cfg.Remotes[name]
	if !ok {
		return fmt.Errorf("set URL of remote %q in %s: remote does not exist", name, r.path)
	}
	updated := *remote
	updated.URLs = []string{url}
	if err := updated.Validate(); err != nil {
		return fmt.Errorf("set URL of remote %q in %s: %w", name, r.path, err)
	}
	cfg.Remotes[name] = &updated
	if err := r.repo.SetConfig(cfg); err != nil {
		return fmt.Errorf("set URL of remote %q in %s: %w", name, r.path, err)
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
