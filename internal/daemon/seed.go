// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file owns one repository record's lifecycle on the daemon: validating the
// state it came from, re-verifying and re-seeding it, and releasing what it
// contributed. It is separate from the service surface (server.go) because recovery
// and seeding are a policy of their own — one bad source degrades one record and must
// not take down every other seed.

package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// recoverState validates the on-disk state, loads the registry, checks every
// source, and re-seeds what each verified source still offers (§3). Sources
// that fail are marked degraded, never silently forgotten, and never stop the
// daemon from serving the sources that do work.
func (s *server) recoverState() error {
	_, err := LoadConfig(s.root)
	if err != nil && !errors.Is(err, ErrNoState) {
		// A corrupt or unsupported state file is not silently replaced: the
		// operator decides what happens to state this build cannot interpret.
		return fmt.Errorf("existing daemon state: %w", err)
	}
	reg, err := OpenRegistry(NewLayout(s.root).Registry)
	if err != nil {
		return fmt.Errorf("open registry: %w", err)
	}
	s.reg = reg
	if err := reg.CheckSources(); err != nil {
		return fmt.Errorf("check registered sources: %w", err)
	}
	if err := s.reconcileInterruptedPushes(); err != nil {
		return err
	}
	for _, rec := range reg.List() {
		s.recoverRecord(&rec)
	}
	// Recovery leaves the signed names to the workers: the durable publisher
	// state is the truth a restart republishes, with no new publication (§8.5),
	// but a put is a network write and readiness must not wait for one.
	return nil
}

// reconcileInterruptedPushes resolves records left behind by crashed
// receive-pack sessions before anything re-seeds, so a half-finished push
// either completes or degrades its repository before the swarm serves it
// (§12.3).
func (s *server) reconcileInterruptedPushes() error {
	if err := s.reconcilePushTransactions(); err != nil {
		return fmt.Errorf("reconcile interrupted pushes: %w", err)
	}
	return nil
}

// recoverRecord re-verifies and re-seeds one registered source. A record's
// seeding failure degrades the record; it never fails the daemon, because one
// bad source must not take down the seeds of every other repository.
func (s *server) recoverRecord(rec *Repository) {
	if !rec.Enabled || rec.Degraded {
		return
	}
	if err := s.seedRecord(rec); err != nil {
		_ = s.reg.MarkResult(rec.ID, err)
	}
}

// seedRecord enumerates a source's verified candidates and hands each one to
// the engine, seeding publisher data in place and cache data from the owned
// cache. Idempotent: re-seeding what the engine already serves only counts
// another holder, and restarts never mint new info-hashes (§3).
func (s *server) seedRecord(rec *Repository) error {
	candidates, err := s.sourceSeeds(rec)
	if err != nil {
		return err
	}
	if rec.Kind == KindCache {
		// Refresh the observed repository names; the registry keeps them for
		// status output without ever treating a path as an identity.
		if names, err := cacheRepositoryNames(rec.Source); err == nil {
			_ = s.reg.RefreshRepositories(rec.ID, names)
		}
	}
	seeded := make([][]byte, 0, len(candidates))
	var firstErr error
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// A record's own cap is installed before its torrents are mounted and each one
	// is assigned to it as it lands: the cap belongs to the repository, so a
	// restart must come back serving under it rather than at the daemon's
	// process-wide cap (issue #131).
	if rec.MaxUploadBytesPerSecond > 0 || rec.MaxDownloadBytesPerSecond > 0 {
		_ = s.engine.SetRepositoryCap(rec.ID, rec.MaxUploadBytesPerSecond, rec.MaxDownloadBytesPerSecond)
	}
	for _, candidate := range candidates {
		info, err := s.engine.Seed(ctx, candidate.root, candidate.metainfo)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("seed from %s: %w", candidate.root, err)
			}
			continue
		}
		s.engine.AssignRepository(info.InfoHash, rec.ID)
		seeded = append(seeded, candidate.metainfo)
	}
	s.seedMu.Lock()
	existing := s.seeds[rec.ID]
	s.seeds[rec.ID] = append(existing, seeded...)
	s.seedMu.Unlock()
	if firstErr != nil {
		return firstErr
	}
	return s.reg.MarkResult(rec.ID, nil)
}

// sourceSeeds maps every verified artifact to the root that actually holds it.
func (s *server) sourceSeeds(rec *Repository) ([]seedCandidate, error) {
	switch rec.Kind {
	case KindPublisher:
		stateDir := state.PublisherDir(rec.Source)
		metainfos, err := PublisherTorrents(rec.Source)
		if err != nil {
			return nil, err
		}
		// The webseed origin is a property of this daemon, not of whichever
		// process staged the bytes, so the url-list is reconciled here: a
		// publication staged by `got publish` advertises the origin while it is
		// on, and stops advertising it when the operator turns it off.
		metainfos, err = publish.ReconcileWebseeds(stateDir, metainfos, s.webseed.BaseURL())
		if err != nil {
			return nil, err
		}
		return seedCandidatesAtRoot(publish.DataDir(stateDir), metainfos), nil
	case KindCache:
		return cacheSeedCandidates(rec.Source)
	default:
		return nil, fmt.Errorf("unknown source kind %q", rec.Kind)
	}
}

// releaseRecord stops serving every torrent a record contributed, without
// touching the bytes on disk: unregistering never deletes content (§3).
func (s *server) releaseRecord(id string) {
	s.seedMu.Lock()
	metainfos := s.seeds[id]
	delete(s.seeds, id)
	s.seedMu.Unlock()
	for _, mi := range metainfos {
		_ = s.engine.Unseed(mi)
	}
}
