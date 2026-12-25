// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/torrentx"
)

// requireAutoEventually polls cond until it holds or timeout elapses.
func requireAutoEventually(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for: %s", timeout, what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func hasPeerAddr(addrs []string, target string) bool {
	for _, addr := range addrs {
		if addr == target {
			return true
		}
	}
	return false
}

// autoLoopbackFilter is a test-only filter seam for hermetic loopback tests:
// production default FilterPublicCandidates rightly rejects loopback IPs, and
// tests connecting to a loopback got-relay opt in explicitly here. SSRF tests
// leave Filter nil so the production default filter runs unmodified.
func autoLoopbackFilter(addrs []string, _ func(net.IP) bool) []string {
	return append([]string(nil), addrs...)
}

type fakeAutoNAT struct {
	mu   sync.Mutex
	ip   string
	port int
	ok   bool
}

func (m *fakeAutoNAT) Map(int) (string, int, bool)    { return m.get() }
func (m *fakeAutoNAT) TryMap(int) (string, int, bool) { return m.get() }
func (m *fakeAutoNAT) Release()                       {}

func (m *fakeAutoNAT) get() (string, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ip, m.port, m.ok
}

func (m *fakeAutoNAT) set(ip string, port int, ok bool) {
	m.mu.Lock()
	m.ip, m.port, m.ok = ip, port, ok
	m.mu.Unlock()
}

func startAutoRelayServer(t *testing.T, cfg gotrelay.Config) *gotrelay.Server {
	t.Helper()
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:0"
	}
	server, err := gotrelay.Listen(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-done; err != nil {
			t.Errorf("relay serve: %v", err)
		}
	})
	return server
}

func stageAutoArtifact(t *testing.T, root, name string, size int, seed byte) (artifact.Descriptor, string) {
	t.Helper()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*29 + int(seed))
	}
	srcDir := filepath.Join(root, "src-"+name)
	if err := os.MkdirAll(srcDir, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(srcDir, name+".src")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	staging, err := artifact.NewDir(filepath.Join(root, "stage-"+name))
	if err != nil {
		t.Fatal(err)
	}
	desc, err := staging.Ingest(src, name+".bundle")
	if err != nil {
		t.Fatal(err)
	}
	return desc, staging.Path()
}

func fetchOnlyFrom(t *testing.T, root, name string, desc artifact.Descriptor, peers ...string) []byte {
	t.Helper()
	consumer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir: filepath.Join(root, "consumer-"+name),
	})
	if err != nil {
		t.Fatalf("open consumer: %v", err)
	}
	defer consumer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	path, err := consumer.Fetch(ctx, torrentx.FetchSpec{
		Metainfo: desc.Metainfo, Peers: peers, WantSHA256: desc.SHA256, Timeout: 40 * time.Second,
	})
	if err != nil {
		t.Fatalf("fetch from %v: %v", peers, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != desc.Size {
		t.Fatalf("fetched %d bytes, want %d", len(data), desc.Size)
	}
	return data
}

func holdInAutoArtifact(t *testing.T, p *torrentx.Peer, dir string, mi []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := p.HoldIn(ctx, dir, mi); err != nil {
		t.Fatalf("HoldIn: %v", err)
	}
}

func holdAutoArtifact(t *testing.T, p *torrentx.Peer, mi []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := p.Hold(ctx, mi); err != nil {
		t.Fatalf("Hold: %v", err)
	}
}

func TestAutoRelayIdleNeverLooksUpOrDials(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	var lookups, dials atomic.Int32
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		NATMapper: &fakeAutoNAT{}, RelayBootstrap: []string{"127.0.0.1:1"},
	}, torrentx.AutoRelayTestHooks{
		Lookup: func(context.Context) ([]string, error) {
			lookups.Add(1)
			return []string{relaySrv.Addr().String()}, nil
		},
		Filter: autoLoopbackFilter,
		Dial: func(ctx context.Context, ep string) (*gotrelay.Publisher, error) {
			dials.Add(1)
			return gotrelay.DialPublisher(ctx, ep, nil)
		},
		RecheckInterval: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	time.Sleep(300 * time.Millisecond)
	if got := lookups.Load(); got != 0 {
		t.Fatalf("idle auto-relay ran %d lookups, want 0", got)
	}
	if got := dials.Load(); got != 0 {
		t.Fatalf("idle auto-relay ran %d dials, want 0", got)
	}
	if relaySrv.Stats().PublisherSessions != 0 {
		t.Fatalf("idle auto-relay opened relay sessions: %+v", relaySrv.Stats())
	}
	if hasPeerAddr(p.AdvertiseAddrs(), relaySrv.Addr().String()) {
		t.Fatalf("idle peer advertised relay endpoint: %v", p.AdvertiseAddrs())
	}
}

func TestAutoRelayPublicOutboundAddrNeverEngages(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	root := t.TempDir()
	desc, dataDir := stageAutoArtifact(t, root, "pubdirect", artifact.PieceLengthFloor+512, 3)
	var dials atomic.Int32
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: dataDir, ListenAddr: "0.0.0.0:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		OutboundAddrs: func() []string { return []string{"203.0.113.40"} },
		Lookup: func(context.Context) ([]string, error) {
			return []string{relaySrv.Addr().String()}, nil
		},
		Filter: autoLoopbackFilter,
		Dial: func(ctx context.Context, ep string) (*gotrelay.Publisher, error) {
			dials.Add(1)
			return gotrelay.DialPublisher(ctx, ep, nil)
		},
		RecheckInterval: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	holdAutoArtifact(t, p, desc.Metainfo)
	time.Sleep(350 * time.Millisecond)
	if dials.Load() != 0 || relaySrv.Stats().PublisherSessions != 0 {
		t.Fatalf("public direct peer dialed relay: dials=%d stats=%+v", dials.Load(), relaySrv.Stats())
	}
	if hasPeerAddr(p.AdvertiseAddrs(), relaySrv.Addr().String()) {
		t.Fatalf("public direct peer advertised relay: %v", p.AdvertiseAddrs())
	}
}

func TestAutoRelayDetachesWhenDirectPublicReturns(t *testing.T) {
	relaySrv := startAutoRelayServer(t, gotrelay.Config{})
	root := t.TempDir()
	desc, dataDir := stageAutoArtifact(t, root, "detach", artifact.PieceLengthFloor+512, 7)
	nat := &fakeAutoNAT{}
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: dataDir, ListenAddr: "0.0.0.0:0", Public: true, NATMapper: nat,
	}, torrentx.AutoRelayTestHooks{
		OutboundAddrs:   func() []string { return []string{"192.168.77.8"} },
		Lookup:          func(context.Context) ([]string, error) { return []string{relaySrv.Addr().String()}, nil },
		Filter:          autoLoopbackFilter,
		RecheckInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	holdAutoArtifact(t, p, desc.Metainfo)
	ep := relaySrv.Addr().String()
	requireAutoEventually(t, 10*time.Second, "auto session attaches when no public direct", func() bool {
		return hasPeerAddr(p.AdvertiseAddrs(), ep)
	})
	// Direct LAN hint is preserved alongside the auto relay hint.
	lanHint := net.JoinHostPort("192.168.77.8", portStringOf(t, p))
	if !hasPeerAddr(p.AdvertiseAddrs(), lanHint) {
		t.Fatalf("direct LAN hint %s lost when auto relay attached: %v", lanHint, p.AdvertiseAddrs())
	}

	nat.set("203.0.113.21", 34567, true)
	requireAutoEventually(t, 10*time.Second, "auto session detaches when direct public returns", func() bool {
		return relaySrv.Stats().PublisherSessions == 0 && !hasPeerAddr(p.AdvertiseAddrs(), ep)
	})
	if hasPeerAddr(p.AdvertiseAddrsFor(desc.InfoHash), ep) {
		t.Fatalf("detached auto hint still present in AdvertiseAddrsFor: %v", p.AdvertiseAddrsFor(desc.InfoHash))
	}
	if gotEndpoint, connected, _ := p.RelayState(); gotEndpoint != "" || connected {
		t.Fatalf("detached RelayState = (%q, %t), want empty and false", gotEndpoint, connected)
	}
}

func portStringOf(t *testing.T, p *torrentx.Peer) string {
	t.Helper()
	port, err := p.Port()
	if err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(port)
}

func TestAutoRelaySSRFPoisonedLookupNeverDialed(t *testing.T) {
	canary, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer canary.Close()
	canaryHits := make(chan struct{}, 16)
	go func() {
		for {
			conn, aerr := canary.Accept()
			if aerr != nil {
				return
			}
			_ = conn.Close()
			canaryHits <- struct{}{}
		}
	}()

	ranger := autoBlocklistRanger(t, "203.0.113.77\n")
	canaryPort := canary.Addr().(*net.TCPAddr).Port
	poison := []string{
		"127.0.0.1:" + portNumberString(canaryPort),
		"[::1]:" + portNumberString(canaryPort),
		"10.1.2.3:9000", "172.16.5.4:9000", "192.168.1.50:9000",
		"100.64.1.2:9000", "100.127.200.3:9000",
		"169.254.169.254:80", "169.254.1.1:80",
		"224.0.0.1:1234", "0.0.0.0:9000",
		"203.0.113.50:0", "203.0.113.50:70000",
		"relay.example.com:9000", "localhost:9000",
		"[fd00::1]:9000", "[fe80::1]:9000",
		"203.0.113.77:9000", // public but operator-blocklisted
	}
	var mu sync.Mutex
	var dialed []string
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		NATMapper: &fakeAutoNAT{}, IPBlocklist: ranger,
	}, torrentx.AutoRelayTestHooks{
		// Filter nil: production relaydir.FilterPublicCandidates runs unmodified.
		Lookup: func(context.Context) ([]string, error) { return poison, nil },
		Dial: func(_ context.Context, ep string) (*gotrelay.Publisher, error) {
			mu.Lock()
			dialed = append(dialed, ep)
			mu.Unlock()
			return nil, errors.New("instrumented dial stop")
		},
		LookupRetry:     60 * time.Millisecond,
		BackoffBase:     50 * time.Millisecond,
		BackoffMax:      100 * time.Millisecond,
		RecheckInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	stageAndHoldIn(t, p, "ssrfhold", 41)
	time.Sleep(500 * time.Millisecond)

	mu.Lock()
	gotDialed := append([]string(nil), dialed...)
	mu.Unlock()
	if len(gotDialed) != 0 {
		t.Fatalf("production filter allowed poisoned candidates to dial: %v", gotDialed)
	}
	select {
	case <-canaryHits:
		t.Fatal("canary loopback listener received a connection from poisoned lookup")
	default:
	}
}

func TestAutoRelayDefaultFilterKeepsOnlyUnblocklistedPublic(t *testing.T) {
	ranger := autoBlocklistRanger(t, "203.0.113.77\n")
	raw := []string{
		"127.0.0.1:9000", "192.168.0.5:9000", "100.64.5.6:9000",
		"203.0.113.77:9000",          // blocklisted public
		"203.0.113.99:8443",          // allowed public IPv4
		"[2001:4860:4860::8888]:443", // allowed public IPv6
	}
	allowed := map[string]bool{"203.0.113.99:8443": true, "[2001:4860:4860::8888]:443": true}
	var mu sync.Mutex
	seen := map[string]int{}
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		NATMapper: &fakeAutoNAT{}, IPBlocklist: ranger,
	}, torrentx.AutoRelayTestHooks{
		Lookup: func(context.Context) ([]string, error) { return raw, nil },
		Dial: func(_ context.Context, ep string) (*gotrelay.Publisher, error) {
			mu.Lock()
			seen[ep]++
			mu.Unlock()
			return nil, errors.New("recorded only")
		},
		BackoffBase:     40 * time.Millisecond,
		BackoffMax:      80 * time.Millisecond,
		RecheckInterval: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	stageAndHoldIn(t, p, "filterok", 43)
	requireAutoEventually(t, 5*time.Second, "both public candidates attempted", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return seen["203.0.113.99:8443"] > 0 && seen["[2001:4860:4860::8888]:443"] > 0
	})
	mu.Lock()
	defer mu.Unlock()
	for ep, n := range seen {
		if !allowed[ep] {
			t.Fatalf("filter allowed non-public or blocklisted candidate %s (%d dials)", ep, n)
		}
	}
}
