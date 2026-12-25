// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"net"
	"time"

	"github.com/anacrolix/torrent/iplist"

	"github.com/pijalu/got/internal/gotrelay"
)

// AutoRelayTestHooks overrides unexported autoRelayController seams before its
// goroutine starts. Zero or nil fields keep production defaults.
type AutoRelayTestHooks struct {
	Lookup        func(ctx context.Context) ([]string, error)
	Filter        func(addrs []string, blocked func(net.IP) bool) []string
	Dial          func(ctx context.Context, endpoint string) (*gotrelay.Publisher, error)
	OutboundAddrs func() []string

	RecheckInterval time.Duration
	LookupRetry     time.Duration
	BackoffBase     time.Duration
	BackoffMax      time.Duration
	DisconnectGrace time.Duration
	LookupTimeout   time.Duration
	DialTimeout     time.Duration
	RegisterTimeout time.Duration
}

func applyAutoRelayFuncHooks(c *autoRelayController, hooks AutoRelayTestHooks) {
	if hooks.Lookup != nil {
		c.lookup = hooks.Lookup
	}
	if hooks.Filter != nil {
		c.filter = hooks.Filter
	}
	if hooks.Dial != nil {
		c.dial = hooks.Dial
	}
	if hooks.OutboundAddrs != nil {
		c.peer.outboundAddrs = hooks.OutboundAddrs
	}
}

func applyAutoRelayIntervalHooks(c *autoRelayController, hooks AutoRelayTestHooks) {
	if hooks.RecheckInterval != 0 {
		c.recheckInterval = hooks.RecheckInterval
	}
	if hooks.LookupRetry != 0 {
		c.lookupRetry = hooks.LookupRetry
	}
	if hooks.BackoffBase != 0 {
		c.backoffBase = hooks.BackoffBase
	}
	if hooks.BackoffMax != 0 {
		c.backoffMax = hooks.BackoffMax
	}
}

func applyAutoRelayTimeoutHooks(c *autoRelayController, hooks AutoRelayTestHooks) {
	if hooks.DisconnectGrace != 0 {
		c.disconnectGrace = hooks.DisconnectGrace
	}
	if hooks.LookupTimeout != 0 {
		c.lookupTimeout = hooks.LookupTimeout
	}
	if hooks.DialTimeout != 0 {
		c.dialTimeout = hooks.DialTimeout
	}
	if hooks.RegisterTimeout != 0 {
		c.registerTimeout = hooks.RegisterTimeout
	}
}

func newAutoRelayWithHooks(p *Peer, bootstrap []string, blocklist iplist.Ranger, hooks AutoRelayTestHooks) *autoRelayController {
	c := newAutoRelayController(p, bootstrap, blocklist)
	applyAutoRelayFuncHooks(c, hooks)
	applyAutoRelayIntervalHooks(c, hooks)
	applyAutoRelayTimeoutHooks(c, hooks)
	return c
}

// AutoRelayRouteReadyForTest reports whether p's attached auto controller has a
// live RouteReady route for infoHash on its active relay session.
func AutoRelayRouteReadyForTest(p *Peer, infoHash string) bool {
	c := p.autoController()
	if c == nil {
		return false
	}
	route, err := ParseRouteInfoHash(infoHash)
	if err != nil {
		return false
	}
	snap := c.snap.Load()
	return snap != nil && snap.pub != nil && snap.pub.RouteReady([20]byte(route))
}

// OpenPeerAutoRelayForTest opens a real Peer via OpenPeer (running production
// OpenPeer config validation and socket setup without starting a default
// controller), then attaches the auto controller with hooks before it starts.
func OpenPeerAutoRelayForTest(cfg PeerConfig, hooks AutoRelayTestHooks) (*Peer, error) {
	openCfg := cfg
	openCfg.RelayAuto = false
	peer, err := OpenPeer(openCfg)
	if err != nil {
		return nil, err
	}
	c := newAutoRelayWithHooks(peer, cfg.RelayBootstrap, cfg.IPBlocklist, hooks)
	if _, err := peer.attachAutoRelay(c); err != nil {
		_ = peer.Close()
		return nil, err
	}
	return peer, nil
}

// OpenSeederAutoRelayForTest opens a real Seeder via OpenPeer and Seeder.Add,
// then attaches the auto controller with hooks before it starts.
func OpenSeederAutoRelayForTest(ctx context.Context, cfg PeerConfig, hooks AutoRelayTestHooks, metainfos ...[]byte) (*Seeder, error) {
	openCfg := cfg
	openCfg.RelayAuto = false
	peer, err := OpenPeer(openCfg)
	if err != nil {
		return nil, err
	}
	seeder := &Seeder{peer: peer, listenHost: listenHostOf(cfg.ListenAddr)}
	if err := seeder.Add(ctx, metainfos...); err != nil {
		_ = peer.Close()
		return nil, err
	}
	c := newAutoRelayWithHooks(peer, cfg.RelayBootstrap, cfg.IPBlocklist, hooks)
	if _, err := peer.attachAutoRelay(c); err != nil {
		_ = peer.Close()
		return nil, err
	}
	return seeder, nil
}
