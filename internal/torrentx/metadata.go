// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"

	"github.com/anacrolix/torrent"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/progress"
)

// Metadata performs the BEP-9 exchange for one torrent and returns the exact
// metainfo bytes, without downloading the content.
func (p *Peer) Metadata(ctx context.Context, spec FetchSpec) (artifact.Info, []byte, error) {
	spec.peer = p
	ctx, cancel := context.WithTimeout(ctx, timeoutOr(spec.Timeout))
	defer cancel()
	target, err := parseSpecMetainfo(spec)
	if err != nil {
		return artifact.Info{}, nil, err
	}
	t, err := p.attach(ctx, spec, target)
	if err != nil {
		return artifact.Info{}, nil, err
	}
	peers, err := p.validatePeers(spec)
	if err != nil {
		return artifact.Info{}, nil, err
	}
	t.AddPeers(p.dropSelf(peers))
	watch := startDiscovery(ctx, t, spec, p.dropSelf(peers))
	defer watch.stop()
	label := labelFor(spec, target.info)
	progress.Report(ctx, "waiting for artifact metadata", label)
	if err := waitForInfo(ctx, t, label); err != nil {
		return artifact.Info{}, nil, watch.explain(err, t)
	}
	if len(spec.Metainfo) == 0 {
		target, t, watch, err = p.learnMetadataIdentity(ctx, spec, target, t, watch, peers)
		if err != nil {
			return artifact.Info{}, nil, err
		}
		defer watch.stop()
		if err := waitForInfo(ctx, t, label); err != nil {
			return artifact.Info{}, nil, watch.explain(err, t)
		}
	}
	if err := waitForHybridLayers(ctx, t, label); err != nil {
		return artifact.Info{}, nil, watch.explain(err, t)
	}
	return p.finishMetadata(ctx, target, t)
}

func (p *Peer) finishMetadata(ctx context.Context, target fetchTarget, t *torrent.Torrent) (artifact.Info, []byte, error) {
	miBytes, err := encodeMetainfo(t)
	if err != nil {
		return artifact.Info{}, nil, err
	}
	info, err := artifact.ParsePeerMetainfo(miBytes)
	if err != nil {
		return artifact.Info{}, nil, err
	}
	if err := target.identity.Matches(info); err != nil {
		return artifact.Info{}, nil, err
	}
	if err := p.track(ctx, info, t); err != nil {
		return artifact.Info{}, nil, err
	}
	return info, miBytes, nil
}

func (p *Peer) learnMetadataIdentity(ctx context.Context, spec FetchSpec, target fetchTarget,
	t *torrent.Torrent, watch *discovery, peers []torrent.PeerInfo,
) (fetchTarget, *torrent.Torrent, *discovery, error) {
	learned, complete, err := learnTorrentIdentity(target.identity, t)
	if err != nil {
		return fetchTarget{}, nil, nil, err
	}
	if learned.Primary() != target.identity.Primary() && !complete {
		watch.stop()
		t.Drop()
		t, watch, err = p.remountForIdentity(ctx, spec, learned, peers)
		if err != nil {
			return fetchTarget{}, nil, nil, err
		}
	}
	target.identity = learned
	return target, t, watch, nil
}

func learnTorrentIdentity(identity Identity, t *torrent.Torrent) (Identity, bool, error) {
	exact, err := identityInfoFromExactBytes(t.Metainfo().InfoBytes)
	if err != nil {
		return Identity{}, false, err
	}
	learned, err := identity.LearnFromExactMetainfo(exact)
	if err != nil {
		return Identity{}, false, err
	}
	_, completeErr := infoFromTorrent(t)
	return learned, completeErr == nil, nil
}

func (p *Peer) remountForIdentity(ctx context.Context, spec FetchSpec, identity Identity,
	peers []torrent.PeerInfo,
) (*torrent.Torrent, *discovery, error) {
	spec.Identity = identity
	t, err := p.attach(ctx, spec, fetchTarget{identity: identity})
	if err != nil {
		return nil, nil, err
	}
	t.AddPeers(p.dropSelf(peers))
	watch := startDiscovery(ctx, t, spec, p.dropSelf(peers))
	return t, watch, nil
}
