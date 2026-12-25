// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"fmt"
	"net"
	"strconv"

	"github.com/anacrolix/torrent"
)

// ListenAddrs returns the raw addresses the peer's sockets are bound to. With
// a wildcard bind these carry unspecified hosts ("0.0.0.0:port"): useful
// diagnostics, never peer hints. AdvertiseAddrs is what other machines get told.
func (p *Peer) ListenAddrs() []string { return append([]string(nil), p.addrs...) }

const maxConnectedPeerDiagnostics = 64

// recordConnected keeps completed handshakes after a connection closes. Current
// PeerConns alone cannot explain a failed transfer because finished or refused
// connections may already have disappeared by the time the error is rendered.
func (p *Peer) recordConnected(infoHash string, addr fmt.Stringer) {
	if addr == nil {
		return
	}
	p.connMu.Lock()
	defer p.connMu.Unlock()
	peers := p.connected[infoHash]
	if peers == nil {
		peers = make(map[string]struct{})
		p.connected[infoHash] = peers
	}
	if len(peers) >= maxConnectedPeerDiagnostics {
		return
	}
	peers[addr.String()] = struct{}{}
}

func (p *Peer) connectedPeers(infoHash string) []string {
	p.connMu.RLock()
	defer p.connMu.RUnlock()
	peers := p.connected[infoHash]
	out := make([]string, 0, len(peers))
	for addr := range peers {
		out = append(out, addr)
	}
	return out
}

// AdvertiseAddrs returns the addresses other machines should be told, best
// first: the explicitly bound host, the primary outbound address, or the
// router-reported external address — always with the actual bound port, and
// never an unspecified host. An empty result means "no dialable hint is
// known": the caller omits x.pe and reports discovery-only operation instead
// of inventing an address.
func (p *Peer) AdvertiseAddrs() []string {
	addrs := p.announceAddrs(p.listenHost, p.natProver(true))
	if p.autoController() == nil {
		return addrs
	}
	return p.appendAutoRelayAddr(p.withoutAutoRelayAddr(addrs))
}

// AdvertiseAddrsCached is AdvertiseAddrs without the router: it answers from
// what a previous Map proved and never knocks on the gateway. Status views
// use it — a control RPC must not block on UPnP discovery inside its dial
// timeout — which means the edge appears there once some announce, pointer,
// or fetch path proved it, and honestly absent before that.
func (p *Peer) AdvertiseAddrsCached() []string {
	addrs := p.announceAddrs(p.listenHost, p.natProver(false))
	if p.autoController() == nil {
		return addrs
	}
	return p.appendAutoRelayAddr(p.withoutAutoRelayAddr(addrs))
}

// AdvertisedPort returns the port publications must announce: the mapped
// external port when the router proves one, else the bound port. It is the
// same split transmission's session keeps between local_peer_port and
// advertised_peer_port — a remapping router hands out an edge port that
// differs from the socket's, and the announce payload names the edge.
func (p *Peer) AdvertisedPort() int {
	return p.advertisedPortOf(p.natProver(true))
}

// AdvertisedPortCached is AdvertisedPort without the router: the mapped
// external port only if one is already proven, else the bound port.
func (p *Peer) AdvertisedPortCached() int {
	return p.advertisedPortOf(p.natProver(false))
}

// advertisedPortOf resolves the announce port through one mapper face. A nil
// prover keeps the bound port, which is exactly what the socket got.
func (p *Peer) advertisedPortOf(prove func(int) (string, int, bool)) int {
	if port, err := p.Port(); err == nil && prove != nil {
		if _, extPort, ok := prove(port); ok {
			return extPort
		}
		return port
	}
	port, _ := p.Port()
	return port
}

// natProver picks which mapper face the ladder uses: the blocking Map where
// a wait is honest (pointer, magnet, announce payload), the cached TryMap
// where an RPC must answer immediately. A nil mapper contributes nothing
// either way.
func (p *Peer) natProver(blocking bool) func(int) (string, int, bool) {
	if p.nat == nil {
		return nil
	}
	if blocking {
		return p.nat.Map
	}
	return p.nat.TryMap
}

// DataDir returns the directory this peer holds its files in.
func (p *Peer) DataDir() string { return p.dataDir }

// Port returns the dialable port announcements must carry.
func (p *Peer) Port() (int, error) {
	if len(p.addrs) == 0 {
		return 0, errors.New("torrent peer is not listening")
	}
	_, port, err := net.SplitHostPort(p.addrs[0])
	if err != nil {
		return 0, fmt.Errorf("parse peer address %q: %w", p.addrs[0], err)
	}
	value, err := strconv.Atoi(port)
	if err != nil {
		return 0, fmt.Errorf("parse peer port %q: %w", port, err)
	}
	return value, nil
}

// Hashes returns every info-hash this peer holds, in registration order.
func (p *Peer) Hashes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.hashes...)
}

// AnnounceHashes returns every full identity held by the peer. Wire routing
// truncates only at the discovery boundary; Hashes retains legacy enumeration.
func (p *Peer) AnnounceHashes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.announceHashes...)
}

// TrackerAnnouncing reports how many mounted torrents this peer announces to
// trackers, so a statistics consumer can see tracker announcing is live. It
// is a gauge of torrents with trackers, not an announce success count: the
// announce schedule belongs to the client library. A NoAnnounce peer reports
// zero even when its torrents carry announce URLs — the gauge measures
// announcing, and the carriers live in the pointer and metainfo on disk.
func (p *Peer) TrackerAnnouncing() int64 {
	if !p.announceEnabled {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var n int64
	for _, t := range p.byHash {
		mi := t.Metainfo()
		if mi.Announce != "" || len(mi.AnnounceList) > 0 {
			n++
		}
	}
	return n
}

// TrackersEnabled reports whether this peer announces to trackers at all:
// configured trackers turn announcing on (a loopback test pins a tracker on
// 127.0.0.1), and NoAnnounce outranks every carrier. Like the peer cap, the
// switch has no other externally visible effect, so it is observed directly.
func (p *Peer) TrackersEnabled() bool { return p.announceEnabled }

// LocalDiscovery reports whether BEP 14 multicast announcing is live: a
// requested switch is only honoured on a public listener, so this answers what
// the client actually got rather than what the caller asked for.
func (p *Peer) LocalDiscovery() bool { return p.localDiscovery }

// SuperSeeding lives in superseed.go, beside the policy it reports.

// Uploaded reports the payload bytes this peer has sent for one info-hash. It is
// the only honest way to say a peer contributed to a transfer.
func (p *Peer) Uploaded(infoHash string) int64 {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	stats := t.Stats()
	return stats.BytesWrittenData.Int64()
}

// Downloaded reports the payload bytes this peer has received for one info-hash.
func (p *Peer) Downloaded(infoHash string) int64 {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	stats := t.Stats()
	return stats.BytesReadData.Int64()
}

// ActivePeers reports how many peer connections this torrent holds right now. It exists
// so a test can observe that a configured peer cap is actually enforced: the cap has no
// other externally visible effect.
func (p *Peer) ActivePeers(infoHash string) int {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	return t.Stats().ActivePeers
}

// torrentFor looks up a registered torrent by info-hash.
func (p *Peer) torrentFor(infoHash string) *torrent.Torrent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byHash[infoHash]
}
