// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/credentials"
)

// tlsListenerHarness wires a capped countedListener and the remote TLS
// ServerHandshake wrapper against loopback TLS material, with a client
// handshake helper and an accept/handshake loop handing secured server
// connections to the test. It mirrors gRPC's concurrent per-connection
// ServerHandshake goroutines without changing what the tests assert.
type tlsListenerHarness struct {
	addr     string
	listener *countedListener
	caPath   string
	pool     *x509.CertPool
	accepted chan net.Conn
	ctx      context.Context
	creds    credentials.TransportCredentials

	mu          sync.Mutex
	serverConns []net.Conn
}

func newTLSListenerHarness(t *testing.T, cap int) *tlsListenerHarness {
	t.Helper()
	dir := t.TempDir()
	cert, key := generateTestCertificate(t, filepath.Join(dir, "tls"), "127.0.0.1")
	tlsCfg, err := LoadTLSConfig(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	caPEM, err := os.ReadFile(cert)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("test CA unreadable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	h := &tlsListenerHarness{
		addr:     raw.Addr().String(),
		listener: newCountedListener(raw, cap),
		caPath:   cert,
		pool:     pool,
		accepted: make(chan net.Conn, 8),
		ctx:      ctx,
		creds:    newRemoteTLSCreds(tlsCfg, 2*time.Second),
	}
	t.Cleanup(func() {
		_ = h.listener.Close()
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, sc := range h.serverConns {
			_ = sc.Close()
		}
	})
	go func() {
		for {
			c, err := h.listener.Accept()
			if err != nil {
				return
			}
			go h.terminate(c)
		}
	}()
	return h
}

func (h *tlsListenerHarness) terminate(c net.Conn) {
	sc, _, err := h.creds.ServerHandshake(c)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.serverConns = append(h.serverConns, sc)
	h.mu.Unlock()
	h.accepted <- sc
}

// handshake completes one client TLS handshake against the listener.
func (h *tlsListenerHarness) handshake(t *testing.T) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	tc := tls.Client(c, &tls.Config{
		RootCAs: h.pool, ServerName: "127.0.0.1", MinVersion: tlsMinVersion,
		NextProtos: []string{"h2"},
	})
	if err := tc.HandshakeContext(h.ctx); err != nil {
		_ = c.Close()
		t.Fatalf("handshake: %v", err)
	}
	return tc
}

// refused proves the server closes a raw connection beyond the cap instead
// of queueing it.
func (h *tlsListenerHarness) refused(t *testing.T) {
	t.Helper()
	c, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatalf("dial beyond cap: %v", err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("connection beyond the cap stayed open")
	}
}

// TestTLSListenerCapsConnections proves the remote listener refuses
// connections beyond its bound (§6) instead of queueing them, and admits new
// ones again as slots free up.
func TestTLSListenerRequiresHybridPostQuantum(t *testing.T) {
	h := newTLSListenerHarness(t, 2)
	conn := h.handshake(t)
	state := conn.(*tls.Conn).ConnectionState()
	_ = conn.Close()
	if state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("negotiated group = %v, want X25519MLKEM768", state.CurveID)
	}

	raw, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatalf("dial classical-only client: %v", err)
	}
	defer raw.Close()
	classical := tls.Client(raw, &tls.Config{
		RootCAs: h.pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
	})
	if err := classical.HandshakeContext(h.ctx); err == nil {
		_ = classical.Close()
		t.Fatal("classical X25519-only handshake succeeded")
	}
}

func TestTLSListenerCapsConnections(t *testing.T) {
	h := newTLSListenerHarness(t, 2)

	c1 := h.handshake(t)
	defer c1.Close()
	c2 := h.handshake(t)
	defer c2.Close()
	h.refused(t)

	// Freeing a slot admits a new connection again.
	<-h.accepted
	_ = (<-h.accepted).Close() // release the second slot server-side
	c4 := h.handshake(t)
	_ = c4.Close()
}
