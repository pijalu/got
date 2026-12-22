// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"context"
	"errors"
	"io"
	"net"
	"runtime"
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
		testExclusiveRouteConflictRelease(t, Config{MaxPublishersPerIP: 64, MaxPublishers: 128})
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

func TestPublisherSessionsCappedAndDecrementedOnDisconnect(t *testing.T) {
	t.Run("loopback per-IP cap and clean/abrupt decrement", func(t *testing.T) {
		testPublisherSessionCapLoopback(t)
	})
	t.Run("global cap across synthetic IPs", func(t *testing.T) {
		testPublisherSessionGlobalCapIPs(t)
	})
}

func testPublisherSessionCapLoopback(t *testing.T) {
	server := startTestServer(t, Config{MaxPublishersPerIP: 3, MaxPublishers: 10})
	addr := server.Addr().String()

	s0, _ := mustPublisherYamux(t, addr)
	s1, _ := mustPublisherYamux(t, addr)
	_, _ = mustPublisherYamux(t, addr)
	if _, _, err := openPublisherYamux(addr, "127.0.0.1", nil); err == nil {
		t.Fatal("4th publisher session from one IP succeeded above MaxPublishersPerIP=3")
	} else if !errors.Is(err, errRefused) {
		t.Fatalf("4th per-IP session error = %v, want errRefused", err)
	}
	if got := server.Stats().PublisherSessions; got != 3 {
		t.Fatalf("live publisher sessions = %d, want 3", got)
	}

	_ = s0.Close()
	waitForServerCondition(t, 2*time.Second, "live session gauge decrement after clean close to 2", func() bool {
		return server.Stats().PublisherSessions == 2
	})

	_, rawAbrupt := mustPublisherYamux(t, addr)
	waitForServerCondition(t, 2*time.Second, "live session gauge back to 3", func() bool {
		return server.Stats().PublisherSessions == 3
	})
	rawAbrupt.SetLinger(0)
	_ = rawAbrupt.Close()
	waitForServerCondition(t, 2*time.Second, "live session gauge decrement after abrupt RST to 2", func() bool {
		return server.Stats().PublisherSessions == 2
	})
	_ = s1.Close()
	_, _ = mustPublisherYamux(t, addr)
}

func testPublisherSessionGlobalCapIPs(t *testing.T) {
	server := startTestServer(t, Config{MaxPublishers: 5, MaxPublishersPerIP: 2})
	for i := 1; i <= 3; i++ {
		host := net.IPv4(10, 0, 0, byte(i)).String()
		if !server.beginPublisherSession(host) {
			t.Fatalf("session %d on new IP %s refused below MaxPublishers=5", i, host)
		}
	}
	if !server.beginPublisherSession("10.0.0.1") {
		t.Fatal("2nd session on 10.0.0.1 refused below per-IP 2 and global 5")
	}
	if server.beginPublisherSession("10.0.0.1") {
		t.Fatal("3rd session on 10.0.0.1 succeeded above MaxPublishersPerIP=2")
	}
	if !server.beginPublisherSession("10.0.0.4") {
		t.Fatal("5th global session refused below MaxPublishers=5")
	}
	if server.beginPublisherSession("10.0.0.99") {
		t.Fatal("6th global session succeeded above MaxPublishers=5")
	}
	server.endPublisherSession("10.0.0.1")
	server.endPublisherSession("10.0.0.2")
	if server.publisherSessionCount() != 3 {
		t.Fatalf("publisherSessionCount after end = %d, want 3", server.publisherSessionCount())
	}
}

func TestConsumerIdleTimeoutReleasesActiveSlotsAndPerIPLimit(t *testing.T) {
	t.Run("per-IP active cap and idle timeout release", func(t *testing.T) {
		testConsumerPerIPAndIdleTimeout(t)
	})
	t.Run("global MaxActive still enforced", func(t *testing.T) {
		testConsumerGlobalActiveCap(t)
	})
	t.Run("setup slots held across claimRoute wait", func(t *testing.T) {
		testSetupHeldAcrossClaimRoute(t)
	})
}

func testConsumerPerIPAndIdleTimeout(t *testing.T) {
	server := startTestServer(t, Config{
		ConsumerIdleTimeout: 400 * time.Millisecond, MaxActive: 4, MaxActivePerIP: 2,
	})
	addr := server.Addr().String()
	psess, _ := mustPublisherYamux(t, addr)
	hash := [20]byte{0x44, 1}

	holdSilent := func(peer byte, wantActive int) net.Conn {
		mustRegisterStream(t, psess, hash)
		waitForServerCondition(t, 2*time.Second, "ready idle route before claim", func() bool {
			_, idle := routeHolderAndIdleCount(server, hash)
			return idle >= 1
		})
		conn := dialConsumerFromIP(t, addr, "127.0.0.1", hash, peer)
		waitForActiveRelays(t, server, wantActive)
		return conn
	}
	baseGoroutines := runtime.NumGoroutine()

	c1 := holdSilent(1, 1)
	c2 := holdSilent(2, 2)
	// 3rd from same IP: MaxActivePerIP=2 binds even though MaxActive=4 is not full.
	mustRegisterStream(t, psess, hash)
	c3 := dialConsumerFromIP(t, addr, "127.0.0.1", hash, 3)
	requireConsumerClosed(t, c3, time.Second)
	if got := server.Stats().ActiveRelays; got != 2 {
		t.Fatalf("3rd same-IP consumer changed ActiveRelays to %d, want 2 (MaxActivePerIP=2)", got)
	}

	requireConsumerClosed(t, c1, 3*time.Second)
	requireConsumerClosed(t, c2, 3*time.Second)
	waitForServerCondition(t, 3*time.Second, "ActiveRelays back to 0 after idle timeout", func() bool {
		return server.Stats().ActiveRelays == 0
	})
	waitForServerCondition(t, 3*time.Second, "consumer watchdog/copy goroutines to exit", func() bool {
		return runtime.NumGoroutine() <= baseGoroutines+5
	})
	requireActiveTransferSurvivesIdleTimeout(t, server, psess)
}

func testConsumerGlobalActiveCap(t *testing.T) {
	server := startTestServer(t, Config{
		ConsumerIdleTimeout: 5 * time.Second, MaxActive: 2, MaxActivePerIP: 10,
	})
	addr := server.Addr().String()
	psess, _ := mustPublisherYamux(t, addr)
	hash := [20]byte{0x45, 1}
	mustRegisterStream(t, psess, hash)
	_ = dialConsumerFromIP(t, addr, "127.0.0.1", hash, 1)
	waitForActiveRelays(t, server, 1)
	mustRegisterStream(t, psess, hash)
	_ = dialConsumerFromIP(t, addr, "127.0.0.1", hash, 2)
	waitForActiveRelays(t, server, 2)
	c3 := dialConsumerFromIP(t, addr, "127.0.0.1", hash, 3)
	requireConsumerClosed(t, c3, time.Second)
	if got := server.Stats().ActiveRelays; got != 2 {
		t.Fatalf("global MaxActive=2 exceeded: ActiveRelays = %d", got)
	}
}

func requireActiveTransferSurvivesIdleTimeout(t *testing.T, server *Server, psess *yamux.Session) {
	t.Helper()
	hash := [20]byte{0x44, 99}
	liveStream := mustRegisterStream(t, psess, hash)
	consumer := dialConsumerFromIP(t, server.Addr().String(), "127.0.0.1", hash, 42)
	_ = consumer.SetDeadline(time.Now().Add(5 * time.Second))
	_ = liveStream.SetDeadline(time.Now().Add(5 * time.Second))
	handshake := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(liveStream, handshake); err != nil {
		t.Fatalf("publisher side read handshake: %v", err)
	}
	if _, err := liveStream.Write(peerHandshake(hash, 43)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(consumer, make([]byte, btHandshakeSize)); err != nil {
		t.Fatalf("consumer read handshake response: %v", err)
	}
	// Exchange bytes every 50ms for 1.5s (~4x the 400ms idle timeout): an idle
	// timeout must never cut off a stream with live traffic in either direction.
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		payload := []byte("ping-1234567890")
		if _, err := consumer.Write(payload); err != nil {
			t.Fatalf("active consumer write: %v", err)
		}
		got := make([]byte, len(payload))
		if _, err := io.ReadFull(liveStream, got); err != nil {
			t.Fatalf("active publisher-side read: %v", err)
		}
		if _, err := liveStream.Write(got); err != nil {
			t.Fatalf("active publisher-side write: %v", err)
		}
		if _, err := io.ReadFull(consumer, got); err != nil {
			t.Fatalf("active consumer read: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = consumer.Close()
	_ = liveStream.Close()
	waitForServerCondition(t, 3*time.Second, "ActiveRelays back to 0 after active close", func() bool {
		return server.Stats().ActiveRelays == 0
	})
}

func testSetupHeldAcrossClaimRoute(t *testing.T) {
	server := startTestServer(t, Config{
		SetupTimeout: 2 * time.Second, MaxSetupPerIP: 2, MaxActivePerIP: 10, MaxActive: 20,
	})
	addr := server.Addr().String()
	psess, _ := mustPublisherYamux(t, addr)
	hash := [20]byte{0x55, 1}
	mustRegisterStream(t, psess, hash)
	waitForIdleRegistrations(t, server, 1)

	_ = dialConsumerFromIP(t, addr, "127.0.0.1", hash, 1)
	waitForActiveRelays(t, server, 1)
	_ = dialConsumerFromIP(t, addr, "127.0.0.1", hash, 2)
	_ = dialConsumerFromIP(t, addr, "127.0.0.1", hash, 3)
	waitForActiveRelays(t, server, 3)

	fourth := dialConsumerFromIP(t, addr, "127.0.0.1", hash, 4)
	requireConsumerClosed(t, fourth, 800*time.Millisecond)
}

func TestIdleCapsAreGlobalAcrossSessions(t *testing.T) {
	t.Run("per-IP idle shared across sessions on one IP", func(t *testing.T) {
		server := startTestServer(t, Config{MaxIdle: 5, MaxIdlePerPublisher: 3})
		addr := server.Addr().String()
		s1, _ := mustPublisherYamux(t, addr)
		s2, _ := mustPublisherYamux(t, addr)

		for i := byte(1); i <= 3; i++ {
			mustRegisterStream(t, s1, [20]byte{0x10, i})
		}
		requireRegistrationStatus(t, s2, [20]byte{0x20, 1}, statusRefused)
		if got := server.Stats().IdleRegistrations; got != 3 {
			t.Fatalf("cross-session per-IP idle exceeded cap: %d, want 3", got)
		}

		_ = s1.Close()
		waitForIdleRegistrations(t, server, 0)
		for i := byte(1); i <= 3; i++ {
			mustRegisterStream(t, s2, [20]byte{0x20, i})
		}
		requireRegistrationStatus(t, s2, [20]byte{0x20, 4}, statusRefused)
		if got := server.Stats().IdleRegistrations; got != 3 {
			t.Fatalf("per-IP idle cap drifted: %d, want 3", got)
		}
	})
	t.Run("global idle across synthetic IPs and exact decrement", func(t *testing.T) {
		server := startTestServer(t, Config{MaxIdle: 5, MaxIdlePerPublisher: 3})
		p1 := &publisherSession{server: server, host: "10.0.0.1", regs: make(map[*registration]struct{})}
		p2 := &publisherSession{server: server, host: "10.0.0.2", regs: make(map[*registration]struct{})}
		addSynthetic := func(p *publisherSession, tag byte) *registration {
			reg := &registration{server: server, publisher: p, hash: [20]byte{tag}, stream: &net.TCPConn{}, done: make(chan struct{})}
			server.mu.Lock()
			_, err := server.installRegistrationLocked(reg)
			server.mu.Unlock()
			if err != nil {
				t.Fatalf("synthetic idle add %d failed: %v", tag, err)
			}
			return reg
		}
		for i := byte(1); i <= 3; i++ {
			addSynthetic(p1, i)
		}
		// p1 at per-IP/session cap 3; p2 (other IP) adds 2 more to reach global 5.
		addSynthetic(p2, 10)
		r2 := addSynthetic(p2, 11)
		if server.Stats().IdleRegistrations != 5 {
			t.Fatalf("synthetic global idle = %d, want 5", server.Stats().IdleRegistrations)
		}
		p3 := &publisherSession{server: server, host: "10.0.0.3", regs: make(map[*registration]struct{})}
		reg := &registration{server: server, publisher: p3, hash: [20]byte{99}, stream: &net.TCPConn{}, done: make(chan struct{})}
		server.mu.Lock()
		_, err := server.installRegistrationLocked(reg)
		server.mu.Unlock()
		if err == nil || server.Stats().IdleRegistrations != 5 {
			t.Fatalf("global idle cap 5 not enforced: err=%v idle=%d", err, server.Stats().IdleRegistrations)
		}
		// Removing idle registration decrements global and per-IP idle counters.
		server.removeRegistration(r2)
		server.removeRegistration(r2)
		if server.Stats().IdleRegistrations != 4 || server.idlePerIPCount("10.0.0.2") != 1 {
			t.Fatalf("idle counters after remove: global=%d perIP=%d, want 4/1",
				server.Stats().IdleRegistrations, server.idlePerIPCount("10.0.0.2"))
		}
	})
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
	waitForServerCondition(t, 3*time.Second, "victim route release", func() bool {
		holders, idle := routeHolderAndIdleCount(server, hash)
		return holders == 0 && idle == 0
	})
	if err := att.Register(context.Background(), hash); err != nil {
		t.Fatalf("register after conflict released: %v", err)
	}
	if got := att.RouteConflicts(); got != 0 {
		t.Fatalf("RouteConflicts after recovery = %d, want 0", got)
	}
}
