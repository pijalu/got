// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/merkle"
	"github.com/anacrolix/torrent/metainfo"
	infohash_v2 "github.com/anacrolix/torrent/types/infohash-v2"
)

// IngestHybrid creates one explicitly selected v1+v2 metainfo document for the
// staged payload. The ordinary Ingest methods remain v1-only.
func (d *Dir) IngestHybrid(bundlePath, name string) (Descriptor, error) {
	return d.IngestHybridWithTrackerTiers(bundlePath, name, nil)
}

// IngestHybridWithTrackerTiers is IngestHybrid with BEP-12 announce tiers.
func (d *Dir) IngestHybridWithTrackerTiers(bundlePath, name string, trackers [][]string) (Descriptor, error) {
	return d.ingest(bundlePath, name, trackers, true)
}

// buildHybridMetainfo adds the exact single-file BEP-52 tree to the ordinary v1
// fields. Both infohashes cover the same resulting InfoBytes.
func buildHybridMetainfo(path string, trackers [][]string) (miBytes []byte, v1, v2 string, err error) {
	pieceLength, err := pieceLengthForFile(path)
	if err != nil {
		return nil, "", "", err
	}
	info := metainfo.Info{PieceLength: pieceLength}
	if err := info.BuildFromFilePath(path); err != nil {
		return nil, "", "", fmt.Errorf("build torrent info for %s: %w", path, err)
	}
	root, layers, err := buildV2Hashes(path, info.Length, info.PieceLength)
	if err != nil {
		return nil, "", "", err
	}
	info.MetaVersion = 2
	info.FileTree = metainfo.FileTree{File: metainfo.FileTreeFile{
		Length:     info.Length,
		PiecesRoot: string(root[:]),
	}}
	if err := metainfo.ValidatePieceLayers(layers, &info.FileTree, info.PieceLength); err != nil {
		return nil, "", "", fmt.Errorf("validate constructed v2 piece layers: %w", err)
	}
	return encodeMetainfo(info, trackers, layers)
}

// encodeMetainfo is the common deterministic encoder. A full v2 identity is
// returned only for the complete hybrid shape, never for arbitrary v1 bytes.
func encodeMetainfo(info metainfo.Info, trackers [][]string, layers map[string]string) (miBytes []byte, v1, v2 string, err error) {
	infoBytes, err := bencode.Marshal(&info)
	if err != nil {
		return nil, "", "", fmt.Errorf("encode torrent info: %w", err)
	}
	mi := metainfo.MetaInfo{InfoBytes: infoBytes, PieceLayers: layers}
	if len(trackers) > 0 && len(trackers[0]) > 0 {
		mi.Announce = trackers[0][0]
		mi.AnnounceList = trackers
	}
	var buf bytes.Buffer
	if err := mi.Write(&buf); err != nil {
		return nil, "", "", fmt.Errorf("encode metainfo: %w", err)
	}
	if buf.Len() > MaxMetainfoBytes {
		return nil, "", "", fmt.Errorf("%w: metainfo is %d bytes, limit is %d", ErrUnsafeMetainfo, buf.Len(), MaxMetainfoBytes)
	}
	v1 = mi.HashInfoBytes().HexString()
	if info.MetaVersion == 2 {
		hash := infohash_v2.HashBytes(infoBytes)
		v2 = hash.HexString()
	}
	return buf.Bytes(), v1, v2, nil
}

// buildV2Hashes uses the pinned engine's streaming BEP-52 Merkle hasher. The
// file root uses zero block-hash padding; piece-layer entries additionally pad
// a final partial piece to the declared piece length before the outer root is
// checked with HashForPiecePad by ValidatePieceLayers.
func buildV2Hashes(path string, length, pieceLength int64) ([sha256.Size]byte, map[string]string, error) {
	var zero [sha256.Size]byte
	file, err := os.Open(path)
	if err != nil {
		return zero, nil, fmt.Errorf("open staged artifact for v2 hashes: %w", err)
	}
	defer file.Close()
	whole := merkle.NewHash()
	n, err := io.Copy(whole, file)
	if err != nil {
		return zero, nil, fmt.Errorf("hash v2 blocks: %w", err)
	}
	if n != length {
		return zero, nil, fmt.Errorf("hash v2 blocks: read %d bytes, expected %d", n, length)
	}
	var root [sha256.Size]byte
	copy(root[:], whole.Sum(nil))
	if length <= pieceLength {
		return root, nil, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return zero, nil, fmt.Errorf("rewind v2 piece hashing: %w", err)
	}
	compact := make([]byte, 0, int((length-1)/pieceLength+1)*sha256.Size)
	for offset := int64(0); offset < length; {
		piece := merkle.NewHash()
		want := min(pieceLength, length-offset)
		n, err := io.CopyN(piece, file, want)
		if err != nil {
			return zero, nil, fmt.Errorf("hash v2 piece at %d: read %d/%d bytes: %w", offset, n, want, err)
		}
		if n != want {
			return zero, nil, fmt.Errorf("hash v2 piece at %d: read %d/%d bytes", offset, n, want)
		}
		compact = append(compact, piece.SumMinLength(nil, int(pieceLength))...)
		offset += want
	}
	return root, map[string]string{string(root[:]): string(compact)}, nil
}

// rejectEmptyV2Carriers handles empty dictionaries explicitly: decoding them
// into Go maps produces nil, which otherwise looks identical to an absent key.
func rejectEmptyV2Carriers(data []byte) error {
	var outer map[string]bencode.Bytes
	if err := bencode.Unmarshal(data, &outer); err != nil {
		return fmt.Errorf("%w: decode metainfo dictionary: %v", ErrUnsafeMetainfo, err)
	}
	if bytes.Equal(outer["piece layers"], bencode.Bytes("de")) {
		return fmt.Errorf("%w: empty piece-layer dictionary must be omitted", ErrUnsafeMetainfo)
	}
	var info map[string]bencode.Bytes
	if raw, ok := outer["info"]; ok {
		if err := bencode.Unmarshal(raw, &info); err != nil {
			return fmt.Errorf("%w: decode info dictionary: %v", ErrUnsafeMetainfo, err)
		}
	}
	if bytes.Equal(info["file tree"], bencode.Bytes("de")) {
		return fmt.Errorf("%w: empty file-tree dictionary must be omitted", ErrUnsafeMetainfo)
	}
	return nil
}

// validateVersionedShape distinguishes exact legacy v1 from hybrid v1+v2 and
// returns a full v2 hash only for the latter. All tree invariants are checked
// before calling the engine helpers that assume a 32-byte root.
func validateVersionedShape(mi *metainfo.MetaInfo, info metainfo.Info, provenance Provenance) (string, error) {
	if err := checkURLList(mi, provenance); err != nil {
		return "", err
	}
	if info.MetaVersion == 0 {
		if mi.PieceLayers != nil || info.FileTree.Dir != nil || info.FileTree.File.Length != 0 || len(info.FileTree.File.PiecesRoot) != 0 {
			return "", fmt.Errorf("%w: legacy v1 metainfo carries v2 fields", ErrUnsafeMetainfo)
		}
		return "", nil
	}
	if info.MetaVersion != 2 {
		return "", fmt.Errorf("%w: meta version %d is not v1 or hybrid v2", ErrUnsafeMetainfo, info.MetaVersion)
	}
	if err := validateHybridShape(mi, info); err != nil {
		return "", err
	}
	hash := infohash_v2.HashBytes(mi.InfoBytes)
	return hash.HexString(), nil
}

// checkURLList applies the provenance rule to the document's top-level url-list:
// refused with the historical wording when nobody vouches for the document,
// tolerated when only its info dict is proven, and bounded when got authored it
// (webseed.go). No path returns the origins: the only webseeds a peer ever dials
// are the ones an operator named, and they travel as an explicit fetch option.
func checkURLList(mi *metainfo.MetaInfo, provenance Provenance) error {
	if len(mi.UrlList) == 0 {
		return nil
	}
	switch provenance {
	case ProvenanceAuthored:
		return validateWebseeds(mi.UrlList)
	case ProvenancePeer:
		return nil
	default:
		return fmt.Errorf("%w: webseeds are not supported", ErrUnsafeMetainfo)
	}
}

func validateHybridShape(mi *metainfo.MetaInfo, info metainfo.Info) error {
	if info.PieceLength&(info.PieceLength-1) != 0 {
		return fmt.Errorf("%w: v2 piece length %d is not a power of two", ErrUnsafeMetainfo, info.PieceLength)
	}
	if len(info.FileTree.Dir) != 0 {
		return fmt.Errorf("%w: hybrid file tree must contain exactly one root file", ErrUnsafeMetainfo)
	}
	if info.FileTree.File.Length != info.Length || len(info.FileTree.File.PiecesRoot) != sha256.Size {
		return fmt.Errorf("%w: hybrid file tree length/root does not match the v1 file", ErrUnsafeMetainfo)
	}
	if err := info.FileTree.Validate(); err != nil {
		return fmt.Errorf("%w: invalid hybrid file tree: %v", ErrUnsafeMetainfo, err)
	}
	if err := validateHybridLayers(mi.PieceLayers, info); err != nil {
		return err
	}
	if err := metainfo.ValidatePieceLayers(mi.PieceLayers, &info.FileTree, info.PieceLength); err != nil {
		return fmt.Errorf("%w: invalid v2 piece layers: %v", ErrUnsafeMetainfo, err)
	}
	return nil
}

func validateHybridLayers(layers map[string]string, info metainfo.Info) error {
	root := info.FileTree.File.PiecesRoot
	if info.Length <= info.PieceLength {
		if layers != nil {
			return fmt.Errorf("%w: one-piece hybrid has an unnecessary piece layer", ErrUnsafeMetainfo)
		}
		return nil
	}
	layer, ok := layers[root]
	if len(layers) != 1 || !ok {
		return fmt.Errorf("%w: hybrid must have exactly the root-keyed piece layer", ErrUnsafeMetainfo)
	}
	pieces := (info.Length-1)/info.PieceLength + 1
	want := int(pieces) * sha256.Size
	if len(layer) != want {
		return fmt.Errorf("%w: piece layer is %d bytes, want %d", ErrUnsafeMetainfo, len(layer), want)
	}
	return nil
}

func verifyV2Data(data []byte, info metainfo.Info) error {
	hash := merkle.NewHash()
	if _, err := hash.Write(data); err != nil {
		return fmt.Errorf("%w: hash v2 blocks: %v", ErrPieceMismatch, err)
	}
	if !bytes.Equal(hash.Sum(nil), []byte(info.FileTree.File.PiecesRoot)) {
		return fmt.Errorf("%w: v2 pieces root of %s hashes elsewhere", ErrPieceMismatch, info.Name)
	}
	return nil
}
