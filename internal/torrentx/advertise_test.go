// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// newTestPeerWithNAT opens a public peer with an injected mapper, so tests
// pin the advertise ladder without touching a router.
func newTestPeerWithNAT(t *testing.T, listenAddr string, nat NATMapper) *Peer {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "peer")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create peer directory: %v", err)
	}
	peer, err := OpenPeer(PeerConfig{DataDir: dir, ListenAddr: listenAddr, Public: true, NATMapper: nat})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	return peer
}

// TestPeerExplicitBindAdvertisesItself pins the explicit-bind rung: a peer
// bound to a specific host advertises exactly that host with the port the
// socket got, in both address views.
func TestPeerExplicitBindAdvertisesItself(t *testing.T) {
	peer := newTestPeer(t, "127.0.0.1:0")
	port, err := peer.Port()
	if err != nil {
		t.Fatalf("Port: %v", err)
	}
	want := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if got := peer.ListenAddrs(); len(got) != 1 || got[0] != want {
		t.Fatalf("ListenAddrs = %v, want [%s]", got, want)
	}
	if got := peer.AdvertiseAddrs(); len(got) != 1 || got[0] != want {
		t.Fatalf("AdvertiseAddrs = %v, want [%s]", got, want)
	}
}

// wildcardListenHosts asserts every listen address carries an unspecified
// host, and returns the bound port.
func wildcardListenHosts(t *testing.T, peer *Peer) int {
	t.Helper()
	listen := peer.ListenAddrs()
	if len(listen) == 0 {
		t.Fatal("wildcard peer reports no listen addresses")
	}
	port, err := peer.Port()
	if err != nil {
		t.Fatalf("Port: %v", err)
	}
	for _, addr := range listen {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("listen address %q: %v", addr, err)
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsUnspecified() {
			t.Fatalf("wildcard ListenAddrs entry %q must carry an unspecified host, got %q", addr, host)
		}
	}
	return port
}

// TestPeerWildcardBindAdvertiseNeverUnspecified pins the wildcard contract:
// ListenAddrs shows the raw wildcard bind (diagnostics), while AdvertiseAddrs
// names only dialable hosts and always carries the actually bound port — and
// may be honestly empty when no dialable hint is known.
func TestPeerWildcardBindAdvertiseNeverUnspecified(t *testing.T) {
	peer := newTestPeer(t, ":0")
	port := wildcardListenHosts(t, peer)
	for _, addr := range peer.AdvertiseAddrs() {
		host, addrPort, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("advertised address %q: %v", addr, err)
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
			t.Fatalf("AdvertiseAddrs leaked an unspecified host: %q", addr)
		}
		if addrPort != strconv.Itoa(port) {
			t.Fatalf("advertised %q carries port %s, want the bound port %d", addr, addrPort, port)
		}
	}
}

// fakeNAT is the injected mapper: it proves whatever edge the test names and
// remembers being released, so the ladder's ordering and the Close cleanup
// can be pinned without a router.
type fakeNAT struct {
	edge     string
	extPort  int
	ok       bool
	maps     int
	released bool
}

func (f *fakeNAT) Map(internalPort int) (string, int, bool) {
	f.maps++
	return f.try(internalPort)
}

func (f *fakeNAT) TryMap(internalPort int) (string, int, bool) { return f.try(internalPort) }

func (f *fakeNAT) try(int) (string, int, bool) {
	if !f.ok {
		return "", 0, false
	}
	return f.edge, f.extPort, true
}

func (f *fakeNAT) Release() { f.released = true }

// testPort reads the peer's bound port for mapper calls in tests.
func testPort(t *testing.T, peer *Peer) int {
	t.Helper()
	port, err := peer.Port()
	if err != nil {
		t.Fatalf("Port: %v", err)
	}
	return port
}

// TestLoopbackDefaultBindAdvertisesLoopback pins the regression the bind-truth
// rung fixed: the library's default configuration binds loopback only, and a
// peer on it must announce loopback — the LAN address it used to advertise
// was connection-refused at first dial.
func TestLoopbackDefaultBindAdvertisesLoopback(t *testing.T) {
	peer := newTestPeer(t, "")
	port, err := peer.Port()
	if err != nil {
		t.Fatalf("Port: %v", err)
	}
	want := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if got := peer.AdvertiseAddrs(); len(got) != 1 || got[0] != want {
		t.Fatalf("AdvertiseAddrs = %v, want [%s] (the bound truth)", got, want)
	}
}

// TestWildcardAdvertisePutsProvenPublicEdgeFirst pins the publication order:
// a wildcard public peer announces the router-proved edge first — publications
// seed on the public address — and the LAN hint second, because same-link
// peers reach it when the gateway cannot hairpin.
func TestWildcardAdvertisePutsProvenPublicEdgeFirst(t *testing.T) {
	nat := &fakeNAT{edge: "203.0.113.7", extPort: 4040, ok: true}
	peer := newTestPeerWithNAT(t, ":0", nat)
	addrs := peer.AdvertiseAddrs()
	if len(addrs) == 0 || addrs[0] != "203.0.113.7:4040" {
		t.Fatalf("AdvertiseAddrs = %v, want the proven edge 203.0.113.7:4040 first", addrs)
	}
	for _, addr := range addrs[1:] {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("advertised address %q: %v", addr, err)
		}
		if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() || ip.IsLoopback() {
			t.Fatalf("LAN hint %q is not a dialable non-loopback host", addr)
		}
	}
}

// TestWildcardAdvertiseWithoutProvenMappingStaysLAN pins the honesty gate: a
// mapper that proves nothing contributes no edge address. Advertising a
// queried-but-unforwarded edge is the connection-refused lie in public form.
func TestWildcardAdvertiseWithoutProvenMappingStaysLAN(t *testing.T) {
	nat := &fakeNAT{edge: "203.0.113.7", extPort: 4040, ok: false}
	peer := newTestPeerWithNAT(t, ":0", nat)
	for _, addr := range peer.AdvertiseAddrs() {
		if strings.Contains(addr, "203.0.113.7") {
			t.Fatalf("unproven edge reached the advertisement: %q", addr)
		}
	}
}

// TestWildcardAdvertisePutsDirectPublicIPv6BeforePrivateIPv4 covers a host
// with a real global IPv6 interface and a NATted IPv4 interface. The public
// socket must be preferred even when no router mapping is available.
func TestWildcardAdvertisePutsDirectPublicIPv6BeforePrivateIPv4(t *testing.T) {
	peer := newTestPeerWithNAT(t, ":0", &fakeNAT{ok: false})
	peer.outboundAddrs = func() []string {
		return []string{"192.168.0.137", "2a02:1811:2c0b:d200::1234"}
	}
	port := testPort(t, peer)
	got := peer.AdvertiseAddrs()
	want := []string{
		net.JoinHostPort("2a02:1811:2c0b:d200::1234", strconv.Itoa(port)),
		net.JoinHostPort("192.168.0.137", strconv.Itoa(port)),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AdvertiseAddrs = %v, want public IPv6 before the LAN fallback %v", got, want)
	}
}

// TestCachedAdvertiseNeverKnocksOnTheRouter pins the two faces of the
// mapper: the blocking Map is what pointers and announce payloads pay for,
// while the cached view — the one status RPCs use — replays what is proven
// and never touches the network. This is the guard that keeps a status poll
// inside the control dial timeout after the first UPnP round made it block.
func TestCachedAdvertiseNeverKnocksOnTheRouter(t *testing.T) {
	nat := &fakeNAT{edge: "203.0.113.7", extPort: 4040, ok: true}
	peer := newTestPeerWithNAT(t, ":0", nat)
	_ = peer.AdvertiseAddrsCached() // before any proof: whatever it holds, no knock
	if nat.maps != 0 {
		t.Fatalf("cached advertise knocked on the router %d time(s)", nat.maps)
	}
	if _, _, ok := peer.nat.Map(testPort(t, peer)); !ok {
		t.Fatal("blocking Map did not prove the edge")
	}
	if nat.maps != 1 {
		t.Fatalf("blocking Map called %d times, want 1", nat.maps)
	}
	got := peer.AdvertiseAddrsCached()
	if len(got) == 0 || got[0] != "203.0.113.7:4040" {
		t.Fatalf("cached advertise after proof = %v, want the proven edge first", got)
	}
	if nat.maps != 1 {
		t.Fatalf("cached advertise knocked on the router again (%d maps)", nat.maps)
	}
}

// TestAdvertiseOverrideOutranksTheLadder pins rung zero: the operator-pinned
// announce address is announced verbatim with the advertised port, whatever
// the sockets bound — the knowing override, transmission's announce-ip.
func TestAdvertiseOverrideOutranksTheLadder(t *testing.T) {
	nat := &fakeNAT{edge: "203.0.113.7", extPort: 4040, ok: true}
	peer := newTestPeerWithNAT(t, "127.0.0.1:0", nat)
	peer.advertiseOverride = "81.164.148.85"
	got := peer.AdvertiseAddrs()
	if len(got) != 1 || got[0] != "81.164.148.85:4040" {
		t.Fatalf("AdvertiseAddrs = %v, want the pinned address with the advertised (external) port", got)
	}
}

// TestPeerCloseReleasesTheRouterMapping pins the cleanup: a peer that stops
// unpunches the hole it asked the router for, so a daemon that drains never
// leaves a forwarding rule behind.
func TestPeerCloseReleasesTheRouterMapping(t *testing.T) {
	nat := &fakeNAT{edge: "203.0.113.7", extPort: 4040, ok: true}
	peer := newTestPeerWithNAT(t, ":0", nat)
	if _, _, ok := peer.nat.Map(testPort(t, peer)); !ok {
		t.Fatal("mapper did not prove the fake edge")
	}
	if err := peer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !nat.released {
		t.Fatal("peer closed without releasing the router mapping")
	}
}
