// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Bounded, O(1) amortized layered throttling and KDF concurrency limits for the
// remote control plane. Every budget and table bound is a per-instance field so
// nothing mutable lives at package scope.

const (
	// throttleMaxSources bounds each failure ring (per-(user, IP) and per-IP
	// aggregate): bounded memory under invented-user or IPv6-source floods.
	throttleMaxSources = 4096
	// defaultKDFConcurrency caps simultaneous scrypt derivations per verifier.
	// At default 32 MiB per derivation, 8 in flight is at most ~256 MiB.
	defaultKDFConcurrency = 8
	// ipBudgetMultiplier makes the default per-IP aggregate budget 10x the
	// per-(user, IP) budget (50/min at limit=5): high enough that normal
	// shared-NAT users are not locked out by one neighbor's 5 failures, yet
	// bounded against a single source cycling usernames.
	ipBudgetMultiplier = 10
)

// throttleKey identifies one (user, source) pair.
type throttleKey struct {
	user   string
	source string
}

// ttlSlot is one ring position holding a value and its fixed window expiry.
type ttlSlot[K comparable, V any] struct {
	key       K
	value     V
	expiresAt time.Time
	occupied  bool
}

// ttlRing is a fixed-capacity circular buffer paired with a position index.
// Insertion, lookup, removal, and eviction are all strict O(1): overwriting the
// head slot deletes the old key from the index ONLY if the index still points at
// that overwritten slot (lazy-deletion invariant). Memory is O(capacity).
// Callers serialize access with their own mutex; ttlRing itself is lock-free.
type ttlRing[K comparable, V any] struct {
	slots     []ttlSlot[K, V]
	positions map[K]int
	head      int
}

func newTTLRing[K comparable, V any](capacity int) *ttlRing[K, V] {
	if capacity < 1 {
		capacity = 1
	}
	return &ttlRing[K, V]{
		slots:     make([]ttlSlot[K, V], capacity),
		positions: make(map[K]int, capacity),
	}
}

// get returns the live value and its window expiry, or ok=false when absent or
// expired. Expired entries are lazily dropped on access (O(1), no scans).
func (r *ttlRing[K, V]) get(key K, now time.Time) (value V, expiresAt time.Time, ok bool) {
	var zero V
	pos, found := r.positions[key]
	if !found {
		return zero, time.Time{}, false
	}
	if pos < 0 || pos >= len(r.slots) {
		delete(r.positions, key)
		return zero, time.Time{}, false
	}
	slot := &r.slots[pos]
	if !slot.occupied || slot.key != key {
		delete(r.positions, key)
		return zero, time.Time{}, false
	}
	if !now.Before(slot.expiresAt) {
		r.remove(key)
		return zero, time.Time{}, false
	}
	return slot.value, slot.expiresAt, true
}

// put inserts or updates key with expiry. New keys claim the head slot in O(1).
func (r *ttlRing[K, V]) put(key K, value V, expiresAt time.Time) {
	if pos, found := r.positions[key]; found {
		if pos >= 0 && pos < len(r.slots) && r.slots[pos].occupied && r.slots[pos].key == key {
			r.slots[pos].value = value
			r.slots[pos].expiresAt = expiresAt
			return
		}
		delete(r.positions, key)
	}
	pos := r.head
	old := r.slots[pos]
	if old.occupied {
		// Only delete old.key if positions[old.key] still points at THIS slot.
		if mapped, exists := r.positions[old.key]; exists && mapped == pos {
			delete(r.positions, old.key)
		}
	}
	r.slots[pos] = ttlSlot[K, V]{key: key, value: value, expiresAt: expiresAt, occupied: true}
	r.positions[key] = pos
	r.head = (r.head + 1) % len(r.slots)
}

// remove drops key from both the index and its slot in O(1).
func (r *ttlRing[K, V]) remove(key K) {
	pos, found := r.positions[key]
	if !found {
		return
	}
	delete(r.positions, key)
	if pos >= 0 && pos < len(r.slots) && r.slots[pos].occupied && r.slots[pos].key == key {
		r.slots[pos] = ttlSlot[K, V]{}
	}
}

// ThrottledVerifier wraps a credential store with two bounded layers of failure
// budgets plus a global (per-verifier) concurrent scrypt semaphore:
//   - per-(user, sourceIP) budget: maxFailures attempts per window (default 5).
//   - per-sourceIP aggregate budget: maxIPFailures per window (default 10x =
//     50 at limit 5) independent of username, so cycling usernames from one IP
//     cannot burn unbounded KDF CPU/RAM.
//
// Counting is pessimistic: reserve increments BOTH counters under v.mu BEFORE
// running scrypt, so concurrent parallel bursts cannot all pass a pre-KDF check
// simultaneously. Successful auth clears only that (user, source) user budget;
// the per-IP aggregate decays by its time window so one account's success never
// clears an IP flood lockout. Attempts over budget fail BEFORE the semaphore and
// before scrypt. Semaphore waits honor ctx.Done() so RPC cancellation aborts
// queued derivations promptly.
type ThrottledVerifier struct {
	window      time.Duration
	maxFailures int
	// maxIPFailures is the per-source aggregate budget per window; 0 derives
	// the default 10*maxFailures on first use (tests may set it explicitly).
	maxIPFailures int
	maxEntries    int
	kdfLimit      int

	loadStore func() (*CredentialStore, error)

	mu           sync.Mutex
	userFailures *ttlRing[throttleKey, int]
	ipFailures   *ttlRing[string, int]
	sem          chan struct{}
}

// NewThrottledVerifier builds a throttling wrapper over a fixed in-memory store;
// maxFailures failures from one (user, source) pair use up its window budget.
func NewThrottledVerifier(store *CredentialStore, maxFailures int, window time.Duration) *ThrottledVerifier {
	return newThrottledVerifierWithLoader(func() (*CredentialStore, error) {
		if store == nil {
			return nil, errors.New("credential store is nil")
		}
		return store, nil
	}, maxFailures, window)
}

func newThrottledVerifierWithLoader(loadStore func() (*CredentialStore, error), maxFailures int, window time.Duration) *ThrottledVerifier {
	if maxFailures < 1 {
		maxFailures = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &ThrottledVerifier{
		window:        window,
		maxFailures:   maxFailures,
		maxIPFailures: ipBudgetMultiplier * maxFailures,
		maxEntries:    throttleMaxSources,
		kdfLimit:      defaultKDFConcurrency,
		loadStore:     loadStore,
	}
}

// initLocked initializes lazily-configured fields; called only with v.mu held.
func (v *ThrottledVerifier) initLocked() {
	if v.userFailures == nil {
		capHint := v.maxEntries
		if capHint < 1 {
			capHint = throttleMaxSources
		}
		v.userFailures = newTTLRing[throttleKey, int](capHint)
	}
	if v.ipFailures == nil {
		capHint := v.maxEntries
		if capHint < 1 {
			capHint = throttleMaxSources
		}
		v.ipFailures = newTTLRing[string, int](capHint)
	}
	if v.sem == nil {
		limit := v.kdfLimit
		if limit < 1 {
			limit = defaultKDFConcurrency
		}
		v.sem = make(chan struct{}, limit)
	}
	if v.maxIPFailures < 1 {
		v.maxIPFailures = ipBudgetMultiplier * v.maxFailures
		if v.maxIPFailures < v.maxFailures { // integer overflow guard
			v.maxIPFailures = v.maxFailures
		}
	}
}

// reserve atomically checks both budgets and pessimistically reserves one
// attempt slot in each. Returns false without incrementing when over budget.
func (v *ThrottledVerifier) reserve(user, source string, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.initLocked()

	key := throttleKey{user: user, source: source}
	userCount, userExp, userOK := v.userFailures.get(key, now)
	if userOK && userCount >= v.maxFailures {
		return false
	}
	ipCount, ipExp, ipOK := v.ipFailures.get(source, now)
	if ipOK && ipCount >= v.maxIPFailures {
		return false
	}
	if !userOK {
		userExp = now.Add(v.window)
	}
	v.userFailures.put(key, userCount+1, userExp)
	if !ipOK {
		ipExp = now.Add(v.window)
	}
	v.ipFailures.put(source, ipCount+1, ipExp)
	return true
}

func (v *ThrottledVerifier) clearUser(key throttleKey) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.userFailures != nil {
		v.userFailures.remove(key)
	}
}

func (v *ThrottledVerifier) semaphore() chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.initLocked()
	return v.sem
}

// Verify reports whether the credential is accepted right now.
func (v *ThrottledVerifier) Verify(user, password, source string) bool {
	_, ok := v.VerifyContext(context.Background(), user, password, source)
	return ok
}

// VerifyContext authenticates with context-aware semaphore waiting and returns
// the verified record from the exact store snapshot that verified it. Throttled
// and wrong-password (and store-unavailable fail-closed) outcomes are identical.
func (v *ThrottledVerifier) VerifyContext(ctx context.Context, user, password, source string) (CredentialRecord, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if user == "" || source == "" || ctx.Err() != nil {
		return CredentialRecord{}, false
	}
	// Load/refresh store before semaphore and budget reservation: a broken
	// credential file fails closed without burning scrypt slots or locking
	// users out once the operator repairs the file.
	store, err := v.loadStore()
	if err != nil || store == nil || ctx.Err() != nil {
		return CredentialRecord{}, false
	}
	if !v.reserve(user, source, time.Now()) {
		return CredentialRecord{}, false
	}
	sem := v.semaphore()
	if !acquireKDFSlot(ctx, sem) {
		return CredentialRecord{}, false
	}
	defer releaseKDFSlot(sem)
	rec, ok := store.verifyContext(ctx, user, password)
	if !ok {
		return CredentialRecord{}, false
	}
	v.clearUser(throttleKey{user: user, source: source})
	return rec, true
}

// acquireKDFSlot waits for one global KDF concurrency slot or ctx cancellation.
// On true the caller owns one slot and must release it via releaseKDFSlot.
func acquireKDFSlot(ctx context.Context, sem chan struct{}) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func releaseKDFSlot(sem chan struct{}) {
	<-sem
}

// Throttled reports whether the (user, source) pair has exhausted its budget in
// the current window. It never runs KDF work.
func (v *ThrottledVerifier) Throttled(user, source string) bool {
	key := throttleKey{user: user, source: source}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.initLocked()
	count, _, ok := v.userFailures.get(key, time.Now())
	return ok && count >= v.maxFailures
}
