// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"

	"github.com/pijalu/got/internal/torrentx"
)

// applyEncryptionOverrides folds an explicit obfuscation posture onto the policy.
// The value is validated here, so a mistyped mode is a usage error at policy
// resolution instead of a daemon that starts with a posture nobody asked for. It
// is stored in its canonical spelling, which is what status reports.
func applyEncryptionOverrides(policy NetworkPolicy, ov PolicyOverrides) (NetworkPolicy, error) {
	if ov.Encryption == "" {
		return policy, nil
	}
	mode, err := torrentx.ParseEncryptionPolicy(ov.Encryption)
	if err != nil {
		return NetworkPolicy{}, fmt.Errorf("%w: %v", ErrBadNetworkPolicy, err)
	}
	policy.Encryption = mode.String()
	return policy, nil
}

// EncryptionPolicy is the obfuscation posture this policy runs under: the saved
// or configured mode, or the default posture when the operator never named one.
// It is the effective answer status reports, never an empty string.
func (p NetworkPolicy) EncryptionPolicy() torrentx.EncryptionPolicy {
	mode, err := torrentx.ParseEncryptionPolicy(p.Encryption)
	if err != nil {
		return torrentx.EncryptionPrefer
	}
	return mode
}

// validateEncryption refuses a saved posture that is not one of the three modes,
// so a hand-edited daemon.json cannot start a daemon with a mode it cannot map.
func (p NetworkPolicy) validateEncryption() error {
	if p.Encryption == "" {
		return nil
	}
	if _, err := torrentx.ParseEncryptionPolicy(p.Encryption); err != nil {
		return fmt.Errorf("%w: %v", ErrBadNetworkPolicy, err)
	}
	return nil
}

// encryptionConflict compares the two postures by what they mean, not by how
// they were spelled: an unnamed saved policy runs the default mode, so a request
// naming that same mode agrees with it instead of being refused.
func encryptionConflict(ov PolicyOverrides, saved NetworkPolicy) string {
	if ov.Encryption == "" {
		return ""
	}
	requested, err := torrentx.ParseEncryptionPolicy(ov.Encryption)
	if err != nil {
		return ""
	}
	if requested == saved.EncryptionPolicy() {
		return ""
	}
	return fmt.Sprintf("encryption %s but this request names %s", saved.EncryptionPolicy(), requested)
}
