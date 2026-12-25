// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	peer_store "github.com/anacrolix/dht/v2/peer-store"
	"github.com/pijalu/got/internal/logx"
)

// announceLiteralPeerStore stores announced (IP, port) pairs verbatim so a
// BEP-5 announce of a TCP port round-trips without UDP-port substitution.
type announceLiteralPeerStore struct {
	mu    sync.Mutex
	peers map[peer_store.InfoHash]map[string]krpc.NodeAddr
}

func newAnnounceLiteralPeerStore() *announceLiteralPeerStore {
	return &announceLiteralPeerStore{peers: make(map[peer_store.InfoHash]map[string]krpc.NodeAddr)}
}

func (s *announceLiteralPeerStore) AddPeer(infoHash peer_store.InfoHash, addr krpc.NodeAddr) {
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
	s.peers[infoHash][key] = krpc.NodeAddr{IP: append(net.IP(nil), addr.IP...), Port: addr.Port}
}

func (s *announceLiteralPeerStore) GetPeers(infoHash peer_store.InfoHash) []krpc.NodeAddr {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]krpc.NodeAddr, 0, len(s.peers[infoHash]))
	for _, addr := range s.peers[infoHash] {
		out = append(out, krpc.NodeAddr{IP: append(net.IP(nil), addr.IP...), Port: addr.Port})
	}
	return out
}

type announceDHTStats struct {
	totalQueries  int
	announceNonRO int
	announceRO    int
	impliedPort   int
	sources       map[string]bool
}

// announceTestDHT is a real non-passive loopback DHT node acting as the private
// bootstrap and directory node for got-relay announce integration tests.
type announceTestDHT struct {
	srv   *dht.Server
	conn  *net.UDPConn
	store *announceLiteralPeerStore

	mu    sync.Mutex
	stats announceDHTStats
}

func startAnnounceTestDHT(t *testing.T, bootstrap []string) *announceTestDHT {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	n := &announceTestDHT{
		conn:  conn,
		store: newAnnounceLiteralPeerStore(),
		stats: announceDHTStats{sources: make(map[string]bool)},
	}
	var starting dht.StartingNodesGetter
	if len(bootstrap) > 0 {
		var addrs []dht.Addr
		for _, b := range bootstrap {
			ua, rerr := net.ResolveUDPAddr("udp", b)
			if rerr != nil {
				_ = conn.Close()
				t.Fatalf("resolve bootstrap %q: %v", b, rerr)
			}
			addrs = append(addrs, dht.NewAddr(ua))
		}
		starting = func() ([]dht.Addr, error) { return addrs, nil }
	}
	srv, err := dht.NewServer(&dht.ServerConfig{
		Conn:          conn,
		StartingNodes: starting,
		PeerStore:     n.store,
		Passive:       false,
		DefaultWant:   []krpc.Want{krpc.WantNodes, krpc.WantNodes6},
		Logger:        logx.Logger(),
		OnQuery:       n.observe,
	})
	if err != nil {
		_ = conn.Close()
		t.Fatalf("start loopback DHT server: %v", err)
	}
	n.srv = srv
	t.Cleanup(func() {
		srv.Close()
		_ = conn.Close()
	})
	return n
}

func (n *announceTestDHT) observe(m *krpc.Msg, source net.Addr) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stats.totalQueries++
	if m.Q != "announce_peer" {
		return true
	}
	if m.ReadOnly {
		n.stats.announceRO++
	} else {
		n.stats.announceNonRO++
	}
	if m.A != nil {
		if m.A.ImpliedPort {
			n.stats.impliedPort++
		}
	}
	if source != nil {
		n.stats.sources[source.String()] = true
	}
	return true
}

func (n *announceTestDHT) loopbackAddr() string {
	_, portStr, _ := net.SplitHostPort(n.conn.LocalAddr().String())
	return net.JoinHostPort("127.0.0.1", portStr)
}

func (n *announceTestDHT) queryCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.stats.totalQueries
}

func (n *announceTestDHT) snapshotStats() (nonRO, ro, implied int, sources []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for s := range n.stats.sources {
		sources = append(sources, s)
	}
	return n.stats.announceNonRO, n.stats.announceRO, n.stats.impliedPort, sources
}

func (n *announceTestDHT) storeHasPeer(infoHash [20]byte, wantPort int) bool {
	for _, addr := range n.store.GetPeers(peer_store.InfoHash(infoHash)) {
		if addr.Port == wantPort && addr.IP != nil && addr.IP.String() == "127.0.0.1" {
			return true
		}
	}
	return false
}

func eventuallyAnnounce(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s: %s", timeout, msg)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
