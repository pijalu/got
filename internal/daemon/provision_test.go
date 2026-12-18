// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// parsedProvisionedCertificate reads the PEM a provisioning call wrote.
func parsedProvisionedCertificate(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read certificate: %v", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	return cert
}

// TestCreateRemoteCertificateWritesTheSubjectsClientsDial covers the host
// forms an operator writes: a DNS name, a wildcard name, an IP literal and a
// bracketed IPv6 literal, plus the default lifetime.
func TestCreateRemoteCertificateWritesTheSubjectsClientsDial(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	hosts := []string{"seedbox.example", "*.seedbox.example", "203.0.113.7", "[2001:db8::1]"}
	if err := CreateRemoteCertificate(certPath, keyPath, hosts, 0); err != nil {
		t.Fatalf("CreateRemoteCertificate: %v", err)
	}
	cert := parsedProvisionedCertificate(t, certPath)
	if got := strings.Join(cert.DNSNames, ","); got != "seedbox.example,*.seedbox.example" {
		t.Fatalf("DNS SANs = %q", got)
	}
	if len(cert.IPAddresses) != 2 || cert.IPAddresses[0].String() != "203.0.113.7" || cert.IPAddresses[1].String() != "2001:db8::1" {
		t.Fatalf("IP SANs = %v", cert.IPAddresses)
	}
	if !cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		t.Fatal("provisioned certificate is not its own trust anchor")
	}
	if lifetime := time.Until(cert.NotAfter); lifetime < 364*24*time.Hour || lifetime > DefaultRemoteCertValidity+time.Hour {
		t.Fatalf("default lifetime = %v, want about %v", lifetime, DefaultRemoteCertValidity)
	}
	// The daemon's own startup floor accepts the pair, so a provisioned relay
	// cannot fail to start for an algorithm reason.
	if _, err := LoadTLSConfig(certPath, keyPath); err != nil {
		t.Fatalf("LoadTLSConfig on the provisioned pair: %v", err)
	}
}

func TestCreateRemoteCertificateRefusesBadInput(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	for _, tc := range []struct {
		name  string
		cert  string
		key   string
		hosts []string
	}{
		{"no hosts", certPath, keyPath, nil},
		{"blank host", certPath, keyPath, []string{"   "}},
		{"host with a scheme", certPath, keyPath, []string{"https://seedbox.example"}},
		{"missing certificate path", "", keyPath, []string{"127.0.0.1"}},
		{"same file twice", certPath, certPath, []string{"127.0.0.1"}},
		{"missing parent directory", filepath.Join(dir, "no-such-dir", "remote.crt"), keyPath, []string{"127.0.0.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := CreateRemoteCertificate(tc.cert, tc.key, tc.hosts, time.Hour); err == nil {
				t.Fatalf("%s accepted", tc.name)
			}
		})
	}
	if _, err := os.Stat(certPath); !os.IsNotExist(err) {
		t.Fatalf("a refused provisioning left a certificate behind: %v", err)
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("a refused provisioning left a key behind: %v", err)
	}
}

// TestCreateRemoteCertificateLeavesAnExistingPairAlone keeps a second run from
// replacing the key a running daemon is serving with.
func TestCreateRemoteCertificateLeavesAnExistingPairAlone(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	if err := CreateRemoteCertificate(certPath, keyPath, []string{"127.0.0.1"}, time.Hour); err != nil {
		t.Fatalf("first CreateRemoteCertificate: %v", err)
	}
	keyBefore, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateRemoteCertificate(certPath, keyPath, []string{"other.example"}, time.Hour); err == nil {
		t.Fatal("second provisioning replaced an existing pair")
	}
	keyAfter, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyAfter) != string(keyBefore) {
		t.Fatal("existing private key changed after a refused provision")
	}
}

// TestAddCredentialRecordExtendsWithoutLosingRecords proves the file is a
// policy: adding a user keeps the ones already provisioned, and the daemon's
// own loader verifies every one of them.
func TestAddCredentialRecordExtendsWithoutLosingRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := AddCredentialRecord(path, "operator", "first-password", true); err != nil {
		t.Fatalf("first AddCredentialRecord: %v", err)
	}
	if err := AddCredentialRecord(path, "reader", "second-password", false); err != nil {
		t.Fatalf("second AddCredentialRecord: %v", err)
	}
	store, err := LoadCredentialStore(path)
	if err != nil {
		t.Fatalf("LoadCredentialStore: %v", err)
	}
	for user, want := range map[string]struct {
		password string
		admin    bool
	}{
		"operator": {"first-password", true},
		"reader":   {"second-password", false},
	} {
		record, ok := store.Lookup(user)
		if !ok {
			t.Fatalf("provisioned user %q is missing", user)
		}
		if record.Admin != want.admin {
			t.Fatalf("user %q admin = %v, want %v", user, record.Admin, want.admin)
		}
		if !store.Verify(user, want.password) {
			t.Fatalf("user %q does not verify its password", user)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("credential file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestAddCredentialRecordRefusals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	if err := AddCredentialRecord(path, "operator", "a-password", false); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{\"format\":99,\"users\":[]}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		path     string
		user     string
		password string
	}{
		{"duplicate user", path, "operator", "another-password"},
		{"empty password", path, "newcomer", ""},
		{"user with a space", path, "two words", "a-password"},
		{"empty user", path, "", "a-password"},
		{"missing file path", "", "newcomer", "a-password"},
		{"unreadable policy", corrupt, "newcomer", "a-password"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := AddCredentialRecord(tc.path, tc.user, tc.password, false); err == nil {
				t.Fatalf("%s accepted", tc.name)
			}
		})
	}
	records, err := ReadCredentialRecords(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].User != "operator" {
		t.Fatalf("refused provisioning changed the file: %+v", records)
	}
}
