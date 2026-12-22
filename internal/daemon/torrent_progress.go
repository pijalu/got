// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// The observability conversion: the engine's torrent and peer views become the
// reply messages a status or statistics call carries. It lives in its own file
// because it is one pure translation plus the two bounds that keep it bounded —
// docs/archive/plan/daemon.md §9: a status request must not become an unbounded data or
// metrics-cardinality endpoint.

package daemon

import (
	"github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// Bounds on the detail a status reply carries. They are generous for an
// operator reading a snapshot and small enough that one call cannot be turned
// into a bulk export: a torrent count ceiling and a per-torrent peer list
// ceiling, both reported as a cut rather than silently applied.
const (
	// maxStatusTorrents caps how many mounted torrents a status reply lists.
	maxStatusTorrents = 64
	// maxStatusTorrentPeers caps how many peers one listed torrent reports.
	maxStatusTorrentPeers = 32
)

// torrentProgress lists the engine's torrents with their piece progress and
// live peers, in the engine's own order, cut at the bounds above. A cut torrent
// list is not flagged: the reply's own torrent count still says how many are
// mounted, so a caller can see it was cut. A cut peer list is flagged, because
// nothing else in the reply carries the real peer count.
func torrentProgress(views []torrentx.TorrentView) []*gotdv1.TorrentProgress {
	if len(views) > maxStatusTorrents {
		views = views[:maxStatusTorrents]
	}
	out := make([]*gotdv1.TorrentProgress, 0, len(views))
	for _, view := range views {
		out = append(out, &gotdv1.TorrentProgress{
			InfoHash:        view.InfoHash,
			Name:            view.Name,
			Length:          view.Length,
			BytesCompleted:  view.BytesCompleted,
			PiecesTotal:     int32(view.PiecesTotal),
			PiecesComplete:  int32(view.PiecesComplete),
			Seeders:         int32(view.Seeders),
			Complete:        view.Complete,
			DownloadedBytes: view.DownloadedBytes,
			UploadedBytes:   view.UploadedBytes,
			Peers:           torrentPeers(view.Peers),
			PeersTruncated:  len(view.Peers) > maxStatusTorrentPeers,
		})
	}
	return out
}

// torrentPeers converts one torrent's live connections, cut at the peer bound.
func torrentPeers(peers []torrentx.PeerView) []*gotdv1.TorrentPeer {
	if len(peers) > maxStatusTorrentPeers {
		peers = peers[:maxStatusTorrentPeers]
	}
	out := make([]*gotdv1.TorrentPeer, 0, len(peers))
	for _, peer := range peers {
		out = append(out, &gotdv1.TorrentPeer{
			Addr:            peer.Addr,
			Source:          peer.Source,
			Client:          peer.Client,
			Pieces:          int32(peer.Pieces),
			TotalPieces:     int32(peer.TotalPieces),
			Progress:        peer.Progress,
			DownloadedBytes: peer.DownloadedBytes,
			UploadedBytes:   peer.UploadedBytes,
		})
	}
	return out
}
