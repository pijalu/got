// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/relaydir"
)

func TestAnnounceConfigValidate(t *testing.T) {
	valid := []relaydir.AnnounceConfig{
		{Port: 1},
		{Port: 65535, ListenAddr: "", Interval: 0, RoundTimeout: 0},
		{
			Port: 443, ListenAddr: "127.0.0.1:0",
			Bootstrap:       []string{"127.0.0.1:6881", "[::1]:6881"},
			GlobalBootstrap: true, Interval: time.Second, RoundTimeout: 5 * time.Second,
		},
	}
	for i, cfg := range valid {
		if err := cfg.Validate(); err != nil {
			t.Errorf("valid[%d] Validate() = %v, want nil", i, err)
		}
	}

	cases := []struct {
		name  string
		cfg   relaydir.AnnounceConfig
		field string
	}{
		{"port zero", relaydir.AnnounceConfig{Port: 0}, "Port"},
		{"port negative", relaydir.AnnounceConfig{Port: -1}, "Port"},
		{"port too large", relaydir.AnnounceConfig{Port: 65536}, "Port"},
		{"port 70000", relaydir.AnnounceConfig{Port: 70000}, "Port"},
		{"interval negative", relaydir.AnnounceConfig{Port: 80, Interval: -time.Second}, "Interval"},
		{"round timeout negative", relaydir.AnnounceConfig{Port: 80, RoundTimeout: -time.Millisecond}, "RoundTimeout"},
		{"listen bad port", relaydir.AnnounceConfig{Port: 80, ListenAddr: "127.0.0.1:99999"}, "ListenAddr"},
		{"listen non numeric port", relaydir.AnnounceConfig{Port: 80, ListenAddr: "127.0.0.1:abc"}, "ListenAddr"},
		{"listen missing port", relaydir.AnnounceConfig{Port: 80, ListenAddr: "127.0.0.1"}, "ListenAddr"},
		{"listen bad ipv6 bracket", relaydir.AnnounceConfig{Port: 80, ListenAddr: "[::1"}, "ListenAddr"},
		{"listen negative port", relaydir.AnnounceConfig{Port: 80, ListenAddr: ":-1"}, "ListenAddr"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want error naming %s", tc.field)
			}
			if !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("Validate() error %q does not name field %q", err, tc.field)
			}
		})
	}
}

func TestBootstrapEntryValidation(t *testing.T) {
	badEntries := []string{
		"", "127.0.0.1", ":6881", "127.0.0.1:", "127.0.0.1:0", "127.0.0.1:-1",
		"127.0.0.1:65536", "127.0.0.1:99999", "127.0.0.1:abc", "[::1]:0", "[::1]",
		"[::1]:", "127.0.0.1:80:80", "127.0.0.1:+80", "127.0.0.1: 80", "[::1]:65536",
	}
	for _, entry := range badEntries {
		t.Run("entry="+strconv.Quote(entry), func(t *testing.T) {
			annErr := (relaydir.AnnounceConfig{Port: 80, Bootstrap: []string{entry}}).Validate()
			assertBootstrapError(t, annErr, entry)

			_, lcErr := relaydir.NewLookupClient(relaydir.LookupConfig{Bootstrap: []string{entry}})
			assertBootstrapError(t, lcErr, entry)
		})
	}
	// A bad entry after a valid one must also be refused.
	mixed := []string{"127.0.0.1:6881", "127.0.0.1:0"}
	assertBootstrapError(t, (relaydir.AnnounceConfig{Port: 80, Bootstrap: mixed}).Validate(), "127.0.0.1:0")
	_, err := relaydir.NewLookupClient(relaydir.LookupConfig{Bootstrap: mixed})
	assertBootstrapError(t, err, "127.0.0.1:0")
}

func assertBootstrapError(t *testing.T, err error, entry string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected Bootstrap error for entry %q, got nil", entry)
	}
	if !strings.Contains(err.Error(), "Bootstrap") {
		t.Fatalf("error %q does not name Bootstrap", err)
	}
	if entry != "" && !strings.Contains(err.Error(), entry) {
		t.Fatalf("error %q does not name bad entry %q", err, entry)
	}
}

func TestRunAnnounceValidatesBeforeOpeningSocket(t *testing.T) {
	// Occupy a loopback UDP port so any attempt to bind it fails with EADDRINUSE.
	occupied, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	defer occupied.Close()
	occupiedAddr := occupied.LocalAddr().String()

	// With invalid Port/Bootstrap and an unbindable ListenAddr, RunAnnounce must
	// return the validation error (not a bind error), proving Validate ran first.
	err = relaydir.RunAnnounce(context.Background(), relaydir.AnnounceConfig{
		Port: 0, ListenAddr: occupiedAddr, Bootstrap: []string{"127.0.0.1:0"},
	})
	if err == nil || !strings.Contains(err.Error(), "Port") {
		t.Fatalf("RunAnnounce invalid Port error = %v, want Port validation error", err)
	}

	// Bad Bootstrap with a bindable ListenAddr must also fail before ListenUDP.
	// Point ListenAddr at the occupied port to prove it never even tried to bind.
	err = relaydir.RunAnnounce(context.Background(), relaydir.AnnounceConfig{
		Port: 80, ListenAddr: occupiedAddr, Bootstrap: []string{"bad-bootstrap"},
	})
	if err == nil || !strings.Contains(err.Error(), "Bootstrap") {
		t.Fatalf("RunAnnounce invalid Bootstrap error = %v, want Bootstrap validation error", err)
	}
}

func TestNewLookupClientValidationAndLazySocket(t *testing.T) {
	if _, err := relaydir.NewLookupClient(relaydir.LookupConfig{Timeout: -time.Second}); err == nil || !strings.Contains(err.Error(), "Timeout") {
		t.Fatalf("negative Timeout error = %v, want Timeout error", err)
	}
	if _, err := relaydir.NewLookupClient(relaydir.LookupConfig{ListenAddr: "127.0.0.1:bad"}); err == nil || !strings.Contains(err.Error(), "ListenAddr") {
		t.Fatalf("bad ListenAddr error = %v, want ListenAddr error", err)
	}
	assertBootstrapError(t, func() error {
		_, err := relaydir.NewLookupClient(relaydir.LookupConfig{Bootstrap: []string{":0"}})
		return err
	}(), ":0")

	// Valid NewLookupClient with ListenAddr pointing at an already-bound UDP port
	// must succeed without error because the socket is opened lazily, not here.
	occupied, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	defer occupied.Close()
	c, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: occupied.LocalAddr().String(),
	})
	if err != nil {
		t.Fatalf("NewLookupClient opened socket eagerly (bind conflict): %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close before Lookup = %v, want nil", err)
	}
}

func TestLookupClientCloseIdempotentAndPostCloseLookup(t *testing.T) {
	node := startLoopbackDHT(t, nil, nil)

	// Close before any Lookup opens nothing and is idempotent.
	c, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  []string{node.addr},
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := c.Close(); err != nil {
			t.Fatalf("Close #%d before Lookup = %v, want nil", i, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := c.Lookup(ctx); err == nil {
		t.Fatal("Lookup after Close returned nil error, want non-nil error")
	}
	if got := node.queryTotal(); got != 0 {
		t.Fatalf("Lookup after Close contacted DHT %d times, want 0 (no dialling)", got)
	}

	// Close after Lookup is also idempotent, and subsequent Lookup still errors.
	c2, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  []string{node.addr},
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	peers, err := c2.Lookup(ctx)
	if err != nil {
		t.Fatalf("first Lookup = %v, want nil error", err)
	}
	if peers == nil {
		t.Fatalf("first Lookup returned nil slice, want non-nil slice (possibly empty)")
	}
	if err := c2.Close(); err != nil {
		t.Fatalf("Close after Lookup = %v", err)
	}
	if err := c2.Close(); err != nil {
		t.Fatalf("second Close after Lookup = %v", err)
	}
	if _, err := c2.Lookup(ctx); err == nil {
		t.Fatal("Lookup after Close (post-Lookup) returned nil error")
	}
}

func TestLookupClientCloseRacingLookupClosesSocket(t *testing.T) {
	node := startLoopbackDHT(t, nil, nil)
	// Reserve a specific loopback UDP port and release it for LookupClient.
	reserve, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	specificAddr := reserve.LocalAddr().String()
	_ = reserve.Close()

	c, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: specificAddr,
		Bootstrap:  []string{node.addr},
		Timeout:    3 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}

	// Concurrent Lookup and Close calls must never leak or panic or race.
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Lookup(ctx)
		}()
	}
	doneClose := make(chan struct{})
	go func() {
		defer close(doneClose)
		_ = c.Close()
	}()
	wg.Wait()
	<-doneClose
	if err := c.Close(); err != nil {
		t.Fatalf("final Close = %v", err)
	}
	if _, err := c.Lookup(ctx); err == nil {
		t.Fatal("post-race Lookup returned nil error after Close")
	}

	// Socket bound to specificAddr must be released after Close returns.
	rebound, err := net.ListenUDP("udp4", mustResolveUDP(t, specificAddr))
	if err != nil {
		t.Fatalf("Lookup socket still bound after Close: %v", err)
	}
	_ = rebound.Close()
}

func mustResolveUDP(t *testing.T, addr string) *net.UDPAddr {
	t.Helper()
	ua, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		t.Fatalf("ResolveUDPAddr(%q): %v", addr, err)
	}
	return ua
}
