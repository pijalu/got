// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// stageNamed stages one artifact into dir and returns its descriptor. The
// content is derived from the offset alone, so two directories of the same size
// hold byte-identical artifacts and one metainfo describes both.
func stageNamed(t *testing.T, dir string, size int) artifact.Descriptor {
	t.Helper()
	src := filepath.Join(t.TempDir(), "repo.bundle")
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i * 31) % 251)
	}
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatalf("write source bundle: %v", err)
	}
	staging, err := artifact.NewDir(dir)
	if err != nil {
		t.Fatalf("NewDir: %v", err)
	}
	desc, err := staging.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	return desc
}

// openPeerWith starts a peer on its own directory with the given config
// overrides, which is how a test pins a listen address or a blocklist.
func openPeerWith(t *testing.T, root, name string, cfg torrentx.PeerConfig) *torrentx.Peer {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create peer directory: %v", err)
	}
	cfg.DataDir = dir
	peer, err := torrentx.OpenPeer(cfg)
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	return peer
}

// corruptSeededFile flips one byte in the middle of a seeded artifact on disk,
// so the seeder keeps advertising every piece as complete while serving bytes
// that do not match the metainfo. That is the hostile-peer shape docs/archive/plan.md §9.7
// describes.
func corruptSeededFile(t *testing.T, dir, name string) {
	t.Helper()
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded artifact: %v", err)
	}
	data[len(data)/2] ^= 0xff
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("corrupt seeded artifact: %v", err)
	}
}

// TestCorruptSeederIsBannedAndNamed is the hostile-peer row of docs/archive/plan.md §9.7 on
// loopback: a seeder that serves corrupted chunks is banned by the peer and
// named by BadPeerIPs, and the ban is that client's own — a fresh peer is not
// tainted and the honest seeder still delivers the artifact byte for byte.
//
// Loopback cannot put the hostile and the honest seeder on different addresses
// (a ban is keyed on the peer IP, and one host has one loopback address here),
// so the honest half runs on a second client rather than on the banned one.
func TestCorruptSeederIsBannedAndNamed(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	// Several pieces, so the corrupted middle byte lands in a piece that fails
	// its hash while the rest of the artifact is intact.
	const size = artifact.PieceLengthFloor*2 + 1234
	honestDir := filepath.Join(root, "honest")
	desc := stageNamed(t, honestDir, size)
	badDir := filepath.Join(root, "bad")
	if other := stageNamed(t, badDir, size); other.InfoHash != desc.InfoHash {
		t.Fatalf("identical bytes hashed to %s and %s", desc.InfoHash, other.InfoHash)
	}

	honest, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{DataDir: honestDir}, desc.Metainfo)
	if err != nil {
		t.Fatalf("seed honest artifact: %v", err)
	}
	t.Cleanup(honest.Close)
	hostile, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{DataDir: badDir}, desc.Metainfo)
	if err != nil {
		t.Fatalf("seed hostile artifact: %v", err)
	}
	t.Cleanup(hostile.Close)
	corruptSeededFile(t, badDir, "got-1.bundle")

	consumer := openPeer(t, root, "consumer")
	if banned := consumer.BadPeerIPs(); len(banned) != 0 {
		t.Fatalf("a fresh peer already banned %v", banned)
	}
	// The hostile seeder is the only peer offered: its bytes fail the piece hash
	// and the one peer that supplied them is banned, so the fetch has nobody left
	// and gives up on its own timeout.
	if _, err := consumer.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      hostile.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    8 * time.Second,
	}); err == nil {
		t.Fatal("fetch from a corrupt seeder succeeded, want it refused")
	}
	if banned := consumer.BadPeerIPs(); !slices.Equal(banned, []string{"127.0.0.1"}) {
		t.Fatalf("banned peer IPs = %v, want the corrupt seeder addressed as 127.0.0.1", banned)
	}

	// The ban belongs to the client that saw the bad bytes: a second consumer
	// still fetches the same artifact from the honest seeder and verifies it.
	fresh := openPeer(t, root, "fresh")
	if _, err := fresh.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      honest.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    90 * time.Second,
	}); err != nil {
		t.Fatalf("fetch from the honest seeder: %v", err)
	}
	if banned := fresh.BadPeerIPs(); len(banned) != 0 {
		t.Fatalf("a peer that only ever saw honest bytes banned %v", banned)
	}
}

// TestBlocklistRefusesABlockedPeer proves the blocklist half: a file parsed into
// an iplist.Ranger on PeerConfig.IPBlocklist is honoured by the client, so a
// listed address is never used — and is not confused with a ban — while an
// unlisted one still serves.
func TestBlocklistRefusesABlockedPeer(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	seededDir := filepath.Join(root, "seeded")
	desc := stageNamed(t, seededDir, artifact.PieceLengthFloor+2048)
	seeder, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{DataDir: seededDir}, desc.Metainfo)
	if err != nil {
		t.Fatalf("seed artifact: %v", err)
	}
	t.Cleanup(seeder.Close)

	blockedList, err := torrentx.LoadBlocklist(blocklistFile(t, "127.0.0.1\n"))
	if err != nil {
		t.Fatalf("LoadBlocklist: %v", err)
	}
	blocked := openPeerWith(t, root, "blocked", torrentx.PeerConfig{IPBlocklist: blockedList})
	if _, err := blocked.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      seeder.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    6 * time.Second,
	}); err == nil {
		t.Fatal("fetch from a blocklisted address succeeded, want it refused")
	}
	if banned := blocked.BadPeerIPs(); len(banned) != 0 {
		t.Fatalf("a blocklisted peer was reported as banned: %v", banned)
	}

	// Control: the same seeder serves a peer whose blocklist names another
	// address, so the refusal above is the listed range and not a broken client.
	otherList, err := torrentx.LoadBlocklist(blocklistFile(t, "# an unrelated range\n192.0.2.99\n"))
	if err != nil {
		t.Fatalf("LoadBlocklist: %v", err)
	}
	allowed := openPeerWith(t, root, "allowed", torrentx.PeerConfig{IPBlocklist: otherList})
	if _, err := allowed.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      seeder.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    90 * time.Second,
	}); err != nil {
		t.Fatalf("a blocklist for another address refused the transfer: %v", err)
	}
}

// netIP parses a literal address a blocklist assertion names.
func netIP(t *testing.T, literal string) net.IP {
	t.Helper()
	ip := net.ParseIP(literal)
	if ip == nil {
		t.Fatalf("not an IP literal: %s", literal)
	}
	return ip
}

// blocklistFile writes a blocklist and returns its path.
func blocklistFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write blocklist: %v", err)
	}
	return path
}

// TestLoadBlocklistParsesEveryAcceptedLine pins the operator-facing file format:
// a bare address, a CIDR range, and a PeerGuardian range line, with comments and
// blank lines ignored. Anything else is refused with the line number, because a
// blocklist that silently drops a line is a filter the operator believes is on.
func TestLoadBlocklistParsesEveryAcceptedLine(t *testing.T) {
	path := blocklistFile(t, `# hostile ranges
127.0.0.2
10.0.0.0/8

bad actor:192.0.2.10-192.0.2.20
`)
	list, err := torrentx.LoadBlocklist(path)
	if err != nil {
		t.Fatalf("LoadBlocklist: %v", err)
	}
	if got := list.NumRanges(); got != 3 {
		t.Fatalf("parsed %d ranges, want 3", got)
	}
	for _, blocked := range []string{"127.0.0.2", "10.1.2.3", "192.0.2.15"} {
		if _, ok := list.Lookup(netIP(t, blocked)); !ok {
			t.Errorf("%s was not blocked", blocked)
		}
	}
	if _, ok := list.Lookup(netIP(t, "127.0.0.3")); ok {
		t.Error("127.0.0.3 was blocked by an unrelated range")
	}
}

// TestLoadBlocklistRefusesUnparseableLines keeps a typo from becoming a silent
// hole in the filter.
func TestLoadBlocklistRefusesUnparseableLines(t *testing.T) {
	if _, err := torrentx.LoadBlocklist(blocklistFile(t, "127.0.0.2\nnot an address\n")); err == nil {
		t.Fatal("a malformed blocklist line was accepted")
	}
	if _, err := torrentx.LoadBlocklist(blocklistFile(t, "# only a comment\n")); err == nil {
		t.Fatal("an empty blocklist was accepted: it filters nothing")
	}
	if _, err := torrentx.LoadBlocklist(filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Fatal("a missing blocklist file was accepted")
	}
}
