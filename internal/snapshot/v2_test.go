// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const testV2 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func TestHybridExtensionSignsAndBindsHashPairs(t *testing.T) {
	key := newKey(t)
	s := newSnapshot(t, key)
	if err := s.SetV2InfoHashes(map[string]string{testIH: testV2}); err != nil {
		t.Fatal(err)
	}
	if err := s.Sign(key); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateForRepository(); err != nil {
		t.Fatalf("hybrid snapshot failed verification: %v", err)
	}
	requireHybridHashBindings(t, s)

	s.Extensions[V2ExtensionKey] = json.RawMessage(`{"format":1,"artifacts":{"` + testIH + `":"` + strings.Repeat("0", 64) + `"}}`)
	if err := s.ValidateForRepository(); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("changed signed v2 pair error = %v, want ErrBadSignature", err)
	}
}

func requireHybridHashBindings(t *testing.T, s *Snapshot) {
	t.Helper()
	pairs, present, err := s.V2InfoHashes()
	if err != nil || !present || pairs[testIH] != testV2 {
		t.Fatalf("v2 pairs = %v, %t, %v", pairs, present, err)
	}
	requireArtifactHashLookup(t, s)
	requireMatchHashPairs(t, s)
}

func requireArtifactHashLookup(t *testing.T, s *Snapshot) {
	t.Helper()
	byV1, found, err := s.ArtifactByHash(testIH)
	if err != nil || !found {
		t.Fatalf("v1 lookup = %+v, %t, %v", byV1, found, err)
	}
	byV2, found, err := s.ArtifactByHash(testV2)
	if err != nil || !found || byV2 != byV1 {
		t.Fatalf("v2 lookup = %+v, %t, %v; want same artifact as v1", byV2, found, err)
	}
	if _, found, err := s.ArtifactByHash(testV2[:40]); err != nil || found {
		t.Fatalf("truncated v2 unexpectedly matched: %t, %v", found, err)
	}
}

func requireMatchHashPairs(t *testing.T, s *Snapshot) {
	t.Helper()
	if err := s.MatchArtifactHashes(testIH, testV2); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{"", strings.Repeat("0", 64)} {
		if err := s.MatchArtifactHashes(testIH, wrong); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("hash pair with v2 %q error = %v, want ErrInvalidSnapshot", wrong, err)
		}
	}
}

func TestLegacySnapshotHasNoV2Identity(t *testing.T) {
	s, _ := signedSnapshot(t)
	pairs, present, err := s.V2InfoHashes()
	if err != nil || present || len(pairs) != 0 {
		t.Fatalf("legacy pairs = %v, %t, %v", pairs, present, err)
	}
	if _, found, err := s.ArtifactByHash(testV2); err != nil || found {
		t.Fatalf("legacy v2 lookup = %t, %v", found, err)
	}
	if err := s.MatchArtifactHashes(testIH, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.MatchArtifactHashes(testIH, testV2); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("legacy metainfo acquired v2 identity: %v", err)
	}
}

func TestValidateRejectsInvalidV2Extensions(t *testing.T) {
	secondV1 := strings.Repeat("1", 40)
	secondV2 := strings.Repeat("2", 64)
	cases := map[string]json.RawMessage{
		"null":           nil,
		"not object":     json.RawMessage(`[]`),
		"unknown field":  json.RawMessage(`{"format":1,"artifacts":{},"extra":true}`),
		"wrong format":   json.RawMessage(`{"format":2,"artifacts":{"` + testIH + `":"` + testV2 + `"}}`),
		"null artifacts": json.RawMessage(`{"format":1,"artifacts":null}`),
		"missing pair":   json.RawMessage(`{"format":1,"artifacts":{}}`),
		"extra pair": json.RawMessage(`{"format":1,"artifacts":{"` + testIH + `":"` + testV2 + `","` +
			secondV1 + `":"` + secondV2 + `"}}`),
		"uppercase key":  json.RawMessage(`{"format":1,"artifacts":{"` + strings.ToUpper(testIH) + `":"` + testV2 + `"}}`),
		"uppercase hash": json.RawMessage(`{"format":1,"artifacts":{"` + testIH + `":"` + strings.ToUpper(testV2) + `"}}`),
		"short v2":       json.RawMessage(`{"format":1,"artifacts":{"` + testIH + `":"` + testV2[:40] + `"}}`),
		"aliased v2": json.RawMessage(`{"format":1,"artifacts":{"` + testIH + `":"` + testV2 + `","` +
			secondV1 + `":"` + testV2 + `"}}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			key := newKey(t)
			s := newSnapshot(t, key)
			if name == "aliased v2" {
				second := s.Artifacts[0]
				second.InfoHash = secondV1
				s.Artifacts = append(s.Artifacts, second)
			}
			s.Extensions[V2ExtensionKey] = raw
			if err := s.Validate(); !errors.Is(err, ErrInvalidSnapshot) {
				t.Fatalf("Validate error = %v, want ErrInvalidSnapshot", err)
			}
		})
	}
}

func TestDecodeRejectsDuplicateV2ArtifactKeys(t *testing.T) {
	key := newKey(t)
	s := newSnapshot(t, key)
	if err := s.SetV2InfoHashes(map[string]string{testIH: testV2}); err != nil {
		t.Fatal(err)
	}
	if err := s.Sign(key); err != nil {
		t.Fatal(err)
	}
	encoded, err := s.Encode()
	if err != nil {
		t.Fatal(err)
	}
	// Replace the compact or indented extension with a duplicate-key object.
	start := strings.Index(string(encoded), `"`+V2ExtensionKey+`"`)
	if start < 0 {
		t.Fatal("encoded snapshot has no v2 extension")
	}
	valueStart := strings.Index(string(encoded[start:]), "{") + start
	length := extensionValueLength(encoded[valueStart:])
	if length == 0 {
		t.Fatal("could not locate extension value boundary")
	}
	valueEnd := valueStart + length
	duplicate := `{"format":1,"artifacts":{"` + testIH + `":"` + testV2 + `","` + testIH + `":"` + testV2 + `"}}`
	mutated := append([]byte(nil), encoded[:valueStart]...)
	mutated = append(mutated, duplicate...)
	mutated = append(mutated, encoded[valueEnd:]...)
	if _, err := Decode(mutated); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("duplicate-key Decode error = %v, want ErrInvalidSnapshot", err)
	}
}

func extensionValueLength(data []byte) int {
	dec := json.NewDecoder(bytes.NewReader(data))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return 0
	}
	return len(raw)
}
