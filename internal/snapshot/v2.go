// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/pijalu/got/internal/refs"
)

const (
	// V2ExtensionKey is the signed extension (extension format v2Format = 1)
	// mapping every artifact's BitTorrent v1 infohash to its full, untruncated
	// SHA-256 v2 infohash. Its version is independent of snapshot Format.
	V2ExtensionKey = "got.bittorrent.v2"
	v2Format       = 1
)

type v2Extension struct {
	Format    int               `json:"format"`
	Artifacts map[string]string `json:"artifacts"`
}

// SetV2InfoHashes adds the signed hybrid hash-pair extension after validating
// it against the complete artifact set. The receiver is unchanged on error.
func (s *Snapshot) SetV2InfoHashes(pairs map[string]string) error {
	copyPairs := make(map[string]string, len(pairs))
	for v1, v2 := range pairs {
		copyPairs[v1] = v2
	}
	raw, err := json.Marshal(v2Extension{Format: v2Format, Artifacts: copyPairs})
	if err != nil {
		return fmt.Errorf("%w: encode v2 extension: %v", ErrInvalidSnapshot, err)
	}
	extensions := make(map[string]json.RawMessage, len(s.Extensions)+1)
	for key, value := range s.Extensions {
		extensions[key] = value
	}
	extensions[V2ExtensionKey] = raw
	candidate := *s
	candidate.Extensions = extensions
	if _, _, err := candidate.V2InfoHashes(); err != nil {
		return err
	}
	s.Extensions = extensions
	return nil
}

// V2InfoHashes returns a copy of the complete signed v1/full-v2 map. present is
// false only for a legacy snapshot with no v2 extension.
func (s *Snapshot) V2InfoHashes() (map[string]string, bool, error) {
	raw, present := s.Extensions[V2ExtensionKey]
	if !present {
		return nil, false, nil
	}
	extension, err := decodeV2Extension(raw)
	if err != nil {
		return nil, true, err
	}
	if err := validateV2Pairs(extension, s.Artifacts); err != nil {
		return nil, true, err
	}
	pairs := make(map[string]string, len(extension.Artifacts))
	for v1, v2 := range extension.Artifacts {
		pairs[v1] = v2
	}
	return pairs, true, nil
}

func decodeV2Extension(raw json.RawMessage) (v2Extension, error) {
	var extension v2Extension
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&extension); err != nil {
		return extension, fmt.Errorf("%w: %s: %v", ErrInvalidSnapshot, V2ExtensionKey, err)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return extension, fmt.Errorf("%w: %s: %v", ErrInvalidSnapshot, V2ExtensionKey, err)
	}
	if extension.Format != v2Format {
		return extension, fmt.Errorf("%w: %s format %d", ErrInvalidSnapshot, V2ExtensionKey, extension.Format)
	}
	return extension, nil
}

func validateV2Pairs(extension v2Extension, artifacts []Artifact) error {
	if len(extension.Artifacts) != len(artifacts) {
		return fmt.Errorf("%w: %s has %d pairs for %d artifacts", ErrInvalidSnapshot, V2ExtensionKey, len(extension.Artifacts), len(artifacts))
	}
	seenV2 := make(map[string]struct{}, len(extension.Artifacts))
	for _, artifact := range artifacts {
		v2, ok := extension.Artifacts[artifact.InfoHash]
		if !ok || !refs.ValidSHA256(v2) {
			return fmt.Errorf("%w: %s has missing or invalid pair for %s", ErrInvalidSnapshot, V2ExtensionKey, artifact.InfoHash)
		}
		if _, duplicate := seenV2[v2]; duplicate {
			return fmt.Errorf("%w: duplicate full v2 hash %s", ErrInvalidSnapshot, v2)
		}
		seenV2[v2] = struct{}{}
	}
	for v1, v2 := range extension.Artifacts {
		if !refs.ValidOID(v1) || !refs.ValidSHA256(v2) {
			return fmt.Errorf("%w: non-canonical v1/v2 pair %s/%s", ErrInvalidSnapshot, v1, v2)
		}
	}
	return nil
}

// ArtifactByHash looks up either a 20-byte v1 or full 32-byte v2 infohash. A
// truncated v2 hash is only a wire route and is never accepted as a full hash.
func (s *Snapshot) ArtifactByHash(hash string) (Artifact, bool, error) {
	switch len(hash) {
	case 40:
		if !refs.ValidOID(hash) {
			return Artifact{}, false, fmt.Errorf("%w: invalid v1 infohash %q", ErrInvalidSnapshot, hash)
		}
		artifact, found := s.ArtifactByInfoHash(hash)
		return artifact, found, nil
	case 64:
		if !refs.ValidSHA256(hash) {
			return Artifact{}, false, fmt.Errorf("%w: invalid full v2 infohash %q", ErrInvalidSnapshot, hash)
		}
		pairs, present, err := s.V2InfoHashes()
		if err != nil || !present {
			return Artifact{}, false, err
		}
		for v1, v2 := range pairs {
			if v2 == hash {
				artifact, found := s.ArtifactByInfoHash(v1)
				return artifact, found, nil
			}
		}
		return Artifact{}, false, nil
	default:
		return Artifact{}, false, fmt.Errorf("%w: infohash %q is neither 20-byte v1 nor full 32-byte v2", ErrInvalidSnapshot, hash)
	}
}

// MatchArtifactHashes binds exact metainfo hashes to one signed artifact. A
// legacy artifact requires an empty v2 value; a hybrid artifact refuses a
// missing, substituted, or downgraded v2 value.
func (s *Snapshot) MatchArtifactHashes(v1, v2 string) error {
	if _, found := s.ArtifactByInfoHash(v1); !found {
		return fmt.Errorf("%w: no signed artifact has v1 infohash %s", ErrInvalidSnapshot, v1)
	}
	pairs, present, err := s.V2InfoHashes()
	if err != nil {
		return err
	}
	if !present {
		if v2 != "" {
			return fmt.Errorf("%w: legacy artifact %s unexpectedly has v2 hash", ErrInvalidSnapshot, v1)
		}
		return nil
	}
	if expected := pairs[v1]; expected == "" || v2 != expected {
		return fmt.Errorf("%w: artifact %s v2 hash does not match the signed pair", ErrInvalidSnapshot, v1)
	}
	return nil
}

func ensureJSONEOF(dec *json.Decoder) error {
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}
