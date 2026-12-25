// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/pijalu/got/internal/logx"
)

// loopbackDHT is a real private loopback DHT server with a literal peer store.
type loopbackDHT struct {
	srv   *dht.Server
	conn  *net.UDPConn
	store *literalPeerStore
	addr  string

	mu             sync.Mutex
	totalQueries   int
	getPeersRO     int
	getPeersNonRO  int
	announceRO     int
	announceNonRO  int
	announcedPorts []int
	announceAddrs  map[string]struct{}
}

func startLoopbackDHT(t *testing.T, bootstrap []string, seedStore func(*literalPeerStore)) *loopbackDHT {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP sockets unavailable in this environment: %v", err)
	}
	store := newLiteralPeerStore()
	if seedStore != nil {
		seedStore(store)
	}
	n := &loopbackDHT{
		conn:          conn,
		store:         store,
		addr:          conn.LocalAddr().String(),
		announceAddrs: make(map[string]struct{}),
	}
	starting := startingGetterFor(t, bootstrap)
	srv, err := dht.NewServer(&dht.ServerConfig{
		Conn:          conn,
		StartingNodes: starting,
		PeerStore:     store,
		Passive:       false,
		DefaultWant:   []krpc.Want{krpc.WantNodes, krpc.WantNodes6},
		Logger:        logx.Logger(),
		OnQuery:       n.observeQuery,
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

func startingGetterFor(t *testing.T, bootstrap []string) dht.StartingNodesGetter {
	t.Helper()
	if len(bootstrap) == 0 {
		return nil
	}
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

func (n *loopbackDHT) observeQuery(m *krpc.Msg, source net.Addr) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.totalQueries++
	switch m.Q {
	case "get_peers":
		if m.ReadOnly {
			n.getPeersRO++
		} else {
			n.getPeersNonRO++
		}
	case "announce_peer":
		n.observeAnnounceLocked(m, source)
	}
	return true
}

func (n *loopbackDHT) observeAnnounceLocked(m *krpc.Msg, source net.Addr) {
	if m.ReadOnly {
		n.announceRO++
	} else {
		n.announceNonRO++
	}
	if m.A != nil && m.A.Port != nil {
		n.announcedPorts = append(n.announcedPorts, *m.A.Port)
	}
	if source != nil {
		n.announceAddrs[source.String()] = struct{}{}
	}
}

func (n *loopbackDHT) queryTotal() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.totalQueries
}

func (n *loopbackDHT) announceStats() (nonRO, ro int, ports []int, sources []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	outPorts := slices.Clone(n.announcedPorts)
	outSources := make([]string, 0, len(n.announceAddrs))
	for s := range n.announceAddrs {
		outSources = append(outSources, s)
	}
	return n.announceNonRO, n.announceRO, outPorts, outSources
}

func (n *loopbackDHT) lookupReadOnlyCounts() (ro, nonRO int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.getPeersRO, n.getPeersNonRO
}

// combinedAnnounceStats aggregates directory announce observations across the
// bootstrap nodes: a DHT announce traversal reaches its responding closest
// nodes, which need not include every individual bootstrap node on every round.
func combinedAnnounceStats(nodes ...*loopbackDHT) (nonRO, ro int, ports []int, sources []string) {
	sourceSet := make(map[string]struct{})
	for _, n := range nodes {
		nNonRO, nRO, nPorts, nSources := n.announceStats()
		nonRO += nNonRO
		ro += nRO
		ports = append(ports, nPorts...)
		for _, s := range nSources {
			sourceSet[s] = struct{}{}
		}
	}
	for s := range sourceSet {
		sources = append(sources, s)
	}
	slices.Sort(sources)
	return nonRO, ro, ports, sources
}

func combinedLookupReadOnlyCounts(nodes ...*loopbackDHT) (ro, nonRO int) {
	for _, n := range nodes {
		nRO, nNonRO := n.lookupReadOnlyCounts()
		ro += nRO
		nonRO += nNonRO
	}
	return ro, nonRO
}

func containsString(list []string, want string) bool {
	return slices.Contains(list, want)
}

func eventually(t *testing.T, timeout, step time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s: %s", timeout, msg)
		}
		time.Sleep(step)
	}
}
