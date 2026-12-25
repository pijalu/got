// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net"
	"testing"
	"time"

	"github.com/pijalu/got/internal/relaydir"
)

// Compile-time assertions for every exported identifier and signature required
// by docs/decisions.md. If a name or signature drifts, the package fails to build.
var (
	_ string   = relaydir.DirectorySalt
	_ [20]byte = relaydir.DirectoryInfoHash

	_ func() string                                                   = relaydir.InfoHashHex
	_ func([]string, func(net.IP) bool) []string                      = relaydir.FilterPublicCandidates
	_ func(relaydir.AnnounceConfig) error                             = relaydir.AnnounceConfig.Validate
	_ func(context.Context, relaydir.AnnounceConfig) error            = relaydir.RunAnnounce
	_ func(relaydir.LookupConfig) (*relaydir.LookupClient, error)     = relaydir.NewLookupClient
	_ func(*relaydir.LookupClient, context.Context) ([]string, error) = (*relaydir.LookupClient).Lookup
	_ func(*relaydir.LookupClient) error                              = (*relaydir.LookupClient).Close

	_ = relaydir.AnnounceConfig{
		Port:            0,
		ListenAddr:      "",
		Bootstrap:       nil,
		GlobalBootstrap: false,
		Interval:        0,
		RoundTimeout:    0,
		Logf:            nil,
	}
	_ = relaydir.LookupConfig{
		ListenAddr:      "",
		Bootstrap:       nil,
		GlobalBootstrap: false,
		Timeout:         0,
	}
)

func TestDirectorySaltAndInfoHash(t *testing.T) {
	const wantSalt = "got-relay-directory/v1"
	const wantHex = "2722a3a61433495108c8ff5264564404adbd7f35"
	if relaydir.DirectorySalt != wantSalt {
		t.Fatalf("DirectorySalt = %q, want %q", relaydir.DirectorySalt, wantSalt)
	}
	wantHash := sha1.Sum([]byte("got-relay-directory/v1"))
	if relaydir.DirectoryInfoHash != wantHash {
		t.Fatalf("DirectoryInfoHash = %x, want sha1(%q) = %x", relaydir.DirectoryInfoHash, wantSalt, wantHash)
	}
	if got := relaydir.InfoHashHex(); got != wantHex {
		t.Fatalf("InfoHashHex() = %q, want %q", got, wantHex)
	}
	if got := relaydir.InfoHashHex(); got != hex.EncodeToString(relaydir.DirectoryInfoHash[:]) {
		t.Fatalf("InfoHashHex() = %q does not match DirectoryInfoHash hex", got)
	}
}

func TestDefaultConstants(t *testing.T) {
	if relaydir.DefaultAnnounceInterval != 20*time.Minute {
		t.Errorf("DefaultAnnounceInterval = %v, want 20m", relaydir.DefaultAnnounceInterval)
	}
	if relaydir.DefaultRoundTimeout != 2*time.Minute {
		t.Errorf("DefaultRoundTimeout = %v, want 2m", relaydir.DefaultRoundTimeout)
	}
	if relaydir.DefaultLookupTimeout != 15*time.Second {
		t.Errorf("DefaultLookupTimeout = %v, want 15s", relaydir.DefaultLookupTimeout)
	}
	if relaydir.DefaultLookupQuiet != 750*time.Millisecond {
		t.Errorf("DefaultLookupQuiet = %v, want 750ms", relaydir.DefaultLookupQuiet)
	}
}
