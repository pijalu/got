// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/torrentx"
)

// TestParseEncryptionPolicy pins the accepted spellings and the refusal: the
// policy is a three-value choice, and a typo must be a usage error rather than
// a silent fallback to a posture the operator did not ask for.
func TestParseEncryptionPolicy(t *testing.T) {
	for input, want := range map[string]torrentx.EncryptionPolicy{
		"prefer":   torrentx.EncryptionPrefer,
		"require":  torrentx.EncryptionRequire,
		"disable":  torrentx.EncryptionDisable,
		" Require": torrentx.EncryptionRequire,
		"DISABLE":  torrentx.EncryptionDisable,
	} {
		got, err := torrentx.ParseEncryptionPolicy(input)
		if err != nil {
			t.Errorf("ParseEncryptionPolicy(%q): %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ParseEncryptionPolicy(%q) = %v, want %v", input, got, want)
		}
	}
	for _, bad := range []string{"", "enabled", "required", "off", "preferred"} {
		if _, err := torrentx.ParseEncryptionPolicy(bad); err == nil {
			t.Errorf("ParseEncryptionPolicy(%q) was accepted, want a refusal naming prefer|require|disable", bad)
		} else if !strings.Contains(err.Error(), "prefer") {
			t.Errorf("ParseEncryptionPolicy(%q) error %q does not name the accepted values", bad, err)
		}
	}
}

// TestEncryptionPolicyFromEnv pins the environment spelling every child process
// reads: unset means the library default posture, and a bad value is refused
// instead of quietly degrading to it.
func TestEncryptionPolicyFromEnv(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "")
	got, err := torrentx.EncryptionPolicyFromEnv()
	if err != nil || got != torrentx.EncryptionPrefer {
		t.Fatalf("unset %s resolved to %q (%v), want prefer", torrentx.EnvEncryption, got, err)
	}
	t.Setenv(torrentx.EnvEncryption, "require")
	got, err = torrentx.EncryptionPolicyFromEnv()
	if err != nil || got != torrentx.EncryptionRequire {
		t.Fatalf("%s=require resolved to %q (%v), want require", torrentx.EnvEncryption, got, err)
	}
	t.Setenv(torrentx.EnvEncryption, "sometimes")
	if _, err := torrentx.EncryptionPolicyFromEnv(); err == nil {
		t.Fatalf("%s=sometimes was accepted, want a refusal", torrentx.EnvEncryption)
	}
}

// TestRequiredEncryptionCarriesARealTransfer is the behavioural half: with both
// ends demanding obfuscated headers the transfer still completes, so require is
// a policy the swarm honours and not a broken switch.
func TestRequiredEncryptionCarriesARealTransfer(t *testing.T) {
	const size = 256 << 10
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	bundle, _, dataDir := stageOne(t, root, size)
	seeder, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{
		DataDir: dataDir, ListenAddr: "127.0.0.1:0", Public: true,
		Encryption: torrentx.EncryptionRequire,
	}, bundle.Metainfo)
	if err != nil {
		t.Fatalf("SeedWithPeerConfig: %v", err)
	}
	t.Cleanup(seeder.Close)

	if _, _, _, err := torrentx.DownloadByInfoHash(ctx, torrentx.ByInfoHashSpec{
		DataDir:    filepath.Join(root, "download"),
		Identity:   mustTorrentIdentity(t, bundle.InfoHash),
		Peers:      seeder.Addrs(),
		Encryption: torrentx.EncryptionRequire,
		Timeout:    90 * time.Second,
	}); err != nil {
		t.Fatalf("DownloadByInfoHash with encryption required: %v", err)
	}
}

// TestEncryptionModesInteroperateOnTheWire pins that the two permissive modes
// are not walled off: a require seeder still serves the default prefer
// consumer, because prefer offers the obfuscated handshake a require peer
// demands, and a disable seeder serves a disable consumer. The library's own
// rule makes this the whole compatibility story — Preferred=false only prefers
// plaintext, so no got mode can be refused by another.
func TestEncryptionModesInteroperateOnTheWire(t *testing.T) {
	cases := []struct {
		name             string
		seeder, consumer torrentx.EncryptionPolicy
	}{
		{name: "require seeder, prefer consumer", seeder: torrentx.EncryptionRequire, consumer: torrentx.EncryptionPrefer},
		{name: "disable seeder, disable consumer", seeder: torrentx.EncryptionDisable, consumer: torrentx.EncryptionDisable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const size = 128 << 10
			root := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()

			bundle, _, dataDir := stageOne(t, root, size)
			seeder, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{
				DataDir: dataDir, ListenAddr: "127.0.0.1:0", Public: true,
				Encryption: tc.seeder,
			}, bundle.Metainfo)
			if err != nil {
				t.Fatalf("SeedWithPeerConfig: %v", err)
			}
			t.Cleanup(seeder.Close)

			if _, _, _, err := torrentx.DownloadByInfoHash(ctx, torrentx.ByInfoHashSpec{
				DataDir:    filepath.Join(root, "download"),
				Identity:   mustTorrentIdentity(t, bundle.InfoHash),
				Peers:      seeder.Addrs(),
				Encryption: tc.consumer,
				Timeout:    90 * time.Second,
			}); err != nil {
				t.Fatalf("transfer with %s: %v", tc.name, err)
			}
		})
	}
}
