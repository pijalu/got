// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/anacrolix/dht/v2/bep44"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/torrentx"
)

// Identity converts the versioned discovery record to the opaque transfer value.
func (it Item) Identity() (torrentx.Identity, error) {
	return torrentx.NewIdentity(it.InfoHash, it.InfoHashV2)
}

const (
	// V2Salt isolates the dual hash-pair record from old got/v1 readers.
	V2Salt        = "got/v2"
	v2ValuePrefix = "v2|"
)

// TargetV2 returns the dual record's independent BEP-44 rendezvous target.
func TargetV2(pub ed25519.PublicKey) bep44.Target { return targetAtSalt(pub, V2Salt) }

// EncodeV2Item renders exactly v2|<v1>|<full-v2>.
func EncodeV2Item(it Item) ([]byte, error) {
	if err := ValidateV2Item(it); err != nil {
		return nil, err
	}
	return []byte(v2ValuePrefix + it.InfoHash + "|" + it.InfoHashV2), nil
}

func ValidateV2Item(it Item) error {
	if err := ValidateItem(Item{Sequence: it.Sequence, InfoHash: it.InfoHash}); err != nil {
		return err
	}
	return validateFullV2(it.InfoHashV2)
}

func validateFullV2(hash string) error {
	if len(hash) != 64 || hash != strings.ToLower(hash) {
		return fmt.Errorf("%w: full v2 hash %q must be 64 lowercase hex characters", ErrBadItem, hash)
	}
	decoded, err := hex.DecodeString(hash)
	if err != nil || len(decoded) != 32 {
		return fmt.Errorf("%w: full v2 hash %q is not SHA-256 hex", ErrBadItem, hash)
	}
	return nil
}

// DecodeV2Item parses the value only; Sequence comes from the BEP-44 envelope.
func DecodeV2Item(value []byte) (Item, error) {
	parts := strings.Split(string(value), "|")
	if len(parts) != 3 || parts[0] != "v2" {
		return Item{}, fmt.Errorf("%w: v2 value must have exactly three fields", ErrBadItem)
	}
	it := Item{InfoHash: parts[1], InfoHashV2: parts[2]}
	if err := ValidateV2Item(Item{Sequence: 1, InfoHash: it.InfoHash, InfoHashV2: it.InfoHashV2}); err != nil {
		return Item{}, err
	}
	return it, nil
}

// SignV2Item signs a value at the independent got/v2 salt.
func SignV2Item(key *identity.Key, seq int64, value []byte) []byte {
	return signItemAtSalt(key, V2Salt, seq, value)
}

// selectLatestItems resolves ordinary propagation skew while making an
// equal-sequence v1 disagreement or signed integrity failure fatal.
func selectLatestItems(dual Item, dualErr error, legacy Item, legacyErr error) (Item, error) {
	if err := validLookupErrors(dualErr, legacyErr); err != nil {
		return Item{}, err
	}
	dualOK, legacyOK := dualErr == nil, legacyErr == nil
	if dualOK && legacyOK {
		if dual.Sequence == legacy.Sequence && dual.InfoHash != legacy.InfoHash {
			return Item{}, fmt.Errorf("%w: sequence %d has v1 %s and %s across got/v1 and got/v2", ErrEquivocation, dual.Sequence, dual.InfoHash, legacy.InfoHash)
		}
		if legacy.Sequence > dual.Sequence {
			return legacy, nil
		}
		return dual, nil
	}
	if dualOK {
		return dual, nil
	}
	if legacyOK {
		return legacy, nil
	}
	if legacyErr != nil {
		return Item{}, legacyErr
	}
	return Item{}, dualErr
}

func validLookupErrors(errs ...error) error {
	for _, err := range errs {
		// An unavailable independent record must not hide a valid sibling.
		// Caller cancellation and signed-integrity failures remain fatal.
		if err != nil && !errors.Is(err, ErrNoItem) && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
	}
	return nil
}
