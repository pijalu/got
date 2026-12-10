// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"encoding/hex"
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

func (p *Peer) registerProxy(ctx context.Context, hexHash string) error {
	if p.proxyEndpoint == "" {
		return nil
	}
	hashBytes, err := hex.DecodeString(hexHash)
	if err != nil || len(hashBytes) != 20 {
		return fmt.Errorf("register got-proxy infohash %q", hexHash)
	}
	var hash [20]byte
	copy(hash[:], hashBytes)
	p.proxyMu.Lock()
	defer p.proxyMu.Unlock()
	initial := p.proxy == nil
	if initial {
		publisher, err := gotproxy.DialPublisher(ctx, p.proxyEndpoint, p.proxyKey)
		if err != nil {
			return fmt.Errorf("connect got-proxy publisher: %w", err)
		}
		p.client.AddListener(publisher)
		p.proxy = publisher
	}
	if err := p.proxy.Register(ctx, hash); err != nil {
		if initial {
			_ = p.proxy.Close()
			p.proxy = nil
		}
		return fmt.Errorf("register got-proxy infohash %s: %w", hexHash, err)
	}
	p.liveProxy.Store(p.proxy)
	return nil
}

func (p *Peer) dropProxy(hexHash string) {
	hashBytes, err := hex.DecodeString(hexHash)
	if err != nil || len(hashBytes) != 20 {
		return
	}
	var hash [20]byte
	copy(hash[:], hashBytes)
	p.proxyMu.Lock()
	defer p.proxyMu.Unlock()
	if p.proxy != nil {
		p.proxy.Drop(hash)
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
