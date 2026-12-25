// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir

import (
	"net"
	"net/netip"
	"sort"
	"strconv"
)

// FilterPublicCandidates is the SSRF guard applied to raw directory candidates
// before any TCP dial. It keeps only canonical, deduplicated, sorted public IP
// endpoints (never DNS names, loopback, private, CGNAT, link-local, unspecified,
// or multicast addresses, nor invalid ports or blocklisted IPs). It always
// returns a non-nil slice.
func FilterPublicCandidates(addrs []string, blocked func(net.IP) bool) []string {
	seen := make(map[string]struct{}, len(addrs))
	for _, candidate := range addrs {
		if canonical, ok := publicCandidate(candidate, blocked); ok {
			seen[canonical] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for canonical := range seen {
		out = append(out, canonical)
	}
	sort.Strings(out)
	return out
}

func publicCandidate(candidate string, blocked func(net.IP) bool) (string, bool) {
	host, portStr, err := net.SplitHostPort(candidate)
	if err != nil {
		return "", false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "", false
	}
	ip = ip.Unmap()
	if !publicCandidateIP(ip) {
		return "", false
	}
	if blocked != nil && blocked(net.IP(ip.AsSlice())) {
		return "", false
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(port)), true
}

func publicCandidateIP(ip netip.Addr) bool {
	if !ip.IsValid() || !ip.IsGlobalUnicast() {
		return false
	}
	if ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	return !isCGNAT(ip)
}

func isCGNAT(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	b := ip.As4()
	return b[0] == 100 && b[1]&0xc0 == 64
}
