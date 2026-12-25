// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/pijalu/got/internal/gotrelay"
)

// loadPeerRelayConfig resolves the optional outbound relay route. An endpoint
// alone dials a public relay, which authorizes nobody; adding a key file dials a
// private one. A key file without an endpoint is still a usage error: a
// credential with no service to present it to is a mistake, never a default.
func validatePeerRelayPin(cfg PeerConfig) error {
	pin := strings.TrimSpace(cfg.RelayCertPin)
	if _, err := gotrelay.ParseCertPins(pin); err != nil {
		return err
	}
	if pin != "" && strings.TrimSpace(cfg.RelayEndpoint) == "" {
		return errors.New("got-relay requires --relay when --relay-cert-pin is set")
	}
	return nil
}

func loadPeerRelayConfig(cfg PeerConfig) (string, []byte, error) {
	if err := validatePeerRelayPin(cfg); err != nil {
		return "", nil, err
	}
	endpoint := strings.TrimSpace(cfg.RelayEndpoint)
	if endpoint == "" {
		if cfg.RelayKeyFile != "" {
			return "", nil, errors.New("got-relay requires --relay when --relay-key-file is set")
		}
		return "", nil, nil
	}
	if strings.TrimSpace(cfg.Advertise) != "" {
		return "", nil, errors.New("got-relay cannot be combined with --advertise/GOT_ADVERTISE; use the relay endpoint as the public hint")
	}
	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil || dialableHost(host) == "" {
		return "", nil, fmt.Errorf("invalid got-relay endpoint %q: use a dialable host:port", endpoint)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", nil, fmt.Errorf("invalid got-relay endpoint port %q", portText)
	}
	if cfg.RelayKeyFile == "" {
		return net.JoinHostPort(host, portText), nil, nil
	}
	key, err := gotrelay.LoadKeyFile(cfg.RelayKeyFile)
	if err != nil {
		return "", nil, err
	}
	return net.JoinHostPort(host, portText), key, nil
}

func (p *Peer) registerRelay(ctx context.Context, identity Identity) error {
	if p.relayEndpoint == "" {
		return nil
	}
	hashes, err := relayRouteGroup(identity)
	if err != nil {
		return err
	}
	p.relayMu.Lock()
	defer p.relayMu.Unlock()
	if err := p.checkRelayRoutesLocked(identity, hashes); err != nil {
		return err
	}
	publisher := p.relay
	initial := publisher == nil
	if initial {
		publisher, err = gotrelay.DialPublisher(ctx, p.relayEndpoint, p.relayKey, gotrelay.PublisherOptions{CertPin: p.relayCertPin})
		if err != nil {
			return fmt.Errorf("connect got-relay publisher: %w", err)
		}
	}
	if err := publisher.RegisterRoutes(ctx, hashes); err != nil {
		if !gotrelay.IsRouteConflict(err) {
			if initial {
				_ = publisher.Close()
			}
			return fmt.Errorf("register got-relay routes for %s: %w", identity.Primary(), err)
		}
		// Exclusive route conflict is non-fatal to local seeding and fetching:
		// the session and any healthy routes stay up, conflicted hashes retry in
		// the background, and status reports RelayRouteConflicts while relayAddr
		// withholds the relay hint so consumers never reach another holder.
	}
	if initial {
		p.relay = publisher
		p.client.AddListener(publisher)
	}
	for _, hash := range hashes {
		p.relayRoutes[hash] = identity
	}
	p.liveRelay.Store(publisher)
	return nil
}

func relayRouteGroup(identity Identity) ([][20]byte, error) {
	routes, err := identity.WireRoutes()
	if err != nil {
		return nil, err
	}
	hashes := make([][20]byte, 0, len(routes))
	for _, route := range routes {
		hashes = append(hashes, [20]byte(route))
	}
	return hashes, nil
}

func (p *Peer) checkRelayRoutesLocked(identity Identity, hashes [][20]byte) error {
	for _, hash := range hashes {
		owner, exists := p.relayRoutes[hash]
		if exists && !owner.RefersTo(identity) {
			return fmt.Errorf("ambiguous got-relay route %x for %s", hash, identity.Primary())
		}
	}
	return nil
}

func (p *Peer) dropRelay(identity Identity) {
	if p.relayEndpoint == "" {
		return
	}
	hashes, err := relayRouteGroup(identity)
	if err != nil {
		return
	}
	p.relayMu.Lock()
	defer p.relayMu.Unlock()
	for _, hash := range hashes {
		delete(p.relayRoutes, hash)
		if p.relay != nil {
			p.relay.Drop(hash)
		}
	}
}

func (p *Peer) closeRelay() {
	p.liveRelay.Store(nil)
	p.relayMu.Lock()
	defer p.relayMu.Unlock()
	if p.relay != nil {
		_ = p.relay.Close()
		p.relay = nil
	}
	clear(p.relayKey)
	clear(p.relayRoutes)
}

// relayAddr is the session-wide unscoped relay hint (pointer files, status
// views). It is non-blocking and present only while the session is live, no
// route conflict is active, and at least one route is held ready. Per-infohash
// hints use relayAddrFor.
func (p *Peer) relayAddr() (string, int) {
	publisher := p.liveRelay.Load()
	if publisher == nil || !publisher.Connected() || publisher.ReadyRoutes() == 0 || publisher.RouteConflicts() > 0 {
		return "", 0
	}
	return splitRelayHostPort(p.relayEndpoint)
}

func splitRelayHostPort(endpoint string) (string, int) {
	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil {
		return "", 0
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return "", 0
	}
	return host, port
}

// relayAddrFor names the relay endpoint for one wire route only while this
// publisher holds a live ACKed idle route for that route on a connected session.
func (p *Peer) relayAddrFor(hash [20]byte) (string, int) {
	publisher := p.liveRelay.Load()
	if publisher == nil || !publisher.Connected() || !publisher.RouteReady(hash) {
		return "", 0
	}
	return splitRelayHostPort(p.relayEndpoint)
}

func (p *Peer) withoutRelayAddr(addrs []string) []string {
	host, port := splitRelayHostPort(p.relayEndpoint)
	strip := p.knownAutoEndpointSet()
	if host != "" && port > 0 {
		if strip == nil {
			strip = make(map[string]struct{}, 1)
		}
		strip[net.JoinHostPort(host, strconv.Itoa(port))] = struct{}{}
	}
	if len(strip) == 0 {
		return append([]string{}, addrs...)
	}
	return stripEndpointSet(addrs, strip)
}

func appendRelayEndpoint(addrs []string, host string, port int) []string {
	if host == "" || port <= 0 {
		return addrs
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	for _, existing := range addrs {
		if existing == addr {
			return addrs
		}
	}
	return append(addrs, addr)
}

// RelayState is the non-blocking publisher relay view for status responses.
func (p *Peer) RelayState() (endpoint string, connected bool, registered int) {
	if c := p.autoController(); c != nil {
		return autoRelayState(c)
	}
	publisher := p.liveRelay.Load()
	if publisher == nil {
		return p.relayEndpoint, false, 0
	}
	return p.relayEndpoint, publisher.Connected(), publisher.Registered()
}

// RelayRouteConflicts is the non-blocking count of held hash routes the relay
// currently refuses with route conflict because another publisher session
// holds the infohash. Initial Register failures also carry this in their error.
func (p *Peer) RelayRouteConflicts() int {
	if c := p.autoController(); c != nil {
		return autoRelayConflicts(c)
	}
	publisher := p.liveRelay.Load()
	if publisher == nil {
		return 0
	}
	return publisher.RouteConflicts()
}

func (p *Peer) appendRelayAddr(addrs []string) []string {
	host, port := p.relayAddr()
	if host == "" {
		return addrs
	}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	for _, existing := range addrs {
		if existing == addr {
			return addrs
		}
	}
	return append(addrs, addr)
}

// AttachRelay adds an outbound relay listener to a foreground seeder that was
// started without relay routes (the local daemon handoff path) after daemon
// handoff failed, so foreground fallback still serves over the relay. It is
// idempotent for the same endpoint.
func (s *Seeder) AttachRelay(ctx context.Context, endpoint, keyFile string, certPin ...string) error {
	pin := ""
	if len(certPin) > 0 {
		pin = certPin[0]
	}
	relayEndpoint, relayKey, err := loadPeerRelayConfig(PeerConfig{RelayEndpoint: endpoint, RelayKeyFile: keyFile, RelayCertPin: pin})
	if err != nil || relayEndpoint == "" {
		return err
	}
	if !s.setRelayTarget(relayEndpoint, relayKey, pin) {
		return nil
	}
	keys := s.peer.heldHashKeys()
	seen := make(map[string]bool, len(keys))
	for _, hash := range keys {
		if err := s.attachRelayHash(ctx, hash, seen); err != nil {
			return err
		}
	}
	return nil
}

func (s *Seeder) setRelayTarget(endpoint string, key []byte, certPin string) bool {
	p := s.peer
	p.relayMu.Lock()
	defer p.relayMu.Unlock()
	if p.relayEndpoint == endpoint && p.relayCertPin == certPin && (p.relay != nil || p.relayKey != nil) {
		return false
	}
	p.relayEndpoint = endpoint
	p.relayKey = key
	p.relayCertPin = certPin
	s.announcedAt = nil
	return true
}

func (p *Peer) heldHashKeys() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	keys := make([]string, 0, len(p.byHash))
	for hash := range p.byHash {
		keys = append(keys, hash)
	}
	return keys
}

func (s *Seeder) attachRelayHash(ctx context.Context, hash string, seen map[string]bool) error {
	t := s.peer.torrentFor(hash)
	if t == nil {
		return nil
	}
	info, err := infoFromTorrent(t)
	if err != nil {
		return err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return err
	}
	if seen[identity.Primary()] {
		return nil
	}
	seen[identity.Primary()] = true
	return s.peer.registerRelay(ctx, identity)
}

func (p *Peer) addRelayAddr(set *addrSet) {
	host, port := p.relayAddr()
	set.add(host, port)
}

// AdvertiseAddrsFor returns the peer's advertise addresses with the relay hint
// included only when infoHash's wire route is currently ready.
func (p *Peer) AdvertiseAddrsFor(infoHash string) []string {
	addrs := p.withoutRelayAddr(p.AdvertiseAddrs())
	route, err := ParseRouteInfoHash(strings.TrimSpace(infoHash))
	if err != nil {
		return addrs
	}
	host, port := p.relayAddrFor([20]byte(route))
	addrs = appendRelayEndpoint(addrs, host, port)
	ahost, aport := p.autoRelayAddrFor([20]byte(route))
	return appendRelayEndpoint(addrs, ahost, aport)
}

func (s *Seeder) refreshRelayAddrs(cached []string) []string {
	addrs := s.peer.withoutRelayAddr(cached)
	host, port := s.peer.relayAddr()
	addrs = appendRelayEndpoint(addrs, host, port)
	ahost, aport := s.peer.autoRelayAddr()
	return appendRelayEndpoint(addrs, ahost, aport)
}

// AddrsFor is Addrs with the relay hint gated on infoHash's route readiness.
func (s *Seeder) AddrsFor(infoHash string) []string {
	addrs := s.peer.withoutRelayAddr(s.Addrs())
	route, err := ParseRouteInfoHash(strings.TrimSpace(infoHash))
	if err != nil {
		return addrs
	}
	host, port := s.peer.relayAddrFor([20]byte(route))
	addrs = appendRelayEndpoint(addrs, host, port)
	ahost, aport := s.peer.autoRelayAddrFor([20]byte(route))
	return appendRelayEndpoint(addrs, ahost, aport)
}
