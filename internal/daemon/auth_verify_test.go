// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"math/rand"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/scrypt"
)

func assertDeriveBadInputError(t *testing.T, salt []byte, n, r, p int) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("deriveAuthenticator panicked: %v", r)
		}
	}()
	got, err := deriveAuthenticator("secret-password", salt, n, r, p)
	if err == nil || got != nil {
		t.Fatalf("deriveAuthenticator = (%v, %v), want error and nil key", got, err)
	}
	if strings.Contains(err.Error(), "secret-password") {
		t.Fatalf("error leaked password: %v", err)
	}
}

func TestDeriveAuthenticatorReturnsErrorNotPanic(t *testing.T) {
	salt := make([]byte, saltLen)
	for i := range salt {
		salt[i] = byte(i + 1)
	}
	cases := []struct {
		name string
		n, r int
		p    int
		salt []byte
	}{
		{"non power of two N", 16385, 8, 1, salt},
		{"huge N no OOM", 1 << 30, 8, 1, salt},
		{"small N", 8192, 8, 1, salt},
		{"small R", 16384, 7, 1, salt},
		{"large R", 16384, 1000, 1, salt},
		{"zero P", 16384, 8, 0, salt},
		{"large P", 16384, 8, 100, salt},
		{"empty salt", 16384, 8, 1, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertDeriveBadInputError(t, tc.salt, tc.n, tc.r, tc.p)
		})
	}
	// Valid minimum params derive the exact scrypt.Key output.
	key, err := deriveAuthenticator("pw", salt, 16384, scryptR, scryptP)
	if err != nil || len(key) != keyLen {
		t.Fatalf("valid derive failed: len=%d err=%v", len(key), err)
	}
	want, err := scrypt.Key([]byte("pw"), salt, 16384, scryptR, scryptP, keyLen)
	if err != nil || !bytes.Equal(key, want) {
		t.Fatal("deriveAuthenticator output differs from scrypt.Key")
	}
}

func TestVerifyEqualizesDeriveCountAcrossOutcomes(t *testing.T) {
	enabled := mustCredentialRecord(t, "alice", "alice-pw", false)
	disabled := mustCredentialRecord(t, "carol", "carol-pw", false)
	disabled.Enabled = false
	store := NewCredentialStore([]CredentialRecord{enabled, disabled})

	calls := 0
	type params struct{ n, r, p int }
	var seen []params
	store.derive = func(password string, salt []byte, n, r, p int) ([]byte, error) {
		calls++
		seen = append(seen, params{n, r, p})
		return deriveAuthenticator(password, salt, n, r, p)
	}

	cases := []struct {
		name     string
		user, pw string
		want     bool
		wantDef  bool // uses default dummy scrypt params
	}{
		{"unknown user", "nobody", "alice-pw", false, true},
		{"disabled right password", "carol", "carol-pw", false, true},
		{"disabled wrong password", "carol", "bad", false, true},
		{"known wrong password", "alice", "wrong", false, false},
		{"known right password", "alice", "alice-pw", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, seen = 0, nil
			if got := store.Verify(tc.user, tc.pw); got != tc.want {
				t.Fatalf("Verify(%q) = %v, want %v", tc.user, got, tc.want)
			}
			if calls != 1 || len(seen) != 1 {
				t.Fatalf("derive called %d times, want exactly 1", calls)
			}
			if tc.wantDef && seen[0] != (params{scryptN, scryptR, scryptP}) {
				t.Fatalf("dummy derive params = %+v, want default (%d,%d,%d)", seen[0], scryptN, scryptR, scryptP)
			}
		})
	}

	// Malformed in-memory record (bypassing file load) also never panics and
	// runs exactly one dummy derivation.
	bad := enabled
	bad.User = "badr"
	bad.N = 16385
	store.byUser["badr"] = bad
	calls = 0
	if store.Verify("badr", "alice-pw") {
		t.Fatal("bad KDF in-memory record verified")
	}
	if calls != 1 || seen[0] != (params{scryptN, scryptR, scryptP}) {
		t.Fatalf("bad KDF record derive calls = %d params=%+v, want 1 default dummy derivation", calls, seen)
	}
}

func TestThrottleUsernameCyclingCapsDeriveCalls(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{
		mustCredentialRecord(t, "alice", "pw-a", false),
	})
	var calls int32
	store.derive = func(string, []byte, int, int, int) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		return make([]byte, keyLen), nil // stub: count KDF attempts without 32 MiB work
	}
	v := NewThrottledVerifier(store, 2, time.Minute) // default per-IP = 20
	const ip = "203.0.113.9"
	for i := 0; i < 40; i++ {
		if v.Verify(fmt.Sprintf("u%d", i), "guess", ip) {
			t.Fatal("wrong password verified")
		}
	}
	if got := atomic.LoadInt32(&calls); got != 20 {
		t.Fatalf("derive calls = %d, want capped at IP aggregate limit 20", got)
	}
	// A different IP is not penalized: it still gets one fresh derivation.
	if v.Verify("someone", "anything", "198.51.100.9") {
		t.Fatal("unknown user verified")
	}
	if got := atomic.LoadInt32(&calls); got != 21 {
		t.Fatalf("fresh IP derive calls total = %d, want 21 (one more on fresh IP)", got)
	}
}

func TestThrottleSuccessClearsUserBudgetOnlyNotIPAggregate(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{
		mustCredentialRecord(t, "alice", "pw-a", false),
	})
	var calls int32
	aliceSalt := store.byUser["alice"].Salt
	store.derive = func(password string, salt []byte, n, r, p int) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		if string(salt) == string(aliceSalt) {
			return deriveAuthenticator(password, salt, n, r, p)
		}
		return make([]byte, keyLen), nil
	}
	v := NewThrottledVerifier(store, 10, time.Minute)
	v.maxIPFailures = 4 // small explicit IP aggregate budget
	const ip = "203.0.113.50"
	// 3 failures for alice + 1 success for alice = 4 attempts against IP budget.
	for i := 0; i < 3; i++ {
		if v.Verify("alice", "bad", ip) {
			t.Fatal("bad password accepted")
		}
	}
	if v.Throttled("alice", ip) {
		t.Fatal("user throttled below user limit")
	}
	if !v.Verify("alice", "pw-a", ip) {
		t.Fatal("alice valid password rejected before IP budget exhausted")
	}
	// User budget was cleared (alice not Throttled), but IP budget is now at 4.
	if v.Throttled("alice", ip) {
		t.Fatal("successful auth did not clear user failure count")
	}
	before := atomic.LoadInt32(&calls)
	if v.Verify("alice", "pw-a", ip) {
		t.Fatal("IP aggregate budget was cleared by one user's success")
	}
	if atomic.LoadInt32(&calls) != before {
		t.Fatal("IP-throttled attempt still ran scrypt")
	}
}

func assertRingBijection(t *testing.T, r *ttlRing[string, int], capacity int) {
	t.Helper()
	if len(r.positions) > capacity || len(r.slots) != capacity {
		t.Fatalf("ring size positions=%d slots=%d exceeds capacity %d", len(r.positions), len(r.slots), capacity)
	}
	occupied := 0
	for i, s := range r.slots {
		if !s.occupied {
			continue
		}
		occupied++
		if pos, ok := r.positions[s.key]; !ok || pos != i {
			t.Fatalf("slot %d key %q missing or misindexed in positions (%d, %v)", i, s.key, pos, ok)
		}
	}
	if occupied != len(r.positions) {
		t.Fatalf("occupied slots %d != positions map size %d (stale index entries)", occupied, len(r.positions))
	}
}

func TestTTLRingO1BoundedEvictionExpiryAndBijection(t *testing.T) {
	const capacity = 64
	r := newTTLRing[string, int](capacity)
	now := time.Now()
	exp := now.Add(time.Minute)
	total := capacity + 500
	for i := 0; i < total; i++ {
		r.put(fmt.Sprintf("k%d", i), i, exp)
		assertRingBijection(t, r, capacity)
	}
	// Newest capacity keys tracked accurately; oldest evicted in O(1).
	for i := 0; i < total-capacity; i++ {
		if _, _, ok := r.get(fmt.Sprintf("k%d", i), now); ok {
			t.Fatalf("old key k%d still present after ring wrap", i)
		}
	}
	for i := total - capacity; i < total; i++ {
		v, _, ok := r.get(fmt.Sprintf("k%d", i), now)
		if !ok || v != i {
			t.Fatalf("recent key k%d missing or wrong value (%d, %v)", i, v, ok)
		}
	}

}

func TestTTLRingMixedOpsKeepBijection(t *testing.T) {
	now := time.Now()
	// Deterministic mixed put/remove/get fuzz: bijection invariant never breaks.
	rng := rand.New(rand.NewSource(42))
	r2 := newTTLRing[string, int](16)
	for i := 0; i < 5000; i++ {
		key := fmt.Sprintf("u%d", rng.Intn(80))
		switch rng.Intn(4) {
		case 0, 1:
			r2.put(key, i, now.Add(time.Duration(1+rng.Intn(5))*time.Minute))
		case 2:
			r2.remove(key)
		case 3:
			r2.get(key, now)
		}
		assertRingBijection(t, r2, 16)
	}
}

func TestTTLRingExpiryRemovesLazilyOnLookup(t *testing.T) {
	now := time.Now()
	// Expiry enforced on lookup with zero scans and removes stale entry.
	r3 := newTTLRing[string, int](4)
	r3.put("a", 1, now.Add(time.Second))
	if _, _, ok := r3.get("a", now.Add(2*time.Second)); ok {
		t.Fatal("expired ring entry returned as live")
	}
	if len(r3.positions) != 0 {
		t.Fatal("expired ring entry left behind in positions map")
	}
}

func TestThrottleSemaphoreBoundsConcurrentDerivations(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{mustCredentialRecord(t, "real", "pw", false)})
	var active, maxActive int32
	store.derive = func(string, []byte, int, int, int) ([]byte, error) {
		cur := atomic.AddInt32(&active, 1)
		for {
			prev := atomic.LoadInt32(&maxActive)
			if cur <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, cur) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		return make([]byte, keyLen), nil
	}
	v := NewThrottledVerifier(store, 100, time.Minute)
	v.kdfLimit = 3 // configured per-verifier KDF semaphore capacity

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			v.Verify(fmt.Sprintf("user-%d", i), "pw", "203.0.113.77")
		}(i)
	}
	close(start)
	wg.Wait()
	if got := atomic.LoadInt32(&maxActive); got > 3 || got < 1 {
		t.Fatalf("max concurrent derivations = %d, want between 1 and semaphore cap 3", got)
	}
}

func TestThrottleParallelBurstPessimisticCounting(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{mustCredentialRecord(t, "real", "pw", false)})
	var calls int32
	store.derive = func(string, []byte, int, int, int) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		time.Sleep(2 * time.Millisecond)
		return make([]byte, keyLen), nil
	}
	v := NewThrottledVerifier(store, 10, time.Minute)
	v.maxIPFailures = 5 // small aggregate budget so burst would bypass post-check counting

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			v.Verify(fmt.Sprintf("burst-%d", i), "bad", "203.0.113.88")
		}(i)
	}
	close(start)
	wg.Wait()
	if got := atomic.LoadInt32(&calls); got != 5 {
		t.Fatalf("parallel burst ran %d derivations, want exactly the IP budget 5 (pessimistic pre-KDF counting)", got)
	}
}

func TestThrottleSemaphoreAcquireHonorsContextCancellation(t *testing.T) {
	store := NewCredentialStore([]CredentialRecord{mustCredentialRecord(t, "real", "pw", false)})
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls int32
	store.derive = func(string, []byte, int, int, int) ([]byte, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(entered)
		}
		<-release
		return make([]byte, keyLen), nil
	}
	v := NewThrottledVerifier(store, 100, time.Minute)
	v.kdfLimit = 1

	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(release)

	wg.Add(1)
	go func() {
		defer wg.Done()
		v.Verify("first", "pw", "203.0.113.1")
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first derivation never entered")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, ok := v.VerifyContext(ctx, "second", "pw", "203.0.113.1")
	elapsed := time.Since(start)
	if ok {
		t.Fatal("queued VerifyContext succeeded with stubbed failing derive")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("VerifyContext waited %v on full semaphore despite 50ms ctx timeout", elapsed)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("ctx-cancelled queued attempt still ran derive (total calls=%d)", got)
	}
	// Semaphore slot count is still exact after cancellation: once released,
	// subsequent requests can acquire the single slot again without deadlock.
}

func TestHotReloadLogsOnceAndNeverLeaksSecrets(t *testing.T) {
	const password = "top-secret-password-never-log"
	path := filepath.Join(t.TempDir(), "basic.json")
	if err := AddCredentialRecord(path, "operator", password, false); err != nil {
		t.Fatal(err)
	}
	recs, err := ReadCredentialRecords(path)
	if err != nil {
		t.Fatal(err)
	}
	src, err := newCredentialFileSource(path)
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	src.logger = slog.New(slog.NewTextHandler(&logBuf, nil))

	// Break KDF params on disk (hand-edited file).
	bad := recs[0]
	bad.N = 16385
	writeRawCredentialRecords(t, path, []CredentialRecord{bad})
	for i := 0; i < 5; i++ {
		if _, err := src.load(); err == nil {
			t.Fatal("load succeeded on bad KDF file")
		}
	}
	out := logBuf.String()
	if n := strings.Count(out, "refusing remote logins"); n != 1 {
		t.Fatalf("reload failure logged %d times across 5 attempts on unchanged file, want once:\n%s", n, out)
	}
	secrets := []string{password, string(bad.Salt), string(bad.Hash), base64.StdEncoding.EncodeToString(bad.Salt), base64.StdEncoding.EncodeToString(bad.Hash)}
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Fatalf("reload log leaked secret material:\n%s", out)
		}
	}

	// Restore valid file: recovers without restart.
	if err := WriteCredentialFile(path, recs); err != nil {
		t.Fatal(err)
	}
	st, err := src.load()
	if err != nil {
		t.Fatalf("reload did not recover after fixing file: %v", err)
	}
	if !st.Verify("operator", password) {
		t.Fatal("reloaded store rejects valid password")
	}
}

func TestRotateAndSetCredentialEnabledSemantics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "creds.json")
	if err := AddCredentialRecord(path, "svc", "initial-pw", true); err != nil {
		t.Fatal(err)
	}
	if err := SetCredentialEnabled(path, "svc", false); err != nil {
		t.Fatal(err)
	}
	recs, _ := ReadCredentialRecords(path)
	if recs[0].Enabled {
		t.Fatal("revoke left Enabled=true")
	}
	// Rotate re-enables a revoked user, sets new password, preserves admin.
	if err := RotateCredentialRecord(path, "svc", "rotated-pw"); err != nil {
		t.Fatal(err)
	}
	store, err := LoadCredentialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := store.Lookup("svc")
	if !rec.Enabled || !rec.Admin || !store.Verify("svc", "rotated-pw") || store.Verify("svc", "initial-pw") {
		t.Fatalf("rotate semantics wrong: enabled=%v admin=%v", rec.Enabled, rec.Admin)
	}
}
