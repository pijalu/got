// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package transfer_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/transfer"
)

// fakeAnnouncer records what the engine advertised, so the announce lifecycle
// is asserted without a DHT network: one Announce per seeded info-hash, one
// stop per released one.
type fakeAnnouncer struct {
	mu    sync.Mutex
	ports map[string]int
	stops map[string]int
}

func newFakeAnnouncer() *fakeAnnouncer {
	return &fakeAnnouncer{ports: make(map[string]int), stops: make(map[string]int)}
}

func (f *fakeAnnouncer) Announce(infoHash string, port int) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ports[infoHash] = port
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stops[infoHash]++
		delete(f.ports, infoHash)
	}, nil
}

func (f *fakeAnnouncer) announcePort(infoHash string) (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	port, ok := f.ports[infoHash]
	return port, ok
}

func (f *fakeAnnouncer) stopCount(infoHash string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stops[infoHash]
}

// TestEngineAnnounceLifecycle proves the engine advertises what it seeds and
// stops advertising what it no longer seeds: registration and release are
// dynamic, and the cancellation of one announcement is per info-hash
// (docs/archive/plan/daemon.md §11, M21).
func TestEngineAnnounceLifecycle(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	desc, seedPath := stageArtifact(t, root, artifact.PieceLengthFloor+256, "got-1.bundle")
	announcer := newFakeAnnouncer()
	engine, err := transfer.New(transfer.Config{
		DataDir:    filepath.Join(root, "engine"),
		ListenAddr: "127.0.0.1:0",
		Announcer:  announcer,
	})
	if err != nil {
		t.Fatalf("transfer.New: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, err := engine.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("engine.Seed: %v", err)
	}
	port, ok := announcer.announcePort(desc.InfoHash)
	if !ok {
		t.Fatalf("seed %s was not announced", desc.InfoHash)
	}
	if port != engine.Port() {
		t.Fatalf("seed announced on port %d, engine listens on %d", port, engine.Port())
	}

	// Releasing the only registration unannounces exactly this info-hash.
	if err := engine.Unseed(desc.Metainfo); err != nil {
		t.Fatalf("engine.Unseed 1: %v", err)
	}
	if stops := announcer.stopCount(desc.InfoHash); stops == 0 {
		t.Fatalf("released seed %s was never unannounced", desc.InfoHash)
	}
	if _, ok := announcer.announcePort(desc.InfoHash); ok {
		t.Fatalf("seed %s is still held after its only release", desc.InfoHash)
	}

	// Registering again announces again, and releasing again cancels again.
	if _, err := engine.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("engine.Seed again: %v", err)
	}
	if _, ok := announcer.announcePort(desc.InfoHash); !ok {
		t.Fatalf("re-seeded %s was not announced again", desc.InfoHash)
	}
	if err := engine.Unseed(desc.Metainfo); err != nil {
		t.Fatalf("engine.Unseed 2: %v", err)
	}
	if stops := announcer.stopCount(desc.InfoHash); stops < 2 {
		t.Fatalf("second release of %s unannounced %d time(s)", desc.InfoHash, stops)
	}
}

func TestEngineAnnouncesEveryHybridIdentity(t *testing.T) {
	root := t.TempDir()
	seedPath := filepath.Join(root, "payload")
	if err := os.WriteFile(seedPath, []byte("hybrid announcement payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatal(err)
	}
	desc, err := artifacts.IngestHybrid(seedPath, "got-hybrid.bundle")
	if err != nil {
		t.Fatal(err)
	}
	announcer := newFakeAnnouncer()
	engine, err := transfer.New(transfer.Config{
		DataDir: filepath.Join(root, "engine"), ListenAddr: "127.0.0.1:0", Announcer: announcer,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := engine.Seed(ctx, artifacts.Path(), desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{desc.InfoHash, desc.InfoHashV2} {
		if port, ok := announcer.announcePort(hash); !ok || port != engine.Port() {
			t.Fatalf("identity %s announced at %d, %t; engine port %d", hash, port, ok, engine.Port())
		}
	}
	if err := engine.Unseed(desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{desc.InfoHash, desc.InfoHashV2} {
		if announcer.stopCount(hash) != 1 {
			t.Fatalf("identity %s stop count = %d, want 1", hash, announcer.stopCount(hash))
		}
	}
}

// TestEngineKeepsBorrowedDHTNode proves the engine uses a DHT node handed to
// it without owning it: after the engine closes, the node is still alive,
// because a daemon's resolver shares that node and a shutdown must not take
// the discovery owner down from underneath it (the same rule a resolver
// follows for a borrowed node).
func TestEngineKeepsBorrowedDHTNode(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	desc, seedPath := stageArtifact(t, root, artifact.PieceLengthFloor+128, "got-1.bundle")
	// Two loopback DHT nodes: the second bootstraps from the first, so its
	// traversals have an initial node and a real announce is possible.
	bootstrap, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("dhtx.New bootstrap: %v", err)
	}
	defer func() { _ = bootstrap.Close() }()
	node, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0", Bootstrap: []string{bootstrap.Addr()}})
	if err != nil {
		t.Fatalf("dhtx.New borrowed: %v", err)
	}
	defer func() { _ = node.Close() }()

	engine, err := transfer.New(transfer.Config{
		DataDir:    filepath.Join(root, "engine"),
		ListenAddr: "127.0.0.1:0",
		Announcer:  node,
	})
	if err != nil {
		t.Fatalf("transfer.New: %v", err)
	}
	if _, err := engine.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("engine.Seed: %v", err)
	}
	if err := engine.Close(); err != nil {
		t.Fatalf("engine.Close: %v", err)
	}

	// The borrowed node still answers: the engine did not close it.
	stop, err := node.Announce(desc.InfoHash, engine.Port())
	if err != nil {
		t.Fatalf("borrowed DHT node is unusable after engine.Close: %v", err)
	}
	stop()
}

// fakeNAT is a controllable router: Map proves the edge it was last told to
// hand out and TryMap replays it without touching the network, which is the
// same split the production mapper keeps between announce paths and status
// views. remap is a gateway event — a reboot or a lease renewal that hands
// the swarm a new external port.
type fakeNAT struct {
	mu   sync.Mutex
	edge string
	port int
}

func (m *fakeNAT) Map(internalPort int) (string, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.port == 0 {
		return "", 0, false
	}
	return m.edge, m.port, true
}

func (m *fakeNAT) TryMap(internalPort int) (string, int, bool) {
	return m.Map(internalPort)
}

func (m *fakeNAT) Release() {}

func (m *fakeNAT) remap(edge string, port int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.edge, m.port = edge, port
}

// TestEngineAnnounceFollowsTheProvenEdge proves the engine's announce set
// re-queries the advertised port every cycle: a remapping gateway hands a
// persistent seeder a new edge port, and the announce payload must move with
// it instead of naming a port the router no longer forwards (item 8).
func TestEngineAnnounceFollowsTheProvenEdge(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	desc, seedPath := stageArtifact(t, root, artifact.PieceLengthFloor+256, "got-1.bundle")
	announcer := newFakeAnnouncer()
	nat := &fakeNAT{edge: "81.164.148.85", port: 47001}
	engine, err := transfer.New(transfer.Config{
		DataDir:          filepath.Join(root, "engine"),
		ListenAddr:       "127.0.0.1:0",
		Announcer:        announcer,
		AnnounceInterval: 20 * time.Millisecond,
		NATMapper:        nat,
	})
	if err != nil {
		t.Fatalf("transfer.New: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, err := engine.Seed(ctx, seedPath, desc.Metainfo); err != nil {
		t.Fatalf("engine.Seed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for port, _ := announcer.announcePort(desc.InfoHash); port != 47001; port, _ = announcer.announcePort(desc.InfoHash) {
		if time.Now().After(deadline) {
			t.Fatalf("seed %s never announced on the proven edge port 47001", desc.InfoHash)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The gateway reboots and hands the swarm a different external port. The
	// next announce cycle must move the announcement — no new Seed, no new
	// Hold — and retire the announce naming the dead port.
	nat.remap("81.164.148.85", 47002)
	deadline = time.Now().Add(5 * time.Second)
	for port, _ := announcer.announcePort(desc.InfoHash); port != 47002; port, _ = announcer.announcePort(desc.InfoHash) {
		if time.Now().After(deadline) {
			t.Fatalf("announce stayed on the remapped-away port; last = %d", port)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if stops := announcer.stopCount(desc.InfoHash); stops == 0 {
		t.Fatalf("remapped announce replaced nothing: old announce still stacked")
	}
}
