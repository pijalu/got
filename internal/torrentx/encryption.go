// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/anacrolix/torrent"
)

// EnvEncryption names the BitTorrent header obfuscation policy (BEP 8 /
// MSE/PE) for a process that takes no flag: a git remote helper or a daemon
// job. It spells the same three values as --encryption, so one variable
// configures a whole deployment the way GOT_MAX_* does.
const EnvEncryption = "GOT_ENCRYPTION"

// ErrBadEncryptionPolicy reports a policy value that is not one of the three
// accepted modes. It is wrapped by the parse so a caller can tell a mistyped
// policy from any other configuration failure.
var ErrBadEncryptionPolicy = errors.New("invalid encryption policy")

// EncryptionPolicy is the BitTorrent header obfuscation posture: whether the
// handshake is obfuscated, whether that is mandatory, or whether it is off
// altogether. Obfuscation hides the protocol from a passive observer's
// classifier; it is not access control and it is not confidentiality, because
// got's payloads are already signed and public.
type EncryptionPolicy uint8

const (
	// EncryptionPrefer obfuscates the handshake but still talks to a peer that
	// does not, which is the library's default and the only posture that
	// reaches every swarm: a require-only peer and a plaintext-only peer cannot
	// both be served by one client.
	EncryptionPrefer EncryptionPolicy = iota
	// EncryptionRequire refuses any peer whose handshake is not obfuscated, in
	// both directions. It narrows the swarm to peers that obfuscate, so an
	// operator choosing it accepts that the repository is invisible to a peer
	// that will not.
	EncryptionRequire
	// EncryptionDisable prefers a plaintext BitTorrent handshake: got offers
	// plaintext first and never demands obfuscation, which is what a peer
	// behind an inspecting middlebox or on a metered CPU may need. It is not a
	// refusal of obfuscation: the library falls back to an obfuscated handshake
	// when a peer will not talk plaintext, so this mode stays reachable.
	EncryptionDisable
)

// ParseEncryptionPolicy reads one of the three accepted spellings. Anything
// else is refused with the accepted values named: a policy the operator
// mistyped must be a usage error, never a silent fallback to a posture they
// did not ask for.
func ParseEncryptionPolicy(value string) (EncryptionPolicy, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "prefer":
		return EncryptionPrefer, nil
	case "require":
		return EncryptionRequire, nil
	case "disable":
		return EncryptionDisable, nil
	default:
		return EncryptionPrefer, fmt.Errorf("%w: encryption policy %q must be prefer, require, or disable",
			ErrBadEncryptionPolicy, value)
	}
}

// EncryptionPolicyFromEnv resolves the policy the environment names. Unset
// means the default posture, so a process that never mentions encryption runs
// exactly as it did before the switch existed.
func EncryptionPolicyFromEnv() (EncryptionPolicy, error) {
	raw := strings.TrimSpace(os.Getenv(EnvEncryption))
	if raw == "" {
		return EncryptionPrefer, nil
	}
	policy, err := ParseEncryptionPolicy(raw)
	if err != nil {
		return EncryptionPrefer, fmt.Errorf("%s: %w", EnvEncryption, err)
	}
	return policy, nil
}

// String is the spelling the flag, the environment, the saved daemon policy,
// and status all use — one word per mode, no synonyms.
func (p EncryptionPolicy) String() string {
	switch p {
	case EncryptionRequire:
		return "require"
	case EncryptionDisable:
		return "disable"
	default:
		return "prefer"
	}
}

// HeaderObfuscationPolicy is the library config this posture maps onto:
// Preferred is the handshake tried first and RequirePreferred makes it
// mandatory in both directions (the library compares the peer's handshake
// against Preferred when RequirePreferred is set, and refuses a connection
// that fails the comparison). Preferred=false without RequirePreferred is
// "plaintext first", not "plaintext only": the library's dialler falls back
// to an obfuscated handshake when the first attempt fails.
func (p EncryptionPolicy) HeaderObfuscationPolicy() torrent.HeaderObfuscationPolicy {
	switch p {
	case EncryptionRequire:
		return torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: true}
	case EncryptionDisable:
		return torrent.HeaderObfuscationPolicy{Preferred: false, RequirePreferred: false}
	default:
		return torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: false}
	}
}

// EncryptionPolicy reports the header obfuscation posture this peer is
// actually running, which is what status answers: the resolved policy, not the
// operator's request.
func (p *Peer) EncryptionPolicy() EncryptionPolicy { return p.encryption }
