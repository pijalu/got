// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func startTestServer(t *testing.T, cfg Config) *Server {
	t.Helper()
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:0"
	}
	server, err := Listen(cfg)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
		if err := <-serveDone; err != nil {
			t.Errorf("serve: %v", err)
		}
	})
	return server
}

func peerHandshake(hash [20]byte, peer byte) []byte {
	handshake := make([]byte, 68)
	handshake[0] = 19
	copy(handshake[1:20], "BitTorrent protocol")
	copy(handshake[28:48], hash[:])
	for i := 48; i < len(handshake); i++ {
		handshake[i] = peer
	}
	return handshake
}

func dialConsumer(t *testing.T, addr string, hash [20]byte) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial consumer: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(peerHandshake(hash, 1)); err != nil {
		t.Fatalf("write consumer handshake: %v", err)
	}
	return conn
}

func dialTestPublisher(t *testing.T, server *Server, key []byte) *Publisher {
	t.Helper()
	publisher, err := DialPublisher(context.Background(), server.Addr().String(), key)
	if err != nil {
		t.Fatalf("dial publisher: %v", err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	return publisher
}

// testPublisherConn dials the publisher port and completes the encrypted
// transport handshake, which is what any test that speaks the control protocol
// itself has to do before the magic and challenge exchange.
func testPublisherConn(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	secure, err := dialPublisherTransport(context.Background(), conn)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("publisher transport: %v", err)
	}
	t.Cleanup(func() { _ = secure.Close() })
	return secure
}

func registerTestHash(t *testing.T, publisher *Publisher, hash [20]byte) {
	t.Helper()
	if err := publisher.Register(context.Background(), hash); err != nil {
		t.Fatalf("register: %v", err)
	}
}

func TestPublisherRegistrationRoutesAndReplaysHandshake(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	publisher := dialTestPublisher(t, server, key)
	hash := [20]byte{1, 2, 3, 4}
	registerTestHash(t, publisher, hash)
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer accepted.Close()
	replayed := make([]byte, 68)
	if _, err := io.ReadFull(accepted, replayed); err != nil {
		t.Fatalf("read replayed handshake: %v", err)
	}
	if !hmac.Equal(replayed, peerHandshake(hash, 1)) {
		t.Fatal("consumer handshake was not replayed byte for byte")
	}
	response := peerHandshake(hash, 2)
	if _, err := accepted.Write(response); err != nil {
		t.Fatalf("publisher response: %v", err)
	}
	gotResponse := make([]byte, 68)
	if _, err := io.ReadFull(consumer, gotResponse); err != nil {
		t.Fatalf("consumer response: %v", err)
	}
	if !hmac.Equal(gotResponse, response) {
		t.Fatal("publisher response changed")
	}
	for _, payload := range []struct {
		name string
		from net.Conn
		to   net.Conn
		data []byte
	}{
		{"consumer to publisher", consumer, accepted, []byte("request pieces")},
		{"publisher to consumer", accepted, consumer, []byte("verified piece bytes")},
	} {
		if _, err := payload.from.Write(payload.data); err != nil {
			t.Fatalf("%s write: %v", payload.name, err)
		}
		got := make([]byte, len(payload.data))
		if _, err := io.ReadFull(payload.to, got); err != nil {
			t.Fatalf("%s read: %v", payload.name, err)
		}
		if string(got) != string(payload.data) {
			t.Fatalf("%s payload changed", payload.name)
		}
	}
}

func TestPublisherRejectsWrongKey(t *testing.T) {
	server := startTestServer(t, Config{Key: testKey(t)})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if publisher, err := DialPublisher(ctx, server.Addr().String(), testKey(t)); err == nil {
		publisher.Close()
		t.Fatal("wrong publisher key authenticated")
	}
}

func TestPublisherRejectsReplayedProof(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	first := testPublisherConn(t, server.Addr().String())
	challenge, proof := exchangePublisherProof(t, first, key)
	if len(challenge) != 32 || len(proof) != 32 {
		t.Fatalf("challenge/proof lengths = %d/%d", len(challenge), len(proof))
	}
	requirePublisherStatus(t, first, 1)
	_ = first.Close()

	second := testPublisherConn(t, server.Addr().String())
	defer second.Close()
	if _, err := second.Write(publisherMagic[:]); err != nil {
		t.Fatal(err)
	}
	var newChallenge [32]byte
	if _, err := io.ReadFull(second, newChallenge[:]); err != nil {
		t.Fatal(err)
	}
	if hmac.Equal(challenge, newChallenge[:]) {
		t.Fatal("server repeated challenge")
	}
	if _, err := second.Write(proof); err != nil {
		t.Fatal(err)
	}
	requirePublisherStatus(t, second, 0)
}

func requirePublisherStatus(t *testing.T, conn net.Conn, want byte) {
	t.Helper()
	status := []byte{1 - want}
	if _, err := io.ReadFull(conn, status); err != nil {
		t.Fatal(err)
	}
	if status[0] != want {
		t.Fatalf("publisher status = %d, want %d", status[0], want)
	}
}

func exchangePublisherProof(t *testing.T, conn net.Conn, key []byte) ([]byte, []byte) {
	t.Helper()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(publisherMagic[:]); err != nil {
		t.Fatal(err)
	}
	challenge := make([]byte, 32)
	if _, err := io.ReadFull(conn, challenge); err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(publisherProofDomain))
	mac.Write(challenge)
	proof := mac.Sum(nil)
	if _, err := conn.Write(proof); err != nil {
		t.Fatal(err)
	}
	return challenge, proof
}

func TestConsumerRejectsMissingRouteAndWrongProtocol(t *testing.T) {
	server := startTestServer(t, Config{Key: testKey(t)})
	missing := dialConsumer(t, server.Addr().String(), [20]byte{9})
	if err := missing.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := missing.Read(make([]byte, 1)); err == nil {
		t.Fatal("missing route remained open")
	}
	_ = missing.Close()

	conn, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	handshake := peerHandshake([20]byte{8}, 1)
	copy(handshake[1:20], "NotTorrent protocol")
	if _, err := conn.Write(handshake); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("invalid BitTorrent protocol remained open")
	}
}

// TestPublicRelayRoutesAKeylessPublisher covers the default relay: no key file
// and no publisher credential, while the route still carries a real consumer
// handshake back to the publisher.
func TestPublicRelayRoutesAKeylessPublisher(t *testing.T) {
	server := startTestServer(t, Config{})
	if !server.Public() {
		t.Fatal("a relay configured without a key did not run public")
	}
	publisher := dialTestPublisher(t, server, nil)
	hash := [20]byte{7, 7, 7, 1}
	registerTestHash(t, publisher, hash)
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer accepted.Close()
	replayed := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(accepted, replayed); err != nil {
		t.Fatalf("read replayed handshake: %v", err)
	}
	if !hmac.Equal(replayed, peerHandshake(hash, 1)) {
		t.Fatal("public relay altered the consumer handshake")
	}
	if _, err := accepted.Write([]byte("payload through a public relay")); err != nil {
		t.Fatalf("publisher write: %v", err)
	}
	got := make([]byte, len("payload through a public relay"))
	if _, err := io.ReadFull(consumer, got); err != nil {
		t.Fatalf("consumer read: %v", err)
	}
	if string(got) != "payload through a public relay" {
		t.Fatalf("consumer payload = %q", got)
	}
}

// TestPublicRelayAcceptsAKeyedPublisher proves an operator that keeps a key
// file while dialling a public relay still connects: a public relay authorizes
// nobody and therefore refuses nobody.
func TestPublicRelayAcceptsAKeyedPublisher(t *testing.T) {
	server := startTestServer(t, Config{})
	_ = dialTestPublisher(t, server, testKey(t))
}

// TestPrivateRelayRefusesAKeylessPublisher keeps the two modes apart: a private
// relay's key stays a credential, and the error names the missing flag instead
// of reporting a bare refusal.
func TestPrivateRelayRefusesAKeylessPublisher(t *testing.T) {
	server := startTestServer(t, Config{Key: testKey(t)})
	if server.Public() {
		t.Fatal("a relay configured with a key reported itself public")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	publisher, err := DialPublisher(ctx, server.Addr().String(), nil)
	if err == nil {
		publisher.Close()
		t.Fatal("a private relay accepted a publisher with no key")
	}
	if !errors.Is(err, errRefused) || !strings.Contains(err.Error(), "--relay-key-file") {
		t.Fatalf("keyless refusal = %v, want a refusal naming --relay-key-file", err)
	}
}

// TestPublisherLegIsEncrypted captures raw bytes between a publisher and the
// relay and asserts the infohash and the consumer handshake never appear in
// them: the publisher leg is what crosses a network that blocks the publisher,
// so its confidentiality is the property this test protects.
func TestPublisherLegIsEncrypted(t *testing.T) {
	server := startTestServer(t, Config{})
	proxy, captured := startCapturingProxy(t, server.Addr().String())
	publisher, err := DialPublisher(context.Background(), proxy, nil)
	if err != nil {
		t.Fatalf("dial publisher through capture: %v", err)
	}
	defer publisher.Close()
	hash := [20]byte{4, 3, 2, 1}
	registerTestHash(t, publisher, hash)
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer accepted.Close()
	if _, err := io.ReadFull(accepted, make([]byte, btHandshakeSize)); err != nil {
		t.Fatalf("read replayed handshake: %v", err)
	}
	if _, err := accepted.Write([]byte("secret-ish piece bytes")); err != nil {
		t.Fatalf("publisher write: %v", err)
	}
	if _, err := io.ReadFull(consumer, make([]byte, len("secret-ish piece bytes"))); err != nil {
		t.Fatalf("consumer read: %v", err)
	}

	capture := captured()
	if len(capture) == 0 {
		t.Fatal("captured no publisher bytes")
	}
	if capture[0] != tlsRecordHandshake {
		t.Fatalf("first publisher byte = %#x, want a TLS handshake record", capture[0])
	}
	for _, forbidden := range [][]byte{
		hash[:], []byte("BitTorrent protocol"), []byte("GOTPX"), []byte("secret-ish piece bytes"),
	} {
		if bytes.Contains(capture, forbidden) {
			t.Fatalf("publisher leg leaked %q in the clear", forbidden)
		}
	}
}

// TestRelayRefusesALegacyPlaintextPublisher checks the transport version gate:
// a build that speaks the old plaintext publisher handshake is closed instead
// of being relayed in the clear.
func TestRelayRefusesALegacyPlaintextPublisher(t *testing.T) {
	server := startTestServer(t, Config{})
	conn, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	legacy := []byte{'G', 'O', 'T', 'P', 'X', 0, 0, 1}
	if _, err := conn.Write(legacy); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("a plaintext publisher handshake remained open")
	}
}

// startCapturingProxy forwards publisher traffic to addr and returns every byte
// the publisher sent, so a test can assert what a passive observer would see.
func startCapturingProxy(t *testing.T, addr string) (string, func() []byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	capture := &byteCapture{}
	go proxyPublisherTraffic(listener, addr, capture)
	return listener.Addr().String(), capture.bytes
}

// byteCapture collects the publisher's bytes while the proxy keeps forwarding.
type byteCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *byteCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *byteCapture) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}

func proxyPublisherTraffic(listener net.Listener, addr string, capture *byteCapture) {
	client, err := listener.Accept()
	if err != nil {
		return
	}
	defer client.Close()
	upstream, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return
	}
	defer upstream.Close()
	go copyStream(upstream, client, capture)
	copyStream(client, upstream, nil)
}

// copyStream forwards one direction until either side ends. A nil capture makes
// it a plain forwarder; otherwise the bytes are recorded as they pass.
func copyStream(dst io.Writer, src io.Reader, capture io.Writer) {
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := src.Read(buffer)
		if n > 0 {
			if capture != nil {
				_, _ = capture.Write(buffer[:n])
			}
			if _, err := dst.Write(buffer[:n]); err != nil {
				return
			}
		}
		if readErr != nil {
			return
		}
	}
}
