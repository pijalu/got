// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"net"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2/krpc"
	peer_store "github.com/anacrolix/dht/v2/peer-store"
	"github.com/anacrolix/torrent/metainfo"
)

// testHash is the info-hash these cases announce under; one hash per case keeps
// the store's per-hash buckets from being mixed up.
func testHash() peer_store.InfoHash {
	var hash metainfo.Hash
	hash[0] = 0x42
	return hash
}

// TestPeerStoreReturnsAnnouncementsVerbatim pins the reason this store exists
// instead of the library's in-memory one. Up to anacrolix/dht v2.25.0 the
// library keyed entries by the raw IP bytes and then decoded those bytes as an
// "ip:port" string, so an announced peer came back as an address nobody
// announced (v2.25.0 fixed that decode, the port still shares one slot per IP —
// see the next test). Announcements are the only thing keeping a serverless
// fetch alive, so they are stored and returned literally here.
func TestPeerStoreReturnsAnnouncementsVerbatim(t *testing.T) {
	store := newPeerStore()
	announced := krpc.NodeAddr{IP: net.ParseIP("203.0.113.7").To4(), Port: 51413}
	store.AddPeer(testHash(), announced)

	got := store.GetPeers(testHash())
	if len(got) != 1 {
		t.Fatalf("GetPeers returned %d peers, want the one announced", len(got))
	}
	if !got[0].IP.Equal(announced.IP) || got[0].Port != announced.Port {
		t.Fatalf("GetPeers returned %v:%d, want the announced %v:%d",
			got[0].IP, got[0].Port, announced.IP, announced.Port)
	}
}

// TestPeerStoreKeepsPeersSharingAnIPApart pins the second reason: the library
// store keys entries by raw IP bytes, so two peers behind one NAT collapse into
// one slot and the second announcement overwrites the first. A swarm whose
// seeders sit behind the same router still has to be handed out completely.
func TestPeerStoreKeepsPeersSharingAnIPApart(t *testing.T) {
	store := newPeerStore()
	ip := net.ParseIP("198.51.100.4").To4()
	store.AddPeer(testHash(), krpc.NodeAddr{IP: ip, Port: 6881})
	store.AddPeer(testHash(), krpc.NodeAddr{IP: ip, Port: 6882})

	got := store.GetPeers(testHash())
	if len(got) != 2 {
		t.Fatalf("GetPeers returned %d peers, want both ports of the shared address: %v", len(got), got)
	}
	ports := map[int]bool{}
	for _, addr := range got {
		ports[addr.Port] = true
	}
	if !ports[6881] || !ports[6882] {
		t.Fatalf("GetPeers returned ports %v, want 6881 and 6882", ports)
	}
}

// TestPeerStoreLapsesAStaleAnnouncement pins the third reason: the library store
// never forgets. got stops handing out a peer an hour after its last announce,
// which is one missed 30-minute republication (§9.3) — long enough for a live
// seeder, short enough that a departed one stops being advertised.
func TestPeerStoreLapsesAStaleAnnouncement(t *testing.T) {
	store := newPeerStore()
	fresh := krpc.NodeAddr{IP: net.ParseIP("203.0.113.10").To4(), Port: 51413}
	stale := krpc.NodeAddr{IP: net.ParseIP("203.0.113.11").To4(), Port: 51413}
	store.AddPeer(testHash(), fresh)
	store.AddPeer(testHash(), stale)
	store.mu.Lock()
	for key, entry := range store.peers[testHash()] {
		if entry.addr.IP.Equal(stale.IP) {
			entry.announce = time.Now().Add(-2 * peerLifetime)
			store.peers[testHash()][key] = entry
		}
	}
	store.mu.Unlock()

	got := store.GetPeers(testHash())
	if len(got) != 1 || !got[0].IP.Equal(fresh.IP) {
		t.Fatalf("GetPeers returned %v, want only the fresh peer %v", got, fresh.IP)
	}
}

// TestPeerStoreIgnoresUndialableAnnouncements pins the guard: an announce_peer
// without an address or port is dropped, so a hostile node cannot plant an entry
// that later fails to dial and reads as a peer nobody can reach.
func TestPeerStoreIgnoresUndialableAnnouncements(t *testing.T) {
	store := newPeerStore()
	store.AddPeer(testHash(), krpc.NodeAddr{Port: 6881})
	store.AddPeer(testHash(), krpc.NodeAddr{IP: net.ParseIP("203.0.113.5").To4()})
	if got := store.GetPeers(testHash()); len(got) != 0 {
		t.Fatalf("GetPeers returned %v, want nothing for an undialable announcement", got)
	}
}
