// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact_test

import (
	"bytes"
	"crypto/sha1"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
)

// metainfoPieceLength reads the declared piece length straight out of the
// encoded metainfo, independently of the parser under test.
func metainfoPieceLength(t *testing.T, data []byte) int64 {
	t.Helper()
	var mi metainfo.MetaInfo
	if err := bencode.Unmarshal(data, &mi); err != nil {
		t.Fatalf("unmarshal metainfo: %v", err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatalf("unmarshal info: %v", err)
	}
	return info.PieceLength
}

// TestChoosePieceLengthScalesPowerOfTwoPieces pins the size table: the piece
// length is a power of two inside the published bounds, it never shrinks below
// 256 KiB, and it doubles once the payload would need more than 1024 pieces.
// The table is the contract a consumer reads out of the metainfo, so the
// boundaries are asserted on both sides.
func TestChoosePieceLengthScalesPowerOfTwoPieces(t *testing.T) {
	cases := []struct {
		size int64
		want int64
	}{
		{size: 1, want: 256 * 1024},
		{size: 512 * 1024, want: 256 * 1024},
		{size: 256 << 20, want: 256 * 1024},          // 1024 pieces at the floor
		{size: (256 << 20) + 1, want: 512 * 1024},    // one byte over doubles
		{size: 512 << 20, want: 512 * 1024},          // 1024 pieces
		{size: (512 << 20) + 1, want: 1024 * 1024},   // 1 MiB
		{size: 1 << 30, want: 1024 * 1024},           // 1024 pieces
		{size: (1 << 30) + 1, want: 2 * 1024 * 1024}, // 2 MiB
		{size: 2 << 30, want: 2 * 1024 * 1024},
		{size: (2 << 30) + 1, want: 4 * 1024 * 1024}, // 4 MiB, the publisher ceiling
		{size: artifact.MaxArtifactBytes, want: 4 * 1024 * 1024},
	}
	for _, tc := range cases {
		got := artifact.ChoosePieceLength(tc.size)
		if got != tc.want {
			t.Errorf("ChoosePieceLength(%d) = %d, want %d", tc.size, got, tc.want)
		}
		if got < artifact.MinPieceLength || got > artifact.MaxPieceLength {
			t.Errorf("ChoosePieceLength(%d) = %d is outside %d..%d",
				tc.size, got, artifact.MinPieceLength, artifact.MaxPieceLength)
		}
		if got&(got-1) != 0 {
			t.Errorf("ChoosePieceLength(%d) = %d is not a power of two", tc.size, got)
		}
		// The choice never exceeds the 1024-piece target: that bound is why the
		// length grows at all.
		if pieces := (tc.size + got - 1) / got; pieces > 1024 {
			t.Errorf("%d bytes at piece length %d is %d pieces, above the 1024 target", tc.size, got, pieces)
		}
	}
}

// TestChoosePieceLengthIsDeterministic pins the reproducibility half: the same
// payload size always yields the same piece length, because a publication's
// identity is derived from the metainfo that carries it.
func TestChoosePieceLengthIsDeterministic(t *testing.T) {
	for _, size := range []int64{0, 1, 512 * 1024, 1 << 30, artifact.MaxArtifactBytes} {
		first := artifact.ChoosePieceLength(size)
		for i := 0; i < 3; i++ {
			if got := artifact.ChoosePieceLength(size); got != first {
				t.Fatalf("ChoosePieceLength(%d) returned %d then %d", size, first, got)
			}
		}
	}
}

// TestChosenPieceLengthReachesTheMetainfo pins the wiring: an ingested artifact
// carries the chosen length in its metainfo, in both the v1 and the hybrid
// shape, and the hybrid length stays a power of two as BEP 52 requires.
func TestChosenPieceLengthReachesTheMetainfo(t *testing.T) {
	dir, src := stageFixture(t, 512*1024+1234)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if _, err := artifact.Parse(desc.Metainfo); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := metainfoPieceLength(t, desc.Metainfo), artifact.ChoosePieceLength(desc.Size); got != want {
		t.Fatalf("v1 metainfo piece length is %d, want the chosen %d", got, want)
	}
	hybrid, err := dir.IngestHybrid(src, "got-2.bundle")
	if err != nil {
		t.Fatalf("IngestHybrid: %v", err)
	}
	if _, err := artifact.Parse(hybrid.Metainfo); err != nil {
		t.Fatalf("Parse hybrid: %v", err)
	}
	hybridPieceLength := metainfoPieceLength(t, hybrid.Metainfo)
	if want := artifact.ChoosePieceLength(hybrid.Size); hybridPieceLength != want {
		t.Fatalf("hybrid metainfo piece length is %d, want the chosen %d", hybridPieceLength, want)
	}
	if hybridPieceLength&(hybridPieceLength-1) != 0 {
		t.Fatalf("hybrid piece length %d is not a power of two", hybridPieceLength)
	}
}

// TestExistingPublicationsStillValidate pins backwards compatibility: metainfo
// published under the old fixed length, and under a length this build would not
// choose today, still parses and still verifies its pieces.
func TestExistingPublicationsStillValidate(t *testing.T) {
	for _, pieceLength := range []int64{16 * 1024, 256 * 1024, 1024 * 1024, 4 * 1024 * 1024} {
		data := bytes.Repeat([]byte{7}, int(3*pieceLength+99))
		info := metainfo.Info{Name: "got-1.bundle", PieceLength: pieceLength, Length: int64(len(data))}
		info.Pieces = pieceHashes(data, int(pieceLength))
		encoded, err := bencode.Marshal(info)
		if err != nil {
			t.Fatalf("encode info for piece length %d: %v", pieceLength, err)
		}
		mi := metainfo.MetaInfo{InfoBytes: encoded}
		raw, err := bencode.Marshal(mi)
		if err != nil {
			t.Fatalf("encode metainfo: %v", err)
		}
		parsed, err := artifact.Parse(raw)
		if err != nil {
			t.Errorf("a publication with piece length %d no longer parses: %v", pieceLength, err)
			continue
		}
		if parsed.Length != int64(len(data)) {
			t.Errorf("piece length %d parsed length %d, want %d", pieceLength, parsed.Length, len(data))
		}
		if err := artifact.VerifyData(data, raw); err != nil {
			t.Errorf("a publication with piece length %d no longer verifies: %v", pieceLength, err)
		}
	}
}

// pieceHashes is the legacy v1 piece-hash list: SHA-1 over each piece, the last
// one short.
func pieceHashes(data []byte, pieceLength int) []byte {
	out := []byte{}
	for start := 0; start < len(data); start += pieceLength {
		end := min(start+pieceLength, len(data))
		sum := sha1.Sum(data[start:end])
		out = append(out, sum[:]...)
	}
	return out
}
