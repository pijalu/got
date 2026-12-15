// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Observability views: what this engine can honestly report about the torrents
// it holds and the peers connected to them. The views carry measurements, not
// policy — bounding, labelling, and rendering belong to whoever serves them —
// so a cap or a name format never has to be spelled twice.

package torrentx

import (
	"slices"
	"strings"

	"github.com/anacrolix/torrent"
)

// PeerView is one live peer connection: who it is, where it came from, and how
// much of the torrent it claims to hold. Progress is that claim as a fraction
// of the torrent's pieces, never inferred from the bytes we happened to
// receive: a peer that has everything and has sent nothing yet reports 1.
type PeerView struct {
	// Addr is the peer's remote address, "ip:port".
	Addr string
	// Source names the discovery carrier that produced the peer: tracker,
	// incoming, dht, pex, lsd, holepunch, or direct. The library's carrier
	// codes are translated here, so no caller has to spell one.
	Source string
	// Client is the peer's software name when its handshake carried one.
	Client string
	// Pieces is how many pieces the peer claims to hold; TotalPieces is how
	// many the torrent has.
	Pieces      int
	TotalPieces int
	// Progress is Pieces/TotalPieces in [0,1], zero when the torrent has no
	// pieces to hold.
	Progress float64
	// DownloadedBytes and UploadedBytes are the payload bytes exchanged over
	// this connection, one direction each.
	DownloadedBytes int64
	UploadedBytes   int64
}

// TorrentView is one mounted torrent: its identity, its piece progress, and the
// peers connected to it. Complete says every byte is present, which for a
// content-addressed artifact is also the statement that it is seeding.
type TorrentView struct {
	InfoHash        string
	Name            string
	Length          int64
	BytesCompleted  int64
	PiecesTotal     int
	PiecesComplete  int
	Seeders         int
	Complete        bool
	DownloadedBytes int64
	UploadedBytes   int64
	Peers           []PeerView
}

// PieceCounters is process-wide piece progress: the completed pieces of every
// mounted torrent, and the pieces those torrents are made of.
type PieceCounters struct {
	Complete int
	Total    int
}

// mountedTorrent pairs an info-hash with the library's torrent, so a view keeps
// the identifier the daemon already knows as well as the object it measures.
type mountedTorrent struct {
	hash string
	t    *torrent.Torrent
}

// TorrentViews reports every torrent this peer holds in registration order,
// with each torrent's peers ordered by address, so two reads of one state render
// identically.
func (p *Peer) TorrentViews() []TorrentView {
	mounted := p.mounted()
	views := make([]TorrentView, 0, len(mounted))
	for _, m := range mounted {
		views = append(views, torrentViewOf(m))
	}
	return views
}

// PieceCounters sums piece progress over every mounted torrent: the aggregate a
// statistics reply and a metrics endpoint both report.
func (p *Peer) PieceCounters() PieceCounters {
	var counters PieceCounters
	for _, m := range p.mounted() {
		counters.Complete += m.t.Stats().PiecesComplete
		counters.Total += int(m.t.NumPieces())
	}
	return counters
}

// mounted copies the held torrents under the lock, in registration order. The
// lock is released before anything is measured: measuring takes the library's
// own locks, and holding ours across them would order the two.
func (p *Peer) mounted() []mountedTorrent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]mountedTorrent, 0, len(p.hashes))
	for _, hash := range p.hashes {
		if t := p.byHash[hash]; t != nil {
			out = append(out, mountedTorrent{hash: hash, t: t})
		}
	}
	return out
}

func torrentViewOf(m mountedTorrent) TorrentView {
	stats := m.t.Stats()
	view := TorrentView{
		InfoHash:        m.hash,
		Name:            m.t.Name(),
		Length:          m.t.Length(),
		BytesCompleted:  m.t.BytesCompleted(),
		PiecesTotal:     int(m.t.NumPieces()),
		PiecesComplete:  stats.PiecesComplete,
		Seeders:         stats.ConnectedSeeders,
		DownloadedBytes: stats.BytesReadData.Int64(),
		UploadedBytes:   stats.BytesWrittenData.Int64(),
		Peers:           peerViews(m.t),
	}
	view.Complete = view.Length > 0 && view.BytesCompleted == view.Length
	return view
}

// peerViews measures every connected peer of one torrent. A peer whose remote
// address the library no longer knows is still listed: dropping it would hide a
// connection that is holding a slot.
func peerViews(t *torrent.Torrent) []PeerView {
	conns := t.PeerConns()
	total := int(t.NumPieces())
	views := make([]PeerView, 0, len(conns))
	for _, conn := range conns {
		stats := conn.Stats()
		view := PeerView{
			Addr:            peerAddrOf(conn),
			Source:          peerSourceName(conn.Discovery),
			Client:          peerClientName(conn),
			Pieces:          stats.RemotePieceCount,
			TotalPieces:     total,
			DownloadedBytes: stats.BytesReadData.Int64(),
			UploadedBytes:   stats.BytesWrittenData.Int64(),
		}
		if total > 0 {
			view.Progress = float64(stats.RemotePieceCount) / float64(total)
		}
		views = append(views, view)
	}
	slices.SortFunc(views, func(a, b PeerView) int { return strings.Compare(a.Addr, b.Addr) })
	return views
}

// peerClientName reports the software name a peer announced in its handshake,
// or "" when it announced none (or announced something that is not a string).
func peerClientName(conn *torrent.PeerConn) string {
	name, _ := conn.PeerClientName.Load().(string)
	return name
}

// peerAddrOf renders a connection's remote address, or "" when the library has
// already dropped it.
func peerAddrOf(conn *torrent.PeerConn) string {
	if conn.RemoteAddr == nil {
		return ""
	}
	return conn.RemoteAddr.String()
}

// peerSourceName translates the library's discovery carrier codes into the words
// an operator reads. An unknown carrier is passed through rather than hidden:
// a new discovery path should be visible in status before it is named here.
func peerSourceName(source torrent.PeerSource) string {
	switch source {
	case "":
		return "unknown"
	case torrent.PeerSourceTracker:
		return "tracker"
	case torrent.PeerSourceIncoming:
		return "incoming"
	case torrent.PeerSourceDhtGetPeers, torrent.PeerSourceDhtAnnouncePeer:
		return "dht"
	case torrent.PeerSourcePex:
		return "pex"
	case torrent.PeerSourceLPD:
		return "lsd"
	case torrent.PeerSourceUtHolepunch:
		return "holepunch"
	case torrent.PeerSourceDirect:
		return "direct"
	}
	return string(source)
}
