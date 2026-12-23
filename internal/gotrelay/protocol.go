// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gotrelay relays standard BitTorrent v1 peer sessions from a public
// endpoint to publishers. It routes only by infohash; it never accepts a
// destination address or interprets repository content. A public relay accepts
// any publisher; a private one additionally requires a shared publisher key.
// The publisher leg is always encrypted by a handshaked, non-preshared key.
package gotrelay

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/hashicorp/yamux"
)

const (
	KeySize           = 32
	DefaultSetupLimit = 10 * time.Second
	btHandshakeSize   = 68
	registrationSize  = 21

	statusRefused       byte = 0
	statusOK            byte = 1
	statusRouteConflict byte = 2

	// publisherProofDomain keeps its original spelling: it separates the
	// authentication string from any other HMAC input, and a publisher built
	// before the rename must still authenticate against a renamed relay.
	publisherProofDomain = "got-proxy/publisher/v1\x00"
)

var (
	// The trailing byte is the transport version: version 2 puts the publisher
	// leg inside a TLS 1.3 session (transport.go) and makes the publisher key
	// optional. A build from another version fails that handshake.
	publisherMagic   = [8]byte{'G', 'O', 'T', 'P', 'X', 0, 0, 2}
	errRefused       = errors.New("got-relay request refused")
	errRouteConflict = errors.New("got-relay route conflict")
)

// serverAuthenticate completes the publisher handshake on the encrypted
// transport. A nil key marks a public relay: the challenge and proof exchange
// still runs so both sides keep one framing, and any proof is accepted. A
// 32-byte key marks a private relay, where possession of the key is what
// authorizes registration.
// admit, when non-nil, reserves a bounded live publisher session slot after
// proof verification and before the status byte is written, so an over-cap
// publisher receives the same clean refusal status as a bad credential.
func serverAuthenticate(conn net.Conn, key []byte, admit func() bool) error {
	var magic [8]byte
	if _, err := io.ReadFull(conn, magic[:]); err != nil {
		return fmt.Errorf("read publisher magic: %w", err)
	}
	if magic != publisherMagic {
		return errors.New("invalid publisher magic or version")
	}
	challenge := make([]byte, 32)
	if _, err := rand.Read(challenge); err != nil {
		return fmt.Errorf("generate publisher challenge: %w", err)
	}
	if _, err := conn.Write(challenge); err != nil {
		return fmt.Errorf("write publisher challenge: %w", err)
	}
	proof := make([]byte, sha256.Size)
	if _, err := io.ReadFull(conn, proof); err != nil {
		return fmt.Errorf("read publisher proof: %w", err)
	}
	if len(key) == KeySize && !hmac.Equal(proof, publisherProof(key, challenge)) {
		_, _ = conn.Write([]byte{statusRefused})
		return errors.New("publisher authentication failed")
	}
	if admit != nil && !admit() {
		_, _ = conn.Write([]byte{statusRefused})
		return errors.New("live publisher session limit reached")
	}
	if _, err := conn.Write([]byte{statusOK}); err != nil {
		return fmt.Errorf("write publisher status: %w", err)
	}
	return nil
}

func publisherProof(key, challenge []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(publisherProofDomain))
	_, _ = mac.Write(challenge)
	return mac.Sum(nil)
}

// clientAuthenticate proves publisher authorization on the encrypted transport.
// A nil key means the publisher has no credential: it still completes the
// exchange, and a private relay answers with a refusal that names the missing
// credential instead of a bare authentication failure.
func clientAuthenticate(conn net.Conn, key []byte) error {
	if _, err := conn.Write(publisherMagic[:]); err != nil {
		return fmt.Errorf("write publisher magic: %w", err)
	}
	challenge := make([]byte, 32)
	if _, err := io.ReadFull(conn, challenge); err != nil {
		return fmt.Errorf("read publisher challenge: %w", err)
	}
	proof := make([]byte, sha256.Size)
	if len(key) == KeySize {
		proof = publisherProof(key, challenge)
	}
	if _, err := conn.Write(proof); err != nil {
		return fmt.Errorf("write publisher proof: %w", err)
	}
	if err := readStatus(conn, "publisher authentication"); err != nil {
		if len(key) == 0 && errors.Is(err, errRefused) {
			return fmt.Errorf("%w: relay is private and requires --relay-key-file", err)
		}
		return err
	}
	return nil
}

func readStatus(reader io.Reader, operation string) error {
	var status [1]byte
	if _, err := io.ReadFull(reader, status[:]); err != nil {
		return fmt.Errorf("%s status: %w", operation, err)
	}
	switch status[0] {
	case statusOK:
		return nil
	case statusRouteConflict:
		return fmt.Errorf("%w: %s", errRouteConflict, operation)
	default:
		return fmt.Errorf("%w: %s", errRefused, operation)
	}
}

// IsRouteConflict reports whether err is a relay route-ownership conflict:
// another publisher session currently holds the requested infohash. It is
// distinct from a generic capacity or authentication refusal.
func IsRouteConflict(err error) bool {
	return errors.Is(err, errRouteConflict)
}

func readConsumerHandshake(conn net.Conn) ([]byte, [20]byte, error) {
	handshake := make([]byte, btHandshakeSize)
	if _, err := io.ReadFull(conn, handshake); err != nil {
		return nil, [20]byte{}, fmt.Errorf("read BitTorrent handshake: %w", err)
	}
	if string(handshake[1:20]) != "BitTorrent protocol" {
		return nil, [20]byte{}, errors.New("invalid BitTorrent protocol string")
	}
	var hash [20]byte
	copy(hash[:], handshake[28:48])
	return handshake, hash, nil
}

func multiplexConfig(timeout time.Duration, backlog int) *yamux.Config {
	config := yamux.DefaultConfig()
	config.AcceptBacklog = backlog
	config.EnableKeepAlive = true
	config.KeepAliveInterval = 30 * time.Second
	config.ConnectionWriteTimeout = timeout
	config.StreamOpenTimeout = timeout
	config.StreamCloseTimeout = timeout
	config.LogOutput = io.Discard
	return config
}

// closeStreamNow stops local reads and writes on a relay stream immediately and
// closes its write side toward the peer. yamux Stream.Close is half-close only,
// so a plain Close leaves a blocked local Read waiting on peer FIN.
func closeStreamNow(stream net.Conn) {
	if stream == nil {
		return
	}
	now := time.Now()
	_ = stream.SetReadDeadline(now)
	_ = stream.SetWriteDeadline(now)
	_ = stream.Close()
}

func closeWrite(conn net.Conn) {
	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
		return
	}
	// yamux v0.1.2 names its half-close operation Close: local writes stop,
	// while reads continue until the peer's FIN arrives.
	if _, ok := conn.(interface{ Session() *yamux.Session }); ok {
		_ = conn.Close()
	}
}
