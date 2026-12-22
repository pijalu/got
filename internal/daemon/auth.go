// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Remote Basic authentication: an operator-provisioned credential file whose
// records hold a salted, memory-hard (scrypt) password hash, verified by
// constant-time comparison, with layered per-(user, source) and per-source
// throttling plus a bounded concurrent KDF semaphore (see throttle.go).
// Credentials authorize daemon operations only; they are never repository
// signing identities and never relax client verification.

const (
	// scrypt parameters: memory-hard by construction (32 MiB per
	// verification at N=32768, r=8), the §6 requirement, and slow enough to
	// make online guessing expensive while keeping one verification well
	// under a second on ordinary hardware.
	scryptN = 32768
	scryptR = 8
	scryptP = 1
	// salt and derived authenticator lengths in bytes.
	saltLen = 32
	keyLen  = 32
	// credentialFileFormat is the only format this build reads.
	credentialFileFormat = 1

	// Accepted KDF parameter bounds at load and verify time. n must be a
	// power of two in [minScryptN, maxScryptN]; n=1<<20 caps one derivation at
	// 128*n*r = 128 MiB at r=8. r in [8, 32] and p in [1, 16] keep scrypt's
	// internal buffers bounded, and salt/hash lengths are fixed ranges so
	// constant-time compare never short-circuits on length.
	minScryptN = 16384
	maxScryptN = 1 << 20
	minScryptR = 8
	maxScryptR = 32
	minScryptP = 1
	maxScryptP = 16
	minSaltLen = 16
	maxSaltLen = 1024

	// Fixed public dummy material for unknown/disabled users: timing
	// equalization only, never a secret. dummySalt is 16 bytes and
	// dummyExpected is keyLen (32) bytes; both are immutable constants.
	dummySalt     = "got-auth-dummy12"
	dummyExpected = "got-dummy-auth-expected-key-0000"
)

// ErrBadCredentialFile reports a credential file that is unreadable, corrupt,
// an unsupported format, or holds invalid records: the daemon refuses to
// enable remote access with a broken policy rather than guessing.
var ErrBadCredentialFile = errors.New("invalid remote credential file")

// CredentialRecord is one provisioned Basic credential. Hash is the scrypt
// derived authenticator; Salt is per record, so identical passwords produce
// unrelated material. The plaintext password is never stored anywhere.
type CredentialRecord struct {
	User    string `json:"user"`
	Enabled bool   `json:"enabled"`
	Admin   bool   `json:"admin"`
	// KDF parameters are stored per record so provisioning can evolve
	// without breaking older files.
	N      int    `json:"n"`
	R      int    `json:"r"`
	P      int    `json:"p"`
	Salt   []byte `json:"salt"`
	Hash   []byte `json:"hash"`
	Scrypt int    `json:"-"`
}

// String renders the record for logs and diagnostics. §6 forbids the hash,
// the salt, or any password material in that output, so it names only the
// identity and role.
func (r CredentialRecord) String() string {
	role := "client"
	if r.Admin {
		role = "admin"
	}
	state := "enabled"
	if !r.Enabled {
		state = "disabled"
	}
	return fmt.Sprintf("%s (%s, %s)", r.User, role, state)
}

// deriveFunc derives one scrypt authenticator. It is a struct-field dependency
// on CredentialStore so tests can count/equate derivations without package-level
// mutable state or wall-clock timing assertions.
type deriveFunc func(password string, salt []byte, n, r, p int) ([]byte, error)

// NewCredentialRecord derives one record from a plaintext password with a
// fresh random salt. Hashing or entropy errors are returned, never panicked.
func NewCredentialRecord(user, password string, admin bool) (CredentialRecord, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return CredentialRecord{}, fmt.Errorf("read random credential salt: %w", err)
	}
	hash, err := deriveAuthenticator(password, salt, scryptN, scryptR, scryptP)
	if err != nil {
		return CredentialRecord{}, err
	}
	return CredentialRecord{
		User:    user,
		Enabled: true,
		Admin:   admin,
		N:       scryptN,
		R:       scryptR,
		P:       scryptP,
		Salt:    salt,
		Hash:    hash,
	}, nil
}

// validateScryptNumbers checks numeric scrypt parameters before scrypt.Key can
// allocate memory or reject N, so bad parameters can never panic or OOM.
func validateScryptNumbers(n, r, p int) error {
	if n < minScryptN || n > maxScryptN || n&(n-1) != 0 {
		return fmt.Errorf("scrypt n=%d must be a power of two in [%d, %d]", n, minScryptN, maxScryptN)
	}
	if r < minScryptR || r > maxScryptR {
		return fmt.Errorf("scrypt r=%d outside [%d, %d]", r, minScryptR, maxScryptR)
	}
	if p < minScryptP || p > maxScryptP {
		return fmt.Errorf("scrypt p=%d outside [%d, %d]", p, minScryptP, maxScryptP)
	}
	return nil
}

// validateKDFParams is the single KDF validation helper used at load time and
// inside verify (defense in depth). It never includes salt/hash/password bytes
// in its error text.
func validateKDFParams(n, r, p int, salt, hash []byte) error {
	if err := validateScryptNumbers(n, r, p); err != nil {
		return err
	}
	if len(salt) < minSaltLen || len(salt) > maxSaltLen {
		return fmt.Errorf("salt length %d outside [%d, %d] bytes", len(salt), minSaltLen, maxSaltLen)
	}
	if len(hash) != keyLen {
		return fmt.Errorf("authenticator length %d, want %d bytes", len(hash), keyLen)
	}
	return nil
}

// deriveAuthenticator runs the memory-hard KDF, returning an error instead of
// panicking on bad parameters or scrypt failures.
func deriveAuthenticator(password string, salt []byte, n, r, p int) ([]byte, error) {
	if err := validateScryptNumbers(n, r, p); err != nil {
		return nil, err
	}
	if len(salt) < minSaltLen || len(salt) > maxSaltLen {
		return nil, fmt.Errorf("salt length %d outside [%d, %d] bytes", len(salt), minSaltLen, maxSaltLen)
	}
	key, err := scrypt.Key([]byte(password), salt, n, r, p, keyLen)
	if err != nil {
		return nil, fmt.Errorf("scrypt key derivation: %w", err)
	}
	return key, nil
}

// runDummyScrypt performs one full default-cost scrypt derivation and constant-
// time comparison for paths that must refuse without leaking timing (unknown
// user, disabled user, invalid record). Always refuses.
func runDummyScrypt(password string, derive deriveFunc) {
	got, err := derive(password, []byte(dummySalt), scryptN, scryptR, scryptP)
	if err != nil {
		return
	}
	_ = subtle.ConstantTimeCompare(got, []byte(dummyExpected))
}

// verifyRecordWith checks one record, running exactly one derivation whether
// the record is enabled/valid or disabled/malformed so timing matches.
func verifyRecordWith(password string, r CredentialRecord, derive deriveFunc) bool {
	if !r.Enabled || r.User == "" || validateKDFParams(r.N, r.R, r.P, r.Salt, r.Hash) != nil {
		runDummyScrypt(password, derive)
		return false
	}
	want, err := derive(password, r.Salt, r.N, r.R, r.P)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(want, r.Hash) == 1
}

// Verify reports whether password matches this record. Disabled records and
// invalid KDF shapes run a dummy derivation and never verify or panic.
func (r CredentialRecord) Verify(password string) bool {
	return verifyRecordWith(password, r, deriveAuthenticator)
}

// credentialFile is the on-disk shape of --remote-basic-file.
type credentialFile struct {
	Format int                `json:"format"`
	Users  []CredentialRecord `json:"users"`
}

// WriteCredentialFile writes an operator-provisioned credential database via
// temp-file + fsync + atomic rename with 0600 owner-only permissions (also
// tightening any pre-existing looser file mode). Duplicate identities are
// refused: the file is a policy, not a log.
func WriteCredentialFile(path string, records []CredentialRecord) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("%w: empty credential file path", ErrBadCredentialFile)
	}
	seen := make(map[string]bool, len(records))
	for _, rec := range records {
		if rec.User == "" {
			return fmt.Errorf("%w: empty user name", ErrBadCredentialFile)
		}
		if seen[rec.User] {
			return fmt.Errorf("%w: duplicate user %q", ErrBadCredentialFile, rec.User)
		}
		seen[rec.User] = true
	}
	data, err := json.MarshalIndent(credentialFile{Format: credentialFileFormat, Users: records}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal credential file: %w", err)
	}
	return writeCredentialFileAtomic(path, data)
}

// writeCredentialFileAtomic writes data to a 0600 temp file in the target
// directory, syncs and closes it, then atomically renames it over path so
// concurrent readers and crash recovery never see a truncated file.
func writeCredentialFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	// MkdirAll keeps the mode of an existing directory untouched.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create credential directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".credentials-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary credential file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set temporary credential file mode: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary credential file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary credential file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary credential file: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("verify temporary credential file mode: %w", err)
	}
	if err := renameReplaceFile(tmpName, path); err != nil {
		return fmt.Errorf("atomically replace credential file %s: %w", path, err)
	}
	renamed = true
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("enforce owner-only credential file mode on %s: %w", path, err)
	}
	if err := syncDir(dir); err != nil {
		return fmt.Errorf("sync credential directory %s: %w", dir, err)
	}
	return nil
}

// renameReplaceAttempts and renameReplaceDelay bound how long credential
// rotation retries a transient Windows sharing refusal (40 x 50ms = 2s max).
// Off Windows renameSharingError is always false, so only one rename runs.
const (
	renameReplaceAttempts = 40
	renameReplaceDelay    = 50 * time.Millisecond
)

// renameReplaceFile atomically renames tmpName over path with POSIX rename
// semantics. os.Root.Rename uses FileRenameInformationEx with
// FILE_RENAME_POSIX_SEMANTICS on Windows (and renameat on unix), and readers
// opened via openCredentialFile hold FILE_SHARE_DELETE on Windows so an active
// reader never pins basic.json against replacement. Handles opened without
// FILE_SHARE_DELETE (for example antivirus scanners) can still cause brief
// sharing refusals on Windows, retried within the bounded budget above. Both
// names are basenames inside dir, so the operation never escapes dir.
func renameReplaceFile(tmpName, path string) error {
	dir := filepath.Dir(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for attempt := 1; ; attempt++ {
		err = root.Rename(filepath.Base(tmpName), filepath.Base(path))
		if err == nil || attempt >= renameReplaceAttempts || !renameSharingError(err) {
			return err
		}
		time.Sleep(renameReplaceDelay)
	}
}

// CredentialStore is the verified view of one credential file.
type CredentialStore struct {
	byUser map[string]CredentialRecord
	derive deriveFunc
}

// NewCredentialStore builds an in-memory store from provisioned records;
// tests and non-file provisioning paths use it.
func NewCredentialStore(records []CredentialRecord) *CredentialStore {
	store := &CredentialStore{
		byUser: make(map[string]CredentialRecord, len(records)),
		derive: deriveAuthenticator,
	}
	for _, rec := range records {
		store.byUser[rec.User] = rec
	}
	return store
}

// ReadCredentialRecords parses and validates an operator-provisioned file,
// including strict KDF bounds on EVERY record, so a bad file fails startup (or
// a hot reload) before any derivation runs. It is the one reader every
// provisioning path and the serving daemon share.
func ReadCredentialRecords(path string) ([]CredentialRecord, error) {
	f, err := openCredentialFile(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, &os.PathError{Op: "read", Path: path, Err: err}
	}
	var file credentialFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrBadCredentialFile, path, err)
	}
	if file.Format != credentialFileFormat {
		return nil, fmt.Errorf("%w: %s: format %d, want %d", ErrBadCredentialFile, path, file.Format, credentialFileFormat)
	}
	if len(file.Users) == 0 {
		return nil, fmt.Errorf("%w: %s: no users", ErrBadCredentialFile, path)
	}
	seen := make(map[string]bool, len(file.Users))
	for _, rec := range file.Users {
		if rec.User == "" {
			return nil, fmt.Errorf("%w: %s: empty user name", ErrBadCredentialFile, path)
		}
		if seen[rec.User] {
			return nil, fmt.Errorf("%w: %s: duplicate user %q", ErrBadCredentialFile, path, rec.User)
		}
		seen[rec.User] = true
		if err := validateKDFParams(rec.N, rec.R, rec.P, rec.Salt, rec.Hash); err != nil {
			return nil, fmt.Errorf("%w: %s: user %q: %v; re-provision the credential file with valid scrypt parameters",
				ErrBadCredentialFile, path, rec.User, err)
		}
	}
	return file.Users, nil
}

// LoadCredentialStore reads and validates an operator-provisioned file.
func LoadCredentialStore(path string) (*CredentialStore, error) {
	records, err := ReadCredentialRecords(path)
	if err != nil {
		return nil, err
	}
	return NewCredentialStore(records), nil
}

// Lookup returns the record for one user.
func (s *CredentialStore) Lookup(user string) (CredentialRecord, bool) {
	rec, ok := s.byUser[user]
	return rec, ok
}

func (s *CredentialStore) deriveFn() deriveFunc {
	if s.derive != nil {
		return s.derive
	}
	return deriveAuthenticator
}

// Verify reports whether user/password pair verifies. Unknown and disabled
// users execute the same single scrypt derivation and generic outcome.
func (s *CredentialStore) Verify(user, password string) bool {
	return s.VerifyContext(context.Background(), user, password)
}

// VerifyContext is Verify with context cancellation checked before KDF work.
func (s *CredentialStore) VerifyContext(ctx context.Context, user, password string) bool {
	_, ok := s.verifyContext(ctx, user, password)
	return ok
}

// verifyContext returns the matched record from THIS store snapshot so callers
// (the remote auth interceptor) never re-lookup against a newer/stale store.
func (s *CredentialStore) verifyContext(ctx context.Context, user, password string) (CredentialRecord, bool) {
	if ctx != nil && ctx.Err() != nil {
		return CredentialRecord{}, false
	}
	derive := s.deriveFn()
	rec, ok := s.byUser[user]
	if !ok {
		runDummyScrypt(password, derive)
		return CredentialRecord{}, false
	}
	if !verifyRecordWith(password, rec, derive) {
		return CredentialRecord{}, false
	}
	return rec, true
}

// BasicCredentials splits an RFC 7617 Authorization header value. The only
// accepted scheme is Basic with user:password; anything else is refused
// before any KDF work happens.
func BasicCredentials(header string) (user, password string, ok bool) {
	const scheme = "basic "
	if len(header) < len(scheme) || !strings.EqualFold(header[:len(scheme)], scheme) {
		return "", "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(header[len(scheme):]))
	if err != nil {
		return "", "", false
	}
	user, password, found := strings.Cut(string(raw), ":")
	if !found {
		return "", "", false
	}
	return user, password, true
}

// basicAuthorizationHeader renders the RFC 7617 Authorization value. It
// lives here so the client dialer and the tests share one definition.
func basicAuthorizationHeader(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}
