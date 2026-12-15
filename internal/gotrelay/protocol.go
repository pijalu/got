// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gotrelay relays standard BitTorrent v1 peer sessions from a public
// endpoint to authenticated publishers. It routes only by infohash; it never
// accepts a destination address or interprets repository content.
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

	// publisherProofDomain keeps its original spelling: it separates the
	// authentication string from any other HMAC input, and a publisher built
	// before the rename must still authenticate against a renamed relay.
	publisherProofDomain = "got-proxy/publisher/v1\x00"
)

var (
	publisherMagic = [8]byte{'G', 'O', 'T', 'P', 'X', 0, 0, 1}
	errRefused     = errors.New("got-relay request refused")
)

func serverAuthenticate(conn net.Conn, key []byte) error {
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
	if !hmac.Equal(proof, publisherProof(key, challenge)) {
		_, _ = conn.Write([]byte{0})
		return errors.New("publisher authentication failed")
	}
	if _, err := conn.Write([]byte{1}); err != nil {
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

func clientAuthenticate(conn net.Conn, key []byte) error {
	if _, err := conn.Write(publisherMagic[:]); err != nil {
		return fmt.Errorf("write publisher magic: %w", err)
	}
	challenge := make([]byte, 32)
	if _, err := io.ReadFull(conn, challenge); err != nil {
		return fmt.Errorf("read publisher challenge: %w", err)
	}
	if _, err := conn.Write(publisherProof(key, challenge)); err != nil {
		return fmt.Errorf("write publisher proof: %w", err)
	}
	return readStatus(conn, "publisher authentication")
}

func readStatus(reader io.Reader, operation string) error {
	var status [1]byte
	if _, err := io.ReadFull(reader, status[:]); err != nil {
		return fmt.Errorf("%s status: %w", operation, err)
	}
	if status[0] != 1 {
		return fmt.Errorf("%w: %s", errRefused, operation)
	}
	return nil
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
