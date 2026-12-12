// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import "github.com/anacrolix/torrent"

// Super-seeding (BEP 16) is an upload policy for the one-seeder case: instead of
// telling every peer about every piece, each peer is offered one piece at a
// time and the next only once another peer is seen holding the offered one, so
// the publisher uploads each piece about once. The switch belongs to the
// torrent, not the client, which is why this file exists separately from the
// peer: the peer only decides when a torrent enters and leaves the mode.

// SuperSeeding reports whether any held torrent is currently super-seeding,
// read back from the library rather than from the request: the switch has no
// effect on a torrent that is not complete, and Drop and Close clear it. It
// answers the operator's question "is this publisher metering its uploads", and
// false is the default answer even when the policy is on but nothing is seeded.
func (p *Peer) SuperSeeding() bool {
	for _, t := range p.heldTorrents() {
		if t.SuperSeeding() {
			return true
		}
	}
	return false
}

// heldTorrents snapshots the distinct torrents the peer tracks. The library
// takes its own client lock inside every torrent accessor, so callers must not
// hold p.mu while asking a torrent anything.
func (p *Peer) heldTorrents() []*torrent.Torrent {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := make(map[*torrent.Torrent]struct{}, len(p.byHash))
	torrents := make([]*torrent.Torrent, 0, len(p.byHash))
	for _, t := range p.byHash {
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		torrents = append(torrents, t)
	}
	return torrents
}

// applySuperSeeding puts a torrent that just entered the seeding path into (or
// out of) the requested BEP 16 mode. Calling the library setter with the value
// it already holds is a no-op, so re-registering a torrent is safe.
func (p *Peer) applySuperSeeding(t *torrent.Torrent) {
	if t == nil {
		return
	}
	t.SetSuperSeeding(p.superSeed)
}

// clearSuperSeeding drops the mode for one torrent the peer is retiring, so a
// torrent object the client hands back on a later registration starts clean.
func (p *Peer) clearSuperSeeding(t *torrent.Torrent) {
	if t == nil {
		return
	}
	t.SetSuperSeeding(false)
}
