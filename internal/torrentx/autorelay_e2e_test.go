// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/torrentx"
)

const unheldTestInfoHash = "0123456789abcdef0123456789abcdef01234567"

func openAutoPublisherForRelay(t *testing.T, root, name string, relayEndpoints []string, hooks torrentx.AutoRelayTestHooks) (*torrentx.Peer, artifact.Descriptor) {
	t.Helper()
	desc, stagingDir := stageAutoArtifact(t, root, name, artifact.PieceLengthFloor*2+333, 53)
	if hooks.Lookup == nil {
		hooks.Lookup = func(context.Context) ([]string, error) { return relayEndpoints, nil }
	}
	if hooks.Filter == nil {
		hooks.Filter = autoLoopbackFilter
	}
	if hooks.RecheckInterval == 0 {
		hooks.RecheckInterval = 100 * time.Millisecond
	}
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: stagingDir, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, hooks)
	if err != nil {
		t.Fatalf("open auto publisher: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p, desc
}

func TestAutoRelayEndToEndTransferThroughAutoDiscoveredRelay(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	ep := relaySrv.Addr().String()
	root := t.TempDir()
	p, desc := openAutoPublisherForRelay(t, root, "e2e", []string{ep}, torrentx.AutoRelayTestHooks{})

	holdAutoArtifact(t, p, desc.Metainfo)

	requireAutoEventually(t, 15*time.Second, "auto relay route ready in per-hash and unscoped hints", func() bool {
		return hasPeerAddr(p.AdvertiseAddrsFor(desc.InfoHash), ep) && hasPeerAddr(p.AdvertiseAddrs(), ep)
	})
	requireAutoEventually(t, 10*time.Second, "unscoped and cached hints carry ready auto relay", func() bool {
		return hasPeerAddr(p.AdvertiseAddrsCached(), ep) && hasPeerAddr(p.AdvertiseAddrs(), ep)
	})

	gotEndpoint, connected, registered := p.RelayState()
	if gotEndpoint != ep || !connected || registered < 1 {
		t.Fatalf("RelayState = (%q, %t, %d), want (%q, true, >=1)", gotEndpoint, connected, registered, ep)
	}
	// Per-hash gate: another hash is not RouteReady on this session, so even
	// while unscoped AdvertiseAddrs carries ep, AdvertiseAddrsFor omits it.
	if hasPeerAddr(p.AdvertiseAddrsFor(unheldTestInfoHash), ep) {
		t.Fatalf("AdvertiseAddrsFor advertised auto relay for unheld/unready hash: %v", p.AdvertiseAddrsFor(unheldTestInfoHash))
	}
	if hasPeerAddr(p.AdvertiseAddrsFor("not-a-hash"), ep) {
		t.Fatal("AdvertiseAddrsFor advertised auto relay for invalid infohash")
	}

	// Consumer gets ONLY the relay endpoint: direct loopback listener is never
	// supplied, so every byte flows through the real got-relay session, pump,
	// and autoRelayListener into anacrolix's acceptConnections.
	data := fetchOnlyFrom(t, root, "e2e-fetch", desc, ep)
	if int64(len(data)) != desc.Size {
		t.Fatalf("fetched size %d, want %d", len(data), desc.Size)
	}
	if uploaded := p.Uploaded(desc.InfoHash); uploaded < desc.Size/2 {
		t.Fatalf("publisher uploaded %d of %d through auto relay", uploaded, desc.Size)
	}
}

func TestAutoRelayDropWithdrawsUnheldRoutesAndIdleDetaches(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	ep := relaySrv.Addr().String()
	root := t.TempDir()
	p, descA := openAutoPublisherForRelay(t, root, "dropA", []string{ep}, torrentx.AutoRelayTestHooks{})
	descB, dirB := stageAutoArtifact(t, root, "dropB", artifact.PieceLengthFloor+129, 59)
	holdAutoArtifact(t, p, descA.Metainfo)
	holdInAutoArtifact(t, p, dirB, descB.Metainfo)

	requireAutoEventually(t, 15*time.Second, "both held hashes ready on auto relay", func() bool {
		return hasPeerAddr(p.AdvertiseAddrsFor(descA.InfoHash), ep) && hasPeerAddr(p.AdvertiseAddrsFor(descB.InfoHash), ep)
	})
	initialIdle := relaySrv.Stats().IdleRegistrations

	if !p.Drop(descA.InfoHash) {
		t.Fatal("Drop A returned false")
	}
	requireAutoEventually(t, 10*time.Second, "unheld A route withdrawn while held B stays", func() bool {
		return !hasPeerAddr(p.AdvertiseAddrsFor(descA.InfoHash), ep) &&
			hasPeerAddr(p.AdvertiseAddrsFor(descB.InfoHash), ep) &&
			relaySrv.Stats().IdleRegistrations < initialIdle
	})

	// Last held identity dropped: session detaches and hints withdraw.
	if !p.Drop(descB.InfoHash) {
		t.Fatal("Drop B returned false")
	}
	requireAutoEventually(t, 10*time.Second, "zero held identities detaches auto session", func() bool {
		gotEp, connected, reg := p.RelayState()
		return gotEp == "" && !connected && reg == 0 &&
			relaySrv.Stats().PublisherSessions == 0 &&
			!hasPeerAddr(p.AdvertiseAddrs(), ep)
	})
}

func TestAutoRelayFailoverToSecondRelayTransfersBytes(t *testing.T) {
	relayA := startAutoRelayServer(t, gotrelay.Config{})
	relayB := startAutoRelayServer(t, gotrelay.Config{})
	epA, epB := relayA.Addr().String(), relayB.Addr().String()
	root := t.TempDir()
	p, desc := openAutoPublisherForRelay(t, root, "failover", []string{epA, epB}, torrentx.AutoRelayTestHooks{
		RecheckInterval: 80 * time.Millisecond,
		DisconnectGrace: 250 * time.Millisecond,
		BackoffBase:     150 * time.Millisecond,
		BackoffMax:      600 * time.Millisecond,
		DialTimeout:     2 * time.Second,
	})
	holdAutoArtifact(t, p, desc.Metainfo)
	requireAutoEventually(t, 15*time.Second, "initial session attaches to first relay A", func() bool {
		epState, connected, _ := p.RelayState()
		return epState == epA && connected && hasPeerAddr(p.AdvertiseAddrsFor(desc.InfoHash), epA)
	})

	fetchOnlyFrom(t, root, "onA", desc, epA)
	if err := relayA.Close(); err != nil {
		t.Fatal(err)
	}

	requireAutoEventually(t, 20*time.Second, "failover to second relay B with stale A stripped", func() bool {
		epState, connected, _ := p.RelayState()
		scoped := p.AdvertiseAddrsFor(desc.InfoHash)
		return epState == epB && connected &&
			hasPeerAddr(scoped, epB) && !hasPeerAddr(scoped, epA) &&
			hasPeerAddr(p.AdvertiseAddrs(), epB) && !hasPeerAddr(p.AdvertiseAddrs(), epA)
	})
	if got := relayB.Stats().PublisherSessions; got != 1 {
		t.Fatalf("relay B publisher sessions = %d, want 1", got)
	}
	fetchOnlyFrom(t, root, "onB", desc, epB)
	if conflicts := p.RelayRouteConflicts(); conflicts != 0 {
		t.Fatalf("unexpected route conflicts after failover: %d", conflicts)
	}
}

func TestAutoRelayRouteConflictNonFatalStatusAndRecovery(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	epR := relaySrv.Addr().String()
	root := t.TempDir()
	desc, stagingDir := stageAutoArtifact(t, root, "conflict", artifact.PieceLengthFloor*2+77, 61)

	holder, err := torrentx.OpenPeer(torrentx.PeerConfig{DataDir: stagingDir, RelayEndpoint: epR})
	if err != nil {
		t.Fatal(err)
	}
	holdAutoArtifact(t, holder, desc.Metainfo)
	requireAutoEventually(t, 10*time.Second, "explicit holder owns route", func() bool {
		return relaySrv.Stats().IdleRegistrations >= 1
	})

	autoPeer, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: stagingDir, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		Lookup:          func(context.Context) ([]string, error) { return []string{epR}, nil },
		Filter:          autoLoopbackFilter,
		RecheckInterval: 80 * time.Millisecond,
	})
	if err != nil {
		_ = holder.Close()
		t.Fatal(err)
	}
	defer autoPeer.Close()

	// Hold must return nil despite route conflict (conflicts are non-fatal).
	holdAutoArtifact(t, autoPeer, desc.Metainfo)
	requireAutoEventually(t, 15*time.Second, "auto session connected with route conflict reported", func() bool {
		gotEp, connected, _ := autoPeer.RelayState()
		return gotEp == epR && connected && autoPeer.RelayRouteConflicts() >= 1
	})
	if hasPeerAddr(autoPeer.AdvertiseAddrs(), epR) {
		t.Fatalf("unscoped hint advertised during route conflict: %v", autoPeer.AdvertiseAddrs())
	}
	if hasPeerAddr(autoPeer.AdvertiseAddrsFor(desc.InfoHash), epR) {
		t.Fatalf("per-hash hint advertised for conflicted route: %v", autoPeer.AdvertiseAddrsFor(desc.InfoHash))
	}

	// Releasing the competing holder lets built-in conflict retry reclaim the
	// route on the SAME session without tearing down or rotating away.
	if err := holder.Close(); err != nil {
		t.Fatal(err)
	}
	requireAutoEventually(t, 25*time.Second, "conflict cleared and auto hint recovers on same endpoint", func() bool {
		gotEp, connected, _ := autoPeer.RelayState()
		return gotEp == epR && connected && autoPeer.RelayRouteConflicts() == 0 &&
			hasPeerAddr(autoPeer.AdvertiseAddrsFor(desc.InfoHash), epR) &&
			hasPeerAddr(autoPeer.AdvertiseAddrs(), epR)
	})
	fetchOnlyFrom(t, root, "post-conflict", desc, epR)
}

func TestAutoRelayDeadCandidateRotatesToLiveCandidate(t *testing.T) {
	live := startAutoRelayServer(t, gotrelay.Config{})
	epLive := live.Addr().String()
	// Reserve then close a loopback port so its dial fails immediately with connection refused.
	deadLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadEp := deadLn.Addr().String()
	_ = deadLn.Close()

	root := t.TempDir()
	p, desc := openAutoPublisherForRelay(t, root, "deadfirst", []string{deadEp, epLive}, torrentx.AutoRelayTestHooks{
		RecheckInterval: 80 * time.Millisecond,
		BackoffBase:     100 * time.Millisecond,
		BackoffMax:      300 * time.Millisecond,
		DialTimeout:     2 * time.Second,
	})
	holdAutoArtifact(t, p, desc.Metainfo)
	requireAutoEventually(t, 15*time.Second, "rotation past dead candidate to live relay", func() bool {
		epState, connected, _ := p.RelayState()
		return epState == epLive && connected && hasPeerAddr(p.AdvertiseAddrsFor(desc.InfoHash), epLive)
	})
	fetchOnlyFrom(t, root, "deadfirst-fetch", desc, epLive)
}

func TestAutoRelaySeederHintsAndAttachRelayAuto(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	ep := relaySrv.Addr().String()
	root := t.TempDir()
	desc, stagingDir := stageAutoArtifact(t, root, "seeder", artifact.PieceLengthFloor*2+101, 67)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s, err := torrentx.OpenSeederAutoRelayForTest(ctx, torrentx.PeerConfig{
		DataDir: stagingDir, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		Lookup:          func(context.Context) ([]string, error) { return []string{ep}, nil },
		Filter:          autoLoopbackFilter,
		RecheckInterval: 80 * time.Millisecond,
	}, desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	requireAutoEventually(t, 15*time.Second, "Seeder.Addrs and AddrsFor carry ready auto relay", func() bool {
		return hasPeerAddr(s.Addrs(), ep) && hasPeerAddr(s.AddrsFor(desc.InfoHash), ep)
	})
	if hasPeerAddr(s.AddrsFor(unheldTestInfoHash), ep) {
		t.Fatalf("Seeder.AddrsFor advertised auto relay for unready hash: %v", s.AddrsFor(unheldTestInfoHash))
	}
	if !strings.Contains(strings.Join(s.Addrs(), ","), ep) {
		t.Fatal("Seeder.Addrs lost auto hint")
	}
	// Idempotent AttachRelayAuto on an already-auto seeder updates bootstrap
	// without disturbing the active auto session.
	if err := s.AttachRelayAuto([]string{"127.0.0.1:9"}); err != nil {
		t.Fatalf("AttachRelayAuto on active auto seeder: %v", err)
	}
	if err := s.AttachRelayAuto([]string{"127.0.0.1:9"}); err != nil {
		t.Fatalf("second AttachRelayAuto: %v", err)
	}
	if !hasPeerAddr(s.Addrs(), ep) {
		t.Fatalf("idempotent AttachRelayAuto dropped active session hint: %v", s.Addrs())
	}
}
