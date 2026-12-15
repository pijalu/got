// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
)

func identitySeedFixture(t *testing.T, hybrid bool) (artifact.Descriptor, *Seeder) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "got-identity.bin")
	data := make([]byte, 2*artifact.PieceLengthFloor+123)
	for i := range data {
		data[i] = byte(i*11 + 7)
	}
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := artifact.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var desc artifact.Descriptor
	if hybrid {
		desc, err = artifacts.IngestHybrid(source, "got-identity.bin")
	} else {
		desc, err = artifacts.Ingest(source, "got-identity.bin")
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	seeder, err := Seed(ctx, dir, "127.0.0.1:0", desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(seeder.Close)
	return desc, seeder
}

type identityLocator struct {
	name     string
	identity Identity
}

func TestPeerFetchIdentityContract(t *testing.T) {
	for _, publication := range []struct {
		name   string
		hybrid bool
	}{
		{name: "legacy publication"},
		{name: "hybrid publication", hybrid: true},
	} {
		t.Run(publication.name, func(t *testing.T) {
			desc, seeder := identitySeedFixture(t, publication.hybrid)
			for _, locator := range identityLocators(t, desc, publication.hybrid) {
				t.Run(locator.name, func(t *testing.T) {
					assertPeerIdentityFetch(t, desc, seeder, locator.identity)
				})
			}
		})
	}
}

func identityLocators(t *testing.T, desc artifact.Descriptor, hybrid bool) []identityLocator {
	t.Helper()
	legacy, err := NewIdentity(desc.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	locators := []identityLocator{{name: "legacy locator", identity: legacy}}
	if !hybrid {
		return locators
	}
	dual, err := NewIdentity(desc.InfoHashV2, desc.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	extended, err := NewIdentity(desc.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}
	return append(locators,
		identityLocator{name: "dual locator", identity: dual},
		identityLocator{name: "extended locator", identity: extended})
}

func assertPeerIdentityFetch(t *testing.T, desc artifact.Descriptor, seeder *Seeder, identity Identity) {
	t.Helper()
	peer, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	info, metainfoBytes, path, err := peer.FetchByInfoHash(ctx, FetchSpec{
		Identity: identity, Peers: seeder.Addrs(), WantSHA256: desc.SHA256, Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("FetchByInfoHash(%s): %v", identity.Primary(), err)
	}
	expected, err := artifact.Parse(desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	if info != expected {
		t.Fatalf("fetched info = %+v, want %+v", info, expected)
	}
	parsed, err := artifact.Parse(metainfoBytes)
	if err != nil || parsed != expected {
		t.Fatalf("returned metadata = %+v, %v; want %+v", parsed, err, expected)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(desc.Path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("identity fetch payload mismatch: %v", err)
	}
}
