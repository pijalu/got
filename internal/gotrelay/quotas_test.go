// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"errors"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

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
		testIdlePerIPSharedAcrossSessions(t)
	})
	t.Run("global idle across synthetic IPs and exact decrement", func(t *testing.T) {
		testIdleGlobalAcrossIPs(t)
	})
}

func testIdlePerIPSharedAcrossSessions(t *testing.T) {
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
}

func mustSyntheticIdle(t *testing.T, server *Server, p *publisherSession, tag byte) *registration {
	t.Helper()
	reg := &registration{server: server, publisher: p, hash: [20]byte{tag}, stream: &net.TCPConn{}, done: make(chan struct{})}
	server.mu.Lock()
	_, err := server.installRegistrationLocked(reg)
	server.mu.Unlock()
	if err != nil {
		t.Fatalf("synthetic idle add %d failed: %v", tag, err)
	}
	return reg
}

func testIdleGlobalAcrossIPs(t *testing.T) {
	server := startTestServer(t, Config{MaxIdle: 5, MaxIdlePerPublisher: 3})
	p1 := &publisherSession{server: server, host: "10.0.0.1", regs: make(map[*registration]struct{})}
	p2 := &publisherSession{server: server, host: "10.0.0.2", regs: make(map[*registration]struct{})}
	for i := byte(1); i <= 3; i++ {
		mustSyntheticIdle(t, server, p1, i)
	}
	// p1 at per-IP/session cap 3; p2 (other IP) adds 2 more to reach global 5.
	mustSyntheticIdle(t, server, p2, 10)
	r2 := mustSyntheticIdle(t, server, p2, 11)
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
}
