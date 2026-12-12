// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"sort"
	"strings"

	"github.com/pijalu/got/internal/artifact"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/magnet"
)

// repositoryStatistics reports mounted content, not every metainfo a source
// could recover. A registered-only source therefore remains visible with zero
// mounted torrents, and a degraded source still reports any content it retained.
func (s *server) repositoryStatistics(remote bool) ([]*gotdv1.ServedRepositoryStatistics, int, int) {
	records := s.reg.List()
	details := make([]*gotdv1.ServedRepositoryStatistics, 0, len(records))
	serving := 0
	for _, rec := range records {
		metadata := protoRepository(rec)
		detail := &gotdv1.ServedRepositoryStatistics{
			RepositoryId: metadata.RepositoryId, Kind: metadata.Kind,
			Repository: metadata.Repository, RepositoryNames: metadata.Repositories,
			Enabled: metadata.Enabled, Degraded: metadata.Degraded, LastError: metadata.LastError,
		}
		if !remote {
			detail.Uri = metadata.Uri
			detail.Source = metadata.Source
		}
		// Ownership is per registry record. A globally seeded infohash may be
		// mounted for another source and must not make this record look active.
		s.seedMu.Lock()
		metainfos := append([][]byte(nil), s.seeds[rec.ID]...)
		s.seedMu.Unlock()
		seen := make(map[string]struct{}, len(metainfos))
		for _, raw := range metainfos {
			info, err := artifact.ParseAuthored(raw)
			if err != nil || s.engine.Seeded(info.InfoHash) == 0 {
				continue
			}
			if _, duplicate := seen[info.InfoHash]; duplicate {
				continue
			}
			seen[info.InfoHash] = struct{}{}
			detail.MountedTorrents++
			classifyRepositoryArtifact(detail, info.Name)
			hash := info.InfoHash
			detail.VerifiedBytesDownloaded += s.engine.Downloaded(hash)
			detail.VerifiedBytesUploaded += s.engine.Uploaded(hash)
			detail.ActivePeers += int32(s.engine.ActivePeers(hash))
		}
		if detail.MountedTorrents > 0 {
			serving++
		}
		details = append(details, detail)
	}
	sort.Slice(details, func(i, j int) bool { return details[i].RepositoryId < details[j].RepositoryId })
	return details, len(records), serving
}

func classifyRepositoryArtifact(detail *gotdv1.ServedRepositoryStatistics, name string) {
	switch {
	case strings.HasSuffix(name, magnet.SnapshotSuffix):
		detail.SnapshotTorrents++
	case strings.HasPrefix(name, "chunk-"):
		detail.ChunkTorrents++
	default:
		detail.OtherTorrents++
	}
}
