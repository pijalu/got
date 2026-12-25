// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
)

var errLookupClientClosed = errors.New("relay directory lookup client is closed")

// LookupConfig configures a passive LookupClient for the relay directory.
type LookupConfig struct {
	ListenAddr      string
	Bootstrap       []string
	GlobalBootstrap bool
	Timeout         time.Duration
}

// LookupClient looks up announced relay endpoints on DirectoryInfoHash using
// read-only (BEP 43 ro:1) queries. The UDP socket and DHT server open lazily on
// the first Lookup. Lookup returns raw, unfiltered candidates: callers must
// pass them through FilterPublicCandidates before dialling.
type LookupClient struct {
	listenAddr string
	udpAddr    *net.UDPAddr
	starting   dht.StartingNodesGetter
	timeout    time.Duration

	mu     sync.Mutex
	closed bool
	conn   net.PacketConn
	srv    *dht.Server
}

// NewLookupClient validates cfg without opening a socket. Close before any
// Lookup is a no-op returning nil.
func NewLookupClient(cfg LookupConfig) (*LookupClient, error) {
	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("invalid Timeout %s: must not be negative", cfg.Timeout)
	}
	starting, err := newStartingNodesGetter(cfg.Bootstrap, cfg.GlobalBootstrap)
	if err != nil {
		return nil, err
	}
	udpAddr, err := resolveListenAddr(cfg.ListenAddr)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = DefaultLookupTimeout
	}
	listenAddr := cfg.ListenAddr
	if listenAddr == "" {
		listenAddr = ":0"
	}
	return &LookupClient{
		listenAddr: listenAddr,
		udpAddr:    udpAddr,
		starting:   starting,
		timeout:    timeout,
	}, nil
}

// Lookup performs a pure get_peers traversal and returns the deduplicated,
// sorted, raw peer endpoints announced on DirectoryInfoHash. It stops on
// traversal completion, the overall Timeout deadline, DefaultLookupQuiet after
// a non-empty PeersValues, or ctx cancellation. When ctx.Err() is non-nil it
// returns nil, ctx.Err(); otherwise it returns the collected peers and nil.
func (c *LookupClient) Lookup(ctx context.Context) ([]string, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errLookupClientClosed
	}
	srv, err := c.openLocked()
	c.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	ann, err := srv.AnnounceTraversal(DirectoryInfoHash)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("start relay directory lookup: %w", err)
	}
	defer ann.Close()

	seen := collectLookupPeers(ctx, ann, c.timeout)
	// Drain until ann.Peers closes after stopping so in-flight getPeers sends
	// never block on the unbuffered channel, and ann.Close runs via defer above.
	ann.Close()
	for range ann.Peers {
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out := make([]string, 0, len(seen))
	for endpoint := range seen {
		out = append(out, endpoint)
	}
	sort.Strings(out)
	return out, nil
}

func (c *LookupClient) openLocked() (*dht.Server, error) {
	if c.srv != nil {
		return c.srv, nil
	}
	conn, err := net.ListenUDP("udp", c.udpAddr)
	if err != nil {
		return nil, fmt.Errorf("cannot listen on ListenAddr %q: %w", c.listenAddr, err)
	}
	srv, err := dht.NewServer(newServerConfig(conn, c.starting, true))
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("start lookup dht server: %w", err)
	}
	c.conn = conn
	c.srv = srv
	return srv, nil
}

// Close releases the lazily opened server and socket. It is idempotent and safe
// before any Lookup (opens nothing, returns nil). Concurrent with Lookup, it
// cannot leak a socket because openLocked and Close serialize on mu.
func (c *LookupClient) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	srv, conn := c.srv, c.conn
	c.srv, c.conn = nil, nil
	c.mu.Unlock()

	if srv != nil {
		srv.Close()
	}
	if conn != nil {
		_ = conn.Close()
	}
	return nil
}

func collectLookupPeers(ctx context.Context, ann *dht.Announce, timeout time.Duration) map[string]struct{} {
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	seen := make(map[string]struct{})
	quiet := &lookupQuiet{}
	defer quiet.stop()

	for {
		select {
		case pv, ok := <-ann.Peers:
			if !ok {
				return seen
			}
			addLookupPeers(seen, pv.Peers)
			if len(pv.Peers) > 0 {
				quiet.reset(DefaultLookupQuiet)
			}
		case <-quiet.done():
			return seen
		case <-lookupCtx.Done():
			return seen
		}
	}
}

type lookupQuiet struct {
	timer *time.Timer
}

func (q *lookupQuiet) reset(d time.Duration) {
	if q.timer == nil {
		q.timer = time.NewTimer(d)
		return
	}
	resetTimer(q.timer, d)
}

func (q *lookupQuiet) done() <-chan time.Time {
	if q.timer == nil {
		return nil
	}
	return q.timer.C
}

func (q *lookupQuiet) stop() {
	if q.timer != nil {
		q.timer.Stop()
	}
}

func addLookupPeers(seen map[string]struct{}, peers []krpc.NodeAddr) {
	for _, peer := range peers {
		if peer.IP == nil || peer.Port <= 0 {
			continue
		}
		seen[net.JoinHostPort(peer.IP.String(), strconv.Itoa(peer.Port))] = struct{}{}
	}
}
