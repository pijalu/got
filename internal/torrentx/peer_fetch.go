// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/progress"
)

// ErrNoPeers reports a torrent nobody offered to serve: discovery was given its
// time and returned nobody, or the caller supplied no addresses at all. It is an
// availability failure, never an integrity one (docs/archive/plan.md §9.5, §9.7).
var ErrNoPeers = errors.New("no peers available for torrent")

// peerRefresh is how often a running transfer asks discovery for more peers. It
// is short enough that a seeder appearing mid-transfer is used, and long enough
// that a swarm does not turn discovery into a busy loop.
const peerRefresh = 700 * time.Millisecond

// boundFetch applies the transfer's own lifetime bound, and returns the cancel
// function for it. NoTimeout is the caller saying it owns the run: fetch bounds a
// whole publication with an inactivity deadline it resets on progress, and a
// fixed per-transfer clock would cut a slow chunk that is still delivering bytes.
func (p *Peer) boundFetch(ctx context.Context, spec FetchSpec) (context.Context, context.CancelFunc) {
	if spec.NoTimeout {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, timeoutOr(spec.Timeout))
}

// Fetch downloads one torrent on this peer, keeping it seeded afterwards. The
// peer stays open, so the next transfer reuses the same connections, the same
// socket and the same port that was announced.
func (p *Peer) Fetch(ctx context.Context, spec FetchSpec) (string, error) {
	spec.peer = p
	spec, err := p.exactFetchSpec(ctx, spec)
	if err != nil {
		return "", err
	}
	target, peers, err := p.prepareFetch(spec)
	if err != nil {
		return "", err
	}
	ctx, cancel := p.boundFetch(ctx, spec)
	defer cancel()
	t, err := p.attach(ctx, spec, target)
	if err != nil {
		return "", err
	}
	p.addWebseeds(t, spec, labelFor(spec, target.info))
	t.AddPeers(p.dropSelf(peers))
	watch := startDiscovery(ctx, t, spec, p.dropSelf(peers))
	defer watch.stop()
	label := labelFor(spec, target.info)
	progress.Report(ctx, "waiting for artifact metadata", label)
	if err := waitForCompleteMetainfo(ctx, t, label); err != nil {
		return "", watch.explain(err, t)
	}
	complete, err := infoFromTorrent(t)
	if err != nil {
		return "", err
	}
	verifyDir := p.dataDir
	if spec.DataDir != "" {
		verifyDir = spec.DataDir
	}
	progress.Report(ctx, "checking cached artifact", label)
	if path, cacheErr := verifyArtifact(verifyDir, complete, spec.WantSHA256); cacheErr == nil {
		progress.Report(ctx, "using cached artifact", label)
		progress.Report(ctx, "verified artifact", label)
		if err := p.track(ctx, complete, t); err != nil {
			return "", err
		}
		return path, nil
	}
	t.DownloadAll()
	stopProgress := watchFetchProgress(ctx, t, label)
	defer stopProgress()
	if err := waitForComplete(ctx, t, label); err != nil {
		return "", watch.explain(err, t)
	}
	stopProgress()
	progress.Report(ctx, "verifying artifact", label)
	return p.finishFetch(ctx, spec, verifyDir, complete, t, label)
}

func (p *Peer) finishFetch(ctx context.Context, spec FetchSpec, verifyDir string,
	complete artifact.Info, t *torrent.Torrent, label string,
) (string, error) {
	path, err := verifyArtifact(verifyDir, complete, spec.WantSHA256)
	if err != nil {
		return "", err
	}
	progress.Report(ctx, "verified artifact", label)
	if err := p.track(ctx, complete, t); err != nil {
		return "", err
	}
	if spec.OnDone != nil {
		spec.OnDone(complete)
	}
	return path, nil
}

func (p *Peer) exactFetchSpec(ctx context.Context, spec FetchSpec) (FetchSpec, error) {
	if len(spec.Metainfo) != 0 {
		return spec, nil
	}
	info, miBytes, err := p.Metadata(ctx, spec)
	if err != nil {
		return FetchSpec{}, err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return FetchSpec{}, err
	}
	spec.Identity = identity
	spec.Metainfo = miBytes
	return spec, nil
}

// attach registers the torrent to fetch, either from exact metainfo or by
// info-hash alone when the info dict still has to be exchanged.
type fetchTarget struct {
	identity Identity
	info     artifact.Info
}

func (p *Peer) attach(ctx context.Context, spec FetchSpec, target fetchTarget) (*torrent.Torrent, error) {
	if len(spec.Metainfo) > 0 {
		return p.register(spec.Metainfo, target.info, spec.Trackers)
	}
	opts, err := target.identity.AttachOptions()
	if err != nil {
		return nil, err
	}
	// AddTorrentSpec, not AddTorrentOpt: the spec's tracker tiers are merged
	// into the bare info-hash torrent, which is how a magnet with only tr=
	// hints finds a swarm before any info dict exists (BEP-9 needs peers).
	t, _, err := p.client.AddTorrentSpec(&torrent.TorrentSpec{
		AddTorrentOpts: opts,
		Trackers:       p.trackerTiers(spec.Trackers),
	})
	label := labelFor(spec, target.info)
	if err != nil {
		return nil, fmt.Errorf("add torrent %s to peer: %w", label, err)
	}
	if t == nil {
		return nil, fmt.Errorf("add torrent %s to peer", label)
	}
	_ = ctx
	return t, nil
}

// FetchByInfoHash fetches a torrent the caller knows only by info-hash: BEP-9
// metadata first, then the bytes, both on this peer.
func (p *Peer) FetchByInfoHash(ctx context.Context, spec FetchSpec) (artifact.Info, []byte, string, error) {
	info, miBytes, err := p.Metadata(ctx, spec)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	spec.Metainfo = miBytes
	spec.Identity = identity
	path, err := p.Fetch(ctx, spec)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	return info, miBytes, path, nil
}

// verifyArtifact checks downloaded bytes against the metainfo and the digest the
// caller holds. The digest is what a signed snapshot names, so it is checked
// before anything downstream trusts the file.
func verifyArtifact(dataDir string, info artifact.Info, wantSHA256 string) (string, error) {
	path := filepath.Join(dataDir, info.Name)
	digest, size, err := fsx.HashFile(path)
	if err != nil {
		return "", fmt.Errorf("hash downloaded artifact %s: %w", info.Name, err)
	}
	if size != info.Length {
		return "", fmt.Errorf("%w: %s is %d bytes, metainfo says %d", ErrArtifactMismatch, info.Name, size, info.Length)
	}
	if wantSHA256 != "" && digest != wantSHA256 {
		return "", fmt.Errorf("%w: %s has sha256 %s, signed snapshot says %s",
			ErrArtifactMismatch, info.Name, digest, wantSHA256)
	}
	// The bytes are verified in full, so the directory's index can say so: a
	// seeder that starts on this cache later serves it without reading it again.
	recordVerifiedState(dataDir, info, digest)
	return path, nil
}

// infoFromTorrent reads the validated view of a completed torrent.
func infoFromTorrent(t *torrent.Torrent) (artifact.Info, error) {
	miBytes, err := encodeMetainfo(t)
	if err != nil {
		return artifact.Info{}, err
	}
	return artifact.ParsePeerMetainfo(miBytes)
}
