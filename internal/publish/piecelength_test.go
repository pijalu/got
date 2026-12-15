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

// TestPublishedMetainfoCarriesTheChosenPieceLength is the end-to-end claim: a
// real publication's snapshot torrent, every chunk torrent it seeds, and the
// `.torrent` file it writes for another client all declare the piece length
// ChoosePieceLength picks for their own payload. It is one publication on
// purpose — the assertion is the same for every torrent, and a publication
// starts a seeder, so the suite pays for it once.
func TestPublishedMetainfoCarriesTheChosenPieceLength(t *testing.T) {
	f := newFixture(t)
	// Bigger than one chunk, so the publication has several chunk artifacts and
	// the assertion covers more than one torrent.
	gittest.Commit(t, f.repoDir, "payload.bin", strings.Repeat("x", 200*1024), "big payload")
	torrentPath := filepath.Join(f.repoDir, "got-publication.torrent")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := publish.Publish(ctx, publish.Options{
		RepoPath:    f.repoDir,
		ChunkBytes:  64 * 1024,
		TorrentPath: torrentPath,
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

	written, err := os.ReadFile(result.TorrentPath)
	if err != nil {
		t.Fatalf("read %s: %v", result.TorrentPath, err)
	}
	filePiece, fileLength := declaredPieceLength(t, written)
	seededPiece, seededLength := declaredPieceLength(t, result.SnapshotArtifact.Metainfo)
	if fileLength != seededLength || filePiece != seededPiece {
		t.Fatalf("the .torrent declares %d bytes at %d and the seeded metainfo %d at %d",
			fileLength, filePiece, seededLength, seededPiece)
	}
	if want := artifact.ChoosePieceLength(fileLength); filePiece != want {
		t.Fatalf("the .torrent declares piece length %d for %d bytes, want the chosen %d",
			filePiece, fileLength, want)
	}
}
