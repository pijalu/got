// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ErrCertPinMismatch reports that the relay's leaf certificate SHA-256 did not
// match any configured publisher pin. It is returned from TLS VerifyConnection,
// before the publisher sends its magic or key proof.
var ErrCertPinMismatch = errors.New("relay certificate pin mismatch")

// PublisherOptions configures optional checks on a publisher's outbound relay
// session. The zero value preserves unpinned TLS transport behavior.
type PublisherOptions struct {
	// CertPin pins the SHA-256 of the relay leaf certificate DER. Accepts 64 hex
	// characters, an optional "sha256:" prefix, or a comma-separated list of
	// pins. Empty disables certificate pinning.
	CertPin string
}

// CertPinFromDER returns the lowercase hex SHA-256 pin of a certificate's DER.
func CertPinFromDER(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// ParseCertPins validates and decodes a CertPin string into 32-byte SHA-256
// digests, de-duplicating repeated pins and preserving order. Empty input
// returns nil with no error.
func ParseCertPins(value string) ([][sha256.Size]byte, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	pins := make([][sha256.Size]byte, 0, len(parts))
	seen := make(map[[sha256.Size]byte]struct{}, len(parts))
	for _, part := range parts {
		pin, err := parseCertPin(part)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[pin]; exists {
			continue
		}
		seen[pin] = struct{}{}
		pins = append(pins, pin)
	}
	return pins, nil
}

func parseCertPin(raw string) ([sha256.Size]byte, error) {
	text := strings.TrimSpace(raw)
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "sha256:") {
		text = strings.TrimSpace(text[len("sha256:"):])
	}
	if len(text) != 2*sha256.Size {
		return [sha256.Size]byte{}, fmt.Errorf("invalid relay certificate pin %q: want 64 hex characters (32-byte SHA-256 of leaf certificate DER)", raw)
	}
	decoded, err := hex.DecodeString(text)
	if err != nil || len(decoded) != sha256.Size {
		return [sha256.Size]byte{}, fmt.Errorf("invalid relay certificate pin %q: non-hex SHA-256 digest", raw)
	}
	var pin [sha256.Size]byte
	copy(pin[:], decoded)
	return pin, nil
}
