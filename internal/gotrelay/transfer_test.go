// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestConcurrentInfohashRoutingAndReplenishment(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	publisher, err := DialPublisher(ctx, server.Addr().String(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	hashes := [][20]byte{{1, 2, 3}, {9, 8, 7}}
	for _, hash := range hashes {
		if err := publisher.Register(ctx, hash); err != nil {
			t.Fatalf("register %x: %v", hash, err)
		}
	}
	started := time.Now()
	const consumersPerHash = 4
	consumers, errorsCh := startTestConsumers(server.Addr().String(), hashes, consumersPerHash)
	for range len(hashes) * consumersPerHash {
		accepted := acceptWithin(t, publisher, errorsCh, time.Until(started.Add(acceptBound)))
		serveTestConsumer(t, accepted)
	}
	consumers.Wait()
	close(errorsCh)
	for err := range errorsCh {
		t.Error(err)
	}
}

// acceptBound bounds the whole accept loop, not one accept: a consumer that
// dies before it is routed leaves Publisher.Accept blocked for ever, and the
// package then burns its full ten-minute test timeout without ever printing the
// consumer error that explains it. Every consumer has its own ten-second
// handshake deadline, so a bound above that is enough for the error to land
// first and be quoted.
const acceptBound = 30 * time.Second

// acceptWithin waits for the publisher to route one consumer, failing with the
// consumer's own error when one has already died instead of blocking.
func acceptWithin(t *testing.T, publisher *Publisher, consumerErrs <-chan error, bound time.Duration) net.Conn {
	t.Helper()
	type routed struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan routed, 1)
	go func() {
		conn, err := publisher.Accept()
		accepted <- routed{conn: conn, err: err}
	}()
	select {
	case got := <-accepted:
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got.conn
	case <-time.After(bound):
		select {
		case err := <-consumerErrs:
			t.Fatalf("no consumer reached the publisher within %s; one consumer failed first: %v", bound, err)
		default:
		}
		t.Fatalf("no consumer reached the publisher within %s", bound)
		return nil
	}
}

func startTestConsumers(addr string, hashes [][20]byte, perHash int) (*sync.WaitGroup, chan error) {
	consumers := &sync.WaitGroup{}
	errorsCh := make(chan error, len(hashes)*perHash)
	for _, hash := range hashes {
		for peer := byte(1); peer <= byte(perHash); peer++ {
			consumers.Add(1)
			go func(hash [20]byte, peer byte) {
				defer consumers.Done()
				if err := runTestConsumer(addr, hash, peer); err != nil {
					errorsCh <- err
				}
			}(hash, peer)
		}
	}
	return consumers, errorsCh
}

func serveTestConsumer(t *testing.T, accepted net.Conn) {
	t.Helper()
	defer accepted.Close()
	handshake := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(accepted, handshake); err != nil {
		t.Fatal(err)
	}
	hash := [20]byte{}
	copy(hash[:], handshake[28:48])
	if _, err := accepted.Write(peerHandshake(hash, 99)); err != nil {
		t.Fatal(err)
	}
	one := []byte{0}
	if _, err := io.ReadFull(accepted, one); err != nil {
		t.Fatal(err)
	}
	if _, err := accepted.Write(one); err != nil {
		t.Fatal(err)
	}
}

func runTestConsumer(addr string, hash [20]byte, peer byte) error {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(peerHandshake(hash, peer)); err != nil {
		return err
	}
	response := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(conn, response); err != nil {
		return err
	}
	if !bytes.Equal(response[28:48], hash[:]) {
		return errors.New("response routed to wrong infohash")
	}
	if _, err := conn.Write([]byte{peer}); err != nil {
		return err
	}
	echo := []byte{0}
	if _, err := io.ReadFull(conn, echo); err != nil {
		return err
	}
	if echo[0] != peer {
		return errors.New("echo routed to wrong consumer")
	}
	return nil
}

func TestRegisterRoutesRollsBackOnlyNewRoutes(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key, MaxIdle: 2, MaxIdlePerPublisher: 2})
	publisher := dialTestPublisher(t, server, key)
	existing := [20]byte{1}
	added := [20]byte{2}
	refused := [20]byte{3}
	registerTestHash(t, publisher, existing)
	if err := publisher.RegisterRoutes(context.Background(), [][20]byte{added, refused}); !errors.Is(err, errRefused) {
		t.Fatalf("route-group registration error = %v, want capacity refusal", err)
	}
	if got := publisher.Registered(); got != 1 {
		t.Fatalf("registered routes after rollback = %d, want only the existing route", got)
	}
	waitForIdleRegistrations(t, server, 1)
	consumer := dialConsumer(t, server.Addr().String(), added)
	defer consumer.Close()
	if _, err := consumer.Read(make([]byte, 1)); err == nil {
		t.Fatal("rolled-back route accepted an arbitrary consumer")
	}
	if err := publisher.RegisterRoutes(context.Background(), [][20]byte{added}); err != nil {
		t.Fatalf("register rolled-back route: %v", err)
	}
	if got := publisher.Registered(); got != 2 {
		t.Fatalf("registered routes = %d, want existing plus new", got)
	}
}

func TestDropThenRegisterRestoresRoute(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	ctx := context.Background()
	publisher, err := DialPublisher(ctx, server.Addr().String(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	hash := [20]byte{4, 5, 6}
	if err := publisher.Register(ctx, hash); err != nil {
		t.Fatal(err)
	}
	publisher.Drop(hash)
	if err := publisher.Register(ctx, hash); err != nil {
		t.Fatalf("re-register after drop: %v", err)
	}
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = accepted.Close()
}

func TestRegistrationRejectsTrailingGarbage(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	conn, err := net.DialTimeout("tcp", server.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := clientAuthenticate(conn, key); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Time{})
	session, err := yamux.Client(conn, multiplexConfig(2*time.Second, 16))
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stream, err := session.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	frame := append(make([]byte, registrationSize), 42)
	frame[0] = 1
	if _, err := stream.Write(frame); err != nil {
		t.Fatal(err)
	}
	status := []byte{1}
	if _, err := io.ReadFull(stream, status); err != nil {
		t.Fatal(err)
	}
	if status[0] != 0 {
		t.Fatal("registration with trailing garbage was accepted")
	}
}

func acceptTestPublisherHandshake(t *testing.T, publisher *Publisher, consumer net.Conn, hash [20]byte) net.Conn {
	t.Helper()
	accepted, err := publisher.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(accepted, make([]byte, btHandshakeSize)); err != nil {
		accepted.Close()
		t.Fatal(err)
	}
	if _, err := accepted.Write(peerHandshake(hash, 2)); err != nil {
		accepted.Close()
		t.Fatal(err)
	}
	if _, err := io.ReadFull(consumer, make([]byte, btHandshakeSize)); err != nil {
		accepted.Close()
		t.Fatal(err)
	}
	return accepted
}

func TestRelaySlowConsumerReceivesEveryByte(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	publisher := dialTestPublisher(t, server, key)
	hash := [20]byte{6, 7, 8}
	registerTestHash(t, publisher, hash)
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted := acceptTestPublisherHandshake(t, publisher, consumer, hash)
	defer accepted.Close()

	payload := bytes.Repeat([]byte("slow-consumer-payload"), 16*1024)
	written := make(chan error, 1)
	go func() {
		_, err := io.Copy(accepted, bytes.NewReader(payload))
		closeWrite(accepted)
		written <- err
	}()
	received := make([]byte, len(payload))
	for offset := 0; offset < len(received); offset += 1024 {
		if _, err := io.ReadFull(consumer, received[offset:offset+1024]); err != nil {
			t.Fatal(err)
		}
		if offset%4096 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	if !bytes.Equal(received, payload) {
		t.Fatal("slow consumer received changed or truncated data")
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}

func TestRelayPreservesLargeTransferAndHalfClose(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	publisher := dialTestPublisher(t, server, key)
	hash := [20]byte{7, 7, 7}
	registerTestHash(t, publisher, hash)
	consumer := dialConsumer(t, server.Addr().String(), hash)
	defer consumer.Close()
	accepted := acceptTestPublisherHandshake(t, publisher, consumer, hash)
	defer accepted.Close()
	payload := bytes.Repeat([]byte{0, 1, 2, 3, 4, 5, 6, 7}, 128*1024)
	want := sha256.Sum256(payload)
	type readResult struct {
		data []byte
		err  error
	}
	readDone := make(chan readResult, 1)
	go func() {
		data, err := io.ReadAll(accepted)
		readDone <- readResult{data: data, err: err}
	}()
	if _, err := consumer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := consumer.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	result := <-readDone
	if result.err != nil {
		t.Fatal(result.err)
	}
	if len(result.data) != len(payload) || sha256.Sum256(result.data) != want {
		t.Fatalf("half-closed transfer lost bytes: got %d want %d", len(result.data), len(payload))
	}
	response := []byte("complete")
	if _, err := accepted.Write(response); err != nil {
		t.Fatal(err)
	}
	closeWrite(accepted)
	gotResponse, err := io.ReadAll(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotResponse) != string(response) {
		t.Fatalf("response after opposite half-close = %q", gotResponse)
	}
}
