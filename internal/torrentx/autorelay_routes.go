// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/logx"
)

type routeClaims struct {
	want      map[[20]byte]struct{}
	owner     map[[20]byte]string
	ambiguous map[[20]byte]bool
}

func (rc routeClaims) add(primary string, hashes [][20]byte) int {
	conflicts := 0
	for _, h := range hashes {
		if rc.ambiguous[h] {
			continue
		}
		if prev, ok := rc.owner[h]; ok && prev != primary {
			rc.ambiguous[h] = true
			delete(rc.want, h)
			conflicts++
			continue
		}
		rc.owner[h] = primary
		rc.want[h] = struct{}{}
	}
	return conflicts
}

// desiredRoutes computes wire route hashes of currently held identities,
// deduplicated by primary identity. Wire hashes claimed by more than one
// distinct held identity are excluded (never diverted between repositories).
func (c *autoRelayController) desiredRoutes() map[[20]byte]struct{} {
	identities := heldAutoIdentities(c.peer)
	rc := routeClaims{
		want:      make(map[[20]byte]struct{}),
		owner:     make(map[[20]byte]string),
		ambiguous: make(map[[20]byte]bool),
	}
	ambiguousCount := 0
	for _, identity := range identities {
		hashes, err := relayRouteGroup(identity)
		if err != nil {
			continue
		}
		conflicts := rc.add(identity.Primary(), hashes)
		ambiguousCount += conflicts
	}
	if ambiguousCount > 0 {
		logx.Debugf("auto-relay excluding %d ambiguous route claim(s) shared by distinct held identities", ambiguousCount)
	}
	return rc.want
}

func heldAutoIdentities(p *Peer) []Identity {
	keys := p.heldHashKeys()
	seen := make(map[string]bool, len(keys))
	out := make([]Identity, 0, len(keys))
	for _, hash := range keys {
		t := p.torrentFor(hash)
		if t == nil {
			continue
		}
		info, err := infoFromTorrent(t)
		if err != nil {
			continue
		}
		identity, err := IdentityFromInfo(info)
		if err != nil {
			continue
		}
		primary := identity.Primary()
		if seen[primary] {
			continue
		}
		seen[primary] = true
		out = append(out, identity)
	}
	return out
}

// attachAutoRelay is the single guarded helper that registers one
// autoRelayListener on p.client (never closing it while client lives), stores
// the controller on p, and starts its goroutine. Idempotent for existing auto.
func (p *Peer) attachAutoRelay(c *autoRelayController) (*autoRelayController, error) {
	p.autoMu.Lock()
	defer p.autoMu.Unlock()
	if p.autoClosed {
		return nil, fmt.Errorf("attach auto-relay on closed torrent peer: %w", net.ErrClosed)
	}
	if p.auto != nil {
		return p.auto, nil
	}
	l := newAutoRelayListener()
	p.client.AddListener(l)
	c.peer = p
	c.listener = l
	p.autoListener = l
	p.auto = c
	c.start()
	return c, nil
}

func (p *Peer) autoController() *autoRelayController {
	p.autoMu.Lock()
	defer p.autoMu.Unlock()
	return p.auto
}

// notifyAutoRelay wakes the auto controller without ever blocking on relay
// network work. No-op when auto-relay is disabled or already closed.
func (p *Peer) notifyAutoRelay() {
	if c := p.autoController(); c != nil {
		c.notify()
	}
}

// AttachRelayAuto enables (or updates bootstrap for) opt-in auto-relay on an
// existing Seeder whose peer was opened without auto-relay (local daemon
// handoff fallback). Idempotent and safe against concurrent Peer.Close.
func (s *Seeder) AttachRelayAuto(bootstrap []string) error {
	p := s.peer
	if p.relayEndpoint != "" || p.relayKey != nil {
		return errors.New("relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin")
	}
	if strings.TrimSpace(p.advertiseOverride) != "" {
		return errors.New("relay-auto cannot be combined with --advertise")
	}
	c, err := p.attachAutoRelay(newAutoRelayController(p, bootstrap, p.ipBlocklist))
	if err != nil {
		return err
	}
	c.setBootstrap(bootstrap)
	s.announcedAt = nil
	return nil
}

// hasPublicDirectAddr reports whether pure direct announce addresses (which
// never include auto hints) contain a public-routable edge.
func (p *Peer) hasPublicDirectAddr() bool {
	direct := p.announceAddrs(p.listenHost, p.natProver(true))
	for _, addr := range direct {
		if PublicRoutableAddr(addr) {
			return true
		}
	}
	return false
}

// autoRelayAddr returns the active auto session's endpoint for unscoped hints
// only while connected, holding no route conflict, with a ready route.
func (p *Peer) autoRelayAddr() (string, int) {
	c := p.autoController()
	if c == nil {
		return "", 0
	}
	snap := c.snap.Load()
	if snap == nil || snap.pub == nil || !snap.pub.Connected() || snap.pub.ReadyRoutes() == 0 || snap.pub.RouteConflicts() > 0 {
		return "", 0
	}
	return splitRelayHostPort(snap.endpoint)
}

// autoRelayAddrFor returns the active auto session's endpoint for hash only
// while hash has a live ACKed route on a connected auto session.
func (p *Peer) autoRelayAddrFor(hash [20]byte) (string, int) {
	c := p.autoController()
	if c == nil {
		return "", 0
	}
	snap := c.snap.Load()
	if snap == nil || snap.pub == nil || !snap.pub.RouteReady(hash) {
		return "", 0
	}
	return splitRelayHostPort(snap.endpoint)
}

// knownAutoEndpoints returns normalized host:port strings of the current
// active selected auto endpoint (even if unready) and the last advertised auto
// address so stale endpoints can always be stripped.
func (c *autoRelayController) knownAutoEndpoints() []string {
	out := make([]string, 0, 2)
	if snap := c.snap.Load(); snap != nil {
		out = appendEndpointOnce(out, snap.endpoint)
	}
	if ptr := c.advertisedAutoAddr.Load(); ptr != nil {
		out = appendEndpointOnce(out, *ptr)
	}
	return out
}

func appendEndpointOnce(out []string, endpoint string) []string {
	host, port := splitRelayHostPort(endpoint)
	if host == "" || port <= 0 {
		return out
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	for _, existing := range out {
		if existing == addr {
			return out
		}
	}
	return append(out, addr)
}

func (p *Peer) knownAutoEndpointSet() map[string]struct{} {
	c := p.autoController()
	if c == nil {
		return nil
	}
	endpoints := c.knownAutoEndpoints()
	if len(endpoints) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(endpoints))
	for _, ep := range endpoints {
		set[ep] = struct{}{}
	}
	return set
}

func (p *Peer) withoutAutoRelayAddr(addrs []string) []string {
	strip := p.knownAutoEndpointSet()
	if len(strip) == 0 {
		return addrs
	}
	return stripEndpointSet(addrs, strip)
}

func stripEndpointSet(addrs []string, strip map[string]struct{}) []string {
	out := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		if _, drop := strip[addr]; !drop {
			out = append(out, addr)
		}
	}
	return out
}

func (p *Peer) appendAutoRelayAddr(addrs []string) []string {
	host, port := p.autoRelayAddr()
	if host == "" || port <= 0 {
		return addrs
	}
	out := appendRelayEndpoint(addrs, host, port)
	if c := p.autoController(); c != nil {
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		c.advertisedAutoAddr.Store(&addr)
	}
	return out
}

func autoRelayState(c *autoRelayController) (endpoint string, connected bool, registered int) {
	snap := c.snap.Load()
	if snap == nil || snap.pub == nil {
		return "", false, 0
	}
	return snap.endpoint, snap.pub.Connected(), snap.pub.Registered()
}

func autoRelayConflicts(c *autoRelayController) int {
	snap := c.snap.Load()
	if snap == nil || snap.pub == nil {
		return 0
	}
	return snap.pub.RouteConflicts()
}
