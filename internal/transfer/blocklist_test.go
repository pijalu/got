// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package transfer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent/iplist"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/transfer"
)

// TestEngineBlocklistRefusesAPeer is the daemon half of --blocklist: an
// iplist.Ranger on transfer.Config reaches the engine's torrent client, so a
// peer at a listed address cannot fetch from it — while an engine whose
// blocklist names another address still serves the same artifact.
//
// Loopback gives one address (127.0.0.1) to every peer on this host, so the
// listed case blocks the only address there is: the refusal is what the
// blocklist does, not a failure to connect.
func TestEngineBlocklistRefusesAPeer(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	desc, seedPath := stageArtifact(t, root, artifact.PieceLengthFloor+1024, "got-1.bundle")
	blocked, err := transfer.New(transfer.Config{
		DataDir:     filepath.Join(root, "blocked-engine"),
		ListenAddr:  "127.0.0.1:0",
		IPBlocklist: loadRanger(t, "127.0.0.1\n"),
	})
	if err != nil {
		t.Fatalf("transfer.New with a blocklist: %v", err)
	}
	t.Cleanup(func() { _ = blocked.Close() })
	if _, err := blocked.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("blocked engine seed: %v", err)
	}

	// The engine refuses the connection from the listed address, so a fetch
	// from it cannot complete.
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{DataDir: filepath.Join(root, "refused")})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	if _, err := peer.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      blocked.AdvertiseAddrs(),
		WantSHA256: desc.SHA256,
		Timeout:    6 * time.Second,
	}); err == nil {
		t.Fatal("a blocklisted peer fetched from the engine, want it refused")
	}

	// Control: an engine whose blocklist names an unrelated address serves the
	// same artifact, so the refusal above is the listed range and not a broken
	// engine.
	allowed, err := transfer.New(transfer.Config{
		DataDir:     filepath.Join(root, "allowed-engine"),
		ListenAddr:  "127.0.0.1:0",
		IPBlocklist: loadRanger(t, "# unrelated\n192.0.2.99\n"),
	})
	if err != nil {
		t.Fatalf("transfer.New with an unrelated blocklist: %v", err)
	}
	t.Cleanup(func() { _ = allowed.Close() })
	if _, err := allowed.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("allowed engine seed: %v", err)
	}
	fetchFrom(t, ctx, root, desc, allowed)
}

// TestEngineReportsBannedPeerIPs pins the status accessor the daemon reads: a
// fresh engine has banned nobody, and the list is never nil (a status
// document should carry an empty list, not a null).
func TestEngineReportsBannedPeerIPs(t *testing.T) {
	engine := newEngine(t, t.TempDir())
	banned := engine.BannedPeerIPs()
	if banned == nil {
		t.Fatal("BannedPeerIPs returned nil, want an empty list")
	}
	if len(banned) != 0 {
		t.Fatalf("a fresh engine banned %v", banned)
	}
}

// loadRanger writes a blocklist file and parses it the way the daemon does.
func loadRanger(t *testing.T, body string) iplist.Ranger {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write blocklist: %v", err)
	}
	ranger, err := torrentx.LoadBlocklist(path)
	if err != nil {
		t.Fatalf("LoadBlocklist: %v", err)
	}
	return ranger
}
