// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	peer_store "github.com/anacrolix/dht/v2/peer-store"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/relaydir"
	"github.com/pijalu/got/internal/torrentx"
)

// autoLiteralPeerStore is a literal peer_store.Interface: the upstream memory
// store keys by raw IP bytes and mis-decodes them, losing TCP ports.
type autoLiteralPeerStore struct {
	mu    sync.Mutex
	peers map[peer_store.InfoHash]map[string]krpc.NodeAddr
}

func newAutoLiteralPeerStore() *autoLiteralPeerStore {
	return &autoLiteralPeerStore{peers: make(map[peer_store.InfoHash]map[string]krpc.NodeAddr)}
}

func (s *autoLiteralPeerStore) AddPeer(infoHash peer_store.InfoHash, addr krpc.NodeAddr) {
	if addr.IP == nil || addr.Port <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	byAddr := s.peers[infoHash]
	if byAddr == nil {
		byAddr = make(map[string]krpc.NodeAddr)
		s.peers[infoHash] = byAddr
	}
	key := net.JoinHostPort(addr.IP.String(), strconv.Itoa(addr.Port))
	byAddr[key] = krpc.NodeAddr{IP: append(net.IP(nil), addr.IP...), Port: addr.Port}
}

func (s *autoLiteralPeerStore) GetPeers(infoHash peer_store.InfoHash) []krpc.NodeAddr {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]krpc.NodeAddr, 0, len(s.peers[infoHash]))
	for _, entry := range s.peers[infoHash] {
		out = append(out, krpc.NodeAddr{IP: append(net.IP(nil), entry.IP...), Port: entry.Port})
	}
	return out
}

func autoDHTStartingGetter(t *testing.T, bootstrap []string) dht.StartingNodesGetter {
	t.Helper()
	addrs := make([]dht.Addr, 0, len(bootstrap))
	for _, b := range bootstrap {
		ua, err := net.ResolveUDPAddr("udp", b)
		if err != nil {
			t.Fatalf("resolve bootstrap %q: %v", b, err)
		}
		addrs = append(addrs, dht.NewAddr(ua))
	}
	return func() ([]dht.Addr, error) { return addrs, nil }
}

func startAutoDHTNode(t *testing.T, bootstrap []string, onQuery func(*krpc.Msg)) string {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen loopback UDP: %v", err)
	}
	srv, err := dht.NewServer(&dht.ServerConfig{
		Conn:          conn,
		StartingNodes: autoDHTStartingGetter(t, bootstrap),
		PeerStore:     newAutoLiteralPeerStore(),
		Passive:       false,
		DefaultWant:   []krpc.Want{krpc.WantNodes, krpc.WantNodes6},
		Logger:        logx.Logger(),
		OnQuery: func(m *krpc.Msg, _ net.Addr) bool {
			if onQuery != nil {
				onQuery(m)
			}
			return true
		},
	})
	if err != nil {
		_ = conn.Close()
		t.Fatalf("start loopback DHT server: %v", err)
	}
	t.Cleanup(func() {
		srv.Close()
		_ = conn.Close()
	})
	return conn.LocalAddr().String()
}

func TestAutoRelayRealDHTDirectoryDiscoveryWithRelayBootstrap(t *testing.T) {
	var readOnlyGetPeers atomic.Int32
	countRO := func(m *krpc.Msg) {
		if m.Q == "get_peers" && m.ReadOnly {
			readOnlyGetPeers.Add(1)
		}
	}
	rootDHT := startAutoDHTNode(t, nil, countRO)
	secondDHT := startAutoDHTNode(t, []string{rootDHT}, countRO)
	bootstrap := []string{rootDHT, secondDHT}

	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	relayPort, err := strconv.Atoi(mustPortPart(t, relaySrv.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}

	annCtx, annCancel := context.WithCancel(context.Background())
	annDone := make(chan error, 1)
	go func() {
		annDone <- relaydir.RunAnnounce(annCtx, relaydir.AnnounceConfig{
			Port: relayPort, ListenAddr: "127.0.0.1:0",
			Bootstrap: bootstrap, GlobalBootstrap: true, // non-empty Bootstrap must suppress public fallback
			Interval: 200 * time.Millisecond, RoundTimeout: 3 * time.Second,
		})
	}()
	t.Cleanup(func() {
		annCancel()
		if err := <-annDone; err != nil {
			t.Errorf("RunAnnounce: %v", err)
		}
	})

	ep := relaySrv.Addr().String()
	desc, stagingDir := stageAutoArtifact(t, t.TempDir(), "dhtdir", 300*1024+17, 71)
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: stagingDir, ListenAddr: "127.0.0.1:0", Public: true,
		NATMapper: &fakeAutoNAT{}, RelayBootstrap: bootstrap,
	}, torrentx.AutoRelayTestHooks{
		// Lookup nil: default lazy relaydir.NewLookupClient on RelayBootstrap.
		// Dial nil: default keyless gotrelay.DialPublisher.
		// Filter allows loopback ONLY here because honest loopback BEP-5 binds
		// source IP 127.0.0.1 and production filter rightly refuses loopback.
		Filter:          autoLoopbackFilter,
		LookupTimeout:   4 * time.Second,
		RecheckInterval: 200 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	holdAutoArtifact(t, p, desc.Metainfo)

	requireAutoEventually(t, 25*time.Second, "controller discovers relay via DHT directory and serves hint", func() bool {
		gotEp, connected, _ := p.RelayState()
		return gotEp == ep && connected && hasPeerAddr(p.AdvertiseAddrsFor(desc.InfoHash), ep)
	})
	if readOnlyGetPeers.Load() == 0 {
		t.Fatal("expected read-only BEP-5 get_peers directory queries on bootstrap DHT nodes")
	}
	fetchOnlyFrom(t, t.TempDir(), "dht-fetch", desc, ep)
}

func mustPortPart(t *testing.T, hostPort string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		t.Fatal(err)
	}
	return port
}
