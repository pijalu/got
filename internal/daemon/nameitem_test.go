// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// shortItemRefresh is the injected cadence the item tests run at: fast enough
// to observe several refresh rounds inside a bounded test, slow enough that
// per-round Put calls stay ordered.
const shortItemRefresh = 25 * time.Millisecond

// putRecorder is what the fake node remembers about every name-item Put.
type putRecorder struct {
	mu    sync.Mutex
	calls []putCall
	err   error
	// gate, when set, holds every Put until the test closes it or the caller's
	// context ends: a DHT write that outlives the daemon's start budget.
	gate chan struct{}
}

type putCall struct {
	sequence int64
	infoHash string
	repoID   string
}

func (r *putRecorder) record(key *identity.Key, sequence int64, infoHash string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, putCall{sequence: sequence, infoHash: infoHash, repoID: key.ID()})
}

// setErr flips the recorded failure mode under the recorder's lock.
func (r *putRecorder) setErr(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

func (r *putRecorder) putError() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

func (r *putRecorder) snapshot() []putCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]putCall{}, r.calls...)
}

// blockPuts makes every later Put wait for gate: how a real DHT write behaves
// when its replies are slow, bounded only by the caller's context.
func (r *putRecorder) blockPuts(gate chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gate = gate
}

// awaitGate waits for the configured gate, if any.
func (r *putRecorder) awaitGate(ctx context.Context) error {
	r.mu.Lock()
	gate := r.gate
	r.mu.Unlock()
	if gate == nil {
		return nil
	}
	select {
	case <-gate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// waitForPuts polls until the recorder holds at least n calls, returning them.
func waitForPuts(t *testing.T, r *putRecorder, n int) []putCall {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		calls := r.snapshot()
		if len(calls) >= n {
			return calls
		}
		if time.Now().After(deadline) {
			t.Fatalf("name item was put %d times, want at least %d; calls: %+v", len(calls), n, calls)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForPutAt polls until the recorder holds a put of one sequence, returning
// every call it saw: a republish is a network write that lands after the call
// that asked for it, so a count of puts cannot say which one arrived last.
func waitForPutAt(t *testing.T, r *putRecorder, sequence int64) []putCall {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		calls := r.snapshot()
		for _, call := range calls {
			if call.sequence == sequence {
				return calls
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("name item was never put at sequence %d; calls: %+v", sequence, calls)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitUntilPutsQuiet polls until the recorder stops growing across a full
// quiet window, returning the count: a refresh must actually stop, not
// merely slow. The window is sampled twice so an attempt landing inside it
// cannot end the wait — quiet means a whole window without a new attempt.
func waitUntilPutsQuiet(t *testing.T, r *putRecorder, quietFor time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var count int
	for {
		count = len(r.snapshot())
		time.Sleep(quietFor)
		still := len(r.snapshot())
		time.Sleep(quietFor)
		if len(r.snapshot()) == still {
			return still
		}
		if time.Now().After(deadline) {
			t.Fatalf("name item puts never settled (%d -> %d), want refresh to stop", count, still)
		}
	}
}

// itemNodeFor returns a probe whose fake node records name-item puts.
func itemNodeFor() (*discoveryOpenerProbe, *putRecorder) {
	rec := &putRecorder{}
	node := &fakeDiscoveryNode{recordingAnnouncer: newRecordingAnnouncer(), puts: rec}
	return &discoveryOpenerProbe{node: node}, rec
}

// rewritePublisherState overwrites the durable publisher state with a new
// sequence and info-hash, the way a publication done while the daemon was
// down would leave it. It mutates nothing else: same key, same repository,
// no new snapshot files.
func rewritePublisherState(t *testing.T, gitDir string, sequence int64, infoHash string) {
	t.Helper()
	path := filepath.Join(state.PublisherDir(gitDir), state.PublisherFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read publisher state: %v", err)
	}
	var rec state.Publisher
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("decode publisher state: %v", err)
	}
	rec.Sequence = sequence
	rec.SnapshotInfoHash = infoHash
	out, err := json.Marshal(&rec)
	if err != nil {
		t.Fatalf("encode publisher state: %v", err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatalf("write publisher state: %v", err)
	}
}

func TestNameItemPublisherAddsCurrentPeerHints(t *testing.T) {
	key, err := identity.Generate()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	node := &fakeDiscoveryNode{}
	publisher := newNamePublisher(node, time.Minute, func(msg string) { t.Log(msg) })
	var hintedHash string
	publisher.peerHints = func(infoHash string) []string {
		hintedHash = infoHash
		return []string{"192.168.0.137:57742", "203.0.113.7:57742"}
	}
	spec := nameItemSpec{repoID: key.ID(), sequence: 4, infoHash: "0000000000000000000000000000000000000000", key: key}

	if err := publisher.publishOne(context.Background(), key.ID(), spec); err != nil {
		t.Fatalf("publishOne: %v", err)
	}
	node.mu.Lock()
	defer node.mu.Unlock()
	if len(node.hintPuts) != 1 {
		t.Fatalf("peer hint puts = %d, want 1", len(node.hintPuts))
	}
	hints := node.hintPuts[0]
	wantPeers := []string{"192.168.0.137:57742", "203.0.113.7:57742"}
	if hintedHash != spec.infoHash || hints.Sequence != spec.sequence || hints.InfoHash != spec.infoHash || !slices.Equal(hints.Peers, wantPeers) {
		t.Fatalf("peer hints = %+v, want sequence %d, hash %s, current addresses", hints, spec.sequence, spec.infoHash)
	}
}

// TestDaemonRefreshesThePublisherNameItem proves the daemon owns the signed
// name after a registration: it puts the durable publisher state's sequence
// and info-hash with the repository's own key, keeps refreshing on the
// cadence, and never invents a new sequence (bugs.md §8.5).
func TestDaemonRefreshesThePublisherNameItem(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, repoID := pushFixture(t, root, "nameitem")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)

	calls := waitForPuts(t, puts, 1)
	first := calls[0]
	if first.sequence != 1 || first.repoID != repoID {
		t.Fatalf("first put = seq %d repo %s, want seq 1 for %s", first.sequence, first.repoID, repoID)
	}
	if first.infoHash == "" {
		t.Fatal("first put carries no info-hash")
	}
	// The cadence keeps it fresh: same sequence, same name, no new publication.
	waitForPuts(t, puts, 3)
	for _, call := range waitForPuts(t, puts, 3) {
		if call.sequence != 1 || call.infoHash != first.infoHash {
			t.Fatalf("refresh drifted: %+v, want seq 1 with info-hash %s", call, first.infoHash)
		}
	}
}

// TestNoAnnounceStillRefreshesNameItems pins the --no-announce boundary:
// peer announces stay silent, while the publisher's signed name item keeps
// refreshing — the node exists for names, not for announces (§8.4/§8.5).
func TestNoAnnounceStillRefreshesNameItems(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	policy := internetPolicyWithBootstrap("relay.example:6881")
	policy.NoAnnounce = true
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(policy),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, _ := pushFixture(t, root, "silentname")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)

	waitForPuts(t, puts, 1)
	held, starts := probe.node.snapshot()
	if starts != 0 || len(held) != 0 {
		t.Fatalf("no-announce daemon announced %v (%d starts), want silence", held, starts)
	}
	probe.node.mu.Lock()
	hintPuts := len(probe.node.hintPuts)
	probe.node.mu.Unlock()
	if hintPuts != 0 {
		t.Fatalf("no-announce daemon published %d peer hint records, want silence", hintPuts)
	}
}

// TestRestartReconcilesTheNameItemWithoutNewPublication proves a restarted
// daemon republishes exactly what the durable publisher state records — the
// sequence and info-hash a publication done while it was down left on disk —
// with the repository's existing key (bugs.md §8.5 restart).
func TestRestartReconcilesTheNameItemWithoutNewPublication(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	start := func() {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- Serve(ctx, root, WithCacheRoot(root+"/cache"),
				WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
				WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
		}()
		t.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("restarted daemon did not drain after context cancel")
			}
		})
		waitHealthy(t, root)
	}
	start()
	gitDir, repoID := pushFixture(t, root, "restart")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	waitForPuts(t, puts, 1)
	stopDaemonLocal(t, root)

	// A publication that happened while the daemon was down leaves newer
	// durable state. Nothing else changes: same key, same repository.
	const newSequence = 7
	const newInfoHash = "abcdef0123456789abcdef0123456789abcdef01"
	rewritePublisherState(t, gitDir, newSequence, newInfoHash)

	puts.setErr(nil)
	start()
	calls := waitForPutAt(t, puts, newSequence)
	found := false
	for _, call := range calls {
		if call.repoID != repoID {
			t.Fatalf("put names repo %s, want %s", call.repoID, repoID)
		}
		if call.sequence == newSequence {
			found = true
			if call.infoHash != newInfoHash {
				t.Fatalf("reconciled seq %d with info-hash %s, want %s", call.sequence, call.infoHash, newInfoHash)
			}
		}
	}
	if !found {
		t.Fatalf("restart never reconciled sequence %d; calls: %+v", newSequence, puts.snapshot())
	}
}

// TestRestartIsReadyWhileTheNamePutIsStillInFlight proves a restart does not owe
// its readiness to the DHT: `got daemon start` has a bounded start budget, and a
// durable signed-name republish whose replies are slow must not exhaust it and
// report a failure for a daemon that is in fact serving.
func TestRestartIsReadyWhileTheNamePutIsStillInFlight(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, _ := pushFixture(t, root, "slow-name")
	addPublisherSource(t, dialForTest(t, root), gitDir)
	waitForPuts(t, puts, 1)
	stopDaemonLocal(t, root)

	// The restart faces a name put that does not answer while the daemon starts.
	gate := make(chan struct{})
	slowProbe, slowPuts := itemNodeFor()
	slowPuts.blockPuts(gate)
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(slowProbe.open), WithItemRefreshInterval(shortItemRefresh))

	// Readiness happened; the signed name is still wanted once the write lands.
	close(gate)
	waitForPuts(t, slowPuts, 1)
}

// TestRemovedPublisherStopsRefreshing proves an unregistered publisher stops
// costing DHT writes the moment its record is gone.
func TestRemovedPublisherStopsRefreshing(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, repoID := pushFixture(t, root, "removed")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	waitForPuts(t, puts, 2)

	if _, err := c.RemoveRepository(context.Background(), repoID); err != nil {
		t.Fatalf("RemoveRepository: %v", err)
	}
	settled := waitUntilPutsQuiet(t, puts, 300*time.Millisecond)
	_ = settled
}

// TestMissingKeyStopsNameRefresh proves a publisher whose signing key
// vanished stops being refreshed instead of erroring forever: content keeps
// serving, only the name maintenance stops (bugs.md §8.5 missing keys).
func TestMissingKeyStopsNameRefresh(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, _ := pushFixture(t, root, "nokey")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	waitForPuts(t, puts, 1)

	keyPath := filepath.Join(gitDir, "got", "keys", "repository.mldsa87.pem")
	if err := os.Remove(keyPath); err != nil {
		t.Fatalf("remove key: %v", err)
	}
	// Re-registration re-reconciles: the durable state stands, the key is
	// gone, so the name refresh must stop without failing the record.
	if _, err := c.AddRepository(context.Background(), gitDir); err != nil {
		t.Fatalf("re-register after key loss: %v", err)
	}
	waitUntilPutsQuiet(t, puts, 300*time.Millisecond)
}

// TestWrongKeyIsNeverUsedForNames proves the identity boundary: a key that
// does not belong to the registered repository never mints its name — the
// reconciler refuses it and refreshes nothing in that repository's name
// (bugs.md §8.5 wrong keys).
func TestWrongKeyIsNeverUsedForNames(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(shortItemRefresh))
	gitDir, _ := pushFixture(t, root, "wrongkey")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	waitForPuts(t, puts, 1)

	// A different repository's key at the same path: loads fine, signs fine,
	// and must never publish this repository's name.
	otherDir, _ := pushFixture(t, root, "other")
	otherKey, err := publish.LoadKey(otherDir)
	if err != nil {
		t.Fatalf("load other key: %v", err)
	}
	keyPath := filepath.Join(gitDir, "got", "keys", "repository.mldsa87.pem")
	if err := otherKey.WriteFile(keyPath); err != nil {
		t.Fatalf("plant wrong key: %v", err)
	}
	if _, err := c.AddRepository(context.Background(), gitDir); err != nil {
		t.Fatalf("re-register after key swap: %v", err)
	}
	waitUntilPutsQuiet(t, puts, 300*time.Millisecond)
	for _, call := range puts.snapshot() {
		otherID := otherKey.ID()
		if call.repoID == otherID {
			t.Fatalf("the wrong key published a name for %s", otherID)
		}
	}
}

// TestItemRefreshIntervalFromEnv pins the operator/test injection channel:
// GOT_DHT_ITEM_REFRESH sets the daemon's name-item cadence, an unparsable
// value keeps the default rather than poisoning the daemon.
func TestItemRefreshIntervalFromEnv(t *testing.T) {
	t.Setenv("GOT_DHT_ITEM_REFRESH", "90s")
	if got := itemRefreshIntervalFromEnv(); got != 90*time.Second {
		t.Fatalf("item refresh interval from env = %v, want 90s", got)
	}
	t.Setenv("GOT_DHT_ITEM_REFRESH", "not-a-duration")
	if got := itemRefreshIntervalFromEnv(); got != 0 {
		t.Fatalf("unparsable item refresh interval = %v, want zero (keep default)", got)
	}
	t.Setenv("GOT_DHT_ITEM_REFRESH", "")
	if got := itemRefreshIntervalFromEnv(); got != 0 {
		t.Fatalf("unset item refresh interval = %v, want zero", got)
	}
}

// TestFailedNameItemPutsRetriesOnAPromptLadder proves a failed put is retried
// on a bounded ladder inside the cadence, not after it: three prompt attempts
// (an eighth, a quarter, then a half of the cadence) and then the cadence
// takes over. Before item 8, the next attempt waited a whole refresh round —
// at the default cadence that left a fresh publication unresolvable for
// 45 minutes (§8.6). The counts also bound the ladder from above: an
// escalating backoff, never a hot loop.
func TestFailedNameItemPutsRetriesOnAPromptLadder(t *testing.T) {
	probe, puts := itemNodeFor()
	root := t.TempDir()
	// Use a multi-second cadence so a descheduled CI worker cannot turn timer
	// latency into a false report that the prompt retry ladder never advanced.
	const cadence = 2 * time.Second
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(internetPolicyWithBootstrap("relay.example:6881")),
		WithDiscoveryOpener(probe.open), WithItemRefreshInterval(cadence))
	gitDir, repoID := pushFixture(t, root, "ladder")
	c := dialForTest(t, root)

	// The DHT is dark across the first episode: every put is refused, and
	// every refused attempt still lands in the recorder — the ladder is
	// counted in attempts, not successes.
	puts.setErr(errors.New("dht dark"))
	addPublisherSource(t, c, gitDir)

	// One episode: the immediate attempt plus three prompt retries, then a
	// cadence round. A cadence-only loop would produce two attempts in this
	// window (t=0 and t=cadence); the ladder produces five.
	wantPromptBurst(t, puts, 5, 5*time.Second, 8,
		"failed puts never climbed the ladder: the prompt retries are missing")

	// The DHT comes back: the next attempt succeeds and the ladder stands
	// down — from here the name rides the cadence alone.
	puts.setErr(nil)
	assertRecoveredPut(t, puts, repoID)

	// Three more ticks must carry cadence spacing: a burst of attempts after
	// recovery would mean the ladder never stood down on a healthy network.
	assertCadenceSpacing(t, puts, cadence)
}

// wantPromptBurst waits until the recorder counts want attempts within
// within, and refuses both a stalled ladder (fewer) and a hot loop (more
// than max — the backoff must exist).
func wantPromptBurst(t *testing.T, puts *putRecorder, want int, within time.Duration, max int, msg string) {
	t.Helper()
	deadline := time.Now().Add(within)
	for len(puts.snapshot()) < want {
		if time.Now().After(deadline) {
			t.Fatalf("%s: %d attempts in %v, want %d", msg, len(puts.snapshot()), within, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := len(puts.snapshot()); got > max {
		t.Fatalf("retry ladder fired %d times in %v, want a bounded backoff (max %d)", got, within, max)
	}
}

// assertRecoveredPut waits for the first successful re-publish and verifies
// the recovered item's identity: sequence 1 for this repository with an
// info-hash.
func assertRecoveredPut(t *testing.T, puts *putRecorder, repoID string) {
	t.Helper()
	before := len(puts.snapshot())
	deadline := time.Now().Add(5 * time.Second)
	for {
		calls := puts.snapshot()
		if len(calls) > before {
			last := calls[len(calls)-1]
			if last.repoID != repoID || last.sequence != 1 || last.infoHash == "" {
				t.Fatalf("recovered put = %+v, want seq 1 for %s with an info-hash", last, repoID)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("recovered DHT never re-published the name; calls: %d", len(calls))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// assertCadenceSpacing proves the ladder stood down: three cadence ticks
// after recovery must take at least one full cadence, because a healthy
// publisher re-puts on the cadence alone.
func assertCadenceSpacing(t *testing.T, puts *putRecorder, cadence time.Duration) {
	t.Helper()
	before := len(puts.snapshot())
	started := time.Now()
	deadline := started.Add(3*cadence + 5*time.Second)
	for len(puts.snapshot()) < before+3 {
		if time.Now().After(deadline) {
			t.Fatalf("recovered cadence never advanced; calls: %d", len(puts.snapshot()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if elapsed := time.Since(started); elapsed < cadence {
		t.Fatalf("3 ticks took %v after recovery, want cadence spacing — the ladder never stood down", elapsed)
	}
}
