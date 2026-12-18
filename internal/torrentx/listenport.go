// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/anacrolix/torrent"
)

// The torrent library opens one socket per enabled network (tcp4, tcp6, udp4,
// udp6) and gives them all one port: the first socket draws it, the rest bind
// to it, and the library retries with a fresh port when a later bind fails.
// On Windows that retry is not enough. Hyper-V and WinNAT reserve port ranges
// per protocol, so the port the OS hands to a TCP socket can be forbidden to
// UDP, and the library's 150 retries walk the OS's consecutively allocated
// ports — a whole reserved block long. That is the Windows release-gate
// failure this file removes: "subsequent listen: listen udp4 :59671: bind: An
// attempt was made to access a socket in a way forbidden by its access
// permissions" (TestReceivePackRejectsMissingObjects and three sibling tests
// in four of six release runs).
//
// takeListenPort picks the port itself, starting from the protocol that loses
// the draw: a port asked for with a UDP port-0 bind is one the OS would not
// hand out from a UDP reservation, and the probe then proves the same port
// binds for every other network the peer opens. The library keeps its
// single-port contract; it is simply told which port to bind.

// listenSocket is what a probe needs from a bound socket: its address, and the
// ability to give the port back before the library binds it.
type listenSocket interface {
	io.Closer
	Addr() net.Addr
}

// packetListenSocket adapts a PacketConn to listener vocabulary, so a probe
// reads TCP and UDP addresses the same way.
type packetListenSocket struct{ net.PacketConn }

func (s packetListenSocket) Addr() net.Addr { return s.LocalAddr() }

// listenBinder opens one socket on a network/address pair. Tests replace it to
// reproduce a platform whose reservations forbid a range of ports.
type listenBinder func(network, address string) (listenSocket, error)

// bindListenSocket is the production binder: the same two calls the library's
// own listeners use, so a probe proves what the library will open.
func bindListenSocket(network, address string) (listenSocket, error) {
	if strings.HasPrefix(network, "udp") {
		conn, err := net.ListenPacket(network, address)
		if err != nil {
			return nil, err
		}
		return packetListenSocket{conn}, nil
	}
	return net.Listen(network, address)
}

// listenPortProbes bounds how many ports are tried before the library is left
// to choose. A reserved block is a property of the host, not of one attempt,
// so 32 draws from the constrained protocol cover the Windows case several
// times over without turning a genuinely unusable host into a slow start.
const listenPortProbes = 32

// startClientAttempts bounds the probe-plus-start loop. A proven port can be
// taken by another process between the probe's close and the library's bind,
// so a bind conflict re-probes instead of failing the peer.
const startClientAttempts = 3

// listenNetworksFor mirrors the library's network selection
// (anacrolix/torrent client.go listenOnNetwork) in its own order, so the probe
// proves exactly the sockets the client is about to open. The duplication is
// deliberate and narrow: the library keeps that decision unexported, and
// probing a network the client will not open — or missing one it will — would
// reintroduce the failure this file removes.
func listenNetworksFor(cfg *torrent.ClientConfig) []string {
	var networks []string
	for _, candidate := range []struct {
		name                 string
		ipv4, ipv6, tcp, udp bool
	}{
		{"tcp4", true, false, true, false},
		{"tcp6", false, true, true, false},
		{"udp4", true, false, false, true},
		{"udp6", false, true, false, true},
	} {
		switch {
		case candidate.ipv4 && cfg.DisableIPv4:
		case candidate.ipv6 && cfg.DisableIPv6:
		case candidate.tcp && cfg.DisableTCP:
		case candidate.udp && cfg.DisableUTP && cfg.NoDHT:
		default:
			networks = append(networks, candidate.name)
		}
	}
	return networks
}

// takeListenPort returns a port proven to bind for every network the client
// opens, or 0 when none could be proven — the caller then leaves the choice to
// the library, whose own retry loop still applies.
func takeListenPort(cfg *torrent.ClientConfig, bind listenBinder) int {
	networks := listenNetworksFor(cfg)
	if len(networks) == 0 {
		return 0
	}
	chooser := chooseListenNetwork(networks)
	for attempt := 0; attempt < listenPortProbes; attempt++ {
		if port, ok := proveListenPort(cfg, networks, chooser, bind); ok {
			return port
		}
	}
	return 0
}

// chooseListenNetwork names the network that picks the candidate port: the one
// whose protocol is reserved first. Windows reserves ranges per protocol and
// the library binds TCP before UDP, so UDP is the socket that fails — drawing
// the port with UDP is what makes the draw itself respect that reservation.
// Without a UDP network the first network draws, exactly as the library would.
func chooseListenNetwork(networks []string) string {
	for _, network := range networks {
		if strings.HasPrefix(network, "udp") {
			return network
		}
	}
	return networks[0]
}

// proveListenPort binds one candidate for every network, then gives them all
// back. The candidate comes from a port-0 bind of the choosing network and is
// held open until every other bind succeeded, so no second prober can take it.
func proveListenPort(cfg *torrent.ClientConfig, networks []string, chooser string, bind listenBinder) (int, bool) {
	var held []listenSocket
	defer func() {
		for i := len(held) - 1; i >= 0; i-- {
			held[i].Close()
		}
	}()
	chosen, err := bind(chooser, listenAddress(cfg, chooser, "0"))
	if err != nil {
		return 0, false
	}
	held = append(held, chosen)
	port := listenPortOf(chosen)
	if port == 0 {
		return 0, false
	}
	for _, network := range networks {
		if network == chooser {
			// Its socket is the candidate itself: already bound and held.
			continue
		}
		socket, err := bind(network, listenAddress(cfg, network, strconv.Itoa(port)))
		if err != nil {
			return 0, false
		}
		held = append(held, socket)
	}
	return port, true
}

// listenAddress pairs the operator's listen host for one network with the port
// being proven. An empty host is the wildcard the library itself binds.
func listenAddress(cfg *torrent.ClientConfig, network, port string) string {
	host := ""
	if cfg.ListenHost != nil {
		host = cfg.ListenHost(network)
	}
	return net.JoinHostPort(host, port)
}

func listenPortOf(socket listenSocket) int {
	if addr, ok := socket.Addr().(*net.TCPAddr); ok {
		return addr.Port
	}
	if udp, ok := socket.Addr().(*net.UDPAddr); ok {
		return udp.Port
	}
	return 0
}

// bindConflict reports a start failure the probe can repair: the port was
// refused (a reserved range, the Windows symptom) or taken between the probe
// and the bind. Every other start failure is the caller's to see. The platform
// half exists because Windows reports Winsock codes that Go's invented
// syscall.EADDRINUSE/EACCES never match.
func bindConflict(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) || os.IsPermission(err) {
		return true
	}
	return bindConflictPlatform(err)
}

// startClient opens the peer's sockets. A dynamic port is proven for every
// protocol first: the library draws one port for TCP and UDP alike, and on
// Windows a port the OS gave TCP can be forbidden to UDP for the whole length
// of its retry loop. An operator-pinned port is honoured as given — it is a
// statement about the deployment, not a draw to second-guess — and a host
// where no port could be proven still falls back to the library's own choice
// and retries.
func startClient(clientCfg *torrent.ClientConfig) (*torrent.Client, error) {
	// An operator-pinned port is a statement about the deployment — often that
	// it must be this port or nothing — so it is bound as given, once, and a
	// conflict is the caller's to see.
	if clientCfg.ListenPort != 0 {
		return torrent.NewClient(clientCfg)
	}
	var err error
	for attempt := 0; attempt < startClientAttempts; attempt++ {
		clientCfg.ListenPort = 0
		if port := takeListenPort(clientCfg, bindListenSocket); port != 0 {
			clientCfg.ListenPort = port
		}
		var client *torrent.Client
		client, err = torrent.NewClient(clientCfg)
		if err == nil {
			return client, nil
		}
		if !bindConflict(err) {
			return nil, err
		}
	}
	return nil, err
}
