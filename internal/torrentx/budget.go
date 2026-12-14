// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// The peer cap belongs to the process, not to one swarm. A publication holds one
// torrent per chunk (docs/seeding.md), so a per-torrent cap multiplied by the
// chunk count: `--max-peers 20` on a 100-chunk publication permitted 2000
// established connections, which is the opposite of what an operator asking for
// 20 wanted. This file owns the other half of the answer: one client-wide budget
// shared by every torrent the client holds, split evenly and re-derived whenever
// a torrent is mounted or dropped.
//
// The library keeps the per-torrent ceiling on the torrent
// (Torrent.SetMaxEstablishedConns) and the client-wide counters on the
// configuration (Limits.Apply), so the budget has to be applied in both places:
// the configuration cannot know how many torrents will be mounted.

// PeerBudget is the client-wide peer budget in force right now: the number the
// operator set, how many torrents share it, and the share each one holds. It is
// what a status view reports, so an operator can see the effective number rather
// than inferring it from the flag they passed.
type PeerBudget struct {
	// TotalPeers is the client-wide budget the operator set. Zero means the
	// client runs unlimited, as the library does by default.
	TotalPeers int
	// Torrents is how many torrents share the budget right now.
	Torrents int
	// PerTorrent is the established-connection cap each mounted torrent holds.
	// Zero means the library default applies.
	PerTorrent int
	// Effective is the number of established connections the whole client may
	// hold at this instant: the mounted torrents at their derived cap each. It
	// is the number a per-torrent cap alone could not bound, and it never
	// exceeds TotalPeers when one was set.
	Effective int
}

// PeerBudget reports the peer budget in force for the torrents this peer holds.
func (p *Peer) PeerBudget() PeerBudget {
	p.budgetMu.Lock()
	defer p.budgetMu.Unlock()
	return PeerBudget{
		TotalPeers: p.limits.TotalPeers,
		Torrents:   p.budgetTorrents,
		PerTorrent: p.budgetCap,
		Effective:  p.budgetTorrents * p.budgetCap,
	}
}

// PeerCap returns the established-connection cap in force for one torrent, or 0
// when the library default applies or the peer holds no such torrent. Every
// mounted torrent holds the same share of the one budget, so the answer is the
// same for all of them; taking the hash keeps the question honest — a caller
// asking about a torrent this peer does not serve is told so instead of reading
// another torrent's cap.
func (p *Peer) PeerCap(infoHash string) int {
	if p.torrentFor(infoHash) == nil {
		return 0
	}
	p.budgetMu.Lock()
	defer p.budgetMu.Unlock()
	return p.budgetCap
}

// rebalancePeers derives each mounted torrent's share of the client-wide peer
// budget and installs it. It runs whenever the set of mounted torrents changes —
// a registration, a dropped torrent — because the budget is one bucket: mounting
// a 100th chunk takes a share away from the other 99, and dropping one hands its
// share back. Installing a cap the torrent already holds is a no-op, so calling
// this again on an unchanged set of torrents costs nothing.
func (p *Peer) rebalancePeers() {
	torrents := p.heldTorrents()
	share := p.limits.PeerCap(len(torrents))
	p.budgetMu.Lock()
	p.budgetTorrents = len(torrents)
	p.budgetCap = share
	p.budgetMu.Unlock()
	if share <= 0 {
		return
	}
	for _, t := range torrents {
		// SetMaxEstablishedConns also sheds the connections above a lowered cap
		// and dials up to a raised one, so the share is enforced from the moment
		// it changes rather than when the next peer happens to connect.
		t.SetMaxEstablishedConns(share)
	}
}
