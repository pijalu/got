// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// printDaemonTorrentsText renders the mounted torrents' piece progress and its
// live peers: the observability the status reply carries, in the form an
// operator reads without a scraper. The daemon already bounded both lists, so
// this prints what it was willing to send and nothing more.
func printDaemonTorrentsText(st daemonStatusJSON) {
	if len(st.Torrents) == 0 {
		return
	}
	fmt.Printf("torrents: %d mounted\n", len(st.Torrents))
	for _, torrent := range st.Torrents {
		printDaemonTorrentText(torrent)
	}
}

// printDaemonTorrentText renders one mounted torrent: its piece counters, its
// transfer totals, and one line per connected peer. Progress is stated twice on
// purpose — pieces verified against pieces the torrent is made of, and bytes
// against length — because a piece in flight moves the byte count before the
// hash has verified it.
func printDaemonTorrentText(torrent *gotdv1.TorrentProgress) {
	state := "downloading"
	if torrent.GetComplete() {
		state = "complete, seeding"
	}
	name := torrent.GetName()
	if name == "" {
		name = "(metadata pending)"
	}
	fmt.Printf("  %s %s: %d/%d pieces verified, %d/%d bytes, %s; %d peers (%d seeders); up %d B, down %d B\n",
		shortHash(torrent.GetInfoHash()), name,
		torrent.GetPiecesComplete(), torrent.GetPiecesTotal(),
		torrent.GetBytesCompleted(), torrent.GetLength(), state,
		len(torrent.GetPeers()), torrent.GetSeeders(),
		torrent.GetUploadedBytes(), torrent.GetDownloadedBytes())
	for _, peer := range torrent.GetPeers() {
		printDaemonPeerText(peer)
	}
	if torrent.GetPeersTruncated() {
		fmt.Println("    peers truncated at the daemon's reporting bound")
	}
}

// printDaemonPeerText renders one live peer: who it is, how it was found, and
// how much of the torrent it claims to hold.
func printDaemonPeerText(peer *gotdv1.TorrentPeer) {
	client := peer.GetClient()
	if client == "" {
		client = "unknown client"
	}
	fmt.Printf("    peer %s (%s, %s): %d/%d pieces (%d%%); up %d B, down %d B\n",
		peer.GetAddr(), peer.GetSource(), client,
		peer.GetPieces(), peer.GetTotalPieces(),
		int(peer.GetProgress()*100+0.5),
		peer.GetUploadedBytes(), peer.GetDownloadedBytes())
}
