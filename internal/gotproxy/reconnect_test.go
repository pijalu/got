// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"context"
	"testing"
	"time"
)

func TestPublisherReconnectsOneSessionForAllHeldHashes(t *testing.T) {
	key := testKey(t)
	first, err := Listen(Config{ListenAddr: "127.0.0.1:0", Key: key})
	if err != nil {
		t.Fatal(err)
	}
	firstDone := make(chan error, 1)
	go func() { firstDone <- first.Serve(context.Background()) }()
	publisher, err := DialPublisher(context.Background(), first.Addr().String(), key)
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer publisher.Close()
	hashes := [][20]byte{{1, 1, 1}, {2, 2, 2}}
	for _, hash := range hashes {
		if err := publisher.Register(context.Background(), hash); err != nil {
			t.Fatal(err)
		}
	}
	endpoint := first.Addr().String()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	second, err := Listen(Config{ListenAddr: endpoint, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	secondDone := make(chan error, 1)
	go func() { secondDone <- second.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = second.Close()
		if err := <-secondDone; err != nil {
			t.Error(err)
		}
	})
	waitForProxyRoutes(t, second, hashes)
	if got := publisher.Registered(); got != len(hashes) {
		t.Fatalf("registered hashes = %d, want %d", got, len(hashes))
	}
	second.mu.Lock()
	connections := len(second.conns)
	second.mu.Unlock()
	if connections != 1 {
		t.Fatalf("two held hashes used %d publisher TCP sessions, want 1", connections)
	}
	consumer := dialConsumer(t, endpoint, hashes[1])
	defer consumer.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = accepted.Close()
}

func waitForProxyRoutes(t *testing.T, server *Server, hashes [][20]byte) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		server.mu.Lock()
		ready := true
		for _, hash := range hashes {
			if route := server.routes[hash]; route == nil || len(route.idle) == 0 {
				ready = false
			}
		}
		server.mu.Unlock()
		if ready {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("publisher did not re-register after proxy restart")
}
