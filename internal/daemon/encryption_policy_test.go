// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// TestResolveEncryptionPolicyIsTheDefaultPostureWhenUnnamed proves an operator
// who never mentions encryption still gets an answer: the policy resolves to the
// default mode, and status reports it rather than an empty string.
func TestResolveEncryptionPolicyIsTheDefaultPostureWhenUnnamed(t *testing.T) {
	t.Setenv(EnvEncryption, "")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("ResolveNetworkPolicy: %v", err)
	}
	if got := policy.EncryptionPolicy(); got != torrentx.EncryptionPrefer {
		t.Fatalf("an unnamed policy resolved to %q, want prefer", got)
	}
}

// TestResolveEncryptionPolicyAcceptsTheThreeModes proves the explicit flag is
// stored in its canonical spelling and reaches the child's command line.
func TestResolveEncryptionPolicyAcceptsTheThreeModes(t *testing.T) {
	t.Setenv(EnvEncryption, "")
	for value, want := range map[string]torrentx.EncryptionPolicy{
		"prefer":    torrentx.EncryptionPrefer,
		"require":   torrentx.EncryptionRequire,
		"disable":   torrentx.EncryptionDisable,
		" Require ": torrentx.EncryptionRequire,
	} {
		policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{Encryption: value})
		if err != nil {
			t.Errorf("--encryption %q: %v", value, err)
			continue
		}
		if got := policy.EncryptionPolicy(); got != want {
			t.Errorf("--encryption %q resolved to %q, want %q", value, got, want)
		}
		if policy.Encryption != policy.EncryptionPolicy().String() {
			t.Errorf("--encryption %q stored %q, want the canonical spelling", value, policy.Encryption)
		}
		args := PolicyOverrides{Encryption: value}.ChildArgs()
		if wantArg := "--encryption=" + value; !slices.Contains(args, wantArg) {
			t.Errorf("child arguments %v do not carry %q", args, wantArg)
		}
	}
}

// TestResolveEncryptionPolicyRefusesAnUnknownMode proves a mistyped posture is
// refused at policy resolution: a daemon must never start with a mode nobody
// asked for because a word was misspelled.
func TestResolveEncryptionPolicyRefusesAnUnknownMode(t *testing.T) {
	t.Setenv(EnvEncryption, "")
	if _, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{Encryption: "required"}); err == nil {
		t.Fatal("--encryption required was accepted, want a refusal")
	}
	t.Setenv(EnvEncryption, "sometimes")
	if _, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{}); err == nil {
		t.Fatal("GOT_ENCRYPTION=sometimes was accepted, want a refusal")
	}
}

// TestEncryptionPolicySurvivesARestart proves the posture is persisted with the
// policy: a later start reloads it, an explicit value replaces it, and the
// environment of a later start does not silently reshape it.
func TestEncryptionPolicySurvivesARestart(t *testing.T) {
	t.Setenv(EnvEncryption, "")
	root := t.TempDir()
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{Encryption: "require"})
	if err != nil {
		t.Fatalf("first start: %v", err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.EncryptionPolicy() != torrentx.EncryptionRequire {
		t.Fatalf("a restart reloaded %q, want the saved require", reloaded.EncryptionPolicy())
	}
	t.Setenv(EnvEncryption, "disable")
	stillSaved, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("reload with a changed environment: %v", err)
	}
	if stillSaved.EncryptionPolicy() != torrentx.EncryptionRequire {
		t.Fatalf("a later start's environment reshaped the saved posture to %q", stillSaved.EncryptionPolicy())
	}
	replaced, err := ResolveNetworkPolicy(root, PolicyOverrides{Encryption: "disable"})
	if err != nil {
		t.Fatalf("explicit replacement: %v", err)
	}
	if replaced.EncryptionPolicy() != torrentx.EncryptionDisable {
		t.Fatalf("an explicit --encryption did not replace the saved posture: %q", replaced.EncryptionPolicy())
	}
}

// TestEncryptionPolicyDisagreementIsRefused proves an automatic handoff cannot
// silently attach a command asking for one posture to a daemon serving another:
// the disagreement is refused naming both values, and a request naming the same
// mode is not a conflict however it was spelled.
func TestEncryptionPolicyDisagreementIsRefused(t *testing.T) {
	t.Setenv(EnvEncryption, "")
	root := t.TempDir()
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{Encryption: "require"})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	err = CheckNetworkPolicyMatches(root, PolicyOverrides{Encryption: "disable"})
	if err == nil {
		t.Fatal("a request naming disable matched a daemon serving require")
	}
	if !strings.Contains(err.Error(), "encryption require") || !strings.Contains(err.Error(), "disable") {
		t.Fatalf("the refusal %q does not name both postures", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{Encryption: "require"}); err != nil {
		t.Fatalf("a request naming the same posture was refused: %v", err)
	}
	// An unnamed saved policy runs the default mode, so naming it agrees.
	other := t.TempDir()
	bare, err := ResolveNetworkPolicy(other, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve default: %v", err)
	}
	if err := SaveConfig(other, &Config{Format: FormatVersion, Network: &bare}); err != nil {
		t.Fatalf("save default policy: %v", err)
	}
	if err := CheckNetworkPolicyMatches(other, PolicyOverrides{Encryption: "prefer"}); err != nil {
		t.Fatalf("naming the default posture conflicted with an unnamed policy: %v", err)
	}
	if saved.Encryption != "require" {
		t.Fatalf("saved policy = %+v", saved)
	}
}

// TestSavedEncryptionPolicyIsValidated proves a hand-edited daemon.json cannot
// start a daemon in a mode it cannot map onto the library config.
func TestSavedEncryptionPolicyIsValidated(t *testing.T) {
	policy := LoopbackPolicy()
	policy.Encryption = "sometimes"
	if err := policy.Validate(); err == nil {
		t.Fatal("a saved policy with an unknown encryption mode validated")
	}
	policy.Encryption = "require"
	if err := policy.Validate(); err != nil {
		t.Fatalf("a saved require posture was refused: %v", err)
	}
}

// TestDescribeNamesTheEncryptionPosture proves the policy renderer an operator
// reads in a conflict message names the mode too.
func TestDescribeNamesTheEncryptionPosture(t *testing.T) {
	policy := LoopbackPolicy()
	policy.Encryption = "require"
	if got := policy.Describe(); !strings.Contains(got, "encryption require") {
		t.Fatalf("Describe() = %q, want it to name encryption require", got)
	}
}

// TestStatusReportsTheEffectiveEncryptionPolicy is the daemon half of the status
// claim: the reply carries the posture the running peer was started with, read
// back from the peer rather than echoed from the request.
func TestStatusReportsTheEffectiveEncryptionPolicy(t *testing.T) {
	ctx := context.Background()
	header := &gotdv1.RequestHeader{Protocol: ProtocolVersion}
	for _, mode := range []torrentx.EncryptionPolicy{
		torrentx.EncryptionPrefer, torrentx.EncryptionRequire, torrentx.EncryptionDisable,
	} {
		root := t.TempDir()
		policy := LoopbackPolicy()
		policy.Encryption = mode.String()
		srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")), WithNetworkPolicy(policy))
		if err != nil {
			t.Fatalf("newServer with encryption %s: %v", mode, err)
		}
		status, err := srv.Status(ctx, &gotdv1.StatusRequest{Header: header})
		_ = srv.engine.Close()
		if err != nil {
			t.Fatalf("Status with encryption %s: %v", mode, err)
		}
		if got := status.GetEncryption(); got != mode.String() {
			t.Errorf("status reports encryption %q, want %q", got, mode.String())
		}
	}
}
