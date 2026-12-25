// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir

import (
	"context"
	"go/parser"
	"go/token"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/pijalu/got/internal/logx"
)

func TestStartingNodesExplicitOverridesGlobal(t *testing.T) {
	// With GlobalBootstrap=true and no public DNS needed, an explicit Bootstrap
	// list must return ONLY the explicit nodes (never public routers).
	bootstrap := []string{"127.0.0.1:12345", "127.0.0.1:23456"}
	getter, err := newStartingNodesGetter(bootstrap, true)
	if err != nil {
		t.Fatalf("newStartingNodesGetter: %v", err)
	}
	assertGetterAddrs(t, getter, []string{"127.0.0.1:12345", "127.0.0.1:23456"})
	// Second call uses pre-resolved addresses without re-resolving.
	assertGetterAddrs(t, getter, []string{"127.0.0.1:12345", "127.0.0.1:23456"})
}

func TestStartingNodesEmptyLocalAndInvalid(t *testing.T) {
	localGetter, err := newStartingNodesGetter(nil, false)
	if err != nil {
		t.Fatalf("local newStartingNodesGetter: %v", err)
	}
	assertGetterAddrs(t, localGetter, nil)

	if _, err := newStartingNodesGetter([]string{"bad"}, true); err == nil {
		t.Fatal("newStartingNodesGetter accepted malformed bootstrap")
	}
}

func assertGetterAddrs(t *testing.T, getter dht.StartingNodesGetter, want []string) {
	t.Helper()
	got, err := getter()
	if err != nil {
		t.Fatalf("getter() error = %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("getter() returned %d addrs (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Errorf("getter()[%d] = %s, want %s", i, got[i].String(), want[i])
		}
	}
}

type queryObserver struct {
	mu      sync.Mutex
	sources map[string]struct{}
	nonRO   int
}

func (o *queryObserver) onQuery(m *krpc.Msg, source net.Addr) bool {
	if m.Q == "get_peers" {
		o.mu.Lock()
		o.sources[source.String()] = struct{}{}
		if !m.ReadOnly {
			o.nonRO++
		}
		o.mu.Unlock()
	}
	return true
}

func TestLookupClientLazyFieldsAndConcurrentOpen(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	obs := &queryObserver{sources: make(map[string]struct{})}
	srv, err := dht.NewServer(&dht.ServerConfig{
		Conn:        conn,
		DefaultWant: []krpc.Want{krpc.WantNodes, krpc.WantNodes6},
		Logger:      logx.Logger(),
		OnQuery:     obs.onQuery,
	})
	if err != nil {
		_ = conn.Close()
		t.Fatalf("NewServer: %v", err)
	}
	defer func() {
		srv.Close()
		_ = conn.Close()
	}()

	c, err := NewLookupClient(LookupConfig{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  []string{conn.LocalAddr().String()},
		Timeout:    3 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer c.Close()
	if c.srv != nil || c.conn != nil {
		t.Fatal("LookupClient opened srv/conn before first Lookup")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	const workers = 8
	var wg sync.WaitGroup
	srvs := make([]*dht.Server, workers)
	conns := make([]net.PacketConn, workers)
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = c.Lookup(ctx)
			c.mu.Lock()
			srvs[idx] = c.srv
			conns[idx] = c.conn
			c.mu.Unlock()
		}(i)
	}
	wg.Wait()
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Errorf("Lookup[%d] error = %v", i, errs[i])
		}
	}
	if anyDifferentServer(srvs, conns) {
		t.Error("concurrent Lookup calls observed different server/socket pointers")
	}

	obs.mu.Lock()
	observedSources, observedNonRO := len(obs.sources), obs.nonRO
	obs.mu.Unlock()
	if observedSources != 1 {
		t.Errorf("LookupClient sent queries from %d source ports, want 1 socket", observedSources)
	}
	if observedNonRO != 0 {
		t.Errorf("LookupClient sent %d non-readonly get_peers queries, want 0", observedNonRO)
	}
	assertClosedLookupClient(t, c, ctx)
}

func anyDifferentServer(srvs []*dht.Server, conns []net.PacketConn) bool {
	for i := 0; i < len(srvs); i++ {
		if srvs[i] == nil || srvs[i] != srvs[0] || conns[i] == nil || conns[i] != conns[0] {
			return true
		}
	}
	return false
}

func assertClosedLookupClient(t *testing.T, c *LookupClient, ctx context.Context) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	c.mu.Lock()
	closedSrv, closedConn, closed := c.srv, c.conn, c.closed
	c.mu.Unlock()
	if !closed || closedSrv != nil || closedConn != nil {
		t.Fatalf("after Close: closed=%v srv=%v conn=%v", closed, closedSrv, closedConn)
	}
	if _, err := c.Lookup(ctx); err == nil {
		t.Fatal("Lookup after Close returned nil error")
	}
}

func TestPackageImportBoundary(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	found := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		found++
		parsed, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, spec := range parsed.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if !allowedProductionImport(path) {
				t.Errorf("%s imports disallowed package %q", name, path)
			}
		}
	}
	if found == 0 {
		t.Fatal("no production .go files found to audit")
	}
}

func allowedProductionImport(path string) bool {
	if !strings.Contains(strings.Split(path, "/")[0], ".") {
		return true // standard library
	}
	switch {
	case path == "github.com/anacrolix/dht/v2" || strings.HasPrefix(path, "github.com/anacrolix/dht/v2/"):
		return true
	case path == "github.com/anacrolix/log" || strings.HasPrefix(path, "github.com/anacrolix/log/"):
		return true
	case path == "github.com/pijalu/got/internal/logx":
		return true
	}
	return false
}

func TestForbiddenImportListExplicitlyRejected(t *testing.T) {
	forbidden := []string{
		"github.com/pijalu/got/internal/torrentx",
		"github.com/pijalu/got/internal/dhtx",
		"github.com/pijalu/got/internal/swarm",
		"github.com/pijalu/got/internal/gotrelay",
		"github.com/pijalu/got/internal/gitx",
		"github.com/pijalu/got/internal/gitlocal",
		"github.com/go-git/go-git/v6",
		"github.com/anacrolix/torrent",
	}
	for _, path := range forbidden {
		if allowedProductionImport(path) {
			t.Errorf("allowedProductionImport(%q) = true, want false", path)
		}
	}
}

func TestAgentsLayoutListsRelaydir(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	const openFence = "## Layout\n\n```\n"
	start := strings.Index(text, openFence)
	if start < 0 {
		t.Fatal("AGENTS.md has no ## Layout fenced block")
	}
	layout := text[start+len(openFence):]
	end := strings.Index(layout, "\n```\n")
	if end < 0 {
		t.Fatal("AGENTS.md Layout block is not closed")
	}
	layout = layout[:end]
	if !strings.Contains(layout, "internal/relaydir/") {
		t.Fatal("AGENTS.md Layout block does not list internal/relaydir/")
	}
}
