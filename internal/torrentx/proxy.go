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

	"github.com/pijalu/got/internal/gotproxy"
)

func loadPeerProxyConfig(cfg PeerConfig) (string, []byte, error) {
	endpoint := strings.TrimSpace(cfg.ProxyEndpoint)
	if (endpoint == "") != (cfg.ProxyKeyFile == "") {
		return "", nil, errors.New("got-proxy requires both --proxy and --proxy-key-file")
	}
	if endpoint == "" {
		return "", nil, nil
	}
	if strings.TrimSpace(cfg.Advertise) != "" {
		return "", nil, errors.New("got-proxy cannot be combined with --advertise/GOT_ADVERTISE; use the proxy endpoint as the public hint")
	}
	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil || dialableHost(host) == "" {
		return "", nil, fmt.Errorf("invalid got-proxy endpoint %q: use a dialable host:port", endpoint)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", nil, fmt.Errorf("invalid got-proxy endpoint port %q", portText)
	}
	key, err := gotproxy.LoadKeyFile(cfg.ProxyKeyFile)
	if err != nil {
		return "", nil, err
	}
	return net.JoinHostPort(host, portText), key, nil
}

func (p *Peer) registerProxy(ctx context.Context, identity Identity) error {
	if p.proxyEndpoint == "" {
		return nil
	}
	hashes, err := proxyRouteGroup(identity)
	if err != nil {
		return err
	}
	p.proxyMu.Lock()
	defer p.proxyMu.Unlock()
	if err := p.checkProxyRoutesLocked(identity, hashes); err != nil {
		return err
	}
	publisher := p.proxy
	initial := publisher == nil
	if initial {
		publisher, err = gotproxy.DialPublisher(ctx, p.proxyEndpoint, p.proxyKey)
		if err != nil {
			return fmt.Errorf("connect got-proxy publisher: %w", err)
		}
	}
	if err := publisher.RegisterRoutes(ctx, hashes); err != nil {
		if initial {
			_ = publisher.Close()
		}
		return fmt.Errorf("register got-proxy routes for %s: %w", identity.Primary(), err)
	}
	if initial {
		p.proxy = publisher
		p.client.AddListener(publisher)
	}
	for _, hash := range hashes {
		p.proxyRoutes[hash] = identity
	}
	p.liveProxy.Store(publisher)
	return nil
}

func proxyRouteGroup(identity Identity) ([][20]byte, error) {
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

func (p *Peer) checkProxyRoutesLocked(identity Identity, hashes [][20]byte) error {
	for _, hash := range hashes {
		owner, exists := p.proxyRoutes[hash]
		if exists && !owner.RefersTo(identity) {
			return fmt.Errorf("ambiguous got-proxy route %x for %s", hash, identity.Primary())
		}
	}
	return nil
}

func (p *Peer) dropProxy(identity Identity) {
	if p.proxyEndpoint == "" {
		return
	}
	hashes, err := proxyRouteGroup(identity)
	if err != nil {
		return
	}
	p.proxyMu.Lock()
	defer p.proxyMu.Unlock()
	for _, hash := range hashes {
		delete(p.proxyRoutes, hash)
		if p.proxy != nil {
			p.proxy.Drop(hash)
		}
	}
}

func (p *Peer) closeProxy() {
	p.liveProxy.Store(nil)
	p.proxyMu.Lock()
	defer p.proxyMu.Unlock()
	if p.proxy != nil {
		_ = p.proxy.Close()
		p.proxy = nil
	}
	clear(p.proxyKey)
	clear(p.proxyRoutes)
}

// proxyAddr is non-blocking: connection setup never runs in an advertisement
// or status view, and an unready/degraded session contributes no public hint.
func (p *Peer) proxyAddr() (string, int) {
	publisher := p.liveProxy.Load()
	if publisher == nil || !publisher.Connected() {
		return "", 0
	}
	host, portText, err := net.SplitHostPort(p.proxyEndpoint)
	if err != nil {
		return "", 0
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return "", 0
	}
	return host, port
}

// ProxyState is the non-blocking publisher relay view for status responses.
func (p *Peer) ProxyState() (endpoint string, connected bool, registered int) {
	publisher := p.liveProxy.Load()
	if publisher == nil {
		return p.proxyEndpoint, false, 0
	}
	return p.proxyEndpoint, publisher.Connected(), publisher.Registered()
}

func (p *Peer) appendProxyAddr(addrs []string) []string {
	host, port := p.proxyAddr()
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

func (p *Peer) addProxyAddr(set *addrSet) {
	host, port := p.proxyAddr()
	set.add(host, port)
}
