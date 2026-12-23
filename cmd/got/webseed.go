// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// This file owns the consumer-side webseed flag: --webseed, repeatable, and
// GOT_WEBSEED for the paths where no flag can reach (the Git remote helper is a
// child process, and a daemon job is a different one).
//
// An operator-supplied origin is the only kind got ever dials. A url-list carried
// by a metainfo is decided by provenance in internal/artifact and dropped for any
// peer-supplied document, so this flag cannot be used to make a third party's URL
// list trusted, and a metainfo cannot be used to make this flag unnecessary
// (docs/archive/plan/reachability-implementation.md §5).

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fetch"
)

// webseedFlags collects repeated --webseed values. Validation happens once, before
// any transfer starts, so a typo fails the command instead of being skipped at
// dial time: a user who typed an origin expects it to be used.
type webseedFlags struct {
	values []string
}

func (f *webseedFlags) register(fs *flag.FlagSet) {
	fs.Var(f, "webseed",
		"HTTP(S) origin to fetch verified pieces from as well, repeatable (default $"+fetch.EnvWebseed+"); a URL ending in / is a directory the file name is appended to")
}

func (f *webseedFlags) String() string {
	if f == nil {
		return ""
	}
	return strings.Join(f.values, ",")
}

// Set records one more --webseed occurrence.
func (f *webseedFlags) Set(value string) error {
	f.values = append(f.values, value)
	return nil
}

func (f *webseedFlags) given() bool { return f != nil && len(f.values) > 0 }

// urls validates the flag values and returns them in order. Nothing is read here
// on the flag's behalf: an absent flag leaves the environment's value in place,
// which is what fetch reads anyway.
func (f *webseedFlags) urls() ([]string, error) {
	if !f.given() {
		return nil, nil
	}
	out := make([]string, 0, len(f.values))
	for _, raw := range f.values {
		checked, err := artifact.ValidateWebseedURL(raw)
		if err != nil {
			return nil, fmt.Errorf("--webseed: %w", err)
		}
		out = append(out, checked)
	}
	return out, nil
}

// apply exports the flag as the environment the child processes read: a clone
// hands the transfer to git-remote-got, and a fetch registers its verified chunks
// with the daemon, so the only surface both always see is the variable.
func (f *webseedFlags) apply() error {
	if !f.given() {
		return nil
	}
	urls, err := f.urls()
	if err != nil {
		return err
	}
	if err := os.Setenv(fetch.EnvWebseed, strings.Join(urls, ",")); err != nil {
		return fmt.Errorf("set webseed origins: %w", err)
	}
	return nil
}

// env renders the variable for an explicit child process environment.
func (f *webseedFlags) env() (string, bool) {
	if !f.given() {
		return "", false
	}
	urls, err := f.urls()
	if err != nil {
		return "", false
	}
	return fetch.EnvWebseed + "=" + strings.Join(urls, ","), true
}

// maxWebseedFlagValues keeps a repeatable flag from turning one command line into
// unbounded fans-out; the artifact bound is the same number.
const maxWebseedFlagValues = artifact.MaxWebseeds

// validate enforces the count bound --webseed shares with an authored url-list.
func (f *webseedFlags) validate() error {
	if f == nil || len(f.values) <= maxWebseedFlagValues {
		return nil
	}
	return fmt.Errorf("--webseed given %d times, limit is %d", len(f.values), maxWebseedFlagValues)
}
