// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/scrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// baseCredentialRecord builds one valid default-KDF record through the shared
// provisioning path so tests never hard-code scrypt output.
func baseCredentialRecord(t *testing.T, user, password string, admin bool) CredentialRecord {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.json")
	if err := AddCredentialRecord(path, user, password, admin); err != nil {
		t.Fatalf("AddCredentialRecord seed: %v", err)
	}
	recs, err := ReadCredentialRecords(path)
	if err != nil {
		t.Fatalf("ReadCredentialRecords seed: %v", err)
	}
	return recs[0]
}

func writeRawCredentialRecords(t *testing.T, path string, recs []CredentialRecord) {
	t.Helper()
	data, err := json.Marshal(credentialFile{Format: credentialFileFormat, Users: recs})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertKDFLoadRejected(t *testing.T, rec CredentialRecord) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bad-kdf.json")
	writeRawCredentialRecords(t, path, []CredentialRecord{rec})
	_, err := ReadCredentialRecords(path)
	if !errors.Is(err, ErrBadCredentialFile) {
		t.Fatalf("ReadCredentialRecords err = %v, want ErrBadCredentialFile", err)
	}
	// Error text names the user for the operator, never salt or hash bytes.
	for _, secret := range []string{string(rec.Salt), string(rec.Hash), base64.StdEncoding.EncodeToString(rec.Salt), base64.StdEncoding.EncodeToString(rec.Hash)} {
		if len(secret) > 0 && strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked credential material: %v", err)
		}
	}
	if !strings.Contains(err.Error(), rec.User) {
		t.Fatalf("error does not name record user %q: %v", rec.User, err)
	}
}

func TestReadCredentialRecordsValidatesKDFAtLoad(t *testing.T) {
	base := baseCredentialRecord(t, "alice", "pw", false)
	cases := []struct {
		name string
		edit func(*CredentialRecord)
	}{
		{"non power of two N", func(r *CredentialRecord) { r.N = 16385 }},
		{"N too small", func(r *CredentialRecord) { r.N = 8192 }},
		{"N huge OOM", func(r *CredentialRecord) { r.N = 1 << 24 }},
		{"N above max bound", func(r *CredentialRecord) { r.N = 1<<20 + 1 }},
		{"N zero", func(r *CredentialRecord) { r.N = 0 }},
		{"R too small", func(r *CredentialRecord) { r.R = 7 }},
		{"R too big", func(r *CredentialRecord) { r.R = 33 }},
		{"R absurd", func(r *CredentialRecord) { r.R = 1000 }},
		{"P zero", func(r *CredentialRecord) { r.P = 0 }},
		{"P too big", func(r *CredentialRecord) { r.P = 17 }},
		{"P absurd", func(r *CredentialRecord) { r.P = 100 }},
		{"empty salt", func(r *CredentialRecord) { r.Salt = nil }},
		{"short salt", func(r *CredentialRecord) { r.Salt = make([]byte, 8) }},
		{"empty hash", func(r *CredentialRecord) { r.Hash = nil }},
		{"short hash", func(r *CredentialRecord) { r.Hash = make([]byte, 16) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := base
			tc.edit(&rec)
			assertKDFLoadRejected(t, rec)
		})
	}
}

func TestReadCredentialRecordsAcceptsValidKDFBounds(t *testing.T) {
	base := baseCredentialRecord(t, "alice", "min-pw", false)
	// Minimum N=16384 verifies the real password.
	hash, err := scrypt.Key([]byte("min-pw"), base.Salt, 16384, scryptR, scryptP, keyLen)
	if err != nil {
		t.Fatal(err)
	}
	minRec := base
	minRec.N = 16384
	minRec.Hash = hash
	path := filepath.Join(t.TempDir(), "min.json")
	writeRawCredentialRecords(t, path, []CredentialRecord{minRec})
	store, err := LoadCredentialStore(path)
	if err != nil {
		t.Fatalf("minimum valid N=16384 rejected: %v", err)
	}
	if !store.Verify("alice", "min-pw") || store.Verify("alice", "wrong") {
		t.Fatal("N=16384 record verified wrong password or rejected right one")
	}

	// Upper parameter bounds load cleanly (params only; no derivation needed to load).
	maxParams := base
	maxParams.N, maxParams.R, maxParams.P = 1<<20, 32, 16
	writeRawCredentialRecords(t, path, []CredentialRecord{maxParams})
	if _, err := LoadCredentialStore(path); err != nil {
		t.Fatalf("boundary KDF params N=1<<20 R=32 P=16 rejected: %v", err)
	}
}

func assertVerifyNoPanic(t *testing.T, label string, fn func() bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked on malformed KDF params instead of refusing cleanly: %v", label, r)
		}
	}()
	if fn() {
		t.Errorf("%s accepted malformed KDF record", label)
	}
}

func TestVerifyNeverPanicsOnBadKDFRecord(t *testing.T) {
	base := baseCredentialRecord(t, "mallory", "pw", false)
	base.N = 16385 // non-power-of-two N >= 16384 passed the old pre-check and panicked scrypt
	assertVerifyNoPanic(t, "CredentialRecord.Verify", func() bool { return base.Verify("pw") })
	store := NewCredentialStore([]CredentialRecord{base})
	assertVerifyNoPanic(t, "CredentialStore.Verify", func() bool { return store.Verify("mallory", "pw") })
}

func TestThrottledVerifierUsernameCyclingFromOneIP(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{baseCredentialRecord(t, "alice", "pw", false)})
	verifier := NewThrottledVerifier(store, 2, time.Minute)
	const source = "203.0.113.7"
	// 20 distinct usernames from one IP exceed the default per-IP aggregate budget
	// (10 * limit = 20 per window), while no single (user, IP) bucket exceeds 1.
	for i := 0; i < 20; i++ {
		if verifier.Verify(fmt.Sprintf("guess-%d", i), "wrong", source) {
			t.Fatalf("unknown guess %d unexpectedly verified", i)
		}
	}
	if verifier.Verify("alice", "pw", source) {
		t.Fatal("IP cycling usernames was never throttled: valid login still accepted from flooding IP")
	}
	// Another source IP is unaffected by that IP's budget exhaustion.
	if !verifier.Verify("alice", "pw", "198.51.100.4") {
		t.Fatal("unrelated source IP blocked by another IP's aggregate budget")
	}
}

func TestWriteCredentialFileTightensPermissionsAndReplaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "basic.json")
	rec := baseCredentialRecord(t, "alice", "pw", true)
	if err := WriteCredentialFile(path, []CredentialRecord{rec}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	fiBefore, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteCredentialFile(path, []CredentialRecord{rec}); err != nil {
		t.Fatalf("WriteCredentialFile over 0644 file: %v", err)
	}
	fiAfter, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	assertOwnerOnlyMode(t, path)
	if runtime.GOOS != "windows" && os.SameFile(fiBefore, fiAfter) {
		t.Fatal("WriteCredentialFile replaced permissions/content in place rather than atomic rename")
	}
	store, err := LoadCredentialStore(path)
	if err != nil || !store.Verify("alice", "pw") {
		t.Fatalf("rewritten file does not load and verify: store=%v err=%v", store, err)
	}
}

func assertOwnerOnlyMode(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credential file mode = %v, want 0600", info.Mode().Perm())
	}
}

func writeCredentialAlternating(t *testing.T, path string, setA, setB []CredentialRecord, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		set := setA
		if i%2 == 1 {
			set = setB
		}
		if err := WriteCredentialFile(path, set); err != nil {
			t.Errorf("write %d: %v", i, err)
			return
		}
	}
}

func runCredentialReader(path string, stop <-chan struct{}, errs chan<- error) {
	for {
		select {
		case <-stop:
			return
		default:
		}
		if _, err := LoadCredentialStore(path); err != nil {
			select {
			case errs <- err:
			default:
			}
		}
	}
}

func TestWriteCredentialFileConcurrentReadersNeverSeePartial(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "basic.json")
	setA := []CredentialRecord{baseCredentialRecord(t, "alice", "pw-a", false)}
	setB := []CredentialRecord{
		baseCredentialRecord(t, "bob", "pw-b", false),
		baseCredentialRecord(t, "carol", "pw-c", true),
	}
	if err := WriteCredentialFile(path, setA); err != nil {
		t.Fatal(err)
	}
	// Keep the original inode open across every write: once a rename unlinks an
	// unreferenced inode, filesystems with inode-number reuse (e.g. ext4, NTFS)
	// can hand that number to a later temp file, so an unheld start-vs-end
	// os.Stat pair can land back on the original number despite 50 real renames.
	// openCredentialFile includes FILE_SHARE_DELETE on Windows so holding the old
	// handle open does not itself block atomic rename replacement.
	beforeFile, err := openCredentialFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = beforeFile.Close() }()
	before, err := beforeFile.Stat()
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	errs := make(chan error, 64)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runCredentialReader(path, stop, errs)
		}()
	}
	writeCredentialAlternating(t, path, setA, setB, 50)
	close(stop)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent reader saw partial credential file: %v", err)
		break
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Fatal("50 writes never replaced the file inode: in-place write, not atomic rename")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "basic.json" {
		t.Fatalf("credential directory has leftover temp files: %v", entries)
	}
}

// startCredentialFileDaemon runs a real in-process Serve daemon with the remote
// TLS listener wired to basicPath, returning remote addr, CA path, and local root.
func startCredentialFileDaemon(t *testing.T, basicPath string) (addr, caPath, root string) {
	t.Helper()
	dir := t.TempDir()
	root = filepath.Join(dir, "state")
	cert, key := generateTestCertificate(t, filepath.Join(dir, "tls"), "127.0.0.1")
	remote := RemoteAccess{ListenAddr: "127.0.0.1:0", TLSCert: cert, TLSKey: key, BasicFile: basicPath}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- Serve(context.Background(), root, WithRemote(remote), WithCacheRoot(filepath.Join(dir, "cache")))
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c, err := DialLocal(ctx, root)
		if err == nil {
			_, _ = c.Stop(ctx, 2)
			_ = c.Close()
		}
		waitForDaemonExit(t, root)
	})
	deadline := time.Now().Add(15 * time.Second)
	for {
		st, err := tryStatus(root)
		if err == nil && st.Listen != "" && st.Listen != "local" {
			return st.Listen, cert, root
		}
		select {
		case err := <-serveErr:
			t.Fatalf("remote daemon exited during startup: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("remote listener never came up")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// remoteHealthCode dials the live TLS listener fresh, performs one Health RPC
// with the given Basic header, and returns its gRPC status code.
func remoteHealthCode(t *testing.T, addr, caPath, authorization string) codes.Code {
	t.Helper()
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("test CA PEM unusable")
	}
	tlsCreds := credentials.NewTLS(&tls.Config{RootCAs: pool, MinVersion: tlsMinVersion})
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(tlsCreds))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if authorization != "" {
		ctx = remoteMetadataContext(ctx, authorization)
	}
	_, err = gotdv1.NewDaemonClient(conn).Health(ctx, &gotdv1.HealthRequest{Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion}})
	if err == nil {
		return codes.OK
	}
	return status.Code(err)
}

func assertRemoteAuthCode(t *testing.T, addr, ca, user, password string, want codes.Code) {
	t.Helper()
	got := remoteHealthCode(t, addr, ca, basicAuth(user, password))
	if got != want {
		t.Fatalf("remote Health(%s): code = %v, want %v", user, got, want)
	}
}

func TestHotReloadEnabledToggleWithoutRestart(t *testing.T) {
	basic := filepath.Join(t.TempDir(), "basic.json")
	if err := AddCredentialRecord(basic, "mirror", "pw-one", false); err != nil {
		t.Fatal(err)
	}
	addr, ca, _ := startCredentialFileDaemon(t, basic)
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)

	recs, err := ReadCredentialRecords(basic)
	if err != nil {
		t.Fatal(err)
	}
	recs[0].Enabled = false
	if err := WriteCredentialFile(basic, recs); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.Unauthenticated)

	recs[0].Enabled = true
	if err := WriteCredentialFile(basic, recs); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)
}

func TestHotReloadFailsClosedAndRecovers(t *testing.T) {
	basic := filepath.Join(t.TempDir(), "basic.json")
	if err := AddCredentialRecord(basic, "mirror", "pw-one", false); err != nil {
		t.Fatal(err)
	}
	origRecs, err := ReadCredentialRecords(basic)
	if err != nil {
		t.Fatal(err)
	}
	addr, ca, root := startCredentialFileDaemon(t, basic)
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)

	// Corrupt JSON: fail closed for remote auth, local IPC still serves.
	if err := os.WriteFile(basic, []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.Unauthenticated)
	if _, err := tryHealth(root); err != nil {
		t.Fatalf("local RPC broke while credential file corrupt: %v", err)
	}
	if err := WriteCredentialFile(basic, origRecs); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)

	// Invalid KDF params in edited file: fail closed, never panic with Internal.
	bad := origRecs[0]
	bad.N = 16385
	writeRawCredentialRecords(t, basic, []CredentialRecord{bad})
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.Unauthenticated)
	if _, err := tryHealth(root); err != nil {
		t.Fatalf("local RPC broke on bad-KDF credential file: %v", err)
	}
	if err := WriteCredentialFile(basic, origRecs); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)

	// Deleted credential file: fails closed and recovers once restored.
	if err := os.Remove(basic); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.Unauthenticated)
	if err := WriteCredentialFile(basic, origRecs); err != nil {
		t.Fatal(err)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)
}

func runRemoteUserCLI(t *testing.T, stateDir, stdin string, args ...string) (string, error) {
	t.Helper()
	bin := buildGot(t)
	trackDaemonStateDir(t, stateDir)
	trackCommandStateDirs(t, stateDir, map[string]string{"GOT_DAEMON_ENDPOINT": ""}, args)
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = replaceTestEnv(os.Environ(), map[string]string{
		"GOT_DAEMON_STATE_DIR": stateDir,
		"GOT_DHT":              "off",
		"GOT_DAEMON_ENDPOINT":  "",
	})
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestHotReloadCLIRotateRevokeEnableWithoutRestart(t *testing.T) {
	basic := filepath.Join(t.TempDir(), "basic.json")
	if err := AddCredentialRecord(basic, "mirror", "pw-one", true); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(t.TempDir(), "cli-state")
	addr, ca, _ := startCredentialFileDaemon(t, basic)
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.OK)

	// Rotate password via real got CLI; running listener must pick it up at once.
	out, err := runRemoteUserCLI(t, stateDir, "pw-two\n", "daemon", "remote", "user", "rotate", "--file", basic, "--user", "mirror")
	if err != nil {
		t.Fatalf("rotate CLI failed: %v\n%s", err, out)
	}
	if strings.Contains(out, "pw-two") {
		t.Fatalf("rotate CLI printed password: %s", out)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-two", codes.OK)
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-one", codes.Unauthenticated)
	recs, err := ReadCredentialRecords(basic)
	if err != nil {
		t.Fatal(err)
	}
	if !recs[0].Admin {
		t.Fatal("rotate dropped admin role")
	}

	// Revoke via CLI without supplying a password.
	if out, err = runRemoteUserCLI(t, stateDir, "", "daemon", "remote", "user", "revoke", "--file", basic, "--user", "mirror"); err != nil {
		t.Fatalf("revoke CLI failed: %v\n%s", err, out)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-two", codes.Unauthenticated)

	// Re-enable via CLI: same rotated password works again.
	if out, err = runRemoteUserCLI(t, stateDir, "", "daemon", "remote", "user", "enable", "--file", basic, "--user", "mirror"); err != nil {
		t.Fatalf("enable CLI failed: %v\n%s", err, out)
	}
	assertRemoteAuthCode(t, addr, ca, "mirror", "pw-two", codes.OK)

	// Rotate of missing user fails and leaves policy untouched.
	if out, err = runRemoteUserCLI(t, stateDir, "pw-x\n", "daemon", "remote", "user", "rotate", "--file", basic, "--user", "ghost"); err == nil {
		t.Fatalf("rotate for missing user succeeded:\n%s", out)
	}
	assertOwnerOnlyMode(t, basic)
}
