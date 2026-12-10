// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"io"
	"net"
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
	first, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	challenge, proof := exchangePublisherProof(t, first, key)
	if len(challenge) != 32 || len(proof) != 32 {
		t.Fatalf("challenge/proof lengths = %d/%d", len(challenge), len(proof))
	}
	requirePublisherStatus(t, first, 1)
	_ = first.Close()

	second, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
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
