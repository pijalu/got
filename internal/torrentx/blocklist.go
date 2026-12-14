// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"

	"github.com/anacrolix/torrent/iplist"
)

// LoadBlocklist reads a blocklist file into an iplist.Ranger for
// PeerConfig.IPBlocklist. A file with no ranges is refused: it would filter
// nothing while looking like it does.
//
// One line, one entry, in any of the three forms an operator already has:
//
//	192.0.2.10                      a single address
//	198.51.100.0/24                 a CIDR range
//	label:203.0.113.1-203.0.113.9   PeerGuardian P2P ("plaintext") range
//
// Blank lines and `#` comments are ignored, and a trailing `#` comment is
// stripped. Anything else is refused with its line number: a blocklist that
// silently drops a line the operator believed was in force is worse than one
// that refuses to load.
func LoadBlocklist(path string) (iplist.Ranger, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read blocklist: %w", err)
	}
	ranges, err := parseBlocklist(raw)
	if err != nil {
		return nil, fmt.Errorf("blocklist %s: %w", path, err)
	}
	// iplist.IPList.Lookup binary-searches, so the ranges must be ordered by
	// their first address.
	slices.SortFunc(ranges, func(a, b iplist.Range) int { return bytes.Compare(a.First, b.First) })
	return iplist.New(ranges), nil
}

// BadPeerIPs reports the IP addresses the client banned for serving bytes that
// failed a piece hash, sorted so a status is stable. This is the library's own
// smart-ban state: a peer is banned when it is the only one that supplied a
// piece that failed its hash, or when its blocks differ from a piece that later
// hashed correctly; a peer with no IP is dropped instead of banned. A ban is a
// refusal by address — never dialled again and dropped from every torrent —
// client-wide, and in memory only, so a restart forgets it. It is distinct from
// PeerConfig.IPBlocklist, which is an operator policy rather than a library
// verdict.
//
// Addresses are normalised: the library keys bans on the address form the
// connection reported, so an IPv4 peer can appear as its v4-mapped IPv6 form
// (`::ffff:127.0.0.1`). Unmapping keeps a status showing the address the
// operator recognises.
func (p *Peer) BadPeerIPs() []string {
	raw := p.client.BadPeerIPs()
	banned := make([]string, 0, len(raw))
	for _, text := range raw {
		if addr, err := netip.ParseAddr(text); err == nil {
			text = addr.Unmap().String()
		}
		banned = append(banned, text)
	}
	slices.Sort(banned)
	return banned
}

// parseBlocklist turns blocklist text into ranges, one entry per line.
func parseBlocklist(raw []byte) ([]iplist.Range, error) {
	var ranges []iplist.Range
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	// PeerGuardian files can carry long descriptions; the default 64 KiB token
	// limit is generous for an address list and this bound keeps one pathological
	// line from aborting the scan with a bare error.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if comment := strings.IndexByte(text, '#'); comment >= 0 {
			text = strings.TrimSpace(text[:comment])
		}
		if text == "" {
			continue
		}
		r, err := parseBlocklistLine(text)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		ranges = append(ranges, r)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read blocklist text: %w", err)
	}
	if len(ranges) == 0 {
		return nil, fmt.Errorf("no ranges: an empty blocklist filters nothing")
	}
	return ranges, nil
}

// parseBlocklistLine parses one entry: a bare address (which blocks exactly
// that address), a CIDR range, or a PeerGuardian range line.
func parseBlocklistLine(text string) (iplist.Range, error) {
	if ip := net.ParseIP(text); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		return iplist.Range{First: ip, Last: ip, Description: text}, nil
	}
	if strings.Contains(text, "/") {
		_, network, err := net.ParseCIDR(text)
		if err != nil {
			return iplist.Range{}, fmt.Errorf("%q is not a CIDR range: %w", text, err)
		}
		first := network.IP
		if v4 := first.To4(); v4 != nil {
			first = v4
		}
		return iplist.Range{First: first, Last: iplist.IPNetLast(network)}, nil
	}
	// PeerGuardian text lines carry a description and an inclusive range,
	// name:first-last. The description is free text, so the range is what has to
	// parse, and a failure names the whole line.
	r, ok, err := iplist.ParseBlocklistP2PLine([]byte(text))
	if err != nil {
		return iplist.Range{}, fmt.Errorf("%q is not an IP address, CIDR range, or label:first-last range: %w", text, err)
	}
	if !ok {
		return iplist.Range{}, fmt.Errorf("%q names no address", text)
	}
	return r, nil
}
