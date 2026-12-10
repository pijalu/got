// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// This file answers one question: what address should a publication advertise, so
// that another machine can dial it? The socket knows which port it got; it does not
// know which of its host's addresses the rest of the network can reach, and with a
// wildcard bind it does not even know which host it is. Announcing the listen
// address verbatim is therefore wrong — `0.0.0.0:6881` names no machine, and
// `192.168.x.x` for a socket bound to loopback is connection-refused at first dial.

// publicProbeTimeout bounds the outbound-address probe. It opens a UDP socket and
// closes it; no packet is sent, so nothing on the network is contacted.
const publicProbeTimeout = 2 * time.Second

// announceAddrs returns the addresses other machines should be told, best first.
// The order is the publication order, and publications announce the public
// address: a node seeds to the Internet on the edge its router forwards to, and
// only an operator who knowingly bound a specific host overrides that.
//
//  1. the host the caller explicitly bound — the knowing override (a LAN seed,
//     a loopback profile), announced verbatim;
//  2. the specific hosts the sockets actually bound, announced as bound — the
//     bound truth outranks any guess, because a loopback-bound peer advertising
//     a LAN address is refused at first dial;
//  3. a wildcard bind: the public edge a NATMapper proved it forwards to,
//     then the primary outbound (LAN) address, which reaches same-link peers.
//
// The result can be empty, which means "this node is not reachable from another
// machine" — the honest answer on a host with no route out.
func (p *Peer) announceAddrs(explicitHost string, prove func(int) (string, int, bool)) []string {
	port, err := p.Port()
	if err != nil {
		return nil
	}
	// Rungs 0 and 1: a knowing override (operator pin, explicit bind) is
	// announced verbatim and nothing else is guessed.
	if pinned := p.pinnedAddrs(explicitHost, port, prove); len(pinned) > 0 {
		return p.appendProxyAddr(pinned)
	}
	set := newAddrSet()
	wildcard := p.collectBoundAddrs(set, port)
	if len(set.out) > 0 || !wildcard {
		return p.appendProxyAddr(set.out)
	}
	p.collectEdgeAddrs(set, port, prove)
	return set.out
}

// pinnedAddrs renders rungs 0 and 1 of the ladder: the operator-pinned
// announce address (carrying the advertised, possibly router-mapped port),
// then the host the caller explicitly bound. An empty result means neither
// override applies and the ladder continues below.
func (p *Peer) pinnedAddrs(explicitHost string, port int, prove func(int) (string, int, bool)) []string {
	if host := dialableHost(p.advertiseOverride); host != "" {
		return []string{net.JoinHostPort(host, fmt.Sprint(p.advertisedPortOf(prove)))}
	}
	if host := dialableHost(explicitHost); host != "" {
		return []string{net.JoinHostPort(host, fmt.Sprint(port))}
	}
	return nil
}

// collectBoundAddrs adds rung 2 — the specific hosts the sockets actually
// bound, announced as bound — and reports whether any socket was bound to a
// wildcard, which defers the rest of the publication to the edge ladder.
func (p *Peer) collectBoundAddrs(set *addrSet, port int) bool {
	wildcard := false
	for _, bound := range p.addrs {
		host, _, err := net.SplitHostPort(bound)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); ip == nil || !ip.IsUnspecified() {
			set.add(host, port)
		} else {
			wildcard = true
		}
	}
	return wildcard
}

// collectEdgeAddrs adds rung 3 for a wildcard bind. Router-proven and directly
// bound public addresses come first; private addresses remain secondary hints
// for peers on the same network, never substitutes for public reachability.
func (p *Peer) collectEdgeAddrs(set *addrSet, port int, prove func(int) (string, int, bool)) {
	mappedHost, mappedPort := "", 0
	if prove != nil {
		if edgeIP, extPort, ok := prove(port); ok {
			mappedHost, mappedPort = edgeIP, extPort
			if publicRoutableHost(edgeIP) {
				set.add(edgeIP, extPort)
			}
		}
	}
	var outbound []string
	if p.outboundAddrs != nil {
		outbound = p.outboundAddrs()
	}
	for _, host := range outbound {
		if publicRoutableHost(host) {
			set.add(host, port)
		}
	}
	set.add(mappedHost, mappedPort)
	p.addProxyAddr(set)
	for _, host := range outbound {
		if dialableOutboundHost(host) && !publicRoutableHost(host) {
			set.add(host, port)
		}
	}
}

// addrSet collects announce addresses in publication order without
// duplicates.
type addrSet struct {
	out  []string
	seen map[string]struct{}
}

func newAddrSet() *addrSet {
	return &addrSet{seen: make(map[string]struct{})}
}

func (s *addrSet) add(host string, port int) {
	if host == "" {
		return
	}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	if _, dup := s.seen[addr]; dup {
		return
	}
	s.seen[addr] = struct{}{}
	s.out = append(s.out, addr)
}

// dialableHost returns the host part of a listen address when it names a single
// machine, and "" for a wildcard bind, which names none.
func dialableHost(host string) string {
	host = strings.TrimSpace(host)
	// A bracketed IPv6 literal names the same host as the bare form.
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if host == "" {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsUnspecified() {
			return ""
		}
		return ip.String()
	}
	return host
}

// primaryOutboundAddrs reports the IPv4 and IPv6 interface addresses selected
// by the kernel's routes. Connecting a UDP socket selects an address without
// sending a packet, so these probes make no external service request.
func primaryOutboundAddrs() []string {
	var out []string
	for _, probe := range []struct{ network, target string }{
		{"udp4", "203.0.113.1:9"},
		{"udp6", "[2001:db8::1]:9"},
	} {
		if addr := probeOutboundAddr(probe.network, probe.target); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}

func probeOutboundAddr(network, target string) string {
	conn, err := net.DialTimeout(network, target, publicProbeTimeout)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	udp, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || !dialableOutboundHost(udp.IP.String()) {
		return ""
	}
	return udp.IP.String()
}

func dialableOutboundHost(host string) bool {
	ip := outboundIP(host)
	return ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast()
}

// PublicRoutableAddr reports whether a host:port address contains a publicly
// routable IP literal. DNS names are valid peer hints but not public evidence.
func PublicRoutableAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && publicRoutableHost(host)
}

func publicRoutableHost(host string) bool {
	ip := outboundIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || !dialableOutboundHost(host) {
		return false
	}
	// Go intentionally does not classify shared carrier-grade NAT space as
	// private; it is not a public Internet edge either.
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 {
		return false
	}
	return true
}

func outboundIP(host string) net.IP {
	host = dialableHost(host)
	if zone := strings.LastIndex(host, "%"); zone >= 0 {
		host = host[:zone]
	}
	return net.ParseIP(host)
}
