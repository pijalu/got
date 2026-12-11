// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/types/infohash"
	infohash_v2 "github.com/anacrolix/torrent/types/infohash-v2"

	"github.com/pijalu/got/internal/artifact"
)

// Identity is the application-layer content identity. It is opaque: legacy and
// hybrid publications differ only in which digests are present, not in caller
// behavior. Version-specific field names exist only in wire/codec adapters.
type Identity struct {
	primary string
	aliases []string
}

// NewIdentity validates one legacy identity, one extended identity, or both.
// Argument order never selects behavior.
func NewIdentity(hashes ...string) (Identity, error) {
	if len(hashes) < 1 || len(hashes) > 2 {
		return Identity{}, fmt.Errorf("identity needs one or two hashes, got %d", len(hashes))
	}
	identity := Identity{aliases: make([]string, 0, len(hashes))}
	seen := make(map[int]struct{}, len(hashes))
	for _, hash := range hashes {
		if hash == "" {
			continue
		}
		if _, duplicate := seen[len(hash)]; duplicate {
			return Identity{}, fmt.Errorf("identity has more than one %d-character hash", len(hash))
		}
		seen[len(hash)] = struct{}{}
		if err := validateIdentityHash(hash); err != nil {
			return Identity{}, err
		}
		identity.aliases = append(identity.aliases, hash)
		if len(hash) == 64 {
			identity.primary = hash
		}
	}
	if len(identity.aliases) == 0 {
		return Identity{}, fmt.Errorf("identity has no hash")
	}
	if identity.primary == "" {
		identity.primary = identity.aliases[0]
	}
	return identity, nil
}

func validateIdentityHash(hash string) error {
	switch len(hash) {
	case 40:
		_, err := ParseInfoHash(hash)
		return err
	case 64:
		_, err := ParseFullInfoHashV2(hash)
		return err
	default:
		return fmt.Errorf("identity hash %q has unsupported length %d, want 40 or 64", hash, len(hash))
	}
}

// Known reports whether the value contains an identity. Its zero value means
// that exact metainfo must supply the identity.
func (id Identity) Known() bool { return id.primary != "" }

// IdentityFromInfo converts the metainfo codec's result into the common value.
func IdentityFromInfo(info artifact.Info) (Identity, error) {
	return NewIdentity(info.InfoHash, info.InfoHashV2)
}

// IdentityFromExactInfoBytes learns the identities committed by engine-validated
// info bytes. Strict outer metainfo validation still happens before use.
func IdentityFromExactInfoBytes(infoBytes []byte) (Identity, error) {
	info, err := identityInfoFromExactBytes(infoBytes)
	if err != nil {
		return Identity{}, err
	}
	return IdentityFromInfo(info)
}

func identityInfoFromExactBytes(infoBytes []byte) (artifact.Info, error) {
	if len(infoBytes) == 0 {
		return artifact.Info{}, fmt.Errorf("%w: empty info bytes", artifact.ErrUnsafeMetainfo)
	}
	var decoded metainfo.Info
	if err := bencode.Unmarshal(infoBytes, &decoded); err != nil {
		return artifact.Info{}, fmt.Errorf("%w: decode info bytes: %v", artifact.ErrUnsafeMetainfo, err)
	}
	info := artifact.Info{InfoHash: infohash.HashBytes(infoBytes).HexString()}
	if decoded.HasV2() {
		extended := infohash_v2.HashBytes(infoBytes)
		info.InfoHashV2 = extended.HexString()
	}
	return info, nil
}

// Primary is the strongest lookup identity, falling back to the legacy hash.
func (id Identity) Primary() string { return id.primary }

// Aliases returns full identities, primary first; no value is truncated.
func (id Identity) Aliases() []string {
	if len(id.aliases) == 0 {
		return nil
	}
	ordered := []string{id.primary}
	for _, hash := range id.aliases {
		if hash != id.primary {
			ordered = append(ordered, hash)
		}
	}
	return ordered
}

// LearnFromExactMetainfo returns the identity committed by exact info bytes
// after checking every identity the caller requested. The receiver is unchanged.
func (id Identity) LearnFromExactMetainfo(info artifact.Info) (Identity, error) {
	if err := id.Matches(info); err != nil {
		return Identity{}, err
	}
	return IdentityFromInfo(info)
}

// Matches checks every identity the caller specified against exact metainfo.
// A legacy locator accepts a learned extended hash; a dual locator refuses any
// substitution or downgrade.
func (id Identity) Matches(info artifact.Info) error {
	if !id.Known() {
		return fmt.Errorf("%w: no requested identity", artifact.ErrUnsafeMetainfo)
	}
	actual := make(map[string]bool, 2)
	for _, hash := range []string{info.InfoHash, info.InfoHashV2} {
		if hash != "" {
			actual[hash] = true
		}
	}
	for _, expected := range id.aliases {
		if !actual[expected] {
			return fmt.Errorf("%w: metainfo does not contain requested identity %s", artifact.ErrUnsafeMetainfo, expected)
		}
	}
	return nil
}

// DiscoverPeers queries every full identity and merges whatever peers are
// usable. Lookup failures are joined and returned even when another route found
// peers; callers can retain availability without hiding the degraded route.
func (id Identity) DiscoverPeers(ctx context.Context,
	lookup func(context.Context, string) ([]string, error),
) ([]string, error) {
	if !id.Known() {
		return nil, fmt.Errorf("cannot discover peers for an empty identity")
	}
	var peers []string
	var errs []error
	seen := make(map[string]struct{})
	for _, hash := range id.Aliases() {
		found, err := lookup(ctx, hash)
		if err != nil {
			errs = append(errs, err)
		}
		for _, peer := range found {
			if _, duplicate := seen[peer]; duplicate {
				continue
			}
			seen[peer] = struct{}{}
			peers = append(peers, peer)
		}
	}
	return peers, errors.Join(errs...)
}

// RefersTo reports whether two identities share a full digest. Exact metainfo
// and signed descriptors still decide whether the located bytes are accepted.
func (id Identity) RefersTo(other Identity) bool {
	for _, mine := range id.aliases {
		for _, theirs := range other.aliases {
			if mine == theirs {
				return true
			}
		}
	}
	return false
}

// AttachOptions is the sole engine adapter. An extended identity mounts first
// so the engine retrieves its proof layers and installs the legacy alias after
// exact metadata validation; a legacy-only identity retains its old behavior.
func (id Identity) AttachOptions() (torrent.AddTorrentOpts, error) {
	var opts torrent.AddTorrentOpts
	if !id.Known() {
		return opts, fmt.Errorf("cannot attach an empty identity")
	}
	switch len(id.primary) {
	case 40:
		parsed, err := ParseInfoHash(id.primary)
		if err != nil {
			return opts, err
		}
		opts.InfoHash = parsed
	case 64:
		parsed, err := ParseFullInfoHashV2(id.primary)
		if err != nil {
			return opts, err
		}
		opts.InfoHashV2 = g.Some(parsed)
	default:
		return opts, fmt.Errorf("identity has unsupported primary hash")
	}
	return opts, nil
}

// WireRoutes truncates every identity only at the peer/DHT boundary. Callers
// retain full identities for metadata, signatures, storage, and verification.
func (id Identity) WireRoutes() ([]infohash.T, error) {
	routes := make([]infohash.T, 0, len(id.aliases))
	seen := make(map[infohash.T]struct{}, len(id.aliases))
	for _, hash := range id.Aliases() {
		decoded, err := hex.DecodeString(hash)
		if err != nil || len(decoded) < 20 {
			return nil, fmt.Errorf("invalid identity route %q", hash)
		}
		var route infohash.T
		copy(route[:], decoded[:20])
		if _, duplicate := seen[route]; duplicate {
			return nil, fmt.Errorf("identity aliases collide on wire route %s", route.HexString())
		}
		seen[route] = struct{}{}
		routes = append(routes, route)
	}
	return routes, nil
}
