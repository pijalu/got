// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// Holepunch accounting (BEP 55) is report-only: the peer adds nothing to the
// library's counters, and status is the only consumer. It lives apart from the
// rest of the peer so the read-only part of the surface is visible at a glance.

// PunchCounters is what the torrent library measures about UDP holepunching
// (BEP 55). The counters are client-wide: the library keeps one set per client,
// not per torrent, so they answer "did holepunching do anything here" rather
// than "for which info-hash". Undialable counts peer addresses a plain dial
// failed on — the pool holepunching exists for; the Dialable/Connected pairs
// count the addresses that reached a connection after a holepunch connect
// message. They are counters on purpose: zero means nothing happened, never
// that the feature is off.
type PunchCounters struct {
	// UndialableWithoutHolepunch counts peer addresses that failed to dial
	// without any holepunching attempt.
	UndialableWithoutHolepunch int
	// UndialableDialedAfterHolepunchConnect counts those addresses dialed
	// again after a holepunch connect message arrived.
	UndialableDialedAfterHolepunchConnect int
	// DialableOnlyAfterHolepunch counts addresses whose dial succeeded only
	// after such a message: the direct evidence a punch worked.
	DialableOnlyAfterHolepunch int
	// DialedAfterHolepunchConnect counts successful dials that a holepunch
	// connect message preceded.
	DialedAfterHolepunchConnect int
	// ConnectedDueToHolepunch counts the connections the library attributes
	// to holepunching.
	ConnectedDueToHolepunch int
}

// IsZero reports whether the library has counted nothing yet. Callers use it to
// keep ordinary status output unchanged for a swarm that never needed a punch.
func (c PunchCounters) IsZero() bool { return c == PunchCounters{} }

// PunchStats reports the library's holepunch counters for this peer. Every
// counter is a client-wide gauge read from the live client, so a peer that
// holds several torrents reports one shared set. A peer without a client
// reports zeroes.
func (p *Peer) PunchStats() PunchCounters {
	if p.client == nil {
		return PunchCounters{}
	}
	stats := p.client.Stats()
	return PunchCounters{
		UndialableWithoutHolepunch:            stats.NumPeersUndialableWithoutHolepunch,
		UndialableDialedAfterHolepunchConnect: stats.NumPeersUndialableWithoutHolepunchDialedAfterHolepunchConnect,
		DialableOnlyAfterHolepunch:            stats.NumPeersDialableOnlyAfterHolepunch,
		DialedAfterHolepunchConnect:           stats.NumPeersDialedSuccessfullyAfterHolepunchConnect,
		ConnectedDueToHolepunch:               stats.NumPeersProbablyOnlyConnectedDueToHolepunch,
	}
}
