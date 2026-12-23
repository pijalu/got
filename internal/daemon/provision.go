// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"time"
)

// Remote provisioning (docs/archive/plan/daemon.md §6, M25 item 3): the operator creates the
// TLS pair and the Basic credential file from the CLI, so nothing about remote
// access needs a hand-written file or a Go helper. Provisioning grants nothing
// by itself — `got daemon start` still refuses remote access until the operator
// names every artifact explicitly.

// DefaultRemoteCertValidity is how long an issued remote TLS pair is valid when
// the operator does not choose a shorter life.
const DefaultRemoteCertValidity = 365 * 24 * time.Hour

// CreateRemoteCertificate writes a self-signed ML-DSA-87 certificate and its
// private key. The certificate is its own trust anchor: the client pins the
// same PEM the server presents (`--remote-ca-file`/`GOT_REMOTE_CA`). hosts are
// the names and addresses a client may dial, as DNS names or IP literals; at
// least one is required, because the client verifies the host it connected to.
//
// Both files are written owner-only and refused when they already exist: a key
// or certificate is never replaced behind an operator's back. The generated
// chain is put through the same ML-DSA-87 floor the server and client enforce.
func CreateRemoteCertificate(certPath, keyPath string, hosts []string, validFor time.Duration) error {
	if strings.TrimSpace(certPath) == "" || strings.TrimSpace(keyPath) == "" {
		return errors.New("remote certificate provisioning needs both a certificate and a key path")
	}
	if certPath == keyPath {
		return errors.New("remote certificate and key must be different files")
	}
	if validFor <= 0 {
		validFor = DefaultRemoteCertValidity
	}
	dns, ips, err := remoteCertSubjects(hosts)
	if err != nil {
		return err
	}
	template := remoteCertTemplate(dns, ips, validFor)
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return fmt.Errorf("generate ML-DSA-87 remote key: %w", err)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.PublicKey(), key)
	if err != nil {
		return fmt.Errorf("create ML-DSA-87 remote certificate: %w", err)
	}
	if err := validateTLSCertificates([][]byte{der}); err != nil {
		return fmt.Errorf("verify provisioned remote certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("marshal ML-DSA-87 remote key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := writeExclusiveFile(keyPath, keyPEM); err != nil {
		return err
	}
	if err := writeExclusiveFile(certPath, certPEM); err != nil {
		// The pair is one artifact: a certificate that failed to land must not
		// leave an orphaned private key behind.
		_ = os.Remove(keyPath)
		return err
	}
	return nil
}

// remoteCertSubjects splits the operator's hosts into the certificate's DNS
// and IP subject alternative names. Anything that is neither a DNS name nor an
// IP literal is refused instead of being written into a certificate a client
// would then fail to verify against.
func remoteCertSubjects(hosts []string) ([]string, []net.IP, error) {
	var dns []string
	var ips []net.IP
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" {
			continue
		}
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
			ips = append(ips, ip)
			continue
		}
		if !isRemoteCertDNSName(host) {
			return nil, nil, fmt.Errorf("remote certificate host %q is neither a DNS name nor an IP address", host)
		}
		dns = append(dns, host)
	}
	if len(dns) == 0 && len(ips) == 0 {
		return nil, nil, errors.New("remote certificate needs at least one host: the name or address a client dials")
	}
	return dns, ips, nil
}

// isRemoteCertDNSName reports whether host can appear as a certificate DNS SAN.
// Wildcards are allowed only as the leading label, which is the one form X.509
// and every TLS client accept.
func isRemoteCertDNSName(host string) bool {
	for i, label := range strings.Split(host, ".") {
		if label == "*" && i == 0 {
			continue
		}
		if label == "" {
			return false
		}
		for _, char := range label {
			switch {
			case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-':
			default:
				return false
			}
		}
	}
	return true
}

// remoteCertTemplate builds the self-signed certificate request: a CA that
// signs only itself, usable for server authentication, valid from five minutes
// ago so a client whose clock trails the server still verifies it.
func remoteCertTemplate(dns []string, ips []net.IP, validFor time.Duration) *x509.Certificate {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		// Entropy exhaustion is the only failure; without it no certificate
		// exists, so report through a serial the caller's random draw already
		// ruled out rather than publish a guessable one.
		panic("remote certificate: entropy unavailable: " + err.Error())
	}
	commonName := "got remote daemon"
	if len(dns) > 0 {
		commonName = dns[0]
	} else if len(ips) > 0 {
		commonName = ips[0].String()
	}
	now := time.Now()
	return &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: commonName},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(validFor),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              dns,
		IPAddresses:           ips,
	}
}

// writeExclusiveFile writes a new owner-only file and refuses to replace an
// existing one, so provisioning can never quietly destroy a key or a policy.
func writeExclusiveFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%s already exists; refusing to overwrite it", path)
		}
		return fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func validateCredentialIdentity(path, user string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("credential provisioning needs a credential file path")
	}
	if user == "" || strings.ContainsAny(user, " \t\r\n") {
		return errors.New("credential provisioning needs a user name without spaces")
	}
	return nil
}

func validateCredentialPassword(password string) error {
	if password == "" {
		return errors.New("refusing to provision an empty password")
	}
	return nil
}

func credentialIndex(records []CredentialRecord, user string) int {
	for i, record := range records {
		if record.User == user {
			return i
		}
	}
	return -1
}

// readExistingCredentialRecords reads an existing policy for update, naming the
// remedy (`add`) when the file does not exist yet.
func readExistingCredentialRecords(path, action string) ([]CredentialRecord, error) {
	records, err := ReadCredentialRecords(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("credential file %s does not exist for %s: %w; use add to create it", path, action, err)
		}
		return nil, err
	}
	return records, nil
}

// AddCredentialRecord provisions one Basic credential in an operator file,
// creating the file when it does not exist yet and extending it when it does.
// An identity that already exists is refused: changing a password is an
// explicit `rotate`, never a side effect of `add`.
//
// The password is the caller's secret: it is hashed with a fresh salt here and
// never stored, logged, or echoed back. The file is written atomically at 0600.
func AddCredentialRecord(path, user, password string, admin bool) error {
	if err := validateCredentialIdentity(path, user); err != nil {
		return err
	}
	if err := validateCredentialPassword(password); err != nil {
		return err
	}
	records, err := ReadCredentialRecords(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if credentialIndex(records, user) >= 0 {
		return fmt.Errorf("user %q already exists in %s; use rotate to change its password", user, path)
	}
	rec, err := NewCredentialRecord(user, password, admin)
	if err != nil {
		return err
	}
	records = append(records, rec)
	return WriteCredentialFile(path, records)
}

// RotateCredentialRecord replaces an existing user's password with a fresh
// salted scrypt authenticator, re-enables the account (Enabled=true), and keeps
// its existing admin role. It refuses a missing user or file (use `add`), and
// writes atomically so a running daemon hot-reloads the new password.
func RotateCredentialRecord(path, user, password string) error {
	if err := validateCredentialIdentity(path, user); err != nil {
		return err
	}
	if err := validateCredentialPassword(password); err != nil {
		return err
	}
	records, err := readExistingCredentialRecords(path, "rotate")
	if err != nil {
		return err
	}
	idx := credentialIndex(records, user)
	if idx < 0 {
		return fmt.Errorf("user %q not found in %s; use add to create it", user, path)
	}
	rec, err := NewCredentialRecord(user, password, records[idx].Admin)
	if err != nil {
		return err
	}
	records[idx] = rec
	return WriteCredentialFile(path, records)
}

// SetCredentialEnabled sets Enabled=false (revoke) or Enabled=true (enable) on
// an existing record without touching its salt, hash, KDF params, or admin
// role, and writes atomically so running daemons pick it up on next login.
func SetCredentialEnabled(path, user string, enabled bool) error {
	if err := validateCredentialIdentity(path, user); err != nil {
		return err
	}
	records, err := readExistingCredentialRecords(path, "enable/revoke")
	if err != nil {
		return err
	}
	idx := credentialIndex(records, user)
	if idx < 0 {
		return fmt.Errorf("user %q not found in %s; use add to create it", user, path)
	}
	records[idx].Enabled = enabled
	return WriteCredentialFile(path, records)
}
