// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package relaydir advertises and discovers public got-relay endpoints on one
// well-known BitTorrent DHT (BEP-5) infohash.
//
// Directory entries are untrusted availability hints only, never a trust anchor
// and never repository swarm peers. An honest DHT node binds an announced peer
// IP to the UDP source address, but a hostile node can fabricate get_peers
// replies. Callers must therefore pass every Lookup result through
// FilterPublicCandidates (with any operator IP blocklist callback) before
// dialling a candidate.
package relaydir

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"

	"github.com/pijalu/got/internal/logx"
)

// DirectorySalt is the domain string whose SHA-1 identifies the relay directory.
const DirectorySalt = "got-relay-directory/v1"

// DirectoryInfoHash is the dedicated BEP-5 infohash of the public relay directory.
var DirectoryInfoHash [20]byte = sha1.Sum([]byte(DirectorySalt))

// InfoHashHex returns the lowercase hex encoding of DirectoryInfoHash.
func InfoHashHex() string {
	return hex.EncodeToString(DirectoryInfoHash[:])
}

const (
	// DefaultAnnounceInterval is the period between relay directory announce rounds.
	DefaultAnnounceInterval = 20 * time.Minute
	// DefaultRoundTimeout bounds one announce round.
	DefaultRoundTimeout = 2 * time.Minute
	// DefaultLookupTimeout bounds one overall directory lookup.
	DefaultLookupTimeout = 15 * time.Second
	// DefaultLookupQuiet stops a lookup after peers have arrived and then stay quiet.
	DefaultLookupQuiet = 750 * time.Millisecond
)

// resolveBootstrap validates every explicit bootstrap entry and resolves it
// once into DHT addresses. No socket is opened by resolution or validation.
func resolveBootstrap(bootstrap []string) ([]dht.Addr, error) {
	addrs := make([]dht.Addr, 0, len(bootstrap))
	for _, entry := range bootstrap {
		udpAddr, err := resolveBootstrapEntry(entry)
		if err != nil {
			return nil, err
		}
		addrs = append(addrs, dht.NewAddr(udpAddr))
	}
	return addrs, nil
}

func resolveBootstrapEntry(entry string) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(entry)
	if err != nil {
		return nil, fmt.Errorf("invalid Bootstrap entry %q: want host:port: %w", entry, err)
	}
	if host == "" {
		return nil, fmt.Errorf("invalid Bootstrap entry %q: host must not be empty", entry)
	}
	if !isDecimalPort(portStr) {
		return nil, fmt.Errorf("invalid Bootstrap entry %q: port must be decimal 1..65535", entry)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid Bootstrap entry %q: port %q out of range 1..65535", entry, portStr)
	}
	udpAddr, err := net.ResolveUDPAddr("udp", entry)
	if err != nil {
		return nil, fmt.Errorf("invalid Bootstrap entry %q: resolve failed: %w", entry, err)
	}
	return udpAddr, nil
}

func isDecimalPort(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// newStartingNodesGetter builds a StartingNodes getter that resolves explicit
// bootstrap addresses once, before any UDP socket is opened. An explicit
// non-empty bootstrap list disables public-router fallback even when
// globalBootstrap is true.
func newStartingNodesGetter(bootstrap []string, globalBootstrap bool) (dht.StartingNodesGetter, error) {
	addrs, err := resolveBootstrap(bootstrap)
	if err != nil {
		return nil, err
	}
	global := globalBootstrap
	if len(bootstrap) > 0 {
		global = false
	}
	return func() ([]dht.Addr, error) {
		if global {
			return dht.GlobalBootstrapAddrs("udp")
		}
		return addrs, nil
	}, nil
}

// resolveListenAddr resolves ListenAddr (empty means ":0") without opening a socket.
func resolveListenAddr(listenAddr string) (*net.UDPAddr, error) {
	addr := listenAddr
	if addr == "" {
		addr = ":0"
	}
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("invalid ListenAddr %q: %w", listenAddr, err)
	}
	return udpAddr, nil
}

// newServerConfig builds the shared ServerConfig policy: explicit socket
// ownership, IPv4+IPv6 peer replies via DefaultWant, and quiet library logging.
func newServerConfig(conn net.PacketConn, starting dht.StartingNodesGetter, passive bool) *dht.ServerConfig {
	return &dht.ServerConfig{
		Conn:          conn,
		StartingNodes: starting,
		Passive:       passive,
		DefaultWant:   []krpc.Want{krpc.WantNodes, krpc.WantNodes6},
		Logger:        logx.Logger(),
	}
}
