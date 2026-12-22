// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

// Config bounds public listener setup and relay resources. Zero limits select
// conservative defaults. Key is the publisher credential: nil or empty makes
// this a public relay that accepts any publisher, and a 32-byte key makes it a
// private one that refuses publishers without it. Routes are owned exclusively
// by one publisher session unless AllowSharedRoutes is true.
type Config struct {
	ListenAddr          string
	Key                 []byte
	SetupTimeout        time.Duration
	MaxSetup            int
	MaxSetupPerIP       int
	MaxIdle             int
	MaxIdlePerPublisher int
	MaxActive           int
	// MaxActivePerIP bounds active consumer relays per source IP (default 32).
	MaxActivePerIP int
	// MaxPublishers and MaxPublishersPerIP bound live established publisher
	// sessions globally (default 512) and per source IP (default 16).
	MaxPublishers      int
	MaxPublishersPerIP int
	// ConsumerIdleTimeout closes a claimed relay after this long with no bytes
	// flowing in either direction (default 90s). Active traffic resets it.
	ConsumerIdleTimeout time.Duration
	// AllowSharedRoutes lets distinct publisher sessions co-register one
	// infohash. Default false: exclusive route ownership per publisher session.
	AllowSharedRoutes bool
}

// Server is one public TCP listener for both publishers and ordinary peers.
type Server struct {
	listener  net.Listener
	config    Config
	transport *tls.Config

	ctxDone chan struct{}
	once    sync.Once
	wg      sync.WaitGroup
	setup   chan struct{}

	mu                sync.Mutex
	perIP             map[string]int
	conns             map[net.Conn]struct{}
	routes            map[[20]byte]*route
	routeChanged      chan struct{}
	idle              int
	idlePerIP         map[string]int
	pending           int
	active            int
	activePerIP       map[string]int
	publishersPerIP   map[string]int
	publisherSessions int64
}

type route struct {
	idle    []*registration
	holders map[*publisherSession]struct{}
}

type publisherSession struct {
	server  *Server
	host    string
	regs    map[*registration]struct{}
	idle    int
	pending int
}

type registration struct {
	server    *Server
	publisher *publisherSession
	hash      [20]byte
	stream    net.Conn
	done      chan struct{}

	mu       sync.Mutex
	consumer net.Conn
	closed   bool

	// ready is guarded by Server.mu: it flips to true only after the
	// acknowledgement byte has left the relay, so a consumer can never be
	// routed onto a stream whose publisher is still reading the status.
	ready bool
}

// Listen validates cfg and binds the public listener. Serve must still be run.
// A fresh ephemeral transport key is generated here, so every start offers a
// new handshake key on the publisher leg.
func Listen(cfg Config) (*Server, error) {
	if len(cfg.Key) != 0 && len(cfg.Key) != KeySize {
		return nil, errors.New("got-relay key must be empty for a public relay or exactly 32 bytes for a private one")
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":7443"
	}
	cfg = withDefaults(cfg)
	transport, err := serverTransport()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return nil, err
	}
	cfg.Key = append([]byte(nil), cfg.Key...)
	return &Server{
		listener: listener, config: cfg, transport: transport, ctxDone: make(chan struct{}),
		setup: make(chan struct{}, cfg.MaxSetup),
		perIP: make(map[string]int), conns: make(map[net.Conn]struct{}),
		idlePerIP: make(map[string]int), activePerIP: make(map[string]int),
		publishersPerIP: make(map[string]int),
		routes:          make(map[[20]byte]*route), routeChanged: make(chan struct{}),
	}, nil
}

// Public reports whether this relay accepts publishers without a credential.
func (s *Server) Public() bool { return len(s.config.Key) == 0 }

func withDefaults(cfg Config) Config {
	if cfg.SetupTimeout <= 0 {
		cfg.SetupTimeout = DefaultSetupLimit
	}
	if cfg.MaxSetup <= 0 {
		cfg.MaxSetup = 64
	}
	if cfg.MaxSetupPerIP <= 0 {
		cfg.MaxSetupPerIP = 8
	}
	if cfg.MaxIdle <= 0 {
		cfg.MaxIdle = 1024
	}
	if cfg.MaxIdlePerPublisher <= 0 {
		cfg.MaxIdlePerPublisher = 256
	}
	if cfg.MaxActive <= 0 {
		cfg.MaxActive = 128
	}
	if cfg.MaxActivePerIP <= 0 {
		cfg.MaxActivePerIP = 32
	}
	if cfg.MaxPublishers <= 0 {
		cfg.MaxPublishers = 512
	}
	if cfg.MaxPublishersPerIP <= 0 {
		cfg.MaxPublishersPerIP = 16
	}
	if cfg.ConsumerIdleTimeout <= 0 {
		cfg.ConsumerIdleTimeout = 90 * time.Second
	}
	return cfg
}

// Addr is the actual bound address, including an assigned ephemeral port.
func (s *Server) Addr() net.Addr { return s.listener.Addr() }

// Serve accepts until Close or context cancellation. Client handshake and
// authentication failures affect only the offending connection.
func (s *Server) Serve(ctx context.Context) error {
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-stop:
		}
	}()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.ctxDone:
				return nil
			default:
				return err
			}
		}
		if !s.beginSetup(conn) {
			_ = conn.Close()
			continue
		}
		s.wg.Add(1)
		go s.handle(conn)
	}
}

// Close stops accepts, wakes all routes, closes live connections, and waits for
// handlers. It is safe to call more than once.
func (s *Server) Close() error {
	s.once.Do(func() {
		close(s.ctxDone)
		_ = s.listener.Close()
		s.mu.Lock()
		s.signalRoutesLocked()
		connections := make([]net.Conn, 0, len(s.conns))
		for conn := range s.conns {
			connections = append(connections, conn)
		}
		s.mu.Unlock()
		for _, conn := range connections {
			_ = conn.Close()
		}
	})
	s.wg.Wait()
	return nil
}

func (s *Server) beginSetup(conn net.Conn) bool {
	select {
	case s.setup <- struct{}{}:
	case <-s.ctxDone:
		return false
	default:
		return false
	}
	host := remoteHost(conn.RemoteAddr())
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perIP[host] >= s.config.MaxSetupPerIP {
		<-s.setup
		return false
	}
	s.perIP[host]++
	s.conns[conn] = struct{}{}
	return true
}

func remoteHost(addr net.Addr) string {
	host, _, err := net.SplitHostPort(addr.String())
	if err == nil {
		return host
	}
	return addr.String()
}

func (s *Server) handle(conn net.Conn) {
	defer s.wg.Done()
	host := remoteHost(conn.RemoteAddr())
	setup := true
	defer func() {
		if setup {
			s.releaseSetup(host)
		}
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()
	_ = conn.SetDeadline(time.Now().Add(s.config.SetupTimeout))
	first := []byte{0}
	if _, err := io.ReadFull(conn, first); err != nil {
		return
	}
	switch first[0] {
	case 19:
		s.handleConsumer(conn, first[0], &setup, host)
	case tlsRecordHandshake:
		s.handlePublisher(conn, first[0], &setup, host)
	default:
	}
}

func (s *Server) releaseSetup(host string) {
	s.mu.Lock()
	if s.perIP[host] <= 1 {
		delete(s.perIP, host)
	} else {
		s.perIP[host]--
	}
	s.mu.Unlock()
	<-s.setup
}

func (s *Server) handlePublisher(conn net.Conn, first byte, setup *bool, host string) {
	secure, err := acceptPublisherTransport(conn, s.transport, first)
	if err != nil {
		return
	}
	admitted := false
	defer func() {
		if admitted {
			s.endPublisherSession(host)
		}
	}()
	if err := serverAuthenticate(secure, s.config.Key, func() bool {
		if !s.beginPublisherSession(host) {
			return false
		}
		admitted = true
		return true
	}); err != nil {
		return
	}
	s.releaseSetup(host)
	*setup = false
	_ = secure.SetDeadline(time.Time{})
	session, err := yamux.Server(secure, multiplexConfig(s.config.SetupTimeout, s.config.MaxIdlePerPublisher))
	if err != nil {
		return
	}
	publisher := &publisherSession{server: s, host: host, regs: make(map[*registration]struct{})}
	// LIFO: routes/holders close before the live session gauge decrements.
	defer s.closePublisher(publisher, session)
	for {
		stream, err := session.AcceptStream()
		if err != nil {
			return
		}
		reg := &registration{server: s, publisher: publisher, stream: stream, done: make(chan struct{})}
		s.wg.Add(1)
		go s.serveRegistration(reg)
	}
}

type prefixedConn struct {
	net.Conn
	prefix []byte
}

func (c *prefixedConn) Read(p []byte) (int, error) {
	if len(c.prefix) == 0 {
		return c.Conn.Read(p)
	}
	n := copy(p, c.prefix)
	c.prefix = c.prefix[n:]
	return n, nil
}

func (s *Server) serveRegistration(reg *registration) {
	defer s.wg.Done()
	err := s.reserveRegistration(reg)
	if err == nil {
		err = s.register(reg)
		s.releaseRegistration(reg)
	}
	if err != nil {
		status := statusRefused
		if errors.Is(err, errRouteConflict) {
			status = statusRouteConflict
		}
		_, _ = reg.stream.Write([]byte{status})
		_ = reg.stream.Close()
		return
	}
	s.readPublisher(reg)
}

func (s *Server) reserveRegistration(reg *registration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending >= s.config.MaxIdle || reg.publisher.pending >= s.config.MaxIdlePerPublisher {
		return errors.New("pending registration limit reached")
	}
	s.pending++
	reg.publisher.pending++
	return nil
}

func (s *Server) releaseRegistration(reg *registration) {
	s.mu.Lock()
	s.pending--
	reg.publisher.pending--
	s.mu.Unlock()
}

func (s *Server) register(reg *registration) error {
	_ = reg.stream.SetDeadline(time.Now().Add(s.config.SetupTimeout))
	reader := bufio.NewReader(reg.stream)
	frame := make([]byte, registrationSize)
	if _, err := io.ReadFull(reader, frame); err != nil {
		return err
	}
	if frame[0] != 1 || reader.Buffered() != 0 {
		return errors.New("invalid registration frame")
	}
	copy(reg.hash[:], frame[1:])
	s.mu.Lock()
	stale, err := s.installRegistrationLocked(reg)
	s.mu.Unlock()
	if stale != nil {
		_ = stale.Close()
	}
	if err != nil {
		return err
	}
	// Acknowledge before the route can be claimed. A consumer's BitTorrent
	// handshake is written onto this same stream later, so a claim that could
	// interleave with the status byte would make the publisher read a
	// handshake byte where it expects the acknowledgement and refuse a live
	// registration.
	if _, err := reg.stream.Write([]byte{1}); err != nil {
		s.removeRegistration(reg)
		return err
	}
	s.mu.Lock()
	reg.ready = true
	s.signalRoutesLocked()
	s.mu.Unlock()
	// The clear-deadline error is deliberately ignored: the acknowledgement is
	// already on the wire, so a stream that died in between is removed by
	// readPublisher instead of being answered with a second status byte.
	_ = reg.stream.SetDeadline(time.Time{})
	return nil
}

// installRegistrationLocked enforces exclusive route ownership by default,
// replaces an old idle stream for the same publisher/hash, and admits new idle
// slots only within global and per-IP idle caps.
func (s *Server) installRegistrationLocked(reg *registration) (net.Conn, error) {
	if err := s.checkRouteOwnershipLocked(reg); err != nil {
		return nil, err
	}
	r := s.routes[reg.hash]
	if r != nil {
		if stale := s.replaceIdleLocked(r, reg); stale != nil {
			return stale, nil
		}
	}
	if s.idleLimitReachedLocked(reg.publisher) {
		return nil, errors.New("registered stream limit reached")
	}
	if r == nil {
		r = &route{holders: make(map[*publisherSession]struct{})}
		s.routes[reg.hash] = r
	}
	s.addIdleLocked(r, reg)
	return nil, nil
}

func (r *registration) getConsumer() net.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.consumer
}

func (s *Server) handleConsumer(conn net.Conn, first byte, setup *bool, host string) {
	prefixed := &prefixedConn{Conn: conn, prefix: []byte{first}}
	handshake, hash, err := readConsumerHandshake(prefixed)
	if err != nil || !s.hasRoute(hash) {
		return
	}
	if !s.acquireActive(host) {
		return
	}
	defer s.releaseActive(host)
	last := &atomic.Int64{}
	last.Store(time.Now().UnixNano())
	tracked := &activityConn{Conn: conn, last: last}
	// MaxSetup and MaxSetupPerIP stay held (via setup flag in handle) until
	// claimRoute resolves, bounding unclaimed route waits per source IP.
	reg, err := s.claimRoute(hash, tracked)
	if err != nil {
		return
	}
	s.releaseSetup(host)
	*setup = false
	_ = conn.SetDeadline(time.Now().Add(s.config.SetupTimeout))
	_ = reg.stream.SetDeadline(time.Now().Add(s.config.SetupTimeout))
	if _, err := reg.stream.Write(handshake); err != nil {
		closeStreamNow(reg.stream)
		return
	}
	_ = conn.SetDeadline(time.Time{})
	_ = reg.stream.SetDeadline(time.Time{})
	s.relayClaimedConsumer(reg, tracked)
}
