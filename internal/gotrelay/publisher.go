// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

// Publisher is an outbound session and a torrent.Listener. One TCP session
// carries one replaceable idle stream per held infohash plus every active
// consumer connection. The session runs inside a TLS handshake, so the leg that
// crosses whatever blocks the publisher is encrypted with a key neither side
// read from a file.
type Publisher struct {
	endpoint string
	key      []byte
	timeout  time.Duration
	accepts  chan net.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	once     sync.Once
	wg       sync.WaitGroup

	mu         sync.Mutex
	session    *yamux.Session
	live       atomic.Pointer[yamux.Session]
	registered atomic.Int64

	workersMu  sync.Mutex
	workers    map[[20]byte]*publisherWorker
	conflictMu sync.Mutex
	conflicts  map[[20]byte]struct{}
}

type publisherWorker struct {
	cancel  context.CancelFunc
	counted atomic.Bool
	mu      sync.Mutex
	idle    net.Conn
}

// DialPublisher establishes the shared outbound session. A nil or empty key
// dials a public relay and accepts any relay that answers; a 32-byte key dials a
// private one, where possession of the key authorizes registration. Registration
// remains explicit so no relay traffic occurs for an idle peer.
func DialPublisher(ctx context.Context, endpoint string, key []byte, opts ...PublisherOptions) (*Publisher, error) {
	if len(key) != 0 && len(key) != KeySize {
		return nil, errors.New("got-relay key must be empty for a public relay or exactly 32 bytes for a private one")
	}
	if _, _, err := net.SplitHostPort(endpoint); err != nil {
		return nil, fmt.Errorf("invalid got-relay endpoint: %w", err)
	}
	clientCtx, cancel := context.WithCancel(context.Background())
	publisher := &Publisher{
		endpoint: endpoint, key: append([]byte(nil), key...), timeout: DefaultSetupLimit,
		accepts: make(chan net.Conn, 128), ctx: clientCtx, cancel: cancel,
		done: make(chan struct{}), workers: make(map[[20]byte]*publisherWorker),
		conflicts: make(map[[20]byte]struct{}),
	}
	session, err := publisher.connect(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	publisher.session = session
	publisher.live.Store(session)
	return publisher, nil
}

func (p *Publisher) connect(ctx context.Context) (*yamux.Session, error) {
	dialer := net.Dialer{Timeout: p.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", p.endpoint)
	if err != nil {
		return nil, fmt.Errorf("dial got-relay: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(p.timeout))
	secure, err := dialPublisherTransport(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := clientAuthenticate(secure, p.key); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = secure.SetDeadline(time.Time{})
	session, err := yamux.Client(secure, multiplexConfig(p.timeout, 256))
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return session, nil
}

func (p *Publisher) getSession(ctx context.Context) (*yamux.Session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != nil && !p.session.IsClosed() {
		return p.session, nil
	}
	session, err := p.connect(ctx)
	if err != nil {
		return nil, err
	}
	p.session = session
	p.live.Store(session)
	return session, nil
}

func (p *Publisher) invalidate(session *yamux.Session) {
	p.mu.Lock()
	if p.session == session {
		p.session = nil
		p.live.CompareAndSwap(session, nil)
	}
	p.mu.Unlock()
	_ = session.Close()
}

// Register proves one idle route before returning.
func (p *Publisher) Register(ctx context.Context, hash [20]byte) error {
	return p.RegisterRoutes(ctx, [][20]byte{hash})
}

type routeRegistration struct {
	hash   [20]byte
	stream net.Conn
}

// RegisterRoutes acknowledges non-conflicting new routes before starting any
// worker for them. A non-conflict failure (capacity, key, transport) closes only
// routes opened by this call; existing registrations remain independent.
// Exclusive route conflicts are non-atomic across hashes: healthy new routes in
// the group still start workers, conflicted hashes start background retry
// workers with bounded backoff, and the call returns errRouteConflict if any
// requested route is currently held by another publisher session.
func (p *Publisher) RegisterRoutes(ctx context.Context, hashes [][20]byte) error {
	p.workersMu.Lock()
	defer p.workersMu.Unlock()
	if p.isClosed() {
		return net.ErrClosed
	}
	registrations, conflicts, err := p.openRouteGroup(ctx, hashes)
	if err != nil {
		return err
	}
	if p.isClosed() {
		closeRouteGroup(registrations)
		return net.ErrClosed
	}
	for _, registration := range registrations {
		p.startWorker(registration.hash, registration.stream)
	}
	for _, hash := range conflicts {
		p.startConflictWorker(hash)
	}
	conflicted := 0
	for _, hash := range hashes {
		if p.hasConflict(hash) {
			conflicted++
		}
	}
	if conflicted > 0 {
		return fmt.Errorf("%w: %d infohash route(s) held by another publisher session", errRouteConflict, conflicted)
	}
	return nil
}

func (p *Publisher) openRouteGroup(ctx context.Context, hashes [][20]byte) ([]routeRegistration, [][20]byte, error) {
	registrations := make([]routeRegistration, 0, len(hashes))
	conflicts := make([][20]byte, 0)
	pending := make(map[[20]byte]struct{}, len(hashes))
	for _, hash := range hashes {
		if _, exists := p.workers[hash]; exists {
			continue
		}
		if _, duplicate := pending[hash]; duplicate {
			p.rollbackOpenRoutes(registrations, conflicts)
			return nil, nil, fmt.Errorf("duplicate got-relay route %x", hash)
		}
		stream, err := p.openRegistration(ctx, hash)
		if err != nil {
			if errors.Is(err, errRouteConflict) {
				conflicts = append(conflicts, hash)
				pending[hash] = struct{}{}
				continue
			}
			p.rollbackOpenRoutes(registrations, conflicts)
			return nil, nil, err
		}
		pending[hash] = struct{}{}
		registrations = append(registrations, routeRegistration{hash: hash, stream: stream})
	}
	return registrations, conflicts, nil
}

func (p *Publisher) rollbackOpenRoutes(registrations []routeRegistration, conflicts [][20]byte) {
	closeRouteGroup(registrations)
	for _, hash := range conflicts {
		p.noteConflict(hash, false)
	}
}

func closeRouteGroup(registrations []routeRegistration) {
	for _, registration := range registrations {
		_ = registration.stream.Close()
	}
}

func (p *Publisher) startWorker(hash [20]byte, stream net.Conn) {
	workerCtx, cancel := context.WithCancel(p.ctx)
	worker := &publisherWorker{cancel: cancel}
	worker.setIdle(stream)
	p.workers[hash] = worker
	p.setWorkerCounted(worker, true)
	p.wg.Add(1)
	go p.runWorker(workerCtx, worker, hash, stream)
}

// startConflictWorker tracks a route refused with a conflict so the publisher
// reclaims it automatically once the other session releases it. Callers hold
// workersMu.
func (p *Publisher) startConflictWorker(hash [20]byte) {
	workerCtx, cancel := context.WithCancel(p.ctx)
	worker := &publisherWorker{cancel: cancel}
	p.workers[hash] = worker
	p.wg.Add(1)
	go p.runConflictWorker(workerCtx, worker, hash)
}

// setWorkerCounted keeps the registered-route gauge equal to the number of
// workers with an established route, using CAS so concurrent stop/exit paths
// never double-decrement.
func (p *Publisher) setWorkerCounted(worker *publisherWorker, counted bool) {
	if worker.counted.CompareAndSwap(!counted, counted) {
		if counted {
			p.registered.Add(1)
		} else {
			p.decrementRegistered()
		}
	}
}

func (p *Publisher) openRegistration(ctx context.Context, hash [20]byte) (net.Conn, error) {
	session, err := p.getSession(ctx)
	if err != nil {
		return nil, err
	}
	stream, err := session.OpenStream()
	if err != nil {
		p.invalidate(session)
		return nil, fmt.Errorf("open got-relay registration: %w", err)
	}
	_ = stream.SetDeadline(time.Now().Add(p.timeout))
	frame := make([]byte, registrationSize)
	frame[0] = 1
	copy(frame[1:], hash[:])
	if _, err := stream.Write(frame); err != nil {
		_ = stream.Close()
		p.invalidate(session)
		return nil, fmt.Errorf("write got-relay registration: %w", err)
	}
	if err := readStatus(stream, "infohash registration"); err != nil {
		_ = stream.Close()
		if errors.Is(err, errRouteConflict) {
			// Another publisher session owns this infohash: keep the shared
			// session alive for other hashes and retry with backoff instead.
			p.noteConflict(hash, true)
		} else {
			p.noteConflict(hash, false)
			if !errors.Is(err, errRefused) {
				p.invalidate(session)
			}
		}
		return nil, err
	}
	p.noteConflict(hash, false)
	_ = stream.SetDeadline(time.Time{})
	return stream, nil
}

func (p *Publisher) runWorker(ctx context.Context, worker *publisherWorker, hash [20]byte, stream net.Conn) {
	defer p.wg.Done()
	defer worker.cancel()
	defer p.setWorkerCounted(worker, false)
	p.serveWorkerStreams(ctx, worker, hash, stream)
}

func (p *Publisher) runConflictWorker(ctx context.Context, worker *publisherWorker, hash [20]byte) {
	defer p.wg.Done()
	defer worker.cancel()
	defer p.setWorkerCounted(worker, false)
	stream := p.replenish(ctx, hash, true)
	if stream == nil || ctx.Err() != nil {
		if stream != nil {
			_ = stream.Close()
		}
		return
	}
	p.setWorkerCounted(worker, true)
	p.serveWorkerStreams(ctx, worker, hash, stream)
}

func (p *Publisher) serveWorkerStreams(ctx context.Context, worker *publisherWorker, hash [20]byte, stream net.Conn) {
	for ctx.Err() == nil {
		worker.setIdle(stream)
		accepted, err := readProxiedHandshake(stream, hash)
		worker.setIdle(nil)
		if err != nil {
			_ = stream.Close()
		} else if !p.deliver(ctx, accepted) {
			return
		}
		stream = p.replenish(ctx, hash, err != nil)
		if stream == nil {
			return
		}
	}
	if stream != nil {
		_ = stream.Close()
	}
}

func (p *Publisher) deliver(ctx context.Context, conn net.Conn) bool {
	select {
	case p.accepts <- conn:
		return true
	case <-ctx.Done():
		_ = conn.Close()
		return false
	}
}

// replenish retries a lost idle stream with exponential backoff from 1s up to
// 30s. Route conflicts back off the same way (never a 0ms loop) and never
// invalidate the shared TCP session carrying other healthy routes.
func (p *Publisher) replenish(ctx context.Context, hash [20]byte, failed bool) net.Conn {
	backoff := time.Second
	if failed && !waitReconnect(ctx, backoff) {
		return nil
	}
	for {
		stream, err := p.openRegistration(ctx, hash)
		if err == nil {
			if ctx.Err() != nil {
				_ = stream.Close()
				return nil
			}
			return stream
		}
		if !waitReconnect(ctx, backoff) {
			return nil
		}
		backoff = nextBackoff(backoff)
	}
}

func readProxiedHandshake(stream net.Conn, hash [20]byte) (net.Conn, error) {
	reader := bufio.NewReader(stream)
	handshake := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(reader, handshake); err != nil {
		return nil, err
	}
	if string(handshake[1:20]) != "BitTorrent protocol" {
		return nil, errors.New("relay returned invalid BitTorrent protocol")
	}
	if string(handshake[28:48]) != string(hash[:]) {
		return nil, errors.New("relay returned mismatched infohash")
	}
	return &replayConn{Conn: stream, reader: io.MultiReader(bytes.NewReader(handshake), reader)}, nil
}

type replayConn struct {
	net.Conn
	reader io.Reader
}

func (c *replayConn) Read(buffer []byte) (int, error) { return c.reader.Read(buffer) }

func (c *replayConn) CloseWrite() error {
	closeWrite(c.Conn)
	return nil
}

func waitReconnect(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func nextBackoff(current time.Duration) time.Duration {
	current *= 2
	if current > 30*time.Second {
		return 30 * time.Second
	}
	return current
}

func (w *publisherWorker) setIdle(conn net.Conn) {
	w.mu.Lock()
	w.idle = conn
	w.mu.Unlock()
}

func (p *Publisher) hasConflict(hash [20]byte) bool {
	p.conflictMu.Lock()
	defer p.conflictMu.Unlock()
	_, ok := p.conflicts[hash]
	return ok
}

func (w *publisherWorker) stop() {
	w.cancel()
	w.mu.Lock()
	if w.idle != nil {
		_ = w.idle.Close()
	}
	w.mu.Unlock()
}

func (p *Publisher) noteConflict(hash [20]byte, conflict bool) {
	p.conflictMu.Lock()
	defer p.conflictMu.Unlock()
	if p.conflicts == nil {
		if !conflict {
			return
		}
		p.conflicts = make(map[[20]byte]struct{})
	}
	if conflict {
		p.conflicts[hash] = struct{}{}
	} else {
		delete(p.conflicts, hash)
	}
}

// Drop cancels registration and replenishment for hash. Already accepted peer
// connections remain owned by the torrent engine.
func (p *Publisher) Drop(hash [20]byte) {
	p.workersMu.Lock()
	worker := p.workers[hash]
	delete(p.workers, hash)
	p.workersMu.Unlock()
	p.noteConflict(hash, false)
	if worker != nil {
		worker.stop()
		p.setWorkerCounted(worker, false)
	}
}

func (p *Publisher) decrementRegistered() {
	for {
		current := p.registered.Load()
		if current <= 0 || p.registered.CompareAndSwap(current, current-1) {
			return
		}
	}
}

// Registered reports currently held hash workers without waiting on setup.
func (p *Publisher) Registered() int { return int(p.registered.Load()) }

// ReadyRoutes reports live acknowledged idle routes.
func (p *Publisher) ReadyRoutes() int { return int(p.registered.Load()) }

// ReadyCount reports live acknowledged idle routes for hash.
func (p *Publisher) ReadyCount(hash [20]byte) int {
	if !p.Connected() {
		return 0
	}
	return int(p.registered.Load())
}

// RouteReady reports whether hash has a live ready route.
func (p *Publisher) RouteReady(hash [20]byte) bool { return p.ReadyCount(hash) > 0 }

// RouteConflicts reports how many of this publisher's hash routes are currently
// refused with route conflict because another publisher session holds them.
func (p *Publisher) RouteConflicts() int {
	p.conflictMu.Lock()
	defer p.conflictMu.Unlock()
	return len(p.conflicts)
}

// Accept implements torrent.Listener.
func (p *Publisher) Accept() (net.Conn, error) {
	select {
	case conn := <-p.accepts:
		return conn, nil
	case <-p.done:
		return nil, net.ErrClosed
	}
}

type endpointAddr string

func (a endpointAddr) Network() string { return "tcp" }
func (a endpointAddr) String() string  { return string(a) }

// Addr implements torrent.Listener and names the configured public endpoint.
func (p *Publisher) Addr() net.Addr { return endpointAddr(p.endpoint) }

// Connected reports whether the shared outbound session is currently live.
func (p *Publisher) Connected() bool {
	session := p.live.Load()
	return session != nil && !session.IsClosed()
}

func (p *Publisher) isClosed() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// Close stops all workers and the shared session. It is idempotent.
func (p *Publisher) Close() error {
	p.once.Do(func() {
		close(p.done)
		p.cancel()
		p.conflictMu.Lock()
		clear(p.conflicts)
		p.conflictMu.Unlock()
		p.workersMu.Lock()
		for _, worker := range p.workers {
			worker.stop()
		}
		p.workersMu.Unlock()
		p.mu.Lock()
		if p.session != nil {
			_ = p.session.Close()
			p.session = nil
			p.live.Store(nil)
		}
		p.mu.Unlock()
	})
	p.wg.Wait()
	p.registered.Store(0)
	for {
		select {
		case conn := <-p.accepts:
			_ = conn.Close()
		default:
			return nil
		}
	}
}
