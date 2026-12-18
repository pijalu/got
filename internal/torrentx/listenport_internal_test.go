// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"syscall"
	"testing"

	"github.com/anacrolix/torrent"
)

// reservedHost models the Windows release-gate host: a range of ports is
// reserved for UDP only (Hyper-V/WinNAT). A UDP port-0 bind is served outside
// the reservation, exactly as the OS allocates it, while an explicit UDP bind
// inside the range is refused with the access-permission error the gate logged
// — "bind: An attempt was made to access a socket in a way forbidden by its
// access permissions". TCP is unaffected, and its port-0 allocation walks
// consecutive ports, which is what makes the library's own retry loop stay
// inside the reservation for its whole length.
type reservedHost struct {
	nextTCP     int
	nextUDP     int
	reserveFrom int
	reserveTo   int
	sockets     []*probeSocket
}

func newReservedHost() *reservedHost {
	// Both allocators start at the beginning of the reservation: TCP hands out
	// the reserved ports, UDP's allocator skips them.
	return &reservedHost{nextTCP: 50000, nextUDP: 50000, reserveFrom: 50000, reserveTo: 50200}
}

func (h *reservedHost) reserved(port int) bool {
	return port >= h.reserveFrom && port < h.reserveTo
}

func (h *reservedHost) bind(network, address string) (listenSocket, error) {
	_, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, err
	}
	udp := network[:3] == "udp"
	if port == 0 {
		if udp {
			for h.reserved(h.nextUDP) {
				h.nextUDP++
			}
			port = h.nextUDP
			h.nextUDP++
		} else {
			port = h.nextTCP
			h.nextTCP++
		}
	} else if udp && h.reserved(port) {
		return nil, &net.OpError{Op: "listen", Net: network, Err: &os.SyscallError{Syscall: "bind", Err: syscall.EACCES}}
	}
	socket := &probeSocket{network: network, port: port}
	h.sockets = append(h.sockets, socket)
	return socket, nil
}

func (h *reservedHost) closeAll() {
	for _, socket := range h.sockets {
		socket.Close()
	}
}

type probeSocket struct {
	network string
	port    int
	closed  bool
}

func (s *probeSocket) Addr() net.Addr {
	if len(s.network) >= 3 && s.network[:3] == "udp" {
		return &net.UDPAddr{Port: s.port}
	}
	return &net.TCPAddr{Port: s.port}
}

func (s *probeSocket) Close() error {
	s.closed = true
	return nil
}

// libraryDrawPort reproduces the library's own listen loop against the host
// model: bind the first network on port 0, give every later network that same
// port, and retry the whole thing while the port stays dynamic — the shape of
// anacrolix/torrent's listenAllRetry, including its 150-attempt limit.
func libraryDrawPort(host *reservedHost, cfg *torrent.ClientConfig) (int, error) {
	networks := listenNetworksFor(cfg)
	var err error
	for attempt := 0; attempt < 150; attempt++ {
		var bound []listenSocket
		port := 0
		for _, network := range networks {
			portText := strconv.Itoa(port)
			if len(bound) == 0 {
				portText = "0"
			}
			socket, bindErr := host.bind(network, net.JoinHostPort("", portText))
			if bindErr != nil {
				err = bindErr
				break
			}
			bound = append(bound, socket)
			port = listenPortOf(socket)
		}
		for _, socket := range bound {
			socket.Close()
		}
		if err == nil {
			return port, nil
		}
	}
	return 0, err
}

// TestProvenListenPortEscapesUDPReservation is the Windows release-gate
// regression: the port a TCP port-0 bind draws is forbidden to UDP, and the
// library's own retry loop (150 draws, each the next consecutive port) never
// leaves the reservation. The probe must find a port both protocols can bind.
func TestProvenListenPortEscapesUDPReservation(t *testing.T) {
	host := newReservedHost()
	cfg := torrent.NewDefaultClientConfig()
	cfg.ListenHost = func(string) string { return "" }
	cfg.ListenPort = 0
	defer host.closeAll()

	if networks := listenNetworksFor(cfg); fmt.Sprint(networks) != "[tcp4 tcp6 udp4 udp6]" {
		t.Fatalf("default client networks = %v, want [tcp4 tcp6 udp4 udp6]", networks)
	}

	// First the failure itself: the library's tcp-first draw with its own
	// 150-attempt retry loop stays inside the reservation and gives up, which
	// is the gate's "subsequent listen: listen udp4 ... permission" error.
	if port, err := libraryDrawPort(host, cfg); err == nil {
		t.Fatalf("library-style draw found port %d on a UDP-reserved host; the model does not reproduce the gate failure", port)
	}

	port := takeListenPort(cfg, host.bind)
	if port == 0 {
		t.Fatal("no port was proven on a host whose only failure is the TCP-drawn port")
	}
	if host.reserved(port) {
		t.Fatalf("proven port %d is inside the UDP reservation %d-%d", port, host.reserveFrom, host.reserveTo)
	}
	// The proof is only worth anything if the library can rebind every network
	// it opens on exactly this port.
	for _, network := range listenNetworksFor(cfg) {
		socket, err := host.bind(network, net.JoinHostPort("", strconv.Itoa(port)))
		if err != nil {
			t.Fatalf("proven port %d does not bind for %s: %v", port, network, err)
		}
		socket.Close()
	}
	// Nothing stays bound: the library binds the port itself.
	for _, socket := range host.sockets[:len(host.sockets)-len(listenNetworksFor(cfg))] {
		if !socket.closed {
			t.Errorf("probe left %s:%d bound", socket.network, socket.port)
		}
	}
}

// TestProvenListenPortChoosesFromUDP pins the ordering rule the Windows fix
// rests on: the candidate port is drawn by the protocol that loses the bind,
// not by the protocol the library happens to bind first.
func TestProvenListenPortChoosesFromUDP(t *testing.T) {
	host := newReservedHost()
	cfg := torrent.NewDefaultClientConfig()
	cfg.ListenHost = func(string) string { return "" }
	cfg.ListenPort = 0
	if got := chooseListenNetwork(listenNetworksFor(cfg)); got != "udp4" {
		t.Errorf("choosing network = %q, want udp4", got)
	}
	port := takeListenPort(cfg, host.bind)
	if port != host.reserveTo {
		t.Errorf("proven port = %d, want the first port past the reservation (%d)", port, host.reserveTo)
	}
	host.closeAll()
}

// TestLoopbackPeerProvesOnlyTCP keeps the probe honest for the hermetic config:
// a loopback peer opens one TCP socket, so it probes one and never demands a
// UDP port the library will not bind.
func TestLoopbackPeerProvesOnlyTCP(t *testing.T) {
	cfg := LoopbackConfig(t.TempDir(), "")
	if networks := listenNetworksFor(cfg); fmt.Sprint(networks) != "[tcp4]" {
		t.Fatalf("loopback networks = %v, want [tcp4]", networks)
	}
	if got := chooseListenNetwork(listenNetworksFor(cfg)); got != "tcp4" {
		t.Errorf("choosing network = %q, want tcp4", got)
	}
}

// TestProvenListenPortSkipsUnusableHost pins the fallback: when no port can be
// proven the caller gets 0 and leaves the choice to the library, instead of
// failing a peer the OS might still serve.
func TestProvenListenPortSkipsUnusableHost(t *testing.T) {
	cfg := torrent.NewDefaultClientConfig()
	cfg.ListenHost = func(string) string { return "" }
	cfg.ListenPort = 0
	refuseAll := func(network, address string) (listenSocket, error) {
		return nil, &net.OpError{Op: "listen", Net: network, Err: &os.SyscallError{Syscall: "bind", Err: syscall.EACCES}}
	}
	if port := takeListenPort(cfg, refuseAll); port != 0 {
		t.Fatalf("takeListenPort = %d, want 0 when no port can be proven", port)
	}
}

// TestBindConflictRecognizesARealPortCollision drives the OS rather than a
// synthetic errno: a second listen on a port this process holds must count as a
// repairable conflict everywhere, Windows included. Windows reports Winsock
// codes that Go's invented syscall.EADDRINUSE never matches, so without the
// platform check startClient's retry never ran there and one unlucky loopback
// consumer failed the whole peer budget.
func TestBindConflictRecognizesARealPortCollision(t *testing.T) {
	first, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = first.Close() }()
	second, err := net.Listen("tcp4", first.Addr().String())
	if err == nil {
		_ = second.Close()
		t.Fatal("a second listen on a taken port succeeded")
	}
	if !bindConflict(fmt.Errorf("first listen: %w", err)) {
		t.Fatalf("bindConflict(%v) = false, want a repairable conflict", err)
	}
}

// TestListenNetworksMirrorLibrarySwitches pins the mirror against the switches
// got actually sets: an IPv4 literal bind drops IPv6, and the loopback config
// drops UDP only because it disables uTP and the DHT together.
func TestListenNetworksMirrorLibrarySwitches(t *testing.T) {
	ipv4Only := PublicConfig(t.TempDir(), "192.0.2.10:0")
	if networks := listenNetworksFor(ipv4Only); fmt.Sprint(networks) != "[tcp4 udp4]" {
		t.Errorf("IPv4-literal networks = %v, want [tcp4 udp4]", networks)
	}
	noDHT := PublicConfig(t.TempDir(), "")
	noDHT.NoDHT = true
	if networks := listenNetworksFor(noDHT); fmt.Sprint(networks) != "[tcp4 tcp6 udp4 udp6]" {
		t.Errorf("uTP-only UDP networks = %v, want [tcp4 tcp6 udp4 udp6]", networks)
	}
	noDHT.DisableUTP = true
	if networks := listenNetworksFor(noDHT); fmt.Sprint(networks) != "[tcp4 tcp6]" {
		t.Errorf("TCP-only networks = %v, want [tcp4 tcp6]", networks)
	}
}
