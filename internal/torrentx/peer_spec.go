// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// The transfer spec and what it takes to validate one: the caller's request
// (FetchSpec), the webseed origins it may carry, and the checks that run before
// any network work. It lives apart from the peer lifecycle in peer.go so the
// fetch contract can be read in one place, and so a caller reading only the
// spec never has to page through socket and storage code.

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
)

// FetchSpec describes one transfer on a peer.
type FetchSpec struct {
	// Identity is the opaque content identity requested by the caller. Its zero
	// value means exact Metainfo supplies the identity.
	Identity Identity
	// Metainfo registers the torrent exactly; empty means the info dict must be
	// exchanged with a peer first (BEP-9), which is the magnet/DHT case.
	Metainfo []byte
	// Peers are explicit addresses. They are dialled immediately and stay in the
	// set; a pointer or magnet that carries peers therefore works with no
	// discovery at all (§9.6).
	Peers []string
	// Discover is polled while the transfer runs, so "no peers yet" waits for
	// discovery instead of failing. Its errors are reported and retried: a
	// lookup that finds nobody is a reason to ask again, not a fatal one.
	Discover func(ctx context.Context) ([]string, error)
	// WantSHA256 is the digest the downloaded file must match.
	WantSHA256 string
	// Trackers are announce tiers this one transfer adds to the peer's own
	// (the magnet tr= case). The library announces per torrent, so a second
	// magnet on the same peer never inherits another link's trackers.
	Trackers [][]string
	// OnDone observes a torrent that is complete and verified, which is when a
	// node may honestly announce it.
	OnDone func(info artifact.Info)
	// Warn receives discovery complaints; nil discards them.
	Warn func(string)
	// Timeout bounds the transfer, whichever is shorter: this bound or the one ctx
	// already carries. A caller that owns the whole run's lifetime says so with
	// NoTimeout instead.
	Timeout time.Duration
	// NoTimeout leaves the transfer's lifetime to ctx alone. A caller that owns
	// the run — fetch bounds a whole publication with an inactivity deadline it
	// resets on progress — must not have a fixed per-transfer clock kill a slow
	// chunk that is still delivering bytes.
	NoTimeout bool
	// Webseeds are operator-chosen BEP 19 origins to fetch this transfer from.
	// They are the only webseeds this peer ever dials: a url-list carried by
	// Metainfo is dropped, so these URLs must already be validated by the
	// caller (artifact.ValidateWebseedURL) and they are re-checked here. A URL
	// ending in "/" is a base directory the library appends the file name to;
	// any other URL names the file itself.
	Webseeds []string
	// DataDir is where this torrent's bytes live when that is not the peer's
	// own data directory. The daemon transfer engine routes storage per
	// info-hash and sets it so verification hashes the bytes the peer actually
	// serves; direct-mode callers leave it empty.
	DataDir string
	peer    *Peer
}

// addWebseeds mounts the operator's BEP 19 origins on a transfer. Webseeds are an
// addition to the swarm, never a substitute for verification: every piece these
// origins deliver is hashed against the metainfo like a peer's, so a bad origin
// costs a wasted request, not a bad artifact.
//
// A URL this build cannot dial is reported and skipped rather than failing the
// transfer: the swarm path is still there, and one typo in a list of origins must
// not make a clone impossible.
func (p *Peer) addWebseeds(t *torrent.Torrent, spec FetchSpec, label string) {
	if len(spec.Webseeds) == 0 {
		return
	}
	if !p.webseeds {
		warnFetch(spec, "ignoring %d webseed(s) for %s: this client does not fetch over HTTP", len(spec.Webseeds), label)
		return
	}
	urls := make([]string, 0, len(spec.Webseeds))
	for _, raw := range spec.Webseeds {
		checked, err := artifact.ValidateWebseedURL(raw)
		if err != nil {
			warnFetch(spec, "%v", err)
			continue
		}
		urls = append(urls, checked)
	}
	if len(urls) == 0 {
		return
	}
	// The body rate limiter is the client's own download limiter, so an HTTP
	// origin is bounded by the same GOT_MAX_DOWNLOAD budget as the swarm instead
	// of adding an invisible second allowance. A nil limiter means unlimited,
	// which is the library's default and got's when --max-download is unset.
	t.AddWebSeeds(urls, torrent.WebSeedResponseBodyRateLimiter(p.webseedLimiter))
}

// warnFetch reports a degraded webseed setup when the caller asked to hear it.
func warnFetch(spec FetchSpec, format string, args ...any) {
	if spec.Warn == nil {
		return
	}
	spec.Warn(fmt.Sprintf(format, args...))
}

// prepareFetch validates a spec before any network work.
func (p *Peer) prepareFetch(spec FetchSpec) (fetchTarget, []torrent.PeerInfo, error) {
	target, err := parseSpecMetainfo(spec)
	if err != nil {
		return fetchTarget{}, nil, err
	}
	peers, err := p.validatePeers(spec)
	if err != nil {
		return fetchTarget{}, nil, err
	}
	return target, peers, nil
}

// parseSpecMetainfo validates the identity part of a spec: exact metainfo when
// the caller has it, an opaque identity otherwise.
func parseSpecMetainfo(spec FetchSpec) (fetchTarget, error) {
	if len(spec.Metainfo) == 0 {
		if !spec.Identity.Known() {
			return fetchTarget{}, fmt.Errorf("no torrent identity supplied")
		}
		return fetchTarget{identity: spec.Identity}, nil
	}
	info, err := artifact.ParsePeerMetainfo(spec.Metainfo)
	if err != nil {
		return fetchTarget{}, err
	}
	identity := spec.Identity
	if !identity.Known() {
		identity, err = IdentityFromInfo(info)
	} else {
		err = identity.Matches(info)
	}
	if err != nil {
		return fetchTarget{}, err
	}
	return fetchTarget{identity: identity, info: info}, nil
}

// validatePeers turns a spec into a dialable peer list. An empty list is only
// acceptable when a peer source exists, because that is the "nobody yet, keep
// asking" mode (G10 item 2); without one it is a caller error and says so with
// the remedy instead of waiting for a peer that cannot arrive. A tracker is
// such a source: announcing on and announce URLs on this torrent mean the
// library's announce schedule can introduce peers on its own (docs/archive/plan/tracker.md
// gate 3). Under --no-announce the refusal stands, because the process has
// silenced every announce and no peer can arrive.
func (p *Peer) validatePeers(spec FetchSpec) ([]torrent.PeerInfo, error) {
	// Drop addresses that are this node: a hint, a DHT answer or a PEX message can all carry
	// our own address back, and dialling it only produces sockets that never connect.
	peers, err := peerInfos(spec.Peers)
	if err != nil {
		return nil, err
	}
	if len(peers) == 0 && spec.Discover == nil && !p.trackerDiscovery(spec) && len(spec.Webseeds) == 0 {
		return nil, fmt.Errorf("%w: no peers supplied for %s and no discovery source; "+
			"pass an explicit peer address, a magnet with x.pe, or enable discovery",
			ErrNoPeers, labelFor(spec, artifact.Info{}))
	}
	return peers, nil
}

// trackerDiscovery reports whether this transfer can find peers through
// trackers: announcing on, and announce URLs on this torrent after the merge
// of the peer's configured tiers and the spec's own (the magnet tr= case).
func (p *Peer) trackerDiscovery(spec FetchSpec) bool {
	if !p.TrackersEnabled() {
		return false
	}
	if len(p.trackerTiers(spec.Trackers)) > 0 {
		return true
	}
	if len(spec.Metainfo) == 0 {
		return false
	}
	// Exact metainfo is itself a tracker carrier. Looking only at configured
	// and locator tiers made a tracker-only .torrent fetch fail before mount.
	mi, err := metainfo.Load(bytes.NewReader(spec.Metainfo))
	return err == nil && len(mi.UpvertedAnnounceList()) > 0
}

// dropSelf removes candidates that name this node. A peer hint, a DHT answer or a PEX
// message can all carry our own address back, and dialling it only produces sockets that
// never connect: a home router rarely routes a host to its own external address.
func (p *Peer) dropSelf(peers []torrent.PeerInfo) []torrent.PeerInfo {
	if len(peers) == 0 || len(p.addrs) == 0 {
		return peers
	}
	own := make(map[string]struct{}, len(p.addrs))
	for _, addr := range p.addrs {
		if normalized, err := PeerAddr(addr); err == nil {
			own[normalized] = struct{}{}
		}
	}
	if len(own) == 0 {
		return peers
	}
	kept := make([]torrent.PeerInfo, 0, len(peers))
	for _, info := range peers {
		if _, isSelf := own[info.Addr.String()]; isSelf {
			continue
		}
		kept = append(kept, info)
	}
	return kept
}

// labelFor names a transfer in errors before its metadata is known.
func labelFor(spec FetchSpec, info artifact.Info) string {
	if info.Name != "" {
		return info.Name
	}
	if spec.Identity.Known() {
		return spec.Identity.Primary()
	}
	return "torrent"
}
