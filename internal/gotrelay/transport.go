// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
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
// certificate verification on purpose: an ephemeral relay certificate has no
// authority to chain to, and treating one as an identity would claim an
// authentication this project does not perform. The handshake buys encryption
// and forward secrecy for the leg that crosses whatever network blocks the
// publisher; repository trust stays with the signed snapshot.
func clientTransport() *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // no relay identity exists to verify; see above
		MinVersion:         tls.VersionTLS13,
		NextProtos:         []string{publisherALPN},
	}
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
func dialPublisherTransport(ctx context.Context, conn net.Conn) (net.Conn, error) {
	secure := tls.Client(conn, clientTransport())
	if err := secure.HandshakeContext(ctx); err != nil {
		return nil, fmt.Errorf("publisher transport handshake: %w", err)
	}
	return secure, nil
}
