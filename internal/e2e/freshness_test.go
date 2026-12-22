// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/packed"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/source"
)

// rollbackE2EFixture is a verified sequence-2 consumer cache plus a rogue DHT
// rendezvous node serving only the publisher's sequence-1 item.
type rollbackE2EFixture struct {
	t           *testing.T
	root        string
	pubKey      string
	rogueEnv    []string
	peerArgs    []string
	rogueAddr   string
	resolveArgs []string
	cloneArgs   []string
}

// TestE2EBeaconRollbackRefusedByDefaultAndAllowedWithOptIn drives the real got
// binary against a DHT node serving an older signed item to a client that already
// verified a higher sequence and holds that verified snapshot in its cache.
func TestE2EBeaconRollbackRefusedByDefaultAndAllowedWithOptIn(t *testing.T) {
	fx := newRollbackE2EFixture(t)
	t.Run("resolve default exits non-zero naming rollback and allow-stale", fx.resolveDefaultRefuses)
	t.Run("resolve allow-stale exits zero with verified cache and stderr warning", fx.resolveAllowStaleUsesCache)
	t.Run("clone default refuses rollback non-zero", fx.cloneDefaultRefuses)
	t.Run("clone allow-stale uses verified cache and exits zero", fx.cloneAllowStaleUsesCache)
}

func newRollbackE2EFixture(t *testing.T) *rollbackE2EFixture {
	t.Helper()
	h := newHarness(t)
	relay := dhtRelay(t)
	gotBin := filepath.Join(binaries, "got")

	firstInfoHash, _ := publishSeqViaCLI(t, h, relay, gotBin, 1)
	_, secondPacked := publishSeqViaCLI(t, h, relay, gotBin, 2)
	peers := strings.Join(source.PeersOf(secondPacked), ",")
	var peerArgs []string
	if peers != "" {
		peerArgs = []string{"--peer", peers}
	}

	// Warm verified state.json and the DHT snapshot cache at sequence 2 through the
	// real CLI while the publisher still serves sequence 2.
	consumerCache := filepath.Join(h.root, "consumer-cache")
	consumerEnv := envWith(h.gitEnv(), "GOT_CACHE="+consumerCache, "GOT_DHT=on", "GOT_DHT_BOOTSTRAP="+relay.Addr())
	warmArgs := append([]string{"clone", "--id", h.pubKey, "--bootstrap", relay.Addr()}, peerArgs...)
	warmArgs = append(warmArgs, filepath.Join(h.root, "consumer-clone"))
	if out, err := runGot(t, consumerEnv, warmArgs...); err != nil {
		t.Fatalf("warm consumer clone at sequence 2: %v\n%s", err, out)
	}

	rogueAddr := putOldItemToRogueDHT(t, h, firstInfoHash)
	rogueEnv := envWith(consumerEnv, "GOT_DHT_BOOTSTRAP="+rogueAddr)
	return &rollbackE2EFixture{
		t: t, root: h.root, pubKey: h.pubKey, rogueEnv: rogueEnv, peerArgs: peerArgs, rogueAddr: rogueAddr,
		resolveArgs: append([]string{"resolve", "--id", h.pubKey, "--bootstrap", rogueAddr}, peerArgs...),
		cloneArgs:   append([]string{"clone", "--id", h.pubKey, "--bootstrap", rogueAddr}, peerArgs...),
	}
}

func publishSeqViaCLI(t *testing.T, h *harness, relay *dhtx.Node, gotBin string, seq int64) (string, string) {
	t.Helper()
	gittest.Commit(t, h.repoDir, strings.Repeat("x", 2*int(seq))+".txt", "content\n", "commit "+strings.Repeat("i", int(seq)))
	pub := startProcess(t, envWith(h.gitEnv(), "GOT_DHT=on"), gotBin,
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay.Addr())
	packedLine := h.packedFrom(t, pub)
	if err := h.waitForSequence(seq, 90*time.Second); err != nil {
		t.Fatalf("publish seq %d: %v", seq, err)
	}
	waitForItem(t, relay.Addr(), h.pubKey, seq)
	link, err := packed.Parse(packedLine)
	if err != nil {
		t.Fatalf("parse packed link: %v", err)
	}
	return link.SnapshotInfoHash, packedLine
}

func putOldItemToRogueDHT(t *testing.T, h *harness, infoHash string) string {
	t.Helper()
	rogue := dhtRelay(t)
	rogueClient, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0", Bootstrap: []string{rogue.Addr()}, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("rogue client dht: %v", err)
	}
	t.Cleanup(func() { _ = rogueClient.Close() })
	key, err := publish.LoadKey(filepath.Join(h.repoDir, ".git"))
	if err != nil {
		t.Fatalf("load publisher key: %v", err)
	}
	putCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := rogueClient.Put(putCtx, key, dhtx.Item{Sequence: 1, InfoHash: infoHash}); err != nil {
		t.Fatalf("put old item to rogue DHT: %v", err)
	}
	waitForItem(t, rogue.Addr(), h.pubKey, 1)
	return rogue.Addr()
}

func (fx *rollbackE2EFixture) resolveDefaultRefuses(t *testing.T) {
	_, stderr, code := runGotSplit(t, fx.rogueEnv, fx.root, 60*time.Second, fx.resolveArgs...)
	if code == 0 {
		t.Fatalf("got resolve accepted rolled-back beacon with exit 0\nstderr:\n%s", stderr)
	}
	lower := strings.ToLower(stderr)
	for _, want := range []string{"rollback", "--allow-stale", "sequence 1", "sequence 2"} {
		if !strings.Contains(lower, strings.ToLower(want)) {
			t.Errorf("got resolve rollback stderr lacks %q:\n%s", want, stderr)
		}
	}
}

func (fx *rollbackE2EFixture) resolveAllowStaleUsesCache(t *testing.T) {
	args := append(append([]string{}, fx.resolveArgs...), "--allow-stale")
	stdout, stderr, code := runGotSplit(t, fx.rogueEnv, fx.root, 60*time.Second, args...)
	if code != 0 {
		t.Fatalf("got resolve --allow-stale exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "sequence 2") || !strings.Contains(stdout, "cached true") {
		t.Fatalf("got resolve --allow-stale stdout = %q, want sequence 2 and cached true", stdout)
	}
	if !strings.Contains(stderr, "--allow-stale") || !strings.Contains(stderr, "sequence 1") {
		t.Fatalf("got resolve --allow-stale stderr lacks rollback warning:\n%s", stderr)
	}
}

func (fx *rollbackE2EFixture) cloneDefaultRefuses(t *testing.T) {
	args := append(append([]string{}, fx.cloneArgs...), filepath.Join(fx.root, "clone-rollback-default"))
	_, stderr, code := runGotSplit(t, fx.rogueEnv, fx.root, 120*time.Second, args...)
	if code == 0 {
		t.Fatalf("got clone accepted rolled-back beacon with exit 0\nstderr:\n%s", stderr)
	}
	if !strings.Contains(strings.ToLower(stderr), "rollback") && !strings.Contains(stderr, "--allow-stale") {
		t.Fatalf("got clone rollback stderr lacks rollback/--allow-stale explanation:\n%s", stderr)
	}
}

func (fx *rollbackE2EFixture) cloneAllowStaleUsesCache(t *testing.T) {
	args := append(append([]string{}, fx.cloneArgs...), "--allow-stale", filepath.Join(fx.root, "clone-rollback-optin"))
	_, stderr, code := runGotSplit(t, fx.rogueEnv, fx.root, 120*time.Second, args...)
	if code != 0 {
		t.Fatalf("got clone --allow-stale exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
}
