// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/types/infohash"
	infohash_v2 "github.com/anacrolix/torrent/types/infohash-v2"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fsx"
)

// ErrMetadataTimeout reports a peer set that never supplied the info dict.
var ErrMetadataTimeout = errors.New("timed out fetching torrent metadata")

// MetadataSpec asks for the info dict of one torrent by info-hash.
type MetadataSpec struct {
	// DataDir is the client data directory; metadata exchange needs one but
	// writes nothing into it.
	DataDir string
	// Identity is the opaque content identity whose metadata is requested.
	Identity Identity
	// Peers are explicit "host:port" addresses; swarm discovery is disabled
	// unless Discover is also set.
	Peers []string
	// Discover is polled while the exchange runs, so a locator with no peer
	// hints waits for discovery instead of failing outright (§9.6).
	Discover func(ctx context.Context) ([]string, error)
	// Trackers are announce tiers the locator carried (magnet tr=); they are
	// merged into the exchange torrent so peers can come from the tracker too.
	Trackers   [][]string
	NoTrackers bool
	// Timeout bounds the exchange when ctx has no deadline.
	Timeout time.Duration
}

// Metadata performs a BEP-9 metadata exchange with explicit peers and returns
// the validated view and the exact metainfo bytes.
func Metadata(ctx context.Context, spec MetadataSpec) (artifact.Info, []byte, error) {
	peer, err := OpenPeer(PeerConfig{DataDir: spec.DataDir, NoSeed: true, Trackers: spec.Trackers, NoTrackers: spec.NoTrackers})
	if err != nil {
		return artifact.Info{}, nil, err
	}
	defer func() { _ = peer.Close() }()
	return peer.Metadata(ctx, FetchSpec{
		Identity: spec.Identity,
		Peers:    spec.Peers,
		Discover: spec.Discover,
		Trackers: spec.Trackers,
		Timeout:  spec.Timeout,
	})
}

// ByInfoHashSpec asks for a whole single-file torrent by info-hash: metadata
// first, then the bytes it describes.
type ByInfoHashSpec struct {
	// DataDir receives the downloaded file.
	DataDir string
	// Identity is the opaque content identity whose metadata is requested.
	Identity Identity
	// Peers are explicit "host:port" addresses.
	Peers []string
	// Discover is polled while the transfer runs, so a locator with no peer
	// hints waits for discovery instead of failing outright (§9.6).
	Discover func(ctx context.Context) ([]string, error)
	// Trackers are announce tiers the locator carried (magnet tr=); they are
	// merged into the transfer torrent so peers can come from the tracker too.
	Trackers   [][]string
	NoTrackers bool
	// Encryption is the header obfuscation posture of the throwaway client
	// this transfer runs on: prefer (the zero value), require, or disable.
	Encryption EncryptionPolicy
	// Timeout bounds the whole transfer when ctx has no deadline.
	Timeout time.Duration
}

// DownloadByInfoHash fetches a single-file torrent that a caller only knows by
// info-hash with a throwaway client. It returns the validated view, the metainfo
// bytes and the local path; integrity against the info-hash is guaranteed by the
// torrent's own piece hashes, and the caller still verifies whatever digest it
// holds.
func DownloadByInfoHash(ctx context.Context, spec ByInfoHashSpec) (artifact.Info, []byte, string, error) {
	peer, err := OpenPeer(PeerConfig{DataDir: spec.DataDir, NoSeed: true, Trackers: spec.Trackers,
		NoTrackers: spec.NoTrackers, Encryption: spec.Encryption})
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	defer func() { _ = peer.Close() }()
	info, miBytes, path, err := peer.FetchByInfoHash(ctx, FetchSpec{
		Identity: spec.Identity,
		Peers:    spec.Peers,
		Discover: spec.Discover,
		Trackers: spec.Trackers,
		Timeout:  spec.Timeout,
	})
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	if _, size, err := fsx.HashFile(path); err != nil {
		return artifact.Info{}, nil, "", fmt.Errorf("hash downloaded %s: %w", info.Name, err)
	} else if size != info.Length {
		return artifact.Info{}, nil, "", fmt.Errorf("%w: %s is %d bytes, metadata says %d",
			ErrArtifactMismatch, info.Name, size, info.Length)
	}
	return info, miBytes, path, nil
}

// ParseInfoHash validates a lowercase hex v1 info-hash.
func ParseInfoHash(hexHash string) (infohash.T, error) {
	if len(hexHash) != 40 {
		return infohash.T{}, fmt.Errorf("info-hash %q is %d characters, want 40", hexHash, len(hexHash))
	}
	if hexHash != strings.ToLower(hexHash) {
		return infohash.T{}, fmt.Errorf("info-hash %q is not lowercase", hexHash)
	}
	var hash infohash.T
	if err := hash.FromHexString(hexHash); err != nil {
		return infohash.T{}, fmt.Errorf("info-hash %q is not hexadecimal", hexHash)
	}
	if hash.IsZero() {
		return infohash.T{}, fmt.Errorf("info-hash %q is the zero hash", hexHash)
	}
	return hash, nil
}

// ParseRouteInfoHash returns the 20-byte peer/DHT route for v1 or full v2.
// Truncation happens here only; full v2 verification always uses all 32 bytes.
func ParseRouteInfoHash(hexHash string) (infohash.T, error) {
	if len(hexHash) == 64 {
		hash, err := ParseFullInfoHashV2(hexHash)
		if err != nil {
			return infohash.T{}, err
		}
		var route infohash.T
		copy(route[:], hash[:20])
		return route, nil
	}
	return ParseInfoHash(hexHash)
}

// ParseFullInfoHashV2 validates a complete, lowercase SHA-256 v2 infohash. A
// 20-byte truncated v2 route is deliberately not accepted here.
func ParseFullInfoHashV2(hexHash string) (infohash_v2.T, error) {
	if len(hexHash) != 64 {
		return infohash_v2.T{}, fmt.Errorf("v2 info-hash %q is %d characters, want 64", hexHash, len(hexHash))
	}
	if hexHash != strings.ToLower(hexHash) {
		return infohash_v2.T{}, fmt.Errorf("v2 info-hash %q is not lowercase", hexHash)
	}
	var hash infohash_v2.T
	if err := hash.FromHexString(hexHash); err != nil {
		return infohash_v2.T{}, fmt.Errorf("v2 info-hash %q is not hexadecimal", hexHash)
	}
	if hash == (infohash_v2.T{}) {
		return infohash_v2.T{}, fmt.Errorf("v2 info-hash %q is the zero hash", hexHash)
	}
	return hash, nil
}

// waitForCompleteMetainfo waits for hash-checked info bytes and any outer
// layers required to represent those bytes as strict Got hybrid metainfo.
func waitForCompleteMetainfo(ctx context.Context, t *torrent.Torrent, label string) error {
	if err := waitForInfo(ctx, t, label); err != nil {
		return err
	}
	return waitForHybridLayers(ctx, t, label)
}

// waitForHybridLayers keeps the engine's fast v1 metadata path from racing
// ahead without the outer BEP-52 piece layers. A multi-piece hybrid cannot be
// returned as exact Got metainfo until those bytes arrive and can be validated.
func waitForHybridLayers(ctx context.Context, t *torrent.Torrent, label string) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		mi := t.Metainfo()
		info, err := mi.UnmarshalInfo()
		if err != nil {
			return fmt.Errorf("decode hybrid metadata for %s: %w", label, err)
		}
		if info.MetaVersion != 2 || info.Length <= info.PieceLength || len(mi.PieceLayers) != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: v2 piece layers for %s: %v", ErrMetadataTimeout, label, ctx.Err())
		case <-ticker.C:
		}
	}
}

// encodeMetainfo renders the exact info bytes and BEP-52 layers a peer
// advertised, so callers can use the same strict parser as staged artifacts.
func encodeMetainfo(t *torrent.Torrent) ([]byte, error) {
	runtime := t.Metainfo()
	if len(runtime.InfoBytes) == 0 {
		return nil, fmt.Errorf("%w: torrent has no info", ErrMetadataTimeout)
	}
	// InfoBytes are already exact and hash-checked by the engine. Preserve the
	// outer piece layers too: re-encoding only Info() would strip hybrid proof.
	layers := runtime.PieceLayers
	if len(layers) == 0 {
		layers = nil
	}
	mi := metainfo.MetaInfo{InfoBytes: runtime.InfoBytes, PieceLayers: layers}
	var buf bytes.Buffer
	if err := mi.Write(&buf); err != nil {
		return nil, fmt.Errorf("encode metainfo: %w", err)
	}
	return buf.Bytes(), nil
}
