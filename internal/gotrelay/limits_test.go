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

func TestAuthenticatedPublisherReleasesSetupSlot(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key, MaxSetupPerIP: 1})
	_ = dialTestPublisher(t, server, key)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// The server releases the setup slot after writing the auth reply, so under
	// runner load the second dial can arrive a few goroutine ticks before the
	// first session's releaseSetup runs. Retry within the 2s budget: a session
	// that truly retains its slot keeps refusing every retry and still fails.
	var second *Publisher
	var err error
	for {
		second, err = DialPublisher(ctx, server.Addr().String(), key)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("authenticated publisher retained the only per-IP setup slot: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer second.Close()
}

func TestRegistrationLimitsRefuseExcessIdleStreams(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{name: "global", cfg: Config{MaxIdle: 1, MaxIdlePerPublisher: 2}},
		{name: "per publisher", cfg: Config{MaxIdle: 2, MaxIdlePerPublisher: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := testKey(t)
			tc.cfg.Key = key
			server := startTestServer(t, tc.cfg)
			publisher := dialTestPublisher(t, server, key)
			registerTestHash(t, publisher, [20]byte{1})
			err := publisher.Register(context.Background(), [20]byte{2})
			if !errors.Is(err, errRefused) {
				t.Fatalf("second registration error = %v, want refusal", err)
			}
			if got := server.Stats().IdleRegistrations; got != 1 {
				t.Fatalf("idle registrations = %d, want 1", got)
			}
		})
	}
}

func TestStalledRegistrationSetupIsBounded(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key, MaxIdle: 1, MaxIdlePerPublisher: 1})
	conn := testPublisherConn(t, server.Addr().String())
	if err := clientAuthenticate(conn, key); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Time{})
	session, err := yamux.Client(conn, multiplexConfig(time.Second, 8))
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	writeTestRegistration(t, session, [20]byte{1})
	stalled, err := session.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	waitForPendingRegistrations(t, server, 1)
	excess, err := session.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	defer excess.Close()
	_ = excess.SetReadDeadline(time.Now().Add(time.Second))
	if err := readStatus(excess, "excess stalled registration"); !errors.Is(err, errRefused) {
		t.Fatalf("excess stalled registration error = %v, want immediate refusal", err)
	}
}

func writeTestRegistration(t *testing.T, session *yamux.Session, hash [20]byte) {
	t.Helper()
	stream, err := session.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, registrationSize)
	frame[0] = 1
	copy(frame[1:], hash[:])
	if _, err := stream.Write(frame); err != nil {
		t.Fatal(err)
	}
	if err := readStatus(stream, "test registration"); err != nil {
		t.Fatal(err)
	}
}

func TestActiveRelayLimitRefusesSecondConsumer(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key, MaxActive: 1})
	publisher := dialTestPublisher(t, server, key)
	hash := [20]byte{3, 2, 1}
	registerTestHash(t, publisher, hash)
	first := dialConsumer(t, server.Addr().String(), hash)
	defer first.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	if _, err := io.ReadFull(accepted, make([]byte, btHandshakeSize)); err != nil {
		t.Fatal(err)
	}
	waitForActiveRelays(t, server, 1)
	second := dialConsumer(t, server.Addr().String(), hash)
	defer second.Close()
	if _, err := second.Read(make([]byte, 1)); err == nil {
		t.Fatal("consumer beyond the active relay limit remained open")
	}
}

func TestSlowSetupTimesOutAndReleasesCapacity(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{
		Key: key, SetupTimeout: 100 * time.Millisecond, MaxSetup: 1, MaxSetupPerIP: 1,
	})
	conn, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if publisher, err := DialPublisher(ctx, server.Addr().String(), key); err == nil {
		publisher.Close()
		t.Fatal("slow connection did not occupy the global setup slot")
	}
	time.Sleep(200 * time.Millisecond)
	publisher, err := DialPublisher(ctx, server.Addr().String(), key)
	if err != nil {
		t.Fatalf("timed-out setup slot was not released: %v", err)
	}
	defer publisher.Close()
}

func waitForPendingRegistrations(t *testing.T, server *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if server.Stats().PendingRegistrations == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("pending registrations = %d, want %d", server.Stats().PendingRegistrations, want)
}

func waitForIdleRegistrations(t *testing.T, server *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if server.Stats().IdleRegistrations == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("idle registrations = %d, want %d", server.Stats().IdleRegistrations, want)
}

func waitForActiveRelays(t *testing.T, server *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if server.Stats().ActiveRelays == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("active relays = %d, want %d", server.Stats().ActiveRelays, want)
}
