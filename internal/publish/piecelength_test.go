// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

// declaredPieceLength decodes one encoded metainfo and reports the piece length
// and payload length it declares, read straight from the bytes a consumer gets
// rather than from the descriptor the publisher kept.
func declaredPieceLength(t *testing.T, data []byte) (pieceLength, length int64) {
	t.Helper()
	var mi metainfo.MetaInfo
	if err := bencode.Unmarshal(data, &mi); err != nil {
		t.Fatalf("unmarshal metainfo: %v", err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatalf("unmarshal info: %v", err)
	}
	return info.PieceLength, info.Length
}

// bigPayloadCommit commits a file bigger than one chunk, so a publication seeds
// several chunk artifacts and the assertion covers more than one torrent.
func bigPayloadCommit(t *testing.T, repoDir string, size int) {
	t.Helper()
	gittest.Commit(t, repoDir, "payload.bin", strings.Repeat("x", size), "big payload")
}

// TestPublishedMetainfoCarriesTheChosenPieceLength is the end-to-end claim: a
// real publication's snapshot torrent and every chunk torrent it seeds declare
// the piece length ChoosePieceLength picks for their own payload, so the size
// table is what a consumer actually downloads against.
func TestPublishedMetainfoCarriesTheChosenPieceLength(t *testing.T) {
	f := newFixture(t)
	bigPayloadCommit(t, f.repoDir, 3*512*1024)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := publish.Publish(ctx, publish.Options{
		RepoPath:   f.repoDir,
		ChunkBytes: 256 * 1024,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	t.Cleanup(result.Seeder.Close)

	seeded := [][]byte{result.SnapshotArtifact.Metainfo}
	for _, chunk := range result.Chunks {
		seeded = append(seeded, chunk.Metainfo)
	}
	if len(seeded) < 2 {
		t.Fatalf("publication seeded %d torrents, want the snapshot and at least one chunk", len(seeded))
	}
	for i, raw := range seeded {
		pieceLength, length := declaredPieceLength(t, raw)
		if want := artifact.ChoosePieceLength(length); pieceLength != want {
			t.Errorf("torrent %d declares piece length %d for %d bytes, want the chosen %d",
				i, pieceLength, length, want)
		}
		if pieceLength&(pieceLength-1) != 0 {
			t.Errorf("torrent %d declares piece length %d, which is not a power of two", i, pieceLength)
		}
	}
}

// TestPublishedTorrentFileCarriesTheChosenPieceLength checks the file a
// publisher hands to another client: the `.torrent` written for TorrentPath
// declares the same length the seeded metainfo does.
func TestPublishedTorrentFileCarriesTheChosenPieceLength(t *testing.T) {
	f := newFixture(t)
	bigPayloadCommit(t, f.repoDir, 512*1024+77)
	torrentPath := filepath.Join(f.repoDir, "got-publication.torrent")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := publish.Publish(ctx, publish.Options{
		RepoPath:    f.repoDir,
		TorrentPath: torrentPath,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	t.Cleanup(result.Seeder.Close)

	written, err := os.ReadFile(result.TorrentPath)
	if err != nil {
		t.Fatalf("read %s: %v", result.TorrentPath, err)
	}
	filePiece, fileLength := declaredPieceLength(t, written)
	seededPiece, seededLength := declaredPieceLength(t, result.SnapshotArtifact.Metainfo)
	if fileLength != seededLength {
		t.Fatalf("the .torrent declares %d bytes and the seeded metainfo %d", fileLength, seededLength)
	}
	if filePiece != seededPiece {
		t.Fatalf("the .torrent declares piece length %d and the seeded metainfo %d", filePiece, seededPiece)
	}
	if want := artifact.ChoosePieceLength(fileLength); filePiece != want {
		t.Fatalf("the .torrent declares piece length %d for %d bytes, want the chosen %d",
			filePiece, fileLength, want)
	}
}
