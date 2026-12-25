// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/iplist"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/relaydir"
)

const (
	defaultAutoRecheckInterval = 30 * time.Second
	defaultAutoLookupRetry     = 30 * time.Second
	defaultAutoBackoffBase     = 2 * time.Second
	defaultAutoBackoffMax      = 2 * time.Minute
	defaultAutoDisconnectGrace = 30 * time.Second
	defaultAutoDialTimeout     = 15 * time.Second
	defaultAutoRegisterTimeout = 15 * time.Second
)

// validatePeerRelayAutoConfig checks the OpenPeer policy for --relay-auto before
// any socket or NAT mapper is opened. Order and substrings are fixed by
// docs/decisions.md (--relay-auto decisions).
func validatePeerRelayAutoConfig(cfg PeerConfig) error {
	if !cfg.RelayAuto {
		return nil
	}
	if cfg.RelayEndpoint != "" || cfg.RelayKeyFile != "" || cfg.RelayCertPin != "" {
		return errors.New("relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin")
	}
	if strings.TrimSpace(cfg.Advertise) != "" {
		return errors.New("relay-auto cannot be combined with --advertise")
	}
	if !cfg.Public {
		return errors.New("relay-auto requires a public listener")
	}
	if cfg.NoAnnounce {
		return errors.New("relay-auto cannot be combined with --no-announce")
	}
	return nil
}

func autoRelayBlocklistFunc(ranger iplist.Ranger) func(net.IP) bool {
	if ranger == nil {
		return nil
	}
	return func(ip net.IP) bool {
		_, ok := ranger.Lookup(ip)
		return ok
	}
}

func defaultAutoRelayDial(ctx context.Context, endpoint string) (*gotrelay.Publisher, error) {
	return gotrelay.DialPublisher(ctx, endpoint, nil, gotrelay.PublisherOptions{})
}

// autoRelaySnapshot is the immutable per-session view read without locks by
// hint and status callers.
type autoRelaySnapshot struct {
	pub      *gotrelay.Publisher
	endpoint string
}

// autoRelayController owns at most one auto-relay session for a Peer. All
// session swaps, pumps, lookups, and dials run on one background goroutine;
// callers never block on network work and never receive auto-relay errors.
type autoRelayController struct {
	peer     *Peer
	listener *autoRelayListener // immutable once set before start

	// Unexported test seams; defaults installed by newAutoRelayController.
	lookup func(ctx context.Context) ([]string, error)
	filter func(addrs []string, blocked func(net.IP) bool) []string
	dial   func(ctx context.Context, endpoint string) (*gotrelay.Publisher, error)

	recheckInterval time.Duration
	lookupRetry     time.Duration
	backoffBase     time.Duration
	backoffMax      time.Duration
	disconnectGrace time.Duration
	lookupTimeout   time.Duration
	dialTimeout     time.Duration
	registerTimeout time.Duration

	blocked func(net.IP) bool

	bootstrapMu sync.Mutex
	bootstrap   []string

	notifyCh           chan struct{}
	ctx                context.Context
	cancel             context.CancelFunc
	snap               atomic.Pointer[autoRelaySnapshot]
	advertisedAutoAddr atomic.Pointer[string]

	startOnce sync.Once
	closeOnce sync.Once
	done      chan struct{}
	wg        sync.WaitGroup

	dirMu     sync.Mutex
	dirClient *relaydir.LookupClient
	dirErr    error

	// Controller-goroutine-only session state:
	pub               *gotrelay.Publisher
	endpoint          string
	routes            map[[20]byte]struct{}
	pumpStop          chan struct{}
	pumpDone          chan struct{}
	disconnectedSince time.Time
	routeRetryAfter   time.Time
	routeBackoff      time.Duration
	pendingCands      []string
	lastEndpoint      string
}

// newAutoRelayController builds a controller with production seams and default
// timings. Seams and timing fields may be replaced before start().
func newAutoRelayController(p *Peer, bootstrap []string, blocklist iplist.Ranger) *autoRelayController {
	ctx, cancel := context.WithCancel(context.Background())
	c := &autoRelayController{
		peer:            p,
		bootstrap:       append([]string(nil), bootstrap...),
		blocked:         autoRelayBlocklistFunc(blocklist),
		filter:          relaydir.FilterPublicCandidates,
		dial:            defaultAutoRelayDial,
		recheckInterval: defaultAutoRecheckInterval,
		lookupRetry:     defaultAutoLookupRetry,
		backoffBase:     defaultAutoBackoffBase,
		backoffMax:      defaultAutoBackoffMax,
		disconnectGrace: defaultAutoDisconnectGrace,
		lookupTimeout:   relaydir.DefaultLookupTimeout,
		dialTimeout:     defaultAutoDialTimeout,
		registerTimeout: defaultAutoRegisterTimeout,
		notifyCh:        make(chan struct{}, 1),
		ctx:             ctx,
		cancel:          cancel,
		done:            make(chan struct{}),
	}
	c.lookup = c.defaultLookup
	return c
}

func (c *autoRelayController) applyDefaults() {
	if c.recheckInterval <= 0 {
		c.recheckInterval = defaultAutoRecheckInterval
	}
	if c.lookupRetry <= 0 {
		c.lookupRetry = defaultAutoLookupRetry
	}
	if c.backoffBase <= 0 {
		c.backoffBase = defaultAutoBackoffBase
	}
	if c.backoffMax <= 0 {
		c.backoffMax = defaultAutoBackoffMax
	}
	if c.disconnectGrace <= 0 {
		c.disconnectGrace = defaultAutoDisconnectGrace
	}
	if c.lookupTimeout <= 0 {
		c.lookupTimeout = relaydir.DefaultLookupTimeout
	}
	if c.dialTimeout <= 0 {
		c.dialTimeout = defaultAutoDialTimeout
	}
	if c.registerTimeout <= 0 {
		c.registerTimeout = defaultAutoRegisterTimeout
	}
	if c.filter == nil {
		c.filter = relaydir.FilterPublicCandidates
	}
	if c.dial == nil {
		c.dial = defaultAutoRelayDial
	}
	if c.lookup == nil {
		c.lookup = c.defaultLookup
	}
}

func (c *autoRelayController) run() {
	defer c.wg.Done()
	defer close(c.done)
	defer c.stopSession()
	c.applyDefaults()

	backoff := c.backoffBase
	for c.ctx.Err() == nil {
		if len(c.peer.heldHashKeys()) == 0 || c.peer.hasPublicDirectAddr() {
			c.stopSession()
			backoff = c.backoffBase
			c.sleepOrNotify(c.recheckInterval)
			continue
		}
		if c.pub != nil {
			c.maintainSession()
			continue
		}
		backoff = c.tryAcquire(backoff)
	}
}

// maintainSession reconciles routes on a live session, rotates it when the
// pump exited or disconnect grace elapsed, and otherwise waits for the next
// re-check tick or hold/drop notification.
func (c *autoRelayController) maintainSession() {
	if c.sessionShouldRotate() {
		endpoint := c.endpoint
		c.stopSession()
		logx.Debugf("auto-relay session to %s closed; rotating", endpoint)
		return
	}
	c.reconcileRoutes()
	c.sleepOrNotify(c.nextMaintainWait())
}

func (c *autoRelayController) sessionShouldRotate() bool {
	if channelClosed(c.pumpDone) {
		return true
	}
	if c.pub.Connected() {
		c.disconnectedSince = time.Time{}
		return false
	}
	if c.disconnectedSince.IsZero() {
		c.disconnectedSince = time.Now()
	}
	return time.Since(c.disconnectedSince) >= c.disconnectGrace
}

func (c *autoRelayController) nextMaintainWait() time.Duration {
	wait := c.recheckInterval
	if !c.disconnectedSince.IsZero() {
		remaining := c.disconnectGrace - time.Since(c.disconnectedSince)
		if remaining < wait {
			wait = remaining
		}
	}
	if wait <= 0 {
		return time.Millisecond
	}
	return wait
}

// tryAcquire performs one step toward an attached session: pop the next
// candidate from the current round, or run a fresh filtered lookup when none
// remain. All failures are non-fatal and apply candidate rotation or backoff.
func (c *autoRelayController) tryAcquire(backoff time.Duration) time.Duration {
	if len(c.pendingCands) == 0 {
		cands, err := c.lookupCandidates()
		if c.ctx.Err() != nil {
			return backoff
		}
		if err != nil {
			c.sleep(backoff)
			return nextAutoBackoff(backoff, c.backoffMax)
		}
		if len(cands) == 0 {
			c.sleep(c.lookupRetry)
			return backoff
		}
		c.pendingCands = orderAutoCandidates(cands, c.lastEndpoint)
	}
	endpoint := c.pendingCands[0]
	c.pendingCands = c.pendingCands[1:]
	c.lastEndpoint = endpoint
	return c.tryCandidate(endpoint, backoff)
}

func (c *autoRelayController) lookupCandidates() ([]string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.lookupTimeout)
	raw, err := c.lookup(ctx)
	cancel()
	if err != nil {
		if c.ctx.Err() == nil {
			logx.Debugf("auto-relay directory lookup failed: %v", err)
		}
		return nil, err
	}
	cands := c.filter(raw, c.blocked)
	if cands == nil {
		cands = []string{}
	}
	return cands, nil
}

func (c *autoRelayController) tryCandidate(endpoint string, backoff time.Duration) time.Duration {
	ctx, cancel := context.WithTimeout(c.ctx, c.dialTimeout)
	pub, err := c.dial(ctx, endpoint)
	cancel()
	if c.ctx.Err() != nil {
		if pub != nil {
			_ = pub.Close()
		}
		return backoff
	}
	if err != nil || pub == nil {
		logx.Debugf("auto-relay dial %s failed: %v", endpoint, err)
		if pub != nil {
			_ = pub.Close()
		}
		return c.candidateFailurePause(backoff)
	}
	if c.attachPublisher(endpoint, pub) {
		return c.backoffBase
	}
	return c.candidateFailurePause(backoff)
}

func (c *autoRelayController) candidateFailurePause(backoff time.Duration) time.Duration {
	if len(c.pendingCands) > 0 || c.ctx.Err() != nil {
		return backoff
	}
	c.sleep(backoff)
	return nextAutoBackoff(backoff, c.backoffMax)
}

// attachPublisher registers desired routes on a freshly dialed publisher and,
// on success (or non-fatal route conflict), starts its pump and publishes it.
func (c *autoRelayController) attachPublisher(endpoint string, pub *gotrelay.Publisher) bool {
	want := c.desiredRoutes()
	if len(want) == 0 {
		_ = pub.Close()
		return true // nothing held: re-check via idle path without penalty
	}
	err := c.registerBounded(pub, hashesFromRouteSet(want))
	if c.ctx.Err() != nil || (err != nil && !gotrelay.IsRouteConflict(err)) {
		_ = pub.Close()
		if err != nil && c.ctx.Err() == nil {
			logx.Debugf("auto-relay initial route registration on %s failed: %v", endpoint, err)
		}
		return false
	}
	if err != nil {
		logx.Debugf("auto-relay route conflict on %s (background retry continues): %v", endpoint, err)
	}
	c.startSession(pub, endpoint, want)
	return true
}

func (c *autoRelayController) reconcileRoutes() {
	want := c.desiredRoutes()
	c.dropStaleRoutes(want)
	missing := missingRoutes(want, c.routes)
	if len(missing) == 0 || time.Now().Before(c.routeRetryAfter) {
		return
	}
	err := c.registerBounded(c.pub, missing)
	if c.ctx.Err() != nil {
		return
	}
	if err != nil && !gotrelay.IsRouteConflict(err) {
		logx.Debugf("auto-relay route update on %s failed: %v", c.endpoint, err)
		if c.routeBackoff <= 0 {
			c.routeBackoff = c.backoffBase
		}
		c.routeRetryAfter = time.Now().Add(c.routeBackoff)
		c.routeBackoff = nextAutoBackoff(c.routeBackoff, c.backoffMax)
		return
	}
	for _, hash := range missing {
		c.routes[hash] = struct{}{}
	}
	c.routeRetryAfter = time.Time{}
	c.routeBackoff = 0
	if err != nil {
		logx.Debugf("auto-relay route conflict on %s (background retry continues): %v", c.endpoint, err)
	}
}

func (c *autoRelayController) dropStaleRoutes(want map[[20]byte]struct{}) {
	for hash := range c.routes {
		if _, ok := want[hash]; !ok {
			c.pub.Drop(hash)
			delete(c.routes, hash)
		}
	}
}

func (c *autoRelayController) registerBounded(pub *gotrelay.Publisher, hashes [][20]byte) error {
	if len(hashes) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(c.ctx, c.registerTimeout)
	defer cancel()
	return pub.RegisterRoutes(ctx, hashes)
}
