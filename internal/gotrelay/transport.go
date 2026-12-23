// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"time"
)

const (
	// publisherALPN names the publisher transport version. A relay and a
	// publisher from different builds refuse the session inside the TLS
	// handshake instead of after it, so a version change cannot be mistaken
	// for a routing failure.
	publisherALPN = "got-relay/2"
	// tlsRecordHandshake is the first byte of a TLS handshake record. A
	// publisher dials with a ClientHello, which is what separates it from a
	// BitTorrent consumer on the same public port (that peer's first byte is
	// the 19-byte protocol name length).
	tlsRecordHandshake = 0x16
)

// serverTransport builds the publisher listener's TLS configuration. The
// certificate is generated once per process and never reused, so the session
// key on the publisher leg comes from a fresh handshake rather than from a
// file the operator had to distribute. Consumers never see this handshake.
func serverTransport() (*tls.Config, error) {
	certificate, err := ephemeralCertificate()
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{publisherALPN},
	}, nil
}

// ephemeralCertificate signs a throwaway self-signed certificate. It carries no
// identity because none is claimed: the publisher authenticates the relay by the
// endpoint it dialled and by the repository signature it verifies, never by a
// relay certificate authority.
func ephemeralCertificate() (tls.Certificate, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate got-relay transport key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate got-relay certificate serial: %w", err)
	}
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "got-relay"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, public, private)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create got-relay transport certificate: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: private}, nil
}

// clientTransport returns the publisher's TLS client configuration. It skips
// PKI chain verification because a relay's self-signed certificate has no CA to
// chain to. When pins are supplied, VerifyConnection checks the leaf DER's
// SHA-256 against them in constant time before the publisher proves its key or
// opens any registration stream. With no pins, behavior is unchanged: encryption
// and forward secrecy against passive observers, and repository trust stays with
// the signed snapshot.
func clientTransport(pins ...[32]byte) *tls.Config {
	config := &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // pinning, when configured, is enforced in VerifyConnection
		MinVersion:         tls.VersionTLS13,
		NextProtos:         []string{publisherALPN},
	}
	if len(pins) > 0 {
		expected := append([][32]byte(nil), pins...)
		config.VerifyConnection = func(cs tls.ConnectionState) error {
			return verifyCertificatePins(cs, expected)
		}
	}
	return config
}

func verifyCertificatePins(cs tls.ConnectionState, expected [][32]byte) error {
	if len(cs.PeerCertificates) == 0 {
		return fmt.Errorf("%w: relay presented no certificate", ErrCertPinMismatch)
	}
	leaf := sha256.Sum256(cs.PeerCertificates[0].Raw)
	matched := 0
	for _, pin := range expected {
		matched |= subtle.ConstantTimeCompare(leaf[:], pin[:])
	}
	if matched != 1 {
		return fmt.Errorf("%w: expected SHA-256 of relay leaf certificate to match configured pin", ErrCertPinMismatch)
	}
	return nil
}

// acceptPublisherTransport runs the server side of the publisher handshake on an
// accepted connection whose first byte has already been read and put back.
func acceptPublisherTransport(conn net.Conn, config *tls.Config, first byte) (net.Conn, error) {
	secure := tls.Server(&prefixedConn{Conn: conn, prefix: []byte{first}}, config)
	if err := secure.Handshake(); err != nil {
		return nil, fmt.Errorf("publisher transport handshake: %w", err)
	}
	return secure, nil
}

// dialPublisherTransport runs the client side of the publisher handshake on a
// freshly dialled connection. The caller's deadline on conn bounds it.
func dialPublisherTransport(ctx context.Context, conn net.Conn, pins ...[32]byte) (net.Conn, error) {
	secure := tls.Client(conn, clientTransport(pins...))
	if err := secure.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("publisher transport handshake: %w", err)
	}
	return secure, nil
}
