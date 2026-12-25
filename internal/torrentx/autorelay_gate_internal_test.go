// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gotrelay"
)

func requireAutoAddrMatchesEndpoint(t *testing.T, host string, port int, wantEp string) {
	t.Helper()
	if net.JoinHostPort(host, strconv.Itoa(port)) != wantEp {
		t.Fatalf("got host:port %q,%d, want %s", host, port, wantEp)
	}
}

func requireWithoutRelayStripsAllRelayForms(t *testing.T, p *Peer, ep, staleEp string) {
	t.Helper()
	joined := []string{
		"203.0.113.1:1000", "203.0.113.77:9000", ep, staleEp, "192.168.1.5:1000",
	}
	got := p.withoutRelayAddr(joined)
	want := []string{"203.0.113.1:1000", "192.168.1.5:1000"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("withoutRelayAddr(%v) = %v, want %v", joined, got, want)
	}
	gotOnlyAuto := p.withoutAutoRelayAddr(joined)
	if !containsStr(gotOnlyAuto, "203.0.113.77:9000") || containsStr(gotOnlyAuto, ep) || containsStr(gotOnlyAuto, staleEp) {
		t.Fatalf("withoutAutoRelayAddr = %v", gotOnlyAuto)
	}
}

func requireAutoHintsCleared(t *testing.T, p *Peer, ep, staleEp string, hashA [20]byte) {
	t.Helper()
	if h, port := p.autoRelayAddr(); h != "" || port != 0 {
		t.Fatal("autoRelayAddr still non-empty after disconnect")
	}
	if h, port := p.autoRelayAddrFor(hashA); h != "" || port != 0 {
		t.Fatal("autoRelayAddrFor still non-empty after disconnect")
	}
	if got := p.AdvertiseAddrs(); containsStr(got, ep) || containsStr(got, staleEp) {
		t.Fatalf("AdvertiseAddrs kept auto hint after disconnect: %v", got)
	}
}

func TestAutoRelayPerHashAndUnscopedHintGates(t *testing.T) {
	server := startPeerRelay(t, nil)
	ep := server.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pub, err := gotrelay.DialPublisher(ctx, ep, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()

	var hashA, hashB [20]byte
	hashA[0], hashB[0] = 0xaa, 0xbb
	if err := pub.Register(ctx, hashA); err != nil {
		t.Fatalf("register hashA: %v", err)
	}

	c := newAutoRelayController(nil, nil, nil)
	c.snap.Store(&autoRelaySnapshot{pub: pub, endpoint: ep})
	p := &Peer{auto: c, relayEndpoint: "203.0.113.77:9000"}

	ah, aport := p.autoRelayAddrFor(hashA)
	requireAutoAddrMatchesEndpoint(t, ah, aport, ep)
	if h, port := p.autoRelayAddrFor(hashB); h != "" || port != 0 {
		t.Fatalf("autoRelayAddrFor(unready hashB) = %q,%d, want empty", h, port)
	}
	uh, uport := p.autoRelayAddr()
	requireAutoAddrMatchesEndpoint(t, uh, uport, ep)

	staleEp := "203.0.113.88:7777"
	c.advertisedAutoAddr.Store(&staleEp)
	requireWithoutRelayStripsAllRelayForms(t, p, ep, staleEp)
	if !containsStr(p.AdvertiseAddrsFor(hex.EncodeToString(hashA[:])), ep) {
		t.Fatalf("AdvertiseAddrsFor(hashA) missing %s", ep)
	}
	if containsStr(p.AdvertiseAddrsFor(hex.EncodeToString(hashB[:])), ep) {
		t.Fatal("AdvertiseAddrsFor(hashB) included relay for unready route")
	}

	_ = pub.Close()
	requireAutoHintsCleared(t, p, ep, staleEp, hashA)
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestAutoRelayAttachGuardAndConcurrentClose(t *testing.T) {
	p, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Seeder{peer: p}
	// AttachRelayAuto on plain peer initializes controller and listener once.
	if err := s.AttachRelayAuto([]string{"127.0.0.1:1"}); err != nil {
		_ = p.Close()
		t.Fatal(err)
	}
	firstAuto := p.auto
	firstListener := p.autoListener
	if err := s.AttachRelayAuto([]string{"127.0.0.1:2"}); err != nil {
		_ = p.Close()
		t.Fatal(err)
	}
	if p.auto != firstAuto || p.autoListener != firstListener {
		_ = p.Close()
		t.Fatal("second AttachRelayAuto replaced controller or listener")
	}
	if len(p.ListenAddrs()) != 1 {
		t.Fatalf("ListenAddrs changed after attach: %v", p.ListenAddrs())
	}

	runConcurrentAutoChurn(t, p, s)
	// Attach after close is refused cleanly, never panics.
	if err := s.AttachRelayAuto([]string{"127.0.0.1:1"}); err == nil {
		t.Fatal("AttachRelayAuto after Close returned nil error")
	}
}

func runConcurrentAutoChurn(t *testing.T, p *Peer, s *Seeder) {
	t.Helper()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				// Peer-level guarded attach is safe to call concurrently.
				_, _ = p.attachAutoRelay(newAutoRelayController(p, []string{"127.0.0.1:1"}, nil))
				p.notifyAutoRelay()
				_ = p.AdvertiseAddrsFor("0123456789abcdef0123456789abcdef01234567")
				_, _, _ = p.RelayState()
				_ = p.RelayRouteConflicts()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = s.AttachRelayAuto([]string{"127.0.0.1:1"})
	}()
	doneClose := make(chan error, 1)
	go func() { doneClose <- p.Close() }()
	wg.Wait()
	select {
	case err := <-doneClose:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close blocked during concurrent attach/notify")
	}
}

func requireHeldAutoReady(t *testing.T, p *Peer, ep string, mi []byte) {
	t.Helper()
	if _, err := p.Hold(context.Background(), mi); err != nil {
		_ = p.Close()
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if gotEp, connected, reg := p.RelayState(); gotEp == ep && connected && reg > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = p.Close()
	t.Fatal("auto session never connected for pump join test")
}

func TestAutoRelayCloseJoinsActivePumpAndController(t *testing.T) {
	server := startPeerRelay(t, nil)
	ep := server.Addr().String()
	root := t.TempDir()
	desc, stagingDir := stageRelayArtifact(t, root)

	cHooks := AutoRelayTestHooks{
		Lookup: func(context.Context) ([]string, error) { return []string{ep}, nil },
		Filter: func(addrs []string, _ func(net.IP) bool) []string { return append([]string(nil), addrs...) },
	}
	p, err := OpenPeerAutoRelayForTest(PeerConfig{
		DataDir: stagingDir, ListenAddr: "127.0.0.1:0", Public: true,
	}, cHooks)
	if err != nil {
		t.Fatal(err)
	}
	requireHeldAutoReady(t, p, ep, desc.Metainfo)

	c := p.auto
	l := p.autoListener
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-c.done:
	default:
		t.Fatal("controller done channel not closed when Peer.Close returned")
	}
	if c.pub != nil || c.pumpDone != nil || c.pumpStop != nil {
		t.Fatalf("session/pump state not cleaned on Close: pub=%v pumpDone=%v", c.pub, c.pumpDone)
	}
	if snap := c.snap.Load(); snap != nil {
		t.Fatal("snapshot not cleared on Close")
	}
	// l.Close is idempotent and Accept returns net.ErrClosed immediately.
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("listener Accept after Close = %v, want net.ErrClosed", err)
	}
}
