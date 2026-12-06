// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// recordingAnnouncer records every Announce call so a test can prove the
// engine advertised what it seeded. It fails nothing: the tests below assert
// that announces happen, not how the DHT answered.
type recordingAnnouncer struct {
	mu     sync.Mutex
	live   map[string]int
	starts int
}

func newRecordingAnnouncer() *recordingAnnouncer {
	return &recordingAnnouncer{live: make(map[string]int)}
}

func (r *recordingAnnouncer) Announce(infoHash string, port int) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.starts++
	r.live[infoHash] = port
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			delete(r.live, infoHash)
		})
	}, nil
}

func (r *recordingAnnouncer) snapshot() (map[string]int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]int, len(r.live))
	for hash, port := range r.live {
		out[hash] = port
	}
	return out, r.starts
}

// serveStateRoot runs one foreground daemon against an explicit state root —
// the restart tests re-serve the same root, which the mint-a-temp-root helper
// cannot express.
func serveStateRoot(t *testing.T, root string, opts ...ServeOption) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, root, opts...) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("daemon did not drain after context cancel")
		}
	})
	select {
	case err := <-done:
		t.Fatalf("daemon Serve exited during startup: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	waitHealthy(t, root)
}

// addPublisherSource registers gitDir as a publisher record and fails when
// the daemon refuses or reports anything but OK.
func addPublisherSource(t *testing.T, c *Client, gitDir string) *gotdv1.Repository {
	t.Helper()
	add, err := c.AddRepository(context.Background(), gitDir)
	if err != nil {
		t.Fatalf("AddRepository: %v", err)
	}
	if add.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("add code = %v (%s)", add.GetCode(), add.GetMessage())
	}
	rec := add.GetRepository()
	if rec == nil || rec.GetKind() != KindPublisher {
		t.Fatalf("add returned %+v, want a publisher record", rec)
	}
	return rec
}

// enginePort reads the swarm port the daemon's engine listens on.
func enginePort(t *testing.T, root string) int {
	t.Helper()
	c, err := DialLocal(context.Background(), root)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = c.Close() }()
	st, err := c.Status(context.Background())
	if err != nil {
		t.Fatalf("daemon status: %v", err)
	}
	if len(st.GetSwarmAddrs()) == 0 {
		t.Fatalf("daemon reports no swarm addresses")
	}
	_, port, err := net.SplitHostPort(st.GetSwarmAddrs()[0])
	if err != nil {
		t.Fatalf("swarm address %q: %v", st.GetSwarmAddrs()[0], err)
	}
	value := 0
	for _, r := range port {
		if r < '0' || r > '9' {
			t.Fatalf("swarm port %q is not numeric", port)
		}
		value = value*10 + int(r-'0')
	}
	return value
}

// TestNetworkPolicyDrivesEngineListener proves the policy decides the swarm
// socket: the loopback posture binds 127.0.0.1 (the library default the
// tests rely on), while the internet posture binds every interface — the
// daemon a production handoff gets (bugs.md §8 root cause 1).
func TestNetworkPolicyDrivesEngineListener(t *testing.T) {
	loopbackRoot := t.TempDir()
	serveStateRoot(t, loopbackRoot, WithCacheRoot(loopbackRoot+"/cache"),
		WithNetworkPolicy(LoopbackPolicy()))
	st := statusForTest(t, loopbackRoot)
	if len(st.GetSwarmAddrs()) == 0 {
		t.Fatalf("loopback daemon reports no swarm addresses")
	}
	for _, addr := range st.GetSwarmAddrs() {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("swarm address %q: %v", addr, err)
		}
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			t.Fatalf("loopback daemon serves %q, want a loopback bind", addr)
		}
	}

	internetRoot := t.TempDir()
	serveStateRoot(t, internetRoot, WithCacheRoot(internetRoot+"/cache"),
		WithNetworkPolicy(InternetPolicy()))
	st = statusForTest(t, internetRoot)
	if len(st.GetSwarmAddrs()) == 0 {
		t.Fatalf("internet daemon reports no swarm addresses")
	}
	for _, addr := range st.GetSwarmAddrs() {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("swarm address %q: %v", addr, err)
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			t.Fatalf("internet daemon serves %q, want a non-loopback bind", addr)
		}
	}
}

// TestStatusLoopbackAdvertisedEqualsBind pins the explicit-bind semantics:
// what the daemon announces is exactly what it bound, and nothing names an
// unspecified host.
func TestStatusLoopbackAdvertisedEqualsBind(t *testing.T) {
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(LoopbackPolicy()))
	st := statusForTest(t, root)
	binds := st.GetSwarmBindAddrs()
	if len(binds) == 0 {
		t.Fatal("daemon reports no swarm bind addresses")
	}
	if got, want := st.GetSwarmAddrs(), binds; len(got) != len(want) {
		t.Fatalf("swarm_addrs %v != swarm_bind_addrs %v for an explicit bind", got, want)
	}
	for i, addr := range st.GetSwarmAddrs() {
		if addr != binds[i] {
			t.Fatalf("swarm_addrs[%d] = %q, want the bind %q", i, addr, binds[i])
		}
		if isUnspecifiedSwarmHost(t, addr) {
			t.Fatalf("loopback daemon advertised an unspecified host: %q", addr)
		}
	}
}

// TestStatusInternetBindIsWildcardAdvertiseNeverIs pins the internet posture:
// the raw bind is honestly wildcard, while the advertised view — the one
// peers and pointers see — never names an unspecified host, even before any
// router mapping is proven.
func TestStatusInternetBindIsWildcardAdvertiseNeverIs(t *testing.T) {
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"),
		WithNetworkPolicy(InternetPolicy()))
	st := statusForTest(t, root)
	binds := st.GetSwarmBindAddrs()
	if len(binds) == 0 {
		t.Fatal("daemon reports no swarm bind addresses")
	}
	wildcard := false
	for _, addr := range binds {
		if isUnspecifiedSwarmHost(t, addr) {
			wildcard = true
		}
	}
	if !wildcard {
		t.Fatalf("internet daemon binds %v, want a wildcard bind", binds)
	}
	for _, addr := range st.GetSwarmAddrs() {
		if isUnspecifiedSwarmHost(t, addr) {
			t.Fatalf("internet daemon advertised an unspecified host: %q", addr)
		}
	}
}

// isUnspecifiedSwarmHost reports whether the address carries an unspecified
// host, failing the test when the address does not parse at all.
func isUnspecifiedSwarmHost(t *testing.T, addr string) bool {
	t.Helper()
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("swarm address %q: %v", addr, err)
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsUnspecified()
}

// statusForTest reads the daemon status via the local client.
func statusForTest(t *testing.T, root string) *gotdv1.StatusReply {
	t.Helper()
	c, err := DialLocal(context.Background(), root)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = c.Close() }()
	st, err := c.Status(context.Background())
	if err != nil {
		t.Fatalf("daemon status: %v", err)
	}
	return st
}

// TestInjectedAnnouncerAnnouncesRegisteredSeeds proves the announcer option
// reaches the engine: registering one publisher source announces every torrent
// it verified, on the engine's actual swarm port. This is the injection
// contract item 8's daemon needs; the production wiring chooses the announcer
// in a later phase, which is why the production handoff itself is covered by
// the e2e handoff test.
func TestInjectedAnnouncerAnnouncesRegisteredSeeds(t *testing.T) {
	announcer := newRecordingAnnouncer()
	root := t.TempDir()
	cache := root + "/cache"
	serveStateRoot(t, root, WithCacheRoot(cache), WithAnnouncer(announcer),
		WithAnnounceInterval(time.Hour))
	gitDir, repoID := pushFixture(t, root, "announce")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)

	port := enginePort(t, root)
	held, starts := announcer.snapshot()
	// A publication is a snapshot plus its chunks; every one of them is a
	// torrent the daemon verified and must advertise.
	if len(held) < 2 {
		t.Fatalf("daemon announced %d torrents (%v), want the snapshot and its chunks", len(held), held)
	}
	if starts != len(held) {
		t.Fatalf("announcer was called %d times but holds %d entries", starts, len(held))
	}
	for hash, announced := range held {
		if announced != port {
			t.Fatalf("announced %s on port %d, want the engine port %d", hash, announced, port)
		}
	}
	if repoID == "" {
		t.Fatal("fixture returned an empty repository id")
	}
	// The statistics gauges must tell the same truth as the announcer:
	// every announced torrent is wanted and live, and no mounted torrent
	// without an announce is counted (item 8).
	stats, err := c.Statistics(context.Background())
	if err != nil {
		t.Fatalf("Statistics: %v", err)
	}
	if stats.GetAnnounces() != int64(len(held)) || stats.GetAnnouncesLive() != int64(len(held)) {
		t.Fatalf("statistics announces = (%d want, %d live), want (%d, %d)",
			stats.GetAnnounces(), stats.GetAnnouncesLive(), len(held), len(held))
	}
}

// TestNoTrackerDaemonStillAnnouncesToDHT pins the opt-out matrix's tracker
// boundary (bugs.md §8.7): --no-tracker removes tracker carriers only. The
// engine's DHT announcer is independent of tracker selection, so a
// no-tracker daemon still advertises every verified seed to discovery —
// the exact opposite of the --no-announce silence pinned above it.
func TestNoTrackerDaemonStillAnnouncesToDHT(t *testing.T) {
	announcer := newRecordingAnnouncer()
	root := t.TempDir()
	serveStateRoot(t, root, WithCacheRoot(root+"/cache"), WithAnnouncer(announcer),
		WithAnnounceInterval(time.Hour), WithNoTrackers())
	gitDir, _ := pushFixture(t, root, "no-tracker")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)

	held, starts := announcer.snapshot()
	if len(held) < 2 {
		t.Fatalf("no-tracker daemon announced %d torrents (%v), want the snapshot and its chunks on the DHT", len(held), held)
	}
	if starts != len(held) {
		t.Fatalf("announcer was called %d times but holds %d entries", starts, len(held))
	}
}

// TestInjectedAnnouncerReannouncesAfterRestart proves recovery announces too:
// a restarted daemon re-seeds the registry's sources at startup and the same
// injected announcer carries them back into discovery, with no new
// registration step.
func TestInjectedAnnouncerReannouncesAfterRestart(t *testing.T) {
	first := newRecordingAnnouncer()
	root := t.TempDir()
	cache := root + "/cache"
	serveStateRoot(t, root, WithCacheRoot(cache), WithAnnouncer(first),
		WithAnnounceInterval(time.Hour))
	gitDir, _ := pushFixture(t, root, "recover")
	c := dialForTest(t, root)
	addPublisherSource(t, c, gitDir)
	if _, starts := first.snapshot(); starts == 0 {
		t.Fatal("first daemon announced nothing after registration")
	}
	stopDaemonLocal(t, root)

	// The restarted daemon points at the same state root and cache root: the
	// registry on disk is the only thing that tells it what to re-seed.
	second := newRecordingAnnouncer()
	serveStateRoot(t, root, WithCacheRoot(cache), WithAnnouncer(second),
		WithAnnounceInterval(time.Hour))
	held, starts := second.snapshot()
	if starts == 0 || len(held) < 2 {
		t.Fatalf("restarted daemon announced %d torrents in %d calls, want recovery to re-advertise them", len(held), starts)
	}
	port := enginePort(t, root)
	for hash, announced := range held {
		if announced != port {
			t.Fatalf("restarted daemon announced %s on port %d, want the engine port %d", hash, announced, port)
		}
	}
}
