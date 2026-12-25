// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
)

func TestAutoRelayOpenPeerValidationRefusalsAndOrder(t *testing.T) {
	cases := []struct {
		name string
		cfg  PeerConfig
		want string
	}{
		{
			name: "explicit relay endpoint",
			cfg:  PeerConfig{RelayAuto: true, Public: true, RelayEndpoint: "203.0.113.1:9000"},
			want: "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin",
		},
		{
			name: "explicit relay key file",
			cfg:  PeerConfig{RelayAuto: true, Public: true, RelayKeyFile: "/nonexistent/key"},
			want: "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin",
		},
		{
			name: "explicit relay pin",
			cfg:  PeerConfig{RelayAuto: true, Public: true, RelayCertPin: "sha256/pin"},
			want: "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin",
		},
		{
			name: "advertise",
			cfg:  PeerConfig{RelayAuto: true, Public: true, Advertise: " 203.0.113.2:9000 "},
			want: "relay-auto cannot be combined with --advertise",
		},
		{
			name: "non-public listener",
			cfg:  PeerConfig{RelayAuto: true, Public: false},
			want: "relay-auto requires a public listener",
		},
		{
			name: "no-announce",
			cfg:  PeerConfig{RelayAuto: true, Public: true, NoAnnounce: true},
			want: "relay-auto cannot be combined with --no-announce",
		},
		{
			name: "relay conflict outranks advertise public and noannounce",
			cfg: PeerConfig{
				RelayAuto: true, Public: false, Advertise: "203.0.113.2",
				NoAnnounce: true, RelayEndpoint: "203.0.113.1:9000",
			},
			want: "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin",
		},
		{
			name: "advertise conflict outranks non-public and noannounce",
			cfg:  PeerConfig{RelayAuto: true, Public: false, Advertise: "203.0.113.2", NoAnnounce: true},
			want: "relay-auto cannot be combined with --advertise",
		},
		{
			name: "non-public outranks noannounce",
			cfg:  PeerConfig{RelayAuto: true, Public: false, NoAnnounce: true},
			want: "relay-auto requires a public listener",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Reserve a concrete loopback TCP port and release it so we can
			// prove a refused OpenPeer neither binds nor leaks that socket.
			probe, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := probe.Addr().String()
			_ = probe.Close()

			cfg := tc.cfg
			cfg.ListenAddr = addr
			cfg.DataDir = t.TempDir()
			p, err := OpenPeer(cfg)
			if p != nil {
				_ = p.Close()
				t.Fatal("refused config returned non-nil peer")
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("OpenPeer error = %v, want substring %q", err, tc.want)
			}
			rebind, err := net.Listen("tcp4", addr)
			if err != nil {
				t.Fatalf("refused OpenPeer left socket bound on %s: %v", addr, err)
			}
			_ = rebind.Close()
		})
	}
}

func requireNoAutoListenerInListenAddrs(t *testing.T, p *Peer) {
	t.Helper()
	if p.auto == nil || p.autoListener == nil {
		t.Fatal("RelayAuto did not attach controller and listener")
	}
	addrs := p.ListenAddrs()
	if len(addrs) == 0 {
		t.Fatal("ListenAddrs empty")
	}
	for _, addr := range addrs {
		if strings.Contains(addr, autoRelayListenerName) {
			t.Fatalf("ListenAddrs leaked synthetic auto listener address: %v", addrs)
		}
	}
	port, err := p.Port()
	if err != nil || port <= 0 {
		t.Fatalf("Port() = %d, %v", port, err)
	}
	if got := p.client.LocalPort(); got != port {
		t.Fatalf("client.LocalPort() = %d, want %d (synthetic listener disturbed port)", got, port)
	}
}

func requireExplicitRelayUntouched(t *testing.T, p *Peer) {
	t.Helper()
	if p.relayEndpoint != "" || p.relay != nil || p.liveRelay.Load() != nil || p.relayKey != nil {
		t.Fatal("auto mode touched explicit relay state")
	}
	ep, connected, registered := p.RelayState()
	if ep != "" || connected || registered != 0 || p.RelayRouteConflicts() != 0 {
		t.Fatalf("idle RelayState = (%q, %t, %d), conflicts %d", ep, connected, registered, p.RelayRouteConflicts())
	}
}

func requireListenerAcceptClosed(t *testing.T, l *autoRelayListener) {
	t.Helper()
	acceptDone := make(chan error, 1)
	go func() {
		_, aerr := l.Accept()
		acceptDone <- aerr
	}()
	select {
	case aerr := <-acceptDone:
		if !errors.Is(aerr, net.ErrClosed) {
			t.Fatalf("Accept after Close error = %v, want net.ErrClosed", aerr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Accept still blocked after Close")
	}
}

func TestAutoRelayOpenPeerValidListenerAndRelayStateUntouched(t *testing.T) {
	p, err := OpenPeer(PeerConfig{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"},
	})
	if err != nil {
		t.Fatalf("OpenPeer with RelayAuto: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	requireNoAutoListenerInListenAddrs(t, p)
	requireExplicitRelayUntouched(t, p)
	listenerAddr := p.autoListener.Addr()
	if strings.Contains(listenerAddr.String(), ":") || strings.Contains(listenerAddr.Network(), ":") {
		t.Fatalf("listener Addr contains colon: %q %q", listenerAddr.Network(), listenerAddr.String())
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	requireListenerAcceptClosed(t, p.autoListener)
}

func TestAutoRelayListenerAcceptBlocksUntilClosed(t *testing.T) {
	l := newAutoRelayListener()
	accepted := make(chan error, 1)
	go func() {
		_, err := l.Accept()
		accepted <- err
	}()
	select {
	case err := <-accepted:
		t.Fatalf("Accept returned early with %v (must block until Close)", err)
	case <-time.After(60 * time.Millisecond):
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal("second listener Close not idempotent")
	}
	select {
	case err := <-accepted:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Accept error = %v, want net.ErrClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not unblock Accept")
	}
}

func TestAutoRelayRouteClaimsAndDesiredRoutes(t *testing.T) {
	h1, h2, shared := [20]byte{1}, [20]byte{2}, [20]byte{3}
	rc := routeClaims{
		want:      map[[20]byte]struct{}{},
		owner:     map[[20]byte]string{},
		ambiguous: map[[20]byte]bool{},
	}
	rc.add("identity-A", [][20]byte{h1, shared})
	rc.add("identity-B", [][20]byte{shared, h2})
	rc.add("identity-C", [][20]byte{shared}) // must never resurrect ambiguous hash

	if _, ok := rc.want[h1]; !ok {
		t.Fatal("h1 missing from desired set")
	}
	if _, ok := rc.want[h2]; !ok {
		t.Fatal("h2 missing from desired set")
	}
	if _, ok := rc.want[shared]; ok {
		t.Fatal("ambiguous shared hash present in desired set")
	}
}

func requireDesiredRoutesMatchGroup(t *testing.T, want map[[20]byte]struct{}, group [][20]byte) {
	t.Helper()
	if len(want) != len(group) || len(group) == 0 {
		t.Fatalf("desiredRoutes count = %d, want %d (%v)", len(want), len(group), group)
	}
	for _, h := range group {
		if _, ok := want[h]; !ok {
			t.Fatalf("identity route %x missing from desiredRoutes", h)
		}
	}
}

func TestAutoRelayDesiredRoutesTrackHeldAndDrop(t *testing.T) {
	root := t.TempDir()
	desc, dataDir := stageRelayArtifact(t, root)
	p, err := OpenPeer(PeerConfig{
		DataDir: dataDir, ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Hold(context.Background(), desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	c := newAutoRelayController(p, nil, nil)
	if c.dirClient != nil {
		t.Fatal("LookupClient created before first lookup")
	}
	info, err := artifact.ParseAuthored(desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	group, err := relayRouteGroup(identity)
	if err != nil {
		t.Fatal(err)
	}
	requireDesiredRoutesMatchGroup(t, c.desiredRoutes(), group)
	if !p.Drop(desc.InfoHash) {
		t.Fatal("Drop returned false for held artifact")
	}
	if got := c.desiredRoutes(); len(got) != 0 {
		t.Fatalf("desiredRoutes after Drop = %d entries, want 0", len(got))
	}
}

func TestAutoRelayOpenPeerLazyLookupClientClosedOnPeerClose(t *testing.T) {
	root := t.TempDir()
	desc, dataDir := stageRelayArtifact(t, root)
	p, err := OpenPeer(PeerConfig{
		DataDir: dataDir, ListenAddr: "127.0.0.1:0", Public: true,
		RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := p.auto
	if c == nil {
		t.Fatal("auto controller missing")
	}
	if _, err := p.Hold(context.Background(), desc.Metainfo); err != nil {
		t.Fatalf("Hold with dead bootstrap relay lookup: %v", err)
	}
	// dirClient is created lazily inside defaultLookup on the controller loop.
	deadline := time.Now().Add(5 * time.Second)
	var lc interface {
		Lookup(context.Context) ([]string, error)
	}
	for time.Now().Before(deadline) {
		c.dirMu.Lock()
		if c.dirClient != nil {
			lc = c.dirClient
		}
		c.dirMu.Unlock()
		if lc != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if lc == nil {
		_ = p.Close()
		t.Fatal("lazy relaydir.LookupClient never created despite held identity and no public direct")
	}
	start := time.Now()
	if err := p.Close(); err != nil {
		t.Fatalf("Peer.Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Peer.Close blocked %s on in-flight lookup", elapsed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := lc.Lookup(ctx); err == nil {
		t.Fatal("lookup client still usable after Peer.Close (Close did not close LookupClient)")
	}
}
