// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"fmt"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/snapshot"
)

const (
	TorrentVersionV1     = "v1"
	TorrentVersionHybrid = "hybrid"
)

// NormalizeTorrentVersion applies the backward-compatible v1 default and
// rejects v2-only or unknown strings before any repository/state mutation.
func NormalizeTorrentVersion(value string) (string, error) {
	switch value {
	case "", TorrentVersionV1:
		return TorrentVersionV1, nil
	case TorrentVersionHybrid:
		return TorrentVersionHybrid, nil
	default:
		return "", fmt.Errorf("unsupported torrent version %q (want v1 or hybrid)", value)
	}
}

func hybridMode(value string) bool { return value == TorrentVersionHybrid }

// bindSnapshotHashPairs makes the selected publication mode and every staged
// descriptor agree before the snapshot is signed.
func bindSnapshotHashPairs(snap *snapshot.Snapshot, chunks []artifact.Descriptor, hybrid bool) error {
	if !hybrid {
		for _, desc := range chunks {
			if desc.InfoHashV2 != "" {
				return fmt.Errorf("v1 publication received hybrid artifact %s", desc.Name)
			}
		}
		return nil
	}
	pairs := make(map[string]string, len(chunks))
	for _, desc := range chunks {
		if len(desc.InfoHashV2) != 64 {
			return fmt.Errorf("hybrid publication artifact %s has no full v2 hash", desc.Name)
		}
		pairs[desc.InfoHash] = desc.InfoHashV2
	}
	return snap.SetV2InfoHashes(pairs)
}
