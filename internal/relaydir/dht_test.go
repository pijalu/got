// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2/krpc"
	peer_store "github.com/anacrolix/dht/v2/peer-store"
	"github.com/pijalu/got/internal/relaydir"
)

// TestAnnounceAndLookupRoundTripOverLoopbackDHT proves the full directory cycle
// on a private loopback DHT with real sockets and a literal peer store.
func TestAnnounceAndLookupRoundTripOverLoopbackDHT(t *testing.T) {
	root := startLoopbackDHT(t, nil, nil)
	second := startLoopbackDHT(t, []string{root.addr}, nil)
	bootstrap := []string{root.addr, second.addr}

	// A real loopback TCP listener supplies a distinct TCP port to announce.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp loopback: %v", err)
	}
	defer ln.Close()
	tcpPort := ln.Addr().(*net.TCPAddr).Port
	wantPeer := net.JoinHostPort("127.0.0.1", strconv.Itoa(tcpPort))

	lc := newTestLookupClient(t, bootstrap, 3*time.Second)

	nodes := []*loopbackDHT{root, second}
	// Pre-announce Lookup runs while no announcer is active, so every get_peers
	// at either bootstrap node is from LookupClient: all must carry ro:1 (Passive: true).
	prePeers, err := lc.Lookup(context.Background())
	if err != nil || prePeers == nil {
		t.Fatalf("pre-announce Lookup = %v, %v; want non-nil slice and nil error", prePeers, err)
	}
	getRO, getNonRO := combinedLookupReadOnlyCounts(nodes...)
	if getRO == 0 || getNonRO != 0 {
		t.Fatalf("Lookup get_peers ReadOnly counts: ro=%d nonRO=%d, want ro>0 and nonRO=0", getRO, getNonRO)
	}

	annCtx, annCancel := context.WithCancel(context.Background())
	defer annCancel()
	annDone := startTestAnnouncer(annCtx, tcpPort, bootstrap)

	found := lookupUntilContains(t, lc, wantPeer, 10*time.Second)
	assertRawLoopbackResult(t, found, wantPeer)
	sources := assertAnnouncerWireFlags(t, nodes, tcpPort, found)
	assertIntervalRepeats(t, nodes, annDone)
	assertAnnouncerStopsAndReleasesSocket(t, annCancel, annDone, sources)
}

func newTestLookupClient(t *testing.T, bootstrap []string, timeout time.Duration) *relaydir.LookupClient {
	t.Helper()
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr:      "127.0.0.1:0",
		Bootstrap:       bootstrap,
		GlobalBootstrap: true,
		Timeout:         timeout,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	t.Cleanup(func() { _ = lc.Close() })
	return lc
}

func startTestAnnouncer(ctx context.Context, tcpPort int, bootstrap []string) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- relaydir.RunAnnounce(ctx, relaydir.AnnounceConfig{
			Port:            tcpPort,
			ListenAddr:      "127.0.0.1:0",
			Bootstrap:       bootstrap,
			GlobalBootstrap: true, // explicit Bootstrap must suppress this fallback
			Interval:        150 * time.Millisecond,
			RoundTimeout:    3 * time.Second,
		})
	}()
	return done
}

func lookupUntilContains(t *testing.T, lc *relaydir.LookupClient, wantPeer string, timeout time.Duration) []string {
	t.Helper()
	var found []string
	eventually(t, timeout, 100*time.Millisecond, func() bool {
		peers, lerr := lc.Lookup(context.Background())
		if lerr != nil {
			t.Fatalf("Lookup during announce failed: %v", lerr)
		}
		if containsString(peers, wantPeer) {
			found = peers
			return true
		}
		return false
	}, "Lookup finds announced relay endpoint "+wantPeer)
	return found
}

func assertRawLoopbackResult(t *testing.T, found []string, wantPeer string) {
	t.Helper()
	if !slices.IsSorted(found) || containsString(found, "") {
		t.Fatalf("Lookup result invalid (unsorted or empty entry): %v", found)
	}
	filtered := relaydir.FilterPublicCandidates(found, nil)
	if filtered == nil {
		t.Fatal("FilterPublicCandidates returned nil slice")
	}
	if containsString(filtered, wantPeer) {
		t.Fatalf("FilterPublicCandidates kept loopback relay %q from %v", wantPeer, found)
	}
}

func assertAnnouncerWireFlags(t *testing.T, nodes []*loopbackDHT, tcpPort int, found []string) []string {
	t.Helper()
	nonRO, ro, ports, sources := combinedAnnounceStats(nodes...)
	if nonRO == 0 || ro != 0 {
		t.Fatalf("announce_peer ReadOnly counts: nonRO=%d ro=%d, want nonRO>0 and ro=0", nonRO, ro)
	}
	if !containsString(portsToStrings(ports), strconv.Itoa(tcpPort)) {
		t.Fatalf("wire announce_peer ports %v do not include TCP port %d", ports, tcpPort)
	}
	if len(sources) == 0 {
		t.Fatal("no announce_peer source addresses recorded")
	}
	// The announcer's UDP source port must NOT be advertised as the peer port.
	for _, src := range sources {
		_, p, err := net.SplitHostPort(src)
		if err != nil {
			t.Fatalf("bad source addr %q: %v", src, err)
		}
		udpEndpoint := net.JoinHostPort("127.0.0.1", p)
		if containsString(found, udpEndpoint) {
			t.Fatalf("Lookup returned UDP DHT source endpoint %q instead of TCP port: %v", udpEndpoint, found)
		}
	}
	return sources
}

func assertIntervalRepeats(t *testing.T, nodes []*loopbackDHT, annDone <-chan error) {
	t.Helper()
	countBefore, _, _, _ := combinedAnnounceStats(nodes...)
	eventually(t, 5*time.Second, 50*time.Millisecond, func() bool {
		countNow, _, _, _ := combinedAnnounceStats(nodes...)
		select {
		case err := <-annDone:
			t.Fatalf("RunAnnounce exited early during Interval repeats: %v", err)
		default:
		}
		return countNow >= countBefore+2
	}, "RunAnnounce repeats announce_peer rounds on Interval")
}

func assertAnnouncerStopsAndReleasesSocket(t *testing.T, cancel context.CancelFunc, annDone <-chan error, sources []string) {
	t.Helper()
	cancel()
	select {
	case err := <-annDone:
		if err != nil {
			t.Fatalf("RunAnnounce on ctx cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAnnounce did not return after ctx cancellation")
	}
	if len(sources) != 1 {
		t.Fatalf("announcer used %d UDP source addresses %v, want 1", len(sources), sources)
	}
	rebound, err := net.ListenUDP("udp4", mustResolveUDP(t, sources[0]))
	if err != nil {
		t.Fatalf("announcer UDP socket %s still bound after RunAnnounce returned: %v", sources[0], err)
	}
	_ = rebound.Close()
}

func portsToStrings(ports []int) []string {
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		out = append(out, strconv.Itoa(p))
	}
	return out
}

func TestLookupReturnsRawSeededPeersAndFiltersPorts(t *testing.T) {
	seed := func(s *literalPeerStore) {
		hash := peer_store.InfoHash(relaydir.DirectoryInfoHash)
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("8.8.8.8"), Port: 443})
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("1.1.1.1"), Port: 8443})
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("8.8.8.8"), Port: 443}) // duplicate
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("127.0.0.1"), Port: 9999})
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("10.0.0.5"), Port: 80})
		// Invalid peers Lookup must skip (port 0 and nil IP):
		s.seed(hash, krpc.NodeAddr{IP: net.ParseIP("8.8.8.8"), Port: 0})
		s.seed(hash, krpc.NodeAddr{IP: nil, Port: 1234})
	}
	node := startLoopbackDHT(t, nil, seed)

	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  []string{node.addr},
		Timeout:    4 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer lc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	raw, err := lc.Lookup(ctx)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	wantRaw := []string{"1.1.1.1:8443", "10.0.0.5:80", "127.0.0.1:9999", "8.8.8.8:443"}
	if !slices.Equal(raw, wantRaw) {
		t.Fatalf("raw Lookup = %v, want %v (unfiltered, sorted, deduped, no port 0)", raw, wantRaw)
	}
	// Only LookupClient queried node: its get_peers must all be read-only.
	if ro, nonRO := node.lookupReadOnlyCounts(); ro == 0 || nonRO != 0 {
		t.Fatalf("seeded Lookup get_peers ReadOnly counts: ro=%d nonRO=%d", ro, nonRO)
	}
	wantFiltered := []string{"1.1.1.1:8443", "8.8.8.8:443"}
	if got := relaydir.FilterPublicCandidates(raw, nil); !slices.Equal(got, wantFiltered) {
		t.Fatalf("FilterPublicCandidates(raw) = %v, want %v", got, wantFiltered)
	}
	blocked := func(ip net.IP) bool { return ip.Equal(net.ParseIP("8.8.8.8")) }
	if got := relaydir.FilterPublicCandidates(raw, blocked); !slices.Equal(got, []string{"1.1.1.1:8443"}) {
		t.Fatalf("FilterPublicCandidates(raw, blocked 8.8.8.8) = %v, want [1.1.1.1:8443]", got)
	}
}

func TestLookupQuietTimerStopsBeforeOverallTimeout(t *testing.T) {
	seed := func(s *literalPeerStore) {
		h := peer_store.InfoHash(relaydir.DirectoryInfoHash)
		s.seed(h, krpc.NodeAddr{IP: net.ParseIP("8.8.8.8"), Port: 443})
	}
	node := startLoopbackDHT(t, nil, seed)
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  []string{node.addr},
		Timeout:    5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	// Quiet timer should stop collection well before the 5s overall timeout once
	// peers arrive and 750ms DefaultLookupQuiet elapses.
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	peers, err := lc.Lookup(ctx)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Lookup = %v", err)
	}
	if !slices.Contains(peers, "8.8.8.8:443") {
		t.Fatalf("Lookup = %v, want to include seeded 8.8.8.8:443", peers)
	}
	if elapsed >= 5*time.Second {
		t.Fatalf("Lookup ran %v, did not stop on DefaultLookupQuiet before 5s Timeout", elapsed)
	}
	if err := lc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := lc.Lookup(ctx); err == nil {
		t.Fatal("Lookup after Close returned nil error")
	}
}

func TestLookupNeverFallsBackToPublicRouters(t *testing.T) {
	blackhole := startBlackholeUDP(t)
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr:      "127.0.0.1:0",
		Bootstrap:       []string{blackhole},
		GlobalBootstrap: true, // must be suppressed by non-empty Bootstrap
		Timeout:         700 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer lc.Close()

	start := time.Now()
	peers, err := lc.Lookup(context.Background())
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Lookup with unreachable loopback bootstrap returned error %v, want empty result with nil error", err)
	}
	if len(peers) != 0 || peers == nil {
		t.Fatalf("Lookup against blackhole bootstrap = %#v, want non-nil empty slice", peers)
	}
	if elapsed < 500*time.Millisecond || elapsed > 4*time.Second {
		t.Fatalf("Lookup elapsed = %v, want bounded by ~700ms Timeout", elapsed)
	}
}

func TestLookupHonorsContextCancellation(t *testing.T) {
	blackhole := startBlackholeUDP(t)
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr:      "127.0.0.1:0",
		Bootstrap:       []string{blackhole},
		GlobalBootstrap: true,
		Timeout:         10 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer lc.Close()

	// Already-cancelled caller ctx: Lookup returns ctx.Err() (context.Canceled).
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	if _, err := lc.Lookup(cctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Lookup with cancelled ctx error = %v, want context.Canceled", err)
	}

	// Mid-lookup caller cancellation aborts promptly and returns ctx.Err().
	mctx, mcancel := context.WithCancel(context.Background())
	cancelDone := make(chan error, 1)
	go func() {
		_, lerr := lc.Lookup(mctx)
		cancelDone <- lerr
	}()
	time.Sleep(80 * time.Millisecond)
	mcancel()
	select {
	case lerr := <-cancelDone:
		if !errors.Is(lerr, context.Canceled) {
			t.Fatalf("mid-lookup cancel error = %v, want context.Canceled", lerr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("mid-lookup cancellation did not unblock Lookup promptly")
	}
}

func startBlackholeUDP(t *testing.T) string {
	t.Helper()
	blackhole, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	stop := make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		_ = blackhole.Close()
	})
	go drainBlackhole(blackhole, stop)
	return blackhole.LocalAddr().String()
}

func drainBlackhole(conn *net.UDPConn, stop <-chan struct{}) {
	buf := make([]byte, 1500)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		if _, _, err := conn.ReadFromUDP(buf); err != nil {
			select {
			case <-stop:
				return
			default:
			}
		}
	}
}

func TestRunAnnounceLogsRoundTimeoutsAndKeepsRunningWithNilOrActiveLogf(t *testing.T) {
	// Reserve a closed loopback UDP port so announces reach nobody.
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	closedAddr := sock.LocalAddr().String()
	_ = sock.Close()

	// Logf nil-safe: RunAnnounce with unreachable bootstrap must not panic.
	nilCtx, nilCancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer nilCancel()
	err = relaydir.RunAnnounce(nilCtx, relaydir.AnnounceConfig{
		Port:         4444,
		ListenAddr:   "127.0.0.1:0",
		Bootstrap:    []string{closedAddr},
		Interval:     50 * time.Millisecond,
		RoundTimeout: 150 * time.Millisecond,
		Logf:         nil,
	})
	if err != nil {
		t.Fatalf("RunAnnounce with nil Logf and ctx timeout = %v, want nil", err)
	}

	runLoggedUnreachableAnnouncer(t, closedAddr)
}

func runLoggedUnreachableAnnouncer(t *testing.T, closedAddr string) {
	t.Helper()
	var logMu sync.Mutex
	var messages []string
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- relaydir.RunAnnounce(ctx, relaydir.AnnounceConfig{
			Port:         4444,
			ListenAddr:   "127.0.0.1:0",
			Bootstrap:    []string{closedAddr},
			Interval:     60 * time.Millisecond,
			RoundTimeout: 120 * time.Millisecond,
			Logf: func(msg string) {
				logMu.Lock()
				messages = append(messages, msg)
				logMu.Unlock()
			},
		})
	}()
	eventually(t, 5*time.Second, 25*time.Millisecond, func() bool {
		logMu.Lock()
		defer logMu.Unlock()
		return len(messages) >= 2
	}, "Logf records round timeout/failure messages across multiple rounds")
	select {
	case rerr := <-done:
		t.Fatalf("RunAnnounce returned early on round failure: %v", rerr)
	default:
	}
	cancel()
	select {
	case rerr := <-done:
		if rerr != nil {
			t.Fatalf("RunAnnounce after cancel = %v, want nil", rerr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAnnounce did not stop promptly after cancel")
	}
}
