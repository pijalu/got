// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/artifact"
)

const (
	testLegacyIdentity   = "1111111111111111111111111111111111111111"
	testExtendedIdentity = "2222222222222222222222222222222222222222222222222222222222222222"
)

type identityContract struct {
	name    string
	hashes  []string
	primary string
	aliases []string
	wantV2  bool
}

func TestIdentityContract(t *testing.T) {
	for _, test := range []identityContract{
		{name: "legacy", hashes: []string{testLegacyIdentity}, primary: testLegacyIdentity,
			aliases: []string{testLegacyIdentity}},
		{name: "extended", hashes: []string{testExtendedIdentity}, primary: testExtendedIdentity,
			aliases: []string{testExtendedIdentity}, wantV2: true},
		{name: "dual legacy first", hashes: []string{testLegacyIdentity, testExtendedIdentity}, primary: testExtendedIdentity,
			aliases: []string{testExtendedIdentity, testLegacyIdentity}, wantV2: true},
		{name: "dual extended first", hashes: []string{testExtendedIdentity, testLegacyIdentity}, primary: testExtendedIdentity,
			aliases: []string{testExtendedIdentity, testLegacyIdentity}, wantV2: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			identity, err := NewIdentity(test.hashes...)
			if err != nil {
				t.Fatal(err)
			}
			if identity.Primary() != test.primary || !slices.Equal(identity.Aliases(), test.aliases) {
				t.Fatalf("identity = %s %v, want %s %v", identity.Primary(), identity.Aliases(), test.primary, test.aliases)
			}
			assertIdentityAttach(t, identity, test)
			assertIdentityRoutes(t, identity, test)
		})
	}
}

func assertIdentityAttach(t *testing.T, identity Identity, test identityContract) {
	t.Helper()
	opts, err := identity.AttachOptions()
	if err != nil {
		t.Fatal(err)
	}
	if opts.InfoHashV2.Ok != test.wantV2 {
		t.Fatalf("extended attach = %v, want %v", opts.InfoHashV2.Ok, test.wantV2)
	}
	if test.wantV2 {
		if !opts.InfoHash.IsZero() || opts.InfoHashV2.Value.HexString() != testExtendedIdentity {
			t.Fatalf("extended-first attach = %+v", opts)
		}
		return
	}
	if opts.InfoHash.HexString() != testLegacyIdentity {
		t.Fatalf("legacy attach = %+v", opts)
	}
}

func assertIdentityRoutes(t *testing.T, identity Identity, test identityContract) {
	t.Helper()
	routes, err := identity.WireRoutes()
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != len(test.aliases) || routes[0].HexString() != test.primary[:40] {
		t.Fatalf("wire routes = %v, want aliases %v", routes, test.aliases)
	}
}

func TestIdentityLearningContract(t *testing.T) {
	info := artifact.Info{InfoHash: testLegacyIdentity, InfoHashV2: testExtendedIdentity}
	for _, hashes := range [][]string{{testLegacyIdentity}, {testExtendedIdentity}, {testLegacyIdentity, testExtendedIdentity}} {
		identity, err := NewIdentity(hashes...)
		if err != nil {
			t.Fatal(err)
		}
		learned, err := identity.LearnFromExactMetainfo(info)
		if err != nil {
			t.Fatalf("LearnFromExactMetainfo(%v): %v", hashes, err)
		}
		if learned.Primary() != testExtendedIdentity || !slices.Equal(learned.Aliases(), []string{testExtendedIdentity, testLegacyIdentity}) {
			t.Fatalf("learned identity from %v = %s %v", hashes, learned.Primary(), learned.Aliases())
		}
		again, err := learned.LearnFromExactMetainfo(info)
		if err != nil || !slices.Equal(again.Aliases(), learned.Aliases()) {
			t.Fatalf("idempotent learning = %v, %v", again.Aliases(), err)
		}
		wrong := artifact.Info{InfoHash: strings.Repeat("3", 40), InfoHashV2: testExtendedIdentity}
		if _, err := identity.LearnFromExactMetainfo(wrong); hashes[0] == testLegacyIdentity && err == nil {
			t.Fatal("learning accepted metadata that contradicts the requested identity")
		}
	}
}

func TestIdentityDiscoveryRetainsPartialPeers(t *testing.T) {
	identity, err := NewIdentity(testLegacyIdentity, testExtendedIdentity)
	if err != nil {
		t.Fatal(err)
	}
	lookupFailure := errors.New("one route unavailable")
	peers, err := identity.DiscoverPeers(context.Background(), func(_ context.Context, hash string) ([]string, error) {
		if hash == testExtendedIdentity {
			return []string{"192.0.2.1:6881"}, nil
		}
		return nil, lookupFailure
	})
	if !errors.Is(err, lookupFailure) {
		t.Fatalf("discovery error = %v, want joined route failure", err)
	}
	if !slices.Equal(peers, []string{"192.0.2.1:6881"}) {
		t.Fatalf("discovery discarded usable peers: %v", peers)
	}
}

func TestIdentityRejectsAmbiguousHashes(t *testing.T) {
	for _, hashes := range [][]string{
		{testLegacyIdentity, strings.Repeat("3", 40)},
		{testExtendedIdentity, strings.Repeat("4", 64)},
		{testLegacyIdentity, testLegacyIdentity},
		{},
	} {
		if _, err := NewIdentity(hashes...); err == nil {
			t.Fatalf("NewIdentity(%v) succeeded", hashes)
		}
	}
}
