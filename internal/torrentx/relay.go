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
func loadPeerRelayConfig(cfg PeerConfig) (string, []byte, error) {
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
		publisher, err = gotrelay.DialPublisher(ctx, p.relayEndpoint, p.relayKey)
		if err != nil {
			return fmt.Errorf("connect got-relay publisher: %w", err)
		}
	}
	if err := publisher.RegisterRoutes(ctx, hashes); err != nil {
		if initial {
			_ = publisher.Close()
		}
		return fmt.Errorf("register got-relay routes for %s: %w", identity.Primary(), err)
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

// relayAddr is non-blocking: connection setup never runs in an advertisement
// or status view, and an unready/degraded session contributes no public hint.
func (p *Peer) relayAddr() (string, int) {
	publisher := p.liveRelay.Load()
	if publisher == nil || !publisher.Connected() {
		return "", 0
	}
	host, portText, err := net.SplitHostPort(p.relayEndpoint)
	if err != nil {
		return "", 0
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return "", 0
	}
	return host, port
}

// RelayState is the non-blocking publisher relay view for status responses.
func (p *Peer) RelayState() (endpoint string, connected bool, registered int) {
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

func (p *Peer) addRelayAddr(set *addrSet) {
	host, port := p.relayAddr()
	set.add(host, port)
}
