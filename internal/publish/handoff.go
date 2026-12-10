// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"encoding/json"
	"fmt"

	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/packed"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/swarm"
)

// RefreshDaemonHandoff replaces a closing foreground seeder's availability
// hints with the live daemon's addresses. The signed snapshot and artifacts do
// not change. Every locator is refreshed before the caller reports a successful
// handoff, so packed-only and pointer-file consumers never receive a dead port.
func RefreshDaemonHandoff(result *Result, peerHints []string) error {
	ptr, err := pointer.ReadFile(result.PointerPath)
	if err != nil {
		return fmt.Errorf("read daemon pointer: %w", err)
	}
	if ptr.Repository != result.Repository || ptr.Sequence != result.Sequence || ptr.SnapshotSHA256 != result.Digest {
		return fmt.Errorf("daemon pointer advanced while the publication was being handed off")
	}
	peers, _ := swarm.Normalize(peerHints)
	if len(peers) == 0 {
		return fmt.Errorf("daemon has no dialable seeder address")
	}
	link, err := magnetLink(result.SnapshotArtifact, peers, ptr.Trackers)
	if err != nil {
		return fmt.Errorf("rebuild daemon magnet: %w", err)
	}
	short, err := (packed.Link{
		RepositoryID: result.Repository, Sequence: result.Sequence,
		SnapshotInfoHash: result.SnapshotArtifact.InfoHash, Peers: peers,
	}).String()
	if err != nil {
		return fmt.Errorf("rebuild packed daemon link: %w", err)
	}
	ptr.Peers = peers
	data, err := json.MarshalIndent(ptr, "", "  ")
	if err != nil {
		return fmt.Errorf("encode daemon pointer: %w", err)
	}
	if err := fsx.WriteFileAtomic(result.PointerPath, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write daemon pointer: %w", err)
	}
	if result.TorrentPath != "" {
		if _, err := writeTorrent(result.TorrentPath, result.SnapshotArtifact, peers); err != nil {
			return fmt.Errorf("refresh daemon torrent: %w", err)
		}
	}
	result.Magnet = link
	result.Packed = short
	result.PeerHints = peers
	return nil
}
