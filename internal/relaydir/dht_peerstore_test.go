// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2/krpc"
	peer_store "github.com/anacrolix/dht/v2/peer-store"
)

// literalPeerStore is a test-only peer_store.Interface that remembers announced
// (IP, port) pairs verbatim. The upstream in-memory peer store keys by raw IP
// bytes and decodes them wrongly as "ip:port" strings; this literal store
// guarantees an announced TCP port round-trips unchanged.
type literalPeerStore struct {
	mu    sync.Mutex
	peers map[peer_store.InfoHash]map[string]literalPeer
}

type literalPeer struct {
	addr      krpc.NodeAddr
	announced time.Time
}

var _ peer_store.Interface = (*literalPeerStore)(nil)

const literalPeerLifetime = time.Hour

func newLiteralPeerStore() *literalPeerStore {
	return &literalPeerStore{peers: make(map[peer_store.InfoHash]map[string]literalPeer)}
}

func (s *literalPeerStore) AddPeer(infoHash peer_store.InfoHash, addr krpc.NodeAddr) {
	if addr.IP == nil || addr.Port <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.putLocked(infoHash, addr)
}

func (s *literalPeerStore) seed(infoHash peer_store.InfoHash, addr krpc.NodeAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.putLocked(infoHash, addr)
}

func (s *literalPeerStore) putLocked(infoHash peer_store.InfoHash, addr krpc.NodeAddr) {
	byAddr := s.peers[infoHash]
	if byAddr == nil {
		byAddr = make(map[string]literalPeer)
		s.peers[infoHash] = byAddr
	}
	key := net.JoinHostPort(addr.IP.String(), strconv.Itoa(addr.Port))
	s.peers[infoHash][key] = literalPeer{
		addr:      krpc.NodeAddr{IP: append(net.IP(nil), addr.IP...), Port: addr.Port},
		announced: time.Now(),
	}
}

func (s *literalPeerStore) GetPeers(infoHash peer_store.InfoHash) []krpc.NodeAddr {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	out := make([]krpc.NodeAddr, 0, len(s.peers[infoHash]))
	for key, entry := range s.peers[infoHash] {
		if now.Sub(entry.announced) > literalPeerLifetime {
			delete(s.peers[infoHash], key)
			continue
		}
		out = append(out, krpc.NodeAddr{IP: append(net.IP(nil), entry.addr.IP...), Port: entry.addr.Port})
	}
	return out
}
