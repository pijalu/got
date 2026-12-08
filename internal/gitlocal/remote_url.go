// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitlocal

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-git/go-git/v6/plumbing/format/config"
	"github.com/go-git/go-git/v6/storage/filesystem"

	"github.com/pijalu/got/internal/fsx"
)

// SetRemoteURL replaces a configured remote's first fetch URL the way `git
// remote set-url NAME URL` does: every further fetch URL, the push URLs, the
// fetch refspecs and the name stay exactly where they are.
//
// The option is rewritten in place in the config document rather than through
// the remote's URL list: that list folds push URLs into fetch URLs, and the
// list setter keeps surviving values where they were and appends the changed
// one last, which would leave the old first URL first.
func (r *Repo) SetRemoteURL(name, url string) error {
	st, ok := r.repo.Storer.(*filesystem.Storage)
	if !ok {
		return fmt.Errorf("set URL of remote %q in %s: the repository is not stored on a filesystem", name, r.path)
	}
	if url == "" {
		return fmt.Errorf("set URL of remote %q in %s: the URL is empty", name, r.path)
	}
	fs := st.Filesystem()
	path := filepath.Join(fs.Root(), "config")
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("set URL of remote %q in %s: read config: %w", name, r.path, err)
	}
	var doc config.Config
	if err := config.NewDecoder(bytes.NewReader(raw)).Decode(&doc); err != nil {
		return fmt.Errorf("set URL of remote %q in %s: read config: %w", name, r.path, err)
	}
	sub := remoteSubsection(&doc, name)
	if sub == nil {
		return fmt.Errorf("set URL of remote %q in %s: remote does not exist", name, r.path)
	}
	replaceFirstURL(sub, url)
	var out bytes.Buffer
	if err := config.NewEncoder(&out).Encode(&doc); err != nil {
		return fmt.Errorf("set URL of remote %q in %s: encode config: %w", name, r.path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("set URL of remote %q in %s: read config: %w", name, r.path, err)
	}
	if err := fsx.WriteFileAtomic(path, out.Bytes(), info.Mode().Perm()); err != nil {
		return fmt.Errorf("set URL of remote %q in %s: write config: %w", name, r.path, err)
	}
	return nil
}

// remoteSubsection finds `[remote "name"]` without creating it.
func remoteSubsection(doc *config.Config, name string) *config.Subsection {
	for _, section := range doc.Sections {
		if !section.IsName("remote") {
			continue
		}
		for _, sub := range section.Subsections {
			if sub.IsName(name) {
				return sub
			}
		}
	}
	return nil
}

// replaceFirstURL rewrites the first `url` option of the remote in place, so
// every later fetch URL keeps its position; a remote with no fetch URL yet
// gains one, as `git remote set-url` does. Push URLs are other options and
// are never touched.
func replaceFirstURL(sub *config.Subsection, url string) {
	for _, opt := range sub.Options {
		if opt.IsKey("url") {
			opt.Value = url
			return
		}
	}
	sub.Options = append(sub.Options, &config.Option{Key: "url", Value: url})
}
