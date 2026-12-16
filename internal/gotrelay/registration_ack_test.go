// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// TestRegistrationAcknowledgementPrecedesClaim pins the order of the two
// things the relay writes on one registration stream: the status byte first,
// then whatever the consumer routed onto it sends. When a claim can interleave
// with the acknowledgement, the publisher reads the BitTorrent handshake's
// leading 0x13 where it expects the status, refuses a registration the relay
// has already published, and the consumer routed onto it dies with EOF — the
// intermittent "no consumer reached the publisher" failure under load.
//
// The stream below holds the acknowledgement in flight, which is the window
// the race lives in: a consumer must not be routed until the status has left.
func TestRegistrationAcknowledgementPrecedesClaim(t *testing.T) {
	key := testKey(t)
	server := startTestServer(t, Config{Key: key})
	hash := [20]byte{7, 8, 9}
	stream := newAckBlockedStream(registrationFrame(hash))
	// Released on cleanup too, so a failure below unwinds the handler instead
	// of leaving server.Close waiting on it.
	t.Cleanup(stream.stop)
	reg := &registration{
		server:    server,
		publisher: &publisherSession{server: server, regs: make(map[*registration]struct{})},
		hash:      hash,
		stream:    stream,
		done:      make(chan struct{}),
	}
	server.wg.Add(1)
	go server.serveRegistration(reg)
	<-stream.acknowledging
	claimed := make(chan *registration, 1)
	go func() {
		routed, err := server.claimRoute(hash, nil)
		if err != nil {
			t.Errorf("claim route: %v", err)
			return
		}
		claimed <- routed
	}()
	select {
	case routed := <-claimed:
		t.Fatalf("consumer routed to %p while its acknowledgement was still in flight", routed)
	case <-time.After(50 * time.Millisecond):
	}
	stream.release()
	select {
	case routed := <-claimed:
		if routed != reg {
			t.Fatalf("consumer routed to %p, want %p", routed, reg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("consumer was never routed after the acknowledgement")
	}
}

func registrationFrame(hash [20]byte) []byte {
	frame := make([]byte, registrationSize)
	frame[0] = 1
	copy(frame[1:], hash[:])
	return frame
}

// ackBlockedStream hands out one registration frame and then holds every write
// until the test releases the acknowledgement, so a claim that could interleave
// with the status byte is caught instead of being timed.
type ackBlockedStream struct {
	mu            sync.Mutex
	frame         []byte
	acknowledging chan struct{}
	releaseAck    chan struct{}
	closed        chan struct{}
	ackOnce       sync.Once
	releaseOnce   sync.Once
	closeOnce     sync.Once
}

func newAckBlockedStream(frame []byte) *ackBlockedStream {
	return &ackBlockedStream{
		frame:         frame,
		acknowledging: make(chan struct{}),
		releaseAck:    make(chan struct{}),
		closed:        make(chan struct{}),
	}
}

func (s *ackBlockedStream) Read(p []byte) (int, error) {
	s.mu.Lock()
	if len(s.frame) > 0 {
		n := copy(p, s.frame)
		s.frame = s.frame[n:]
		s.mu.Unlock()
		return n, nil
	}
	s.mu.Unlock()
	<-s.closed
	return 0, io.EOF
}

func (s *ackBlockedStream) Write(p []byte) (int, error) {
	s.ackOnce.Do(func() { close(s.acknowledging) })
	<-s.releaseAck
	return len(p), nil
}

func (s *ackBlockedStream) Close() error {
	s.closeOnce.Do(func() { close(s.closed) })
	return nil
}

// release lets the acknowledgement through; stop does the same and closes the
// stream, so a test that fails mid-window still unwinds the handler goroutine.
func (s *ackBlockedStream) release() {
	s.releaseOnce.Do(func() { close(s.releaseAck) })
}

func (s *ackBlockedStream) stop() {
	s.release()
	_ = s.Close()
}

func (s *ackBlockedStream) LocalAddr() net.Addr              { return nil }
func (s *ackBlockedStream) RemoteAddr() net.Addr             { return nil }
func (s *ackBlockedStream) SetDeadline(time.Time) error      { return nil }
func (s *ackBlockedStream) SetReadDeadline(time.Time) error  { return nil }
func (s *ackBlockedStream) SetWriteDeadline(time.Time) error { return nil }
