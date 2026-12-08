// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"errors"
	"testing"
)

func TestRepositoryNameIsSignedAndRoundTrips(t *testing.T) {
	s, _ := signedSnapshot(t)
	data, err := s.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	decoded, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := decoded.ValidateForRepository(); err != nil {
		t.Fatalf("ValidateForRepository: %v", err)
	}
	if decoded.Name != "test" {
		t.Fatalf("Name = %q, want test", decoded.Name)
	}

	decoded.Name = "other"
	if err := decoded.ValidateForRepository(); err == nil {
		t.Fatal("changing the signed repository name did not invalidate the snapshot")
	}
}

func TestRepositoryNameRejectsUnsafeMetadata(t *testing.T) {
	s, _ := signedSnapshot(t)
	for _, name := range []string{"", ".", "..", "../escape", `sub\dir`, "bad\x00name"} {
		s.Name = name
		if err := s.Validate(); !errors.Is(err, ErrInvalidSnapshot) {
			t.Errorf("Validate(%q) error = %v, want ErrInvalidSnapshot", name, err)
		}
	}
}
