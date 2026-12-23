// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

const (
	scriptAccept byte = iota
	scriptRefuse
	scriptDrop
)

// scriptedRelay speaks the real TLS 1.3 + HMAC auth + yamux wire protocol while
// letting one test choose per-hash registration outcomes, drop specific idle
// streams, and sever the TCP transport on demand.
type scriptedRelay struct {
	listener net.Listener
	tlsCfg   *tls.Config
	key      []byte
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup

	closeOnce sync.Once
	mu        sync.Mutex
	modes     map[[20]byte]byte
	idle      map[[20]byte][]net.Conn
	conns     map[net.Conn]struct{}
	sessions  map[*yamux.Session]struct{}
}

func newScriptedRelay(t *testing.T, key []byte, cert tls.Certificate) *scriptedRelay {
	t.Helper()
	if len(cert.Certificate) == 0 {
		generated, err := ephemeralCertificate()
		if err != nil {
			t.Fatal(err)
		}
		cert = generated
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &scriptedRelay{
		listener: listener, key: append([]byte(nil), key...), ctx: ctx, cancel: cancel,
		tlsCfg: &tls.Config{
			Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13,
			NextProtos: []string{publisherALPN},
		},
		modes: make(map[[20]byte]byte), idle: make(map[[20]byte][]net.Conn),
		conns: make(map[net.Conn]struct{}), sessions: make(map[*yamux.Session]struct{}),
	}
	r.wg.Add(1)
	go r.acceptLoop()
	t.Cleanup(r.close)
	return r
}

func (r *scriptedRelay) Addr() string { return r.listener.Addr().String() }

func (r *scriptedRelay) close() {
	r.closeOnce.Do(func() {
		r.cancel()
		_ = r.listener.Close()
		r.mu.Lock()
		conns := make([]net.Conn, 0, len(r.conns))
		for conn := range r.conns {
			conns = append(conns, conn)
		}
		sessions := make([]*yamux.Session, 0, len(r.sessions))
		for session := range r.sessions {
			sessions = append(sessions, session)
		}
		r.mu.Unlock()
		for _, session := range sessions {
			_ = session.Close()
		}
		for _, conn := range conns {
			_ = conn.Close()
		}
		r.wg.Wait()
	})
}

// closeTransport resets live publisher TCP sockets (linger 0) to simulate a
// real network connection loss rather than a graceful session shutdown.
func (r *scriptedRelay) closeTransport() {
	r.mu.Lock()
	conns := make([]net.Conn, 0, len(r.conns))
	for conn := range r.conns {
		conns = append(conns, conn)
	}
	r.mu.Unlock()
	for _, conn := range conns {
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
	}
}

func (r *scriptedRelay) setMode(hash [20]byte, mode byte) {
	r.mu.Lock()
	r.modes[hash] = mode
	r.mu.Unlock()
}

func (r *scriptedRelay) dropIdle(hash [20]byte) {
	r.mu.Lock()
	streams := append([]net.Conn(nil), r.idle[hash]...)
	delete(r.idle, hash)
	r.mu.Unlock()
	for _, stream := range streams {
		_ = stream.Close()
	}
}

func (r *scriptedRelay) acceptLoop() {
	defer r.wg.Done()
	for {
		conn, err := r.listener.Accept()
		if err != nil {
			return
		}
		r.mu.Lock()
		r.conns[conn] = struct{}{}
		r.mu.Unlock()
		r.wg.Add(1)
		go r.handleConn(conn)
	}
}

func (r *scriptedRelay) handleConn(raw net.Conn) {
	defer r.wg.Done()
	defer func() {
		r.mu.Lock()
		delete(r.conns, raw)
		r.mu.Unlock()
		_ = raw.Close()
	}()
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	first := []byte{0}
	if _, err := io.ReadFull(raw, first); err != nil {
		return
	}
	if first[0] != tlsRecordHandshake {
		r.handleConsumer(raw, first[0])
		return
	}
	r.handlePublisher(raw, first[0])
}

func (r *scriptedRelay) handlePublisher(raw net.Conn, first byte) {
	secure, err := acceptPublisherTransport(raw, r.tlsCfg, first)
	if err != nil {
		return
	}
	if err := serverAuthenticate(secure, r.key, func() bool { return r.ctx.Err() == nil }); err != nil {
		return
	}
	_ = secure.SetDeadline(time.Time{})
	session, err := yamux.Server(secure, multiplexConfig(time.Second, 64))
	if err != nil {
		return
	}
	r.mu.Lock()
	r.sessions[session] = struct{}{}
	r.mu.Unlock()
	defer func() {
		_ = session.Close()
		r.mu.Lock()
		delete(r.sessions, session)
		r.mu.Unlock()
	}()
	for {
		stream, err := session.AcceptStream()
		if err != nil {
			return
		}
		r.wg.Add(1)
		go r.serveStream(stream)
	}
}

func (r *scriptedRelay) serveStream(stream net.Conn) {
	defer r.wg.Done()
	_ = stream.SetDeadline(time.Now().Add(5 * time.Second))
	frame := make([]byte, registrationSize)
	if _, err := io.ReadFull(stream, frame); err != nil || frame[0] != 1 {
		_ = stream.Close()
		return
	}
	var hash [20]byte
	copy(hash[:], frame[1:])
	r.mu.Lock()
	mode := r.modes[hash]
	r.mu.Unlock()
	if mode == scriptDrop {
		_ = stream.Close()
		return
	}
	if mode == scriptRefuse {
		_, _ = stream.Write([]byte{statusRefused})
		_ = stream.Close()
		return
	}
	if _, err := stream.Write([]byte{statusOK}); err != nil {
		_ = stream.Close()
		return
	}
	_ = stream.SetDeadline(time.Time{})
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.modes[hash] == scriptAccept && r.ctx.Err() == nil {
		r.idle[hash] = append(r.idle[hash], stream)
		return
	}
	_ = stream.Close()
}

func (r *scriptedRelay) handleConsumer(raw net.Conn, first byte) {
	prefixed := &prefixedConn{Conn: raw, prefix: []byte{first}}
	handshake, hash, err := readConsumerHandshake(prefixed)
	if err != nil {
		return
	}
	for attempt := 0; attempt < 4; attempt++ {
		stream := r.popIdle(hash)
		if stream == nil {
			return
		}
		_ = stream.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if _, err := stream.Write(handshake); err == nil {
			r.bridge(raw, stream)
			return
		}
		closeStreamNow(stream)
	}
}

func (r *scriptedRelay) hasIdle(hash [20]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.idle[hash]) > 0
}

func (r *scriptedRelay) popIdle(hash [20]byte) net.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.idle[hash]
	if len(list) == 0 {
		return nil
	}
	stream := list[0]
	if len(list) == 1 {
		delete(r.idle, hash)
	} else {
		r.idle[hash] = list[1:]
	}
	return stream
}

func (r *scriptedRelay) bridge(raw net.Conn, stream net.Conn) {
	_ = raw.SetDeadline(time.Time{})
	_ = stream.SetDeadline(time.Time{})
	copyDone := make(chan struct{})
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		_, _ = io.Copy(stream, raw)
		close(copyDone)
	}()
	_, _ = io.Copy(raw, stream)
	closeStreamNow(stream)
	_ = raw.Close()
	<-copyDone
}

func startPublisherEchoAcceptor(t *testing.T, publisher *Publisher) {
	t.Helper()
	var wg sync.WaitGroup
	go func() {
		for {
			conn, err := publisher.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				_ = echoPublisherStream(c)
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = publisher.Close()
		wg.Wait()
	})
}

func echoPublisherStream(conn net.Conn) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	handshake := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(conn, handshake); err != nil {
		return err
	}
	hash := [20]byte{}
	copy(hash[:], handshake[28:48])
	if _, err := conn.Write(peerHandshake(hash, 99)); err != nil {
		return err
	}
	one := []byte{0}
	if _, err := io.ReadFull(conn, one); err != nil {
		return err
	}
	_, err := conn.Write(one)
	return err
}

func waitForPublisherCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", timeout, what)
}

func TestPublisherRouteReadyReflectsLiveRegistrations(t *testing.T) {
	r := newScriptedRelay(t, nil, tls.Certificate{})
	publisher, err := DialPublisher(context.Background(), r.Addr(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	h1 := [20]byte{1, 1, 1}
	h2 := [20]byte{2, 2, 2}
	if err := publisher.RegisterRoutes(context.Background(), [][20]byte{h1, h2}); err != nil {
		t.Fatal(err)
	}
	if !publisher.RouteReady(h1) || !publisher.RouteReady(h2) || publisher.ReadyRoutes() != 2 || publisher.ReadyCount(h2) != 1 {
		t.Fatalf("initial ready routes: h1=%t h2=%t total=%d h2count=%d, want both ready and total 2",
			publisher.RouteReady(h1), publisher.RouteReady(h2), publisher.ReadyRoutes(), publisher.ReadyCount(h2))
	}
	sessionBefore := publisher.live.Load()
	checkH2RefusalOnlyDropsH2(t, r, publisher, sessionBefore, h1, h2)
	checkAllRefusedConnectedWithZeroReady(t, r, publisher, sessionBefore, h1)
}

func checkH2RefusalOnlyDropsH2(t *testing.T, r *scriptedRelay, publisher *Publisher, sessionBefore *yamux.Session, h1, h2 [20]byte) {
	t.Helper()
	r.setMode(h2, scriptRefuse)
	r.dropIdle(h2)
	waitForPublisherCondition(t, 5*time.Second, "h2 route to leave ready state", func() bool {
		return !publisher.RouteReady(h2) && publisher.ReadyCount(h2) == 0
	})
	if !publisher.Connected() || publisher.live.Load() != sessionBefore {
		t.Fatal("refusing h2 disconnected or replaced shared session")
	}
	if !publisher.RouteReady(h1) || publisher.ReadyRoutes() != 1 || publisher.Registered() != 1 {
		t.Fatalf("h1 readiness or total ready count drifted: h1=%t ready=%d registered=%d, want true,1,1",
			publisher.RouteReady(h1), publisher.ReadyRoutes(), publisher.Registered())
	}
}

func checkAllRefusedConnectedWithZeroReady(t *testing.T, r *scriptedRelay, publisher *Publisher, sessionBefore *yamux.Session, h1 [20]byte) {
	t.Helper()
	r.setMode(h1, scriptRefuse)
	r.dropIdle(h1)
	waitForPublisherCondition(t, 5*time.Second, "all routes to enter refusal backoff", func() bool {
		return !publisher.RouteReady(h1) && publisher.ReadyRoutes() == 0
	})
	if !publisher.Connected() || publisher.Registered() != 0 || publisher.ReadyRoutes() != 0 {
		t.Fatalf("all routes in backoff: connected=%t registered=%d ready=%d, want true,0,0",
			publisher.Connected(), publisher.Registered(), publisher.ReadyRoutes())
	}
	if publisher.live.Load() != sessionBefore {
		t.Fatal("route refusals invalidated the shared session")
	}
}

func dialReadyPublisher(t *testing.T, r *scriptedRelay, key []byte, hashes ...[20]byte) (*Publisher, *yamux.Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	publisher, err := DialPublisher(ctx, r.Addr(), key)
	if err != nil {
		t.Fatal(err)
	}
	startPublisherEchoAcceptor(t, publisher)
	if err := publisher.RegisterRoutes(ctx, hashes); err != nil {
		t.Fatalf("initial RegisterRoutes: %v", err)
	}
	session := publisher.live.Load()
	if session == nil {
		t.Fatal("publisher has no live session")
	}
	return publisher, session
}

func requireSessionIntact(t *testing.T, publisher *Publisher, sessionBefore *yamux.Session, wantReady int) {
	t.Helper()
	if !publisher.Connected() || publisher.live.Load() != sessionBefore || sessionBefore.IsClosed() {
		t.Fatal("single route failure disconnected, closed, or replaced the shared yamux session")
	}
	// Claimed streams leave held-idle readiness before their replacement is ACKed
	// and held idle by serveWorkerStreams, so readiness after consumers settles
	// asynchronously rather than at the instant the last echo byte arrives.
	waitForPublisherCondition(t, 5*time.Second, "routes to replenish ready idle streams", func() bool {
		return publisher.ReadyRoutes() == wantReady && publisher.Registered() == wantReady
	})
	if !publisher.Connected() || publisher.live.Load() != sessionBefore || sessionBefore.IsClosed() {
		t.Fatal("single route failure disconnected, closed, or replaced the shared yamux session")
	}
	if publisher.ReadyRoutes() != wantReady || publisher.Registered() != wantReady {
		t.Fatalf("ready/registered = %d/%d, want %d/%d", publisher.ReadyRoutes(), publisher.Registered(), wantReady, wantReady)
	}
}

func requireConsumersClaimed(t *testing.T, r *scriptedRelay, publisher *Publisher, hashes [][20]byte, rounds int) {
	t.Helper()
	for round := 1; round <= rounds; round++ {
		for _, hash := range hashes {
			// Consumer claims replenish asynchronously on the route worker; wait
			// until the replacement idle stream is ACKed and held on both sides so
			// the next consumer never races popIdle on an empty relay idle list.
			waitForPublisherCondition(t, 5*time.Second, "route idle stream replenishment", func() bool {
				return publisher.RouteReady(hash) && r.hasIdle(hash)
			})
			if err := runTestConsumer(r.Addr(), hash, byte(40+round)); err != nil {
				t.Fatalf("consumer round %d for %x failed: %v", round, hash, err)
			}
		}
	}
}

func TestSingleRegistrationFailureDoesNotInvalidateSharedSession(t *testing.T) {
	key := testKey(t)
	r := newScriptedRelay(t, key, tls.Certificate{})
	h1, h2, h3 := [20]byte{0x11}, [20]byte{0x22}, [20]byte{0x33}
	publisher, sessionBefore := dialReadyPublisher(t, r, key, h1, h2)
	defer publisher.Close()

	// A non-errRefused stream drop during initial Register(h3) closes only h3's
	// stream and never touches h1/h2 or their shared session.
	r.setMode(h3, scriptDrop)
	err := publisher.Register(context.Background(), h3)
	if err == nil || errors.Is(err, errRefused) || errors.Is(err, errRouteConflict) {
		t.Fatalf("dropped h3 registration error = %v, want non-refusal stream error", err)
	}
	requireSessionIntact(t, publisher, sessionBefore, 2)
	if !publisher.RouteReady(h1) || !publisher.RouteReady(h2) || publisher.RouteReady(h3) {
		t.Fatalf("unexpected RouteReady after h3 failure: h1=%t h2=%t h3=%t",
			publisher.RouteReady(h1), publisher.RouteReady(h2), publisher.RouteReady(h3))
	}
	requireConsumersClaimed(t, r, publisher, [][20]byte{h1, h2}, 3)
	requireSessionIntact(t, publisher, sessionBefore, 2)
}

func TestPublisherRouteFailureBackoffIsolationAndRecovery(t *testing.T) {
	key := testKey(t)
	r := newScriptedRelay(t, key, tls.Certificate{})
	h1, h2, h3 := [20]byte{0x11}, [20]byte{0x22}, [20]byte{0x33}
	publisher, sessionBefore := dialReadyPublisher(t, r, key, h1, h2, h3)
	defer publisher.Close()

	// h3 loses its idle stream and fails replenishment repeatedly while h1/h2
	// keep serving consumers on the SAME yamux session without reconnect.
	r.setMode(h3, scriptDrop)
	r.dropIdle(h3)
	waitForPublisherCondition(t, 5*time.Second, "h3 replacement to fail into backoff", func() bool {
		return !publisher.RouteReady(h3) && publisher.ReadyCount(h3) == 0
	})
	requireSessionIntact(t, publisher, sessionBefore, 2)
	requireConsumersClaimed(t, r, publisher, [][20]byte{h1, h2}, 3)
	requireSessionIntact(t, publisher, sessionBefore, 2)
	if publisher.RouteReady(h3) {
		t.Fatal("h3 became ready while server still dropping its registrations")
	}

	r.setMode(h3, scriptAccept)
	waitForPublisherCondition(t, 8*time.Second, "h3 to recover on shared session", func() bool {
		return publisher.RouteReady(h3) && publisher.ReadyRoutes() == 3 && publisher.Registered() == 3
	})
	requireSessionIntact(t, publisher, sessionBefore, 3)
}

func TestConsumerReplenishmentDelayedStillIsolatesRoutes(t *testing.T) {
	key := testKey(t)
	r := newScriptedRelay(t, key, tls.Certificate{})
	h1, h2 := [20]byte{0x11}, [20]byte{0x22}
	publisher, sessionBefore := dialReadyPublisher(t, r, key, h1, h2)
	defer publisher.Close()

	// Hold p.mu so replenishment stalls inside getSession after the worker has
	// already released h1's claimed idle stream. The consumer still echoes on the
	// shared session while h1's readiness has not yet been restored.
	publisher.mu.Lock()
	time.AfterFunc(150*time.Millisecond, func() { publisher.mu.Unlock() })

	consumerErr := make(chan error, 1)
	go func() { consumerErr <- runTestConsumer(r.Addr(), h1, 41) }()
	select {
	case err := <-consumerErr:
		if err != nil {
			t.Fatalf("consumer failed while replenishment was delayed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("consumer did not complete while replenishment was delayed")
	}
	if publisher.ReadyCount(h1) != 0 || publisher.ReadyCount(h2) != 1 {
		t.Fatalf("mid-replenishment ready counts = h1:%d h2:%d, want 0 and 1",
			publisher.ReadyCount(h1), publisher.ReadyCount(h2))
	}

	requireConsumersClaimed(t, r, publisher, [][20]byte{h1, h2}, 2)
	requireSessionIntact(t, publisher, sessionBefore, 2)
}

func TestPublisherReconnectsNonDroppedRoutesAfterSessionDeath(t *testing.T) {
	key := testKey(t)
	r := newScriptedRelay(t, key, tls.Certificate{})
	h1, h2, h3 := [20]byte{0x11}, [20]byte{0x22}, [20]byte{0x33}
	publisher, sessionBefore := dialReadyPublisher(t, r, key, h1, h2, h3)
	defer publisher.Close()

	publisher.Drop(h3)
	if publisher.RouteReady(h3) || publisher.ReadyCount(h3) != 0 || publisher.ReadyRoutes() != 2 {
		t.Fatalf("Drop(h3) readiness: h3=%t count=%d total=%d, want false,0,2",
			publisher.RouteReady(h3), publisher.ReadyCount(h3), publisher.ReadyRoutes())
	}
	r.closeTransport()
	waitForPublisherCondition(t, 5*time.Second, "old session to observe TCP death", func() bool {
		return sessionBefore.IsClosed()
	})
	waitForPublisherCondition(t, 10*time.Second, "reconnect with h1 and h2 restored", func() bool {
		return reconnectedWithPair(publisher, sessionBefore, h1, h2)
	})
	if publisher.RouteReady(h3) || publisher.ReadyRoutes() != 2 || publisher.Registered() != 2 {
		t.Fatalf("after reconnect h3 ready or total drifted: h3=%t ready=%d registered=%d",
			publisher.RouteReady(h3), publisher.ReadyRoutes(), publisher.Registered())
	}
	if err := runTestConsumer(r.Addr(), h1, 88); err != nil {
		t.Fatalf("consumer failed after session reconnect: %v", err)
	}
}

func reconnectedWithPair(publisher *Publisher, oldSession *yamux.Session, h1, h2 [20]byte) bool {
	s := publisher.live.Load()
	if s == nil || s == oldSession || s.IsClosed() || !publisher.Connected() {
		return false
	}
	return publisher.RouteReady(h1) && publisher.RouteReady(h2) && publisher.ReadyRoutes() == 2
}

func startFixedCertServer(t *testing.T, cert tls.Certificate, key []byte) *Server {
	t.Helper()
	server, err := Listen(Config{ListenAddr: "127.0.0.1:0", Key: key})
	if err != nil {
		t.Fatal(err)
	}
	server.transport = &tls.Config{
		Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13,
		NextProtos: []string{publisherALPN},
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-done; err != nil {
			t.Errorf("serve fixed cert server: %v", err)
		}
	})
	return server
}

type mitmProbeResult struct {
	handshakeOK bool
	proofs      int
	appBytes    int
}

// countingConn counts plaintext bytes read after TLS handshake from one owner
// goroutine; read by the test only after receiving the probe result channel.
type countingConn struct {
	net.Conn
	readBytes int
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.readBytes += n
	return n, err
}

func startMITMProbe(t *testing.T, cert tls.Certificate, key []byte) (string, <-chan mitmProbeResult) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan mitmProbeResult, 1)
	done := make(chan struct{})
	var rawMu sync.Mutex
	var activeRaw net.Conn
	t.Cleanup(func() {
		_ = listener.Close()
		rawMu.Lock()
		if activeRaw != nil {
			_ = activeRaw.Close()
		}
		rawMu.Unlock()
		<-done
	})
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13,
		NextProtos: []string{publisherALPN},
	}
	go func() {
		defer close(done)
		raw, err := listener.Accept()
		if err != nil {
			results <- mitmProbeResult{}
			return
		}
		rawMu.Lock()
		activeRaw = raw
		rawMu.Unlock()
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
		first := []byte{0}
		if _, err := io.ReadFull(raw, first); err != nil {
			results <- mitmProbeResult{}
			return
		}
		secure := tls.Server(&prefixedConn{Conn: raw, prefix: []byte{first[0]}}, tlsCfg)
		if err := secure.Handshake(); err != nil {
			results <- mitmProbeResult{}
			return
		}
		counted := &countingConn{Conn: secure}
		proofs := 0
		authErr := serverAuthenticate(counted, key, func() bool { proofs++; return true })
		results <- mitmProbeResult{handshakeOK: true, proofs: proofs, appBytes: counted.readBytes}
		if authErr != nil {
			return
		}
		// Keep transport open until client disconnects so DialPublisher returns.
		_, _ = io.Copy(io.Discard, secure)
	}()
	return listener.Addr().String(), results
}

func TestPublisherCertPinEnforced(t *testing.T) {
	key := testKey(t)
	certA, err := ephemeralCertificate()
	if err != nil {
		t.Fatal(err)
	}
	certB, err := ephemeralCertificate()
	if err != nil {
		t.Fatal(err)
	}
	pinA := CertPinFromDER(certA.Certificate[0])
	pinB := CertPinFromDER(certB.Certificate[0])
	serverA := startFixedCertServer(t, certA, key)
	serverB := startFixedCertServer(t, certB, key)
	hash := [20]byte{0x77, 0x88}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	checkCorrectPinWorksEndToEnd(t, ctx, serverA.Addr().String(), key, pinA, hash)
	checkRotationPinListAccepted(t, ctx, serverA.Addr().String(), key, pinB, pinA)
	checkPinMismatchRejected(t, ctx, serverB, key, pinA)
	checkPinRejectionBeforeProof(t, ctx, certB, key, pinA)
	checkUnpinnedDefaultStillWorks(t, ctx, serverB.Addr().String(), key)
}

func checkCorrectPinWorksEndToEnd(t *testing.T, ctx context.Context, addr string, key []byte, pin string, hash [20]byte) {
	t.Helper()
	pinned, err := DialPublisher(ctx, addr, key, PublisherOptions{CertPin: "sha256:" + strings.ToUpper(pin)})
	if err != nil {
		t.Fatalf("correct cert pin refused: %v", err)
	}
	startPublisherEchoAcceptor(t, pinned)
	if err := pinned.Register(ctx, hash); err != nil {
		t.Fatalf("register with pinned relay: %v", err)
	}
	if !pinned.RouteReady(hash) {
		t.Fatal("pinned route not ready after ACK")
	}
	if err := runTestConsumer(addr, hash, 7); err != nil {
		t.Fatalf("consumer transfer over correctly pinned relay failed: %v", err)
	}
	_ = pinned.Close()
}

func checkRotationPinListAccepted(t *testing.T, ctx context.Context, addr string, key []byte, pinB, pinA string) {
	t.Helper()
	multi, err := DialPublisher(ctx, addr, key, PublisherOptions{CertPin: pinB + ", " + pinA})
	if err != nil {
		t.Fatalf("pin list containing server pin refused: %v", err)
	}
	_ = multi.Close()
}

func checkPinMismatchRejected(t *testing.T, ctx context.Context, server *Server, key []byte, pinA string) {
	t.Helper()
	wrongPin, err := DialPublisher(ctx, server.Addr().String(), key, PublisherOptions{CertPin: pinA})
	if wrongPin != nil {
		_ = wrongPin.Close()
		t.Fatal("publisher accepted relay certificate that does not match pin")
	}
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "relay certificate pin mismatch") {
		t.Fatalf("pin mismatch error = %v, want relay certificate pin mismatch", err)
	}
	if !errors.Is(err, ErrCertPinMismatch) {
		t.Fatalf("pin mismatch error %v does not wrap ErrCertPinMismatch", err)
	}
	if sessions := server.Stats().PublisherSessions; sessions != 0 {
		t.Fatalf("pin-mismatched publisher established %d sessions on server", sessions)
	}
}

func checkPinRejectionBeforeProof(t *testing.T, ctx context.Context, certB tls.Certificate, key []byte, pinA string) {
	t.Helper()
	probeAddr, resultCh := startMITMProbe(t, certB, key)
	mitmPub, mitmErr := DialPublisher(ctx, probeAddr, key, PublisherOptions{CertPin: pinA})
	if mitmPub != nil {
		_ = mitmPub.Close()
	}
	if mitmErr == nil {
		t.Fatal("publisher connected to MITM cert B despite pin A")
	}
	probeResult := <-resultCh
	if probeResult.handshakeOK || probeResult.proofs != 0 || probeResult.appBytes != 0 {
		t.Fatalf("MITM probe saw publisher traffic before pin rejection: %+v, want handshake failed and 0 bytes/proofs", probeResult)
	}
	checkUnpinnedProbeSendsProof(t, ctx, certB, key)
}

func checkUnpinnedProbeSendsProof(t *testing.T, ctx context.Context, certB tls.Certificate, key []byte) {
	t.Helper()
	controlAddr, controlCh := startMITMProbe(t, certB, key)
	controlPub, controlErr := DialPublisher(ctx, controlAddr, key)
	if controlErr != nil {
		t.Fatalf("unpinned positive control failed against probe: %v", controlErr)
	}
	controlResult := <-controlCh
	_ = controlPub.Close()
	if !controlResult.handshakeOK || controlResult.proofs != 1 || controlResult.appBytes < 40 {
		t.Fatalf("positive control probe did not observe HMAC proof: %+v", controlResult)
	}
}

func checkUnpinnedDefaultStillWorks(t *testing.T, ctx context.Context, addr string, key []byte) {
	t.Helper()
	unpinned, err := DialPublisher(ctx, addr, key)
	if err != nil {
		t.Fatalf("unpinned default behavior broke: %v", err)
	}
	_ = unpinned.Close()
}

func invalidCertPinSamples(pinHex string) []string {
	return []string{
		"not-hex", "zzzz", pinHex[:62], pinHex + "00", "sha256:", "sha256:abcd",
		pinHex + ",", "," + pinHex, strings.Repeat("g", 64),
	}
}

func TestCertPinFormatValidation(t *testing.T) {
	cert, err := ephemeralCertificate()
	if err != nil {
		t.Fatal(err)
	}
	pinHex := CertPinFromDER(cert.Certificate[0])
	valid := []string{"", pinHex, strings.ToUpper(pinHex), "sha256:" + pinHex, " " + pinHex + ", sha256:" + pinHex + " "}
	for _, value := range valid {
		if _, err := ParseCertPins(value); err != nil {
			t.Errorf("ParseCertPins(%q) unexpected error: %v", value, err)
		}
	}
	pins, err := ParseCertPins(pinHex + ", sha256:" + pinHex)
	if err != nil || len(pins) != 1 || len(pins[0]) != sha256.Size {
		t.Fatalf("duplicate pins not deduplicated to one 32-byte pin: len=%d err=%v", len(pins), err)
	}
	for _, bad := range invalidCertPinSamples(pinHex) {
		if _, err := ParseCertPins(bad); err == nil {
			t.Errorf("ParseCertPins(%q) accepted malformed pin", bad)
		}
	}
}

func TestPublisherCertPinRejectedBeforeDial(t *testing.T) {
	cert, err := ephemeralCertificate()
	if err != nil {
		t.Fatal(err)
	}
	pinHex := CertPinFromDER(cert.Certificate[0])
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var accepts atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	for _, bad := range invalidCertPinSamples(pinHex) {
		p, err := DialPublisher(context.Background(), listener.Addr().String(), nil, PublisherOptions{CertPin: bad})
		if p != nil {
			_ = p.Close()
		}
		if err == nil {
			t.Errorf("DialPublisher(CertPin=%q) did not fail validation before dialing", bad)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := accepts.Load(); got != 0 {
		t.Fatalf("invalid cert pins triggered %d TCP dials, want 0", got)
	}
}
