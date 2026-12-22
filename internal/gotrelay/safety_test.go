// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func openPublisherYamux(addr, localIP string, key []byte) (*yamux.Session, *net.TCPConn, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	if localIP != "" {
		dialer.LocalAddr = &net.TCPAddr{IP: net.ParseIP(localIP)}
	}
	conn, err := dialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	raw, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		return nil, nil, errors.New("publisher test dial did not return TCP")
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	secure, err := dialPublisherTransport(context.Background(), conn)
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	if err := clientAuthenticate(secure, key); err != nil {
		_ = secure.Close()
		return nil, nil, err
	}
	_ = secure.SetDeadline(time.Time{})
	session, err := yamux.Client(secure, multiplexConfig(time.Second, 256))
	if err != nil {
		_ = secure.Close()
		return nil, nil, err
	}
	return session, raw, nil
}

func mustPublisherYamux(t *testing.T, addr string) (*yamux.Session, *net.TCPConn) {
	t.Helper()
	return mustPublisherYamuxFromIP(t, addr, "127.0.0.1", nil)
}

func mustPublisherYamuxFromIP(t *testing.T, addr, localIP string, key []byte) (*yamux.Session, *net.TCPConn) {
	t.Helper()
	session, raw, err := openPublisherYamux(addr, localIP, key)
	if err != nil {
		t.Fatalf("open publisher session from %q: %v", localIP, err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		_ = raw.Close()
	})
	return session, raw
}

func openRegistrationStream(session *yamux.Session, hash [20]byte) (net.Conn, byte, error) {
	stream, err := session.OpenStream()
	if err != nil {
		return nil, statusRefused, err
	}
	_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := stream.Write(registrationFrame(hash)); err != nil {
		_ = stream.Close()
		return nil, statusRefused, err
	}
	var status [1]byte
	if _, err := io.ReadFull(stream, status[:]); err != nil {
		_ = stream.Close()
		return nil, statusRefused, err
	}
	if status[0] != statusOK {
		_ = stream.Close()
		return nil, status[0], nil
	}
	_ = stream.SetDeadline(time.Time{})
	return stream, status[0], nil
}

func mustRegisterStream(t *testing.T, session *yamux.Session, hash [20]byte) net.Conn {
	t.Helper()
	stream, status, err := openRegistrationStream(session, hash)
	if err != nil || status != statusOK {
		t.Fatalf("register %x: status=%d err=%v", hash, status, err)
	}
	t.Cleanup(func() { _ = stream.Close() })
	return stream
}

func requireRegistrationStatus(t *testing.T, session *yamux.Session, hash [20]byte, want byte) {
	t.Helper()
	stream, status, err := openRegistrationStream(session, hash)
	if err != nil {
		t.Fatalf("register %x: %v (want status %d)", hash, err, want)
	}
	if stream != nil {
		_ = stream.Close()
	}
	if status != want {
		t.Fatalf("register %x status = %d, want %d", hash, status, want)
	}
}

func waitForServerCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", timeout, what)
}

func routeHolderAndIdleCount(server *Server, hash [20]byte) (holders, idle int) {
	server.mu.Lock()
	defer server.mu.Unlock()
	r := server.routes[hash]
	if r == nil {
		return 0, 0
	}
	return len(r.holders), len(r.idle)
}

func dialConsumerFromIP(t *testing.T, addr, localIP string, hash [20]byte, peer byte) net.Conn {
	t.Helper()
	dialer := net.Dialer{Timeout: 2 * time.Second}
	if localIP != "" {
		dialer.LocalAddr = &net.TCPAddr{IP: net.ParseIP(localIP)}
	}
	conn, err := dialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("dial consumer from %s: %v", localIP, err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(peerHandshake(hash, peer)); err != nil {
		_ = conn.Close()
		t.Fatalf("write consumer handshake: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func requireConsumerClosed(t *testing.T, conn net.Conn, maxWait time.Duration) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(maxWait))
	start := time.Now()
	_, err := conn.Read(make([]byte, 1))
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("refused/idle consumer remained open")
	}
	if elapsed > maxWait {
		t.Fatalf("consumer close took %s, want under %s", elapsed, maxWait)
	}
}

func TestPublicRelayRefusesSecondPublisherRouteConflict(t *testing.T) {
	t.Run("exclusive default refuses 20 attackers and releases on close", func(t *testing.T) {
		testExclusiveRouteConflictRelease(t, Config{
			MaxPublishersPerIP: 64, MaxPublishers: 128, MaxSetupPerIP: 64, MaxActivePerIP: 64,
		})
	})
	t.Run("AllowSharedRoutes opts into shared holders", func(t *testing.T) {
		testSharedRouteOptIn(t, Config{AllowSharedRoutes: true})
	})
	t.Run("same publisher session may refresh idle stream", func(t *testing.T) {
		server := startTestServer(t, Config{})
		session, _ := mustPublisherYamux(t, server.Addr().String())
		hash := [20]byte{5, 5, 5}
		first := mustRegisterStream(t, session, hash)
		second := mustRegisterStream(t, session, hash)
		defer first.Close()
		defer second.Close()
		waitForIdleRegistrations(t, server, 1)
	})
	t.Run("private relay also exclusive by default", func(t *testing.T) {
		key := testKey(t)
		server := startTestServer(t, Config{Key: key})
		victim := dialTestPublisher(t, server, key)
		attacker := dialTestPublisher(t, server, key)
		hash := [20]byte{9, 9, 9}
		registerTestHash(t, victim, hash)
		err := attacker.Register(context.Background(), hash)
		if !errors.Is(err, errRouteConflict) {
			t.Fatalf("second private publisher Register error = %v, want errRouteConflict", err)
		}
	})
}

func testExclusiveRouteConflictRelease(t *testing.T, cfg Config) {
	server := startTestServer(t, cfg)
	addr := server.Addr().String()
	hash := [20]byte{0xde, 0xad, 0xbe, 0xef}
	victim := dialTestPublisher(t, server, nil)
	registerTestHash(t, victim, hash)
	waitForIdleRegistrations(t, server, 1)

	attackerSessions := make([]*yamux.Session, 20)
	for i := range attackerSessions {
		session, _ := mustPublisherYamux(t, addr)
		attackerSessions[i] = session
		requireRegistrationStatus(t, session, hash, statusRouteConflict)
	}
	if got := server.Stats().IdleRegistrations; got != 1 {
		t.Fatalf("attacker registrations added idle routes: IdleRegistrations = %d, want 1", got)
	}

	att := dialTestPublisher(t, server, nil)
	err := att.Register(context.Background(), hash)
	if !errors.Is(err, errRouteConflict) || errors.Is(err, errRefused) {
		t.Fatalf("attacker Publisher.Register error = %v, want distinct errRouteConflict", err)
	}
	requireVictimServesConsumers(t, victim, server, hash)
	_ = att.Close()
	_ = victim.Close()
	waitForServerCondition(t, 3*time.Second, "victim ownership release", func() bool {
		holders, idle := routeHolderAndIdleCount(server, hash)
		return holders == 0 && idle == 0
	})

	replacement := mustRegisterStream(t, attackerSessions[0], hash)
	consumer := dialConsumer(t, addr, hash)
	defer consumer.Close()
	handshake := make([]byte, btHandshakeSize)
	_ = replacement.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(replacement, handshake); err != nil {
		t.Fatalf("new holder did not receive consumer handshake after release: %v", err)
	}
	if _, err := replacement.Write(peerHandshake(hash, 2)); err != nil {
		t.Fatal(err)
	}
	response := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(consumer, response); err != nil {
		t.Fatalf("consumer did not receive new holder response: %v", err)
	}
}

func requireVictimServesConsumers(t *testing.T, victim *Publisher, server *Server, hash [20]byte) {
	t.Helper()
	consumers, errs := startTestConsumers(server.Addr().String(), [][20]byte{hash}, 20)
	for range 20 {
		accepted := acceptWithin(t, victim, errs, acceptBound)
		serveTestConsumer(t, accepted)
	}
	consumers.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("consumer failed: %v", err)
	}
}

func testSharedRouteOptIn(t *testing.T, cfg Config) {
	server := startTestServer(t, cfg)
	hash := [20]byte{8, 8, 8}
	first := dialTestPublisher(t, server, nil)
	second := dialTestPublisher(t, server, nil)
	registerTestHash(t, first, hash)
	if err := second.Register(context.Background(), hash); err != nil {
		t.Fatalf("AllowSharedRoutes second publisher refused: %v", err)
	}
	waitForIdleRegistrations(t, server, 2)
	server.mu.Lock()
	holders := len(server.routes[hash].holders)
	server.mu.Unlock()
	if holders != 2 {
		t.Fatalf("shared route holders = %d, want 2", holders)
	}
}

func TestPublisherConflictBackoffAndRecovery(t *testing.T) {
	server := startTestServer(t, Config{})
	addr := server.Addr().String()
	hash := [20]byte{0x66, 0x77}
	vsess, _ := mustPublisherYamux(t, addr)
	mustRegisterStream(t, vsess, hash)

	att := dialTestPublisher(t, server, nil)
	err := att.Register(context.Background(), hash)
	if !errors.Is(err, errRouteConflict) {
		t.Fatalf("initial conflict error = %v, want errRouteConflict", err)
	}
	if !att.Connected() {
		t.Fatal("route conflict invalidated the shared publisher session")
	}
	if got := att.RouteConflicts(); got != 1 {
		t.Fatalf("RouteConflicts after initial conflict = %d, want 1", got)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if stream := att.replenish(ctx, hash, false); stream != nil {
		_ = stream.Close()
		t.Fatal("conflicted replenish succeeded while victim still holds route")
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("conflicted replenish returned in %s, want ctx-bounded backoff wait", elapsed)
	}
	if got := att.RouteConflicts(); got != 1 {
		t.Fatalf("RouteConflicts after repeated retries = %d, want still 1", got)
	}
	_ = vsess.Close()
	waitForServerCondition(t, 5*time.Second, "automatic conflict recovery after holder disconnect", func() bool {
		return att.RouteConflicts() == 0 && att.Registered() == 1
	})
	requireRegistrationStatus(t, mustExtraPublisherSession(t, addr), hash, statusRouteConflict)
}

func mustExtraPublisherSession(t *testing.T, addr string) *yamux.Session {
	t.Helper()
	session, _ := mustPublisherYamux(t, addr)
	return session
}

func TestPublisherRegisterRoutesKeepsHealthyRoutesOnPartialConflict(t *testing.T) {
	server := startTestServer(t, Config{})
	hashA := [20]byte{0x31, 0x01}
	hashB := [20]byte{0x32, 0x02}
	vsess, _ := mustPublisherYamux(t, server.Addr().String())
	mustRegisterStream(t, vsess, hashB)
	waitForServerCondition(t, 3*time.Second, "victim idle route ready", func() bool {
		_, idle := routeHolderAndIdleCount(server, hashB)
		return idle == 1
	})

	att := dialTestPublisher(t, server, nil)
	err := att.RegisterRoutes(context.Background(), [][20]byte{hashA, hashB})
	if !errors.Is(err, errRouteConflict) {
		t.Fatalf("partial conflict RegisterRoutes error = %v, want errRouteConflict", err)
	}
	if !att.Connected() {
		t.Fatal("partial conflict closed shared publisher session")
	}
	if got := att.Registered(); got != 1 {
		t.Fatalf("Registered after partial conflict = %d, want 1 healthy sibling route", got)
	}
	if got := att.RouteConflicts(); got != 1 {
		t.Fatalf("RouteConflicts after partial conflict = %d, want 1", got)
	}
	requireRegistrationStatus(t, mustExtraPublisherSession(t, server.Addr().String()), hashA, statusRouteConflict)
	requireRegistrationStatus(t, mustExtraPublisherSession(t, server.Addr().String()), hashB, statusRouteConflict)

	_ = vsess.Close()
	waitForServerCondition(t, 5*time.Second, "automatic partial-conflict recovery", func() bool {
		return att.RouteConflicts() == 0 && att.Registered() == 2
	})
}
