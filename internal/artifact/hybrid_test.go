// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact_test

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
)

// These values were calculated independently from BEP 3 and BEP 52 using the
// deterministic writeFile byte pattern, canonical bencode, 16 KiB blocks, zero
// block-hash padding, and HashForPiecePad-equivalent piece padding. They are not
// outputs copied from the Go implementation under test.
var hybridVectors = []struct {
	size int
	root string
	v1   string
	v2   string
}{
	{1, "6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d", "697f01ca0f4305dc6a5861414d0ef8ff199caced", "5976a4ec5a416e7218a8587de144289330a764b8a153ecd6e67c2d7c136877bf"},
	{16 * 1024, "582bf46c154f087f3ba98b298fbe978c18f8b60cae2d67d7cb5c233396744125", "86c04cf14d6f2c00d9fc37ede63e7aeaa4e6daf8", "0bbbcac8e9850f26e94410f371b34dde561548c06b4098884b784e7c684e628a"},
	{16*1024 + 1, "7ed9de8522475cafc28b051eb5526b88b8d90b2dbc5e1a3fd5970e6cb3b25c68", "f2f0d9f87bdb629f7e637b69133796eef4bc9f91", "017f068822440e75404c028159d50880d7a6cc16594ac9a9669dedf3a0567e70"},
	{artifact.PieceLengthFloor, "83fcc51c069a60c8c2f1c9545e9c5733b9f68fa1924802cc1d096975c189a5e6", "8e300546059c1d0a0e0c0c1699ec37681120e68d", "75d5d5784f79cc8d7bfccec9eefba359da1a28252c5223ccafb096e8f249e3e0"},
	{artifact.PieceLengthFloor + 1, "e413d8c0eb0717eeae4a7f1f3e5a5da6a3429be56426b4cab1221c671f3539f9", "0473a3655be3fdcc955572dbd471b65b356160cd", "bf797c1554a1a827142ae465d350955825e1d7cf01ad1919ff034dc846c63aaf"},
	{3*artifact.PieceLengthFloor + 123, "8757ee9f33de22256a07ced091f50c35033aa2e4009392412ce08d0e031a102c", "e34adee0474f0284568e5db37930172ccf891fde", "69d1e73dbb99e69bacfd76d82b887fa8fad269b006a9c236d3225e0ee340f071"},
}

func TestIngestHybridKnownAnswerVectors(t *testing.T) {
	for _, vector := range hybridVectors {
		t.Run(stringSize(vector.size), func(t *testing.T) {
			dir, src := stageFixture(t, vector.size)
			desc, err := dir.IngestHybrid(src, "got-1.bundle")
			if err != nil {
				t.Fatalf("IngestHybrid: %v", err)
			}
			if desc.InfoHash != vector.v1 || desc.InfoHashV2 != vector.v2 {
				t.Fatalf("hash pair = %s/%s, want %s/%s", desc.InfoHash, desc.InfoHashV2, vector.v1, vector.v2)
			}
			parsed, err := artifact.Parse(desc.Metainfo)
			if err != nil {
				t.Fatalf("Parse hybrid: %v", err)
			}
			if parsed.InfoHash != vector.v1 || parsed.InfoHashV2 != vector.v2 || parsed.Length != int64(vector.size) {
				t.Fatalf("parsed hybrid = %+v", parsed)
			}
			assertHybridVectorShape(t, desc.Metainfo, vector.root, vector.size)
		})
	}
}

func stringSize(size int) string {
	return "bytes_" + strconv.Itoa(size)
}

func assertHybridVectorShape(t *testing.T, data []byte, rootHex string, size int) {
	t.Helper()
	var mi metainfo.MetaInfo
	if err := bencode.Unmarshal(data, &mi); err != nil {
		t.Fatal(err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatal(err)
	}
	root, err := hex.DecodeString(rootHex)
	if err != nil {
		t.Fatal(err)
	}
	assertHybridTree(t, info, root, size)
	assertHybridLayer(t, mi, root, size)
	if err := metainfo.ValidatePieceLayers(mi.PieceLayers, &info.FileTree, info.PieceLength); err != nil {
		t.Fatalf("independent engine rejected piece layer: %v", err)
	}
}

func assertHybridTree(t *testing.T, info metainfo.Info, root []byte, size int) {
	t.Helper()
	if info.MetaVersion != 2 || len(info.Files) != 0 || len(info.FileTree.Dir) != 0 || info.FileTree.File.Length != int64(size) || info.FileTree.File.PiecesRoot != string(root) {
		t.Fatalf("hybrid shape = meta %d files %d tree %+v", info.MetaVersion, len(info.Files), info.FileTree)
	}
}

func assertHybridLayer(t *testing.T, mi metainfo.MetaInfo, root []byte, size int) {
	t.Helper()
	wantLayers := 0
	if size > artifact.PieceLengthFloor {
		wantLayers = 1
	}
	if len(mi.PieceLayers) != wantLayers {
		t.Fatalf("piece layers = %d, want %d", len(mi.PieceLayers), wantLayers)
	}
	if wantLayers == 1 {
		layer := mi.PieceLayers[string(root)]
		pieces := (size + artifact.PieceLengthFloor - 1) / artifact.PieceLengthFloor
		if len(layer) != pieces*sha256.Size {
			t.Fatalf("compact layer is %d bytes, want %d", len(layer), pieces*sha256.Size)
		}
	}
}

func TestLegacyV1FixtureRemainsExact(t *testing.T) {
	dir, src := stageFixture(t, 8192)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	if desc.InfoHash != "e48d4de8c91a1715a07dd8c02c67036e6f27409e" || desc.InfoHashV2 != "" {
		t.Fatalf("legacy descriptor hashes = %s/%s", desc.InfoHash, desc.InfoHashV2)
	}
	if got := sha256.Sum256(desc.Metainfo); hex.EncodeToString(got[:]) != "80e0f9f25ae0d7d33d6dc7fe50f6f08ee1708988538e20febcee7570e6d67310" {
		t.Fatalf("legacy metainfo SHA-256 = %x", got)
	}
	parsed, err := artifact.Parse(desc.Metainfo)
	if err != nil || parsed.InfoHashV2 != "" {
		t.Fatalf("legacy parse = %+v, %v", parsed, err)
	}
}

func TestHybridReAnnouncePreservesExactInfoAndBothHashes(t *testing.T) {
	dir, src := stageFixture(t, 3*artifact.PieceLengthFloor+123)
	desc, err := dir.IngestHybrid(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	var before metainfo.MetaInfo
	if err := bencode.Unmarshal(desc.Metainfo, &before); err != nil {
		t.Fatal(err)
	}
	rewritten, err := artifact.ReAnnounce(desc.Metainfo, []string{"http://tracker.example/announce"})
	if err != nil {
		t.Fatal(err)
	}
	var after metainfo.MetaInfo
	if err := bencode.Unmarshal(rewritten, &after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after.InfoBytes, before.InfoBytes) {
		t.Fatal("reannounce changed hybrid info bytes")
	}
	parsed, err := artifact.Parse(rewritten)
	if err != nil || parsed.InfoHash != desc.InfoHash || parsed.InfoHashV2 != desc.InfoHashV2 {
		t.Fatalf("reannounce pair = %+v, %v; want %s/%s", parsed, err, desc.InfoHash, desc.InfoHashV2)
	}
}

func TestVerifyHybridDataChecksV1AndV2Independently(t *testing.T) {
	dir, src := stageFixture(t, 2*artifact.PieceLengthFloor+123)
	desc, err := dir.IngestHybrid(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := artifact.VerifyData(data, desc.Metainfo); err != nil {
		t.Fatal(err)
	}

	badV1 := rewriteMetainfo(t, desc.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
		info.Pieces[0] ^= 0xff
	})
	if err := artifact.VerifyData(data, badV1); !errors.Is(err, artifact.ErrPieceMismatch) {
		t.Fatalf("bad v1 piece error = %v, want ErrPieceMismatch", err)
	}

	corrupt := append([]byte(nil), data...)
	corrupt[len(corrupt)-1] ^= 0xff
	v1OnlyForCorrupt := rewriteMetainfo(t, desc.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
		for start, index := 0, 0; start < len(corrupt); start, index = start+artifact.PieceLengthFloor, index+1 {
			end := min(start+artifact.PieceLengthFloor, len(corrupt))
			sum := sha1.Sum(corrupt[start:end])
			copy(info.Pieces[index*sha1.Size:(index+1)*sha1.Size], sum[:])
		}
	})
	if err := artifact.VerifyData(corrupt, v1OnlyForCorrupt); !errors.Is(err, artifact.ErrPieceMismatch) {
		t.Fatalf("bad v2 root with valid v1 pieces error = %v, want ErrPieceMismatch", err)
	}

	badLayer := rewriteMetainfo(t, desc.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
		for root, layer := range mi.PieceLayers {
			raw := []byte(layer)
			raw[len(raw)-1] ^= 0xff
			mi.PieceLayers[root] = string(raw)
		}
	})
	if err := artifact.VerifyData(data, badLayer); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
		t.Fatalf("bad piece layer error = %v, want ErrUnsafeMetainfo", err)
	}
	if err := artifact.VerifyData(data[:len(data)-1], desc.Metainfo); !errors.Is(err, artifact.ErrPieceMismatch) {
		t.Fatalf("truncated hybrid error = %v, want ErrPieceMismatch", err)
	}
}

func TestParseRejectsHostileHybridShapes(t *testing.T) {
	dir, src := stageFixture(t, artifact.PieceLengthFloor+1)
	valid, err := dir.IngestHybrid(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	oneDir, oneSrc := stageFixture(t, 4096)
	onePiece, err := oneDir.IngestHybrid(oneSrc, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string][]byte{
		"v2 only": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.Length = 0
			info.Pieces = nil
		}),
		"missing tree": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.FileTree = metainfo.FileTree{}
		}),
		"nested tree": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			leaf := metainfo.FileTree{File: info.FileTree.File}
			info.FileTree = metainfo.FileTree{Dir: map[string]metainfo.FileTree{"got-1.bundle": leaf}}
		}),
		"tree length": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.FileTree.File.Length--
		}),
		"short root": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.FileTree.File.PiecesRoot = "short"
		}),
		"long root": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.FileTree.File.PiecesRoot = string(make([]byte, 33))
		}),
		"missing layer": rewriteMetainfo(t, valid.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
			mi.PieceLayers = nil
		}),
		"unknown layer": rewriteMetainfo(t, valid.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
			mi.PieceLayers["unknown"] = string(make([]byte, 32))
		}),
		"short layer": rewriteMetainfo(t, valid.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
			for root, layer := range mi.PieceLayers {
				mi.PieceLayers[root] = layer[:len(layer)-1]
			}
		}),
		"one-piece layer": rewriteMetainfo(t, onePiece.Metainfo, func(mi *metainfo.MetaInfo, info *metainfo.Info) {
			mi.PieceLayers = map[string]string{info.FileTree.File.PiecesRoot: string(make([]byte, 32))}
		}),
		"non-power-of-two piece": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.PieceLength = 3 * 16384
			info.Pieces = piecesFor(info.Length, info.PieceLength)
		}),
		"legacy tree": rewriteMetainfo(t, valid.Metainfo, func(mi *metainfo.MetaInfo, info *metainfo.Info) {
			info.MetaVersion = 0
			mi.PieceLayers = nil
		}),
		"unknown meta version": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.MetaVersion = 3
		}),
		"symlink": rewriteMetainfo(t, valid.Metainfo, func(_ *metainfo.MetaInfo, info *metainfo.Info) {
			info.Attr = "l"
			info.SymlinkPath = []string{"target"}
		}),
		"webseed": rewriteMetainfo(t, valid.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
			mi.UrlList = []string{"https://example.invalid/payload"}
		}),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := artifact.Parse(data); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
				t.Fatalf("Parse error = %v, want ErrUnsafeMetainfo", err)
			}
		})
	}
}

func TestParseRejectsDuplicateDictionaryKeys(t *testing.T) {
	dir, src := stageFixture(t, 4096)
	desc, err := dir.IngestHybrid(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	var mi metainfo.MetaInfo
	if err := bencode.Unmarshal(desc.Metainfo, &mi); err != nil {
		t.Fatal(err)
	}
	duplicate := []byte("d4:info" + string(mi.InfoBytes) + "4:info" + string(mi.InfoBytes) + "e")
	if _, err := artifact.Parse(duplicate); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
		t.Fatalf("duplicate info error = %v, want ErrUnsafeMetainfo", err)
	}
}

func TestParseRejectsEmptyV2Carriers(t *testing.T) {
	legacyDir, legacySrc := stageFixture(t, 4096)
	legacy, err := legacyDir.Ingest(legacySrc, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	hybridDir, hybridSrc := stageFixture(t, 4096)
	hybrid, err := hybridDir.IngestHybrid(hybridSrc, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	var legacyMI, hybridMI metainfo.MetaInfo
	if err := bencode.Unmarshal(legacy.Metainfo, &legacyMI); err != nil {
		t.Fatal(err)
	}
	if err := bencode.Unmarshal(hybrid.Metainfo, &hybridMI); err != nil {
		t.Fatal(err)
	}
	withEmptyLayers := func(info bencode.Bytes) []byte {
		data, err := bencode.Marshal(map[string]any{"info": info, "piece layers": map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	fields := map[string]bencode.Bytes{}
	if err := bencode.Unmarshal(legacyMI.InfoBytes, &fields); err != nil {
		t.Fatal(err)
	}
	fields["file tree"] = bencode.Bytes("de")
	emptyTreeInfo, err := bencode.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	emptyTree, err := bencode.Marshal(map[string]any{"info": bencode.Bytes(emptyTreeInfo)})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"legacy empty layers": withEmptyLayers(legacyMI.InfoBytes),
		"hybrid empty layers": withEmptyLayers(hybridMI.InfoBytes),
		"legacy empty tree":   emptyTree,
	} {
		if _, err := artifact.Parse(data); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
			t.Fatalf("%s error = %v, want ErrUnsafeMetainfo", name, err)
		}
	}
}

func rewriteMetainfo(t *testing.T, data []byte, mutate func(*metainfo.MetaInfo, *metainfo.Info)) []byte {
	t.Helper()
	var mi metainfo.MetaInfo
	if err := bencode.Unmarshal(data, &mi); err != nil {
		t.Fatal(err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatal(err)
	}
	mutate(&mi, &info)
	mi.InfoBytes, err = bencode.Marshal(&info)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := mi.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
