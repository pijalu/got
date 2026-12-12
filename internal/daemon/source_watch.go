// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

var errSourcePublicationBusy = errors.New("repository publication is busy")

// watchSources serializes automatic publication for every registered source.
// Only enabled publishers with a completed first publication participate:
// init-only repositories and passive consumer caches never mint publications.
func (s *server) watchSources(ctx context.Context) {
	ticker := time.NewTicker(publish.SourcePollInterval())
	defer ticker.Stop()
	lastErrors := make(map[string]string)
	for {
		s.refreshSources(ctx, lastErrors)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *server) refreshSources(ctx context.Context, lastErrors map[string]string) {
	for _, rec := range s.reg.List() {
		if rec.Kind != KindPublisher || !rec.Enabled {
			continue
		}
		s.refreshSource(ctx, &rec, lastErrors)
	}
}

func (s *server) refreshSource(ctx context.Context, rec *Repository, lastErrors map[string]string) {
	changed, err := s.refreshPublisher(ctx, rec)
	if errors.Is(err, errSourcePublicationBusy) || errors.Is(err, context.Canceled) {
		return
	}
	if changed {
		logx.Infof("automatically published %s", rec.ID)
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	if message == lastErrors[rec.ID] {
		return
	}
	if message != "" {
		logx.Infof("automatic publication for %s: %s", rec.ID, message)
	} else if lastErrors[rec.ID] != "" {
		logx.Infof("automatic publication for %s recovered", rec.ID)
	}
	lastErrors[rec.ID] = message
}

type publisherSource struct {
	runner   *gitengine.Engine
	repo     gitops.Repo
	key      *identity.Key
	stateDir string
	previous *state.Publisher
}

func openPublisherSource(ctx context.Context, rec *Repository) (*publisherSource, error) {
	runner, err := gitengine.Open(ctx)
	if err != nil {
		return nil, err
	}
	repo, err := runner.Open(ctx, rec.Source)
	if err != nil {
		return nil, err
	}
	key, err := publish.LoadKey(rec.Source)
	if err != nil {
		return nil, err
	}
	if key.ID() != rec.ID {
		return nil, fmt.Errorf("publisher key is %s, registered source is %s", key.ID(), rec.ID)
	}
	stateDir := state.PublisherDir(rec.Source)
	previous, err := state.LoadPublisher(stateDir)
	if err != nil {
		return nil, err
	}
	if previous != nil && previous.Repository != rec.ID {
		return nil, fmt.Errorf("publisher state belongs to %s, registered source is %s", previous.Repository, rec.ID)
	}
	return &publisherSource{runner: runner, repo: repo, key: key, stateDir: stateDir, previous: previous}, nil
}

// refreshPublisher freezes the current refs, stages and verifies their
// candidate, seeds every artifact, and only then advances durable state and the
// pointer. The receive-pack lock serializes it against keyed pushes.
func (s *server) refreshPublisher(ctx context.Context, rec *Repository) (bool, error) {
	if rec == nil || rec.Kind != KindPublisher || !rec.Enabled {
		return false, nil
	}
	release, err := acquirePushLock(pushLockFile(s.root, rec.ID))
	if err != nil {
		return false, fmt.Errorf("%w: %v", errSourcePublicationBusy, err)
	}
	defer releasePushLock(release)

	source, err := openPublisherSource(ctx, rec)
	if err != nil {
		return false, err
	}
	// Registration by `got init` alone remains non-publishing. Automatic
	// freshness starts after the publisher explicitly completes sequence one.
	if source.previous == nil {
		return false, nil
	}
	refSet, err := source.repo.PublicRefs(ctx)
	if err != nil {
		return false, err
	}
	if !publish.PublicationChanged(source.previous, refSet) {
		return false, nil
	}
	candidate, err := publish.PrepareCandidate(ctx, publish.Options{
		Trackers:    s.trackers,
		NoTrackers:  s.noTrackers,
		WebseedBase: s.webseed.BaseURL(),
	}, source.key, refSet, source.stateDir, source.previous, source.previous.Sequence+1, source.runner, source.repo)
	if err != nil {
		return false, err
	}
	if err := s.seedCandidate(ctx, source.stateDir, candidate.Metainfos); err != nil {
		return false, err
	}
	// Account for the durable seeds before the commit point, exactly as a keyed
	// push does. A finalize failure is recovery work, not a reason to unseed.
	s.addRecordSeeds(rec.ID, candidate.Metainfos)
	if err := publish.FinalizeCandidate(candidate, source.key, source.stateDir,
		recordedPointerPath(source.stateDir), s.engine.AdvertiseAddrs()); err != nil {
		return false, err
	}
	s.reconcileNamesContext(ctx)
	return true, nil
}

func (s *server) seedCandidate(ctx context.Context, stateDir string, metainfos [][]byte) error {
	seeded := make([][]byte, 0, len(metainfos))
	for _, metainfo := range metainfos {
		if _, err := s.engine.Seed(ctx, publish.DataDir(stateDir), metainfo); err != nil {
			for _, staged := range seeded {
				_ = s.engine.Unseed(staged)
			}
			return err
		}
		seeded = append(seeded, metainfo)
	}
	return nil
}
