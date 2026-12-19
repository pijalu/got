// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/identity"
)

// fakeDiscoveryNode is a discovery node with no DHT behind it: it records
// announce, put, and close calls so tests can prove wiring, ownership, and
// failure handling without touching a socket.
type fakeDiscoveryNode struct {
	*recordingAnnouncer
	mu       sync.Mutex
	closes   int
	puts     *putRecorder
	hintPuts []dhtx.PeerHintItem
}

func (f *fakeDiscoveryNode) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closes++
	return nil
}

// Put records the name-item publication, then refuses it when puts.err is
// set: an attempt is recorded whether or not it succeeds, so a test can
// count retries, not just successes.
func (f *fakeDiscoveryNode) Put(ctx context.Context, key *identity.Key, item dhtx.Item) error {
	if f.puts == nil {
		return nil
	}
	if err := f.puts.awaitGate(ctx); err != nil {
		return err
	}
	f.puts.record(key, item.Sequence, item.InfoHash)
	return f.puts.putError()
}

func (f *fakeDiscoveryNode) PutPeerHints(_ context.Context, _ *identity.Key, item dhtx.PeerHintItem) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	item.Peers = append([]string(nil), item.Peers...)
	f.hintPuts = append(f.hintPuts, item)
	return nil
}

func (f *fakeDiscoveryNode) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closes
}

// discoveryOpenerProbe is an opener that hands out one fake node, mirroring
// the real openDiscovery's policy decisions (it calls announceFor) without
// touching a socket, and remembering every policy it was asked about.
type discoveryOpenerProbe struct {
	mu     sync.Mutex
	policy []NetworkPolicy
	node   *fakeDiscoveryNode
	// err, when set, makes every open fail.
	err error
}

func (p *discoveryOpenerProbe) open(policy NetworkPolicy) (*discovery, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.policy = append(p.policy, policy)
	if p.err != nil {
		return nil, p.err
	}
	return &discovery{node: p.node, announcer: announceFor(policy, p.node)}, nil
}

func (p *discoveryOpenerProbe) opened() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.policy)
}

func (p *discoveryOpenerProbe) lastPolicy() NetworkPolicy {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.policy) == 0 {
		return NetworkPolicy{}
	}
	return p.policy[len(p.policy)-1]
}

// internetPolicyWithBootstrap is the policy a production daemon carries for a
// private deployment: discovery on, one named relay, internet posture.
func internetPolicyWithBootstrap(relay string) NetworkPolicy {
	policy := InternetPolicy()
	policy.Bootstrap = []string{relay}
	return policy
}

// TestDaemonOwnedDiscoveryAnnouncesRegisteredSeeds is the production wiring
// the handoff e2e red-flags: a daemon whose policy runs discovery opens its
// own node and announces every registered seed through it — no WithAnnouncer
// call anywhere, because the daemon owns the discovery lifecycle (bugs.md §8
// phase 8.4).
func TestDaemonOwnedDiscoveryAnnouncesRegisteredSeeds(t *testing.T) {
	probe := &discoveryOpenerProbe{node: &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer()}}
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithAnnounceInterval(time.Hour))
	gitDir, _ := pushFixture(t, root, "owned")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)

	if got := probe.opened(); got != 1 {
		t.Fatalf("discovery opened %d times, want exactly one node for the process", got)
	}
	if got := probe.lastPolicy(); got.DHT != DHTOn || len(got.Bootstrap) != 1 || got.Bootstrap[0] != "relay.example:6881" {
		t.Fatalf("discovery opened with %+v, want the resolved policy's dht and bootstrap", got)
	}
	held, starts := probe.node.snapshot()
	if len(held) < 2 {
		t.Fatalf("daemon announced %d torrents (%v), want the snapshot and its chunks", len(held), held)
	}
	if starts != len(held) {
		t.Fatalf("announcer was called %d times but holds %d entries", starts, len(held))
	}
	port := enginePort(t, root)
	for hash, announced := range held {
		if announced != port {
			t.Fatalf("announced %s on port %d, want the engine port %d", hash, announced, port)
		}
	}
}

// TestOfflinePolicyNeverOpensDiscovery pins the --offline shape: no node at
// all, and the daemon still serves everything that needs no discovery.
func TestOfflinePolicyNeverOpensDiscovery(t *testing.T) {
	probe := &discoveryOpenerProbe{node: &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer()}}
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(LoopbackPolicy()), // loopback profile runs no discovery
		WithDiscoveryOpener(probe.open))
	if got := probe.opened(); got != 0 {
		t.Fatalf("offline daemon opened discovery %d times, want never", got)
	}
	gitDir, _ := pushFixture(t, root, "offline")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	held, _ := probe.node.snapshot()
	if len(held) != 0 {
		t.Fatalf("offline daemon announced %v, want silence", held)
	}
}

// TestNoAnnounceKeepsNodeButSilencesAnnounces pins the --no-announce shape:
// the node stays open — signed name items (§8.5) still need the DHT — while
// the engine announces nothing.
func TestNoAnnounceKeepsNodeButSilencesAnnounces(t *testing.T) {
	probe := &discoveryOpenerProbe{node: &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer()}}
	root := t.TempDir()
	policy := internetPolicyWithBootstrap("relay.example:6881")
	policy.NoAnnounce = true
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(policy), WithDiscoveryOpener(probe.open))
	if got := probe.opened(); got != 1 {
		t.Fatalf("no-announce daemon skipped its node (%d opens), want the node kept for name items", got)
	}
	gitDir, _ := pushFixture(t, root, "silent")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	held, starts := probe.node.snapshot()
	if starts != 0 || len(held) != 0 {
		t.Fatalf("no-announce daemon announced %v (%d starts), want silence", held, starts)
	}
}

// TestDiscoveryClosesAfterTheEngineDrains pins the shutdown ownership: when
// Serve drains, the discovery node closes exactly once — after the engine
// stopped asking it to announce — and nothing leaks behind the drain.
func TestDiscoveryClosesAfterTheEngineDrains(t *testing.T) {
	probe := &discoveryOpenerProbe{node: &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer()}}
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, root, WithCacheRoot(root+"/cache"),
			WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
			WithDiscoveryOpener(probe.open))
	}()
	t.Cleanup(cancel)
	waitHealthy(t, root)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve drained with an error: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("daemon did not drain after context cancel")
	}
	if got := probe.node.closeCount(); got != 1 {
		t.Fatalf("discovery node closed %d times across one drain, want exactly one", got)
	}
}

// TestDiscoveryFailureFailsStartupAndClosesTheNode pins the failure order:
// when the swarm socket cannot bind, startup fails and the already-opened
// discovery node is closed — never leaked behind a half-built daemon.
func TestDiscoveryFailureFailsStartupAndClosesTheNode(t *testing.T) {
	probe := &discoveryOpenerProbe{node: &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer()}}
	root := t.TempDir()
	// Occupy the swarm port first: the engine's bind then fails after the
	// discovery node is open, which is exactly the leak-prone ordering.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("hold a port: %v", err)
	}
	defer func() { _ = ln.Close() }()
	policy := internetPolicyWithBootstrap("relay.example:6881")
	policy.Listen = ln.Addr().String() // internet posture still binds this exact address
	_, err = newServer(root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(policy), WithDiscoveryOpener(probe.open))
	if err == nil {
		t.Fatal("a daemon whose swarm port is taken started anyway")
	}
	if got := probe.node.closeCount(); got != 1 {
		t.Fatalf("failed startup left the discovery node open (%d closes), want it released", got)
	}
}

// TestDiscoveryOpenerFailureFailsStartup pins the constructor-failure path:
// a node that cannot start fails the daemon start with a named reason,
// before any listener or PID file exists.
func TestDiscoveryOpenerFailureFailsStartup(t *testing.T) {
	probe := &discoveryOpenerProbe{err: errors.New("router exploded")}
	root := t.TempDir()
	_, err := newServer(root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open))
	if err == nil {
		t.Fatal("a daemon whose discovery node cannot start started anyway")
	}
	if !errors.Is(err, errDiscoveryUnavailable) {
		t.Fatalf("startup error %v does not name discovery unavailability", err)
	}
}
