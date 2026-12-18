// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

// newCertPoolFromFile pins one provisioned certificate as the only trust
// anchor, the way GOT_REMOTE_CA does for a real client.
func newCertPoolFromFile(t *testing.T, path string) *x509.CertPool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read certificate: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		t.Fatal("provisioned certificate is not a usable PEM trust anchor")
	}
	return pool
}

// verifyPinned checks the provisioned certificate against the pinned pool for
// the name a client dials.
func verifyPinned(certPath string, pool *x509.CertPool, name string) (*x509.Certificate, error) {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, os.ErrInvalid
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	if _, err := cert.Verify(x509.VerifyOptions{DNSName: name, Roots: pool}); err != nil {
		return nil, err
	}
	return cert, nil
}

// withStdinHolding makes os.Stdin a file holding content, so the piped-password
// path is exercised the way automation uses it.
func withStdinHolding(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	os.Stdin = file
	t.Cleanup(func() {
		os.Stdin = original
		_ = file.Close()
	})
}

// TestDaemonRemoteCertProvisionsPair runs the real command and proves the
// artifacts it printed are the ones the daemon start flags consume: the printed
// names must exist, the key must be owner-only, and the TLS floor the server and
// client enforce must accept the pair.
func TestDaemonRemoteCertProvisionsPair(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	out := captureRun(t, "daemon", "remote", "cert", "--cert", certPath, "--key", keyPath,
		"--host", "127.0.0.1", "--host", "seedbox.example")
	for _, want := range []string{certPath, keyPath, "ML-DSA-87", "seedbox.example", "--remote-tls-cert", "--remote-ca-file"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cert output omits %q:\n%s", want, out)
		}
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat key: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %v, want 0600", info.Mode().Perm())
	}
	if _, err := daemon.LoadTLSConfig(certPath, keyPath); err != nil {
		t.Fatalf("provisioned pair rejected by the daemon TLS floor: %v", err)
	}
	// The certificate is its own trust anchor: a client pinning it verifies the
	// name it dials, which is the whole point of --host.
	pool := newCertPoolFromFile(t, certPath)
	for _, name := range []string{"127.0.0.1", "seedbox.example"} {
		if _, err := verifyPinned(certPath, pool, name); err != nil {
			t.Fatalf("pinned verification for %q: %v", name, err)
		}
	}
	if _, err := verifyPinned(certPath, pool, "other.example"); err == nil {
		t.Fatal("certificate verified a name no --host asked for")
	}
}

// TestDaemonRemoteCertRefusesOverwrite keeps a key from being replaced by a
// second invocation that meant another host name.
func TestDaemonRemoteCertRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	captureRun(t, "daemon", "remote", "cert", "--cert", certPath, "--key", keyPath, "--host", "127.0.0.1")
	before, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	err = run([]string{"daemon", "remote", "cert", "--cert", certPath, "--key", keyPath, "--host", "other.example"})
	if err == nil {
		t.Fatal("second provisioning overwrote an existing pair")
	}
	after, readErr := os.ReadFile(certPath)
	if readErr != nil || string(after) != string(before) {
		t.Fatalf("existing certificate changed after a refused provision: %v", readErr)
	}
}

func TestDaemonRemoteCertNeedsHostAndPaths(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "remote.crt")
	keyPath := filepath.Join(dir, "remote.key")
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no host", []string{"daemon", "remote", "cert", "--cert", certPath, "--key", keyPath}},
		{"no cert", []string{"daemon", "remote", "cert", "--key", keyPath, "--host", "127.0.0.1"}},
		{"same path", []string{"daemon", "remote", "cert", "--cert", certPath, "--key", certPath, "--host", "127.0.0.1"}},
		{"not a host", []string{"daemon", "remote", "cert", "--cert", certPath, "--key", keyPath, "--host", "not a host!"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := run(tc.args); err == nil {
				t.Fatalf("%v succeeded", tc.args)
			}
		})
	}
}

// TestDaemonRemoteUserPipedPasswordProvisionsTheRecord proves the documented
// automation path: the password arrives on stdin, and the file it writes is the
// one the daemon loads and verifies against.
func TestDaemonRemoteUserPipedPasswordProvisionsTheRecord(t *testing.T) {
	file := filepath.Join(t.TempDir(), "credentials.json")
	withStdinHolding(t, "s3cret-passphrase\n")
	out := captureRun(t, "daemon", "remote", "user", "--file", file, "--user", "operator", "--admin")
	for _, want := range []string{"operator", "admin", file, "--remote-basic-file"} {
		if !strings.Contains(out, want) {
			t.Fatalf("user output omits %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "s3cret-passphrase") {
		t.Fatalf("provisioning echoed the password:\n%s", out)
	}
	store, err := daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatalf("daemon cannot load the provisioned file: %v", err)
	}
	if !store.Verify("operator", "s3cret-passphrase") {
		t.Fatal("provisioned record does not verify the password")
	}
	if store.Verify("operator", "wrong") {
		t.Fatal("provisioned record verified a wrong password")
	}
	record, ok := store.Lookup("operator")
	if !ok || !record.Admin {
		t.Fatalf("provisioned record lost its admin role: %+v", record)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3cret-passphrase") {
		t.Fatal("credential file stores the plaintext password")
	}
}

// TestDaemonRemoteUserRefusals keeps the two operator mistakes that would
// silently break the policy: a duplicate identity and an empty password.
func TestDaemonRemoteUserRefusals(t *testing.T) {
	file := filepath.Join(t.TempDir(), "credentials.json")
	withStdinHolding(t, "first-password\n")
	captureRun(t, "daemon", "remote", "user", "--file", file, "--user", "operator")

	withStdinHolding(t, "second-password\n")
	if err := run([]string{"daemon", "remote", "user", "--file", file, "--user", "operator"}); err == nil {
		t.Fatal("duplicate user accepted")
	}
	withStdinHolding(t, "\n")
	if err := run([]string{"daemon", "remote", "user", "--file", file, "--user", "someone"}); err == nil {
		t.Fatal("empty password accepted")
	}
	// The file still holds exactly the first record.
	records, err := daemon.ReadCredentialRecords(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].User != "operator" {
		t.Fatalf("refused provisioning changed the file: %+v", records)
	}
}

// TestDaemonRemoteUserPromptsTwiceFromATerminal covers the interactive path: a
// typo in the confirmation is refused instead of provisioning a password the
// operator does not know.
func TestDaemonRemoteUserPromptsTwiceFromATerminal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "credentials.json")
	terminal := isStdinTerminal
	isStdinTerminal = func() bool { return true }
	t.Cleanup(func() { isStdinTerminal = terminal })

	answers := []string{"typed-once", "typed-twice"}
	prompt := readPasswordPrompt
	readPasswordPrompt = func(string) (string, error) {
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}
	t.Cleanup(func() { readPasswordPrompt = prompt })

	if err := run([]string{"daemon", "remote", "user", "--file", file, "--user", "operator"}); err == nil {
		t.Fatal("mismatched confirmation was accepted")
	}
	answers = []string{"typed-once", "typed-once"}
	captureRun(t, "daemon", "remote", "user", "--file", file, "--user", "operator")
	store, err := daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if !store.Verify("operator", "typed-once") {
		t.Fatal("confirmed password did not verify")
	}
}
