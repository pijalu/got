// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/torrentx"
)

type relayAutoTestNAT struct{}

func (relayAutoTestNAT) Map(int) (string, int, bool)    { return "", 0, false }
func (relayAutoTestNAT) TryMap(int) (string, int, bool) { return "", 0, false }
func (relayAutoTestNAT) Release()                       {}

func TestEngineTransferConfigCarriesRelayAutoBootstrapAndBlocklist(t *testing.T) {
	blockFile := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(blockFile, []byte("203.0.113.0/24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocklist, err := loadBlocklist(blockFile)
	if err != nil {
		t.Fatal(err)
	}
	network := InternetPolicy()
	network.Listen = "127.0.0.1:0"
	network.RelayAuto = true
	network.Bootstrap = []string{"127.0.0.1:6881", "127.0.0.1:6882"}
	network.Blocklist = blockFile

	cfg := engineTransferConfig(network, "/cache", serveOpts{}, newRecordingAnnouncer(), blocklist)
	if !cfg.RelayAuto {
		t.Fatal("engineTransferConfig dropped network.RelayAuto")
	}
	if len(cfg.RelayBootstrap) != 2 || cfg.RelayBootstrap[0] != network.Bootstrap[0] || cfg.RelayBootstrap[1] != network.Bootstrap[1] {
		t.Fatalf("engineTransferConfig RelayBootstrap = %v, want %v verbatim", cfg.RelayBootstrap, network.Bootstrap)
	}
	if cfg.IPBlocklist == nil || cfg.IPBlocklist != blocklist {
		t.Fatal("engineTransferConfig dropped blocklist ranger")
	}
	if !cfg.Public {
		t.Fatal("internet policy engine must be public for relay auto")
	}

	// Empty network.Bootstrap passes empty RelayBootstrap (public routers).
	network.Bootstrap = nil
	cfg = engineTransferConfig(network, "/cache", serveOpts{}, nil, nil)
	if len(cfg.RelayBootstrap) != 0 {
		t.Fatalf("empty network.Bootstrap became %v", cfg.RelayBootstrap)
	}
}

func TestDaemonServePersistsAndReloadsRelayAutoPolicy(t *testing.T) {
	root := t.TempDir()
	cacheRoot := filepath.Join(root, "cache")
	policy := InternetPolicy()
	policy.Listen = "127.0.0.1:0"
	policy.RelayAuto = true
	policy.Bootstrap = []string{"127.0.0.1:6881"}

	serveStateRoot(t, root, WithCacheRoot(cacheRoot), WithNetworkPolicy(policy),
		WithAnnouncer(newRecordingAnnouncer()), WithNATMapper(relayAutoTestNAT{}))

	loaded, err := LoadConfig(root)
	if err != nil || loaded.Network == nil || !loaded.Network.RelayAuto {
		t.Fatalf("running daemon did not persist relayAuto in daemon.json: %+v, %v", loaded, err)
	}
	data, err := os.ReadFile(NewLayout(root).Config)
	if err != nil || !strings.Contains(string(data), `"relayAuto": true`) {
		t.Fatalf("daemon.json lacks relayAuto field: %s (%v)", data, err)
	}

	// Reload with omitted override while env says off: saved policy wins.
	t.Setenv(EnvRelayAuto, "false")
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil || !reloaded.RelayAuto {
		t.Fatalf("omitted override did not reload persisted relayAuto=true: %+v, %v", reloaded, err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayAuto: boolPtr(true)}); err != nil {
		t.Fatalf("matching --relay-auto refused against running daemon: %v", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayAuto: boolPtr(false)}); err == nil ||
		!strings.Contains(err.Error(), "relay auto is on but this request disables it") {
		t.Fatalf("mismatching --relay-auto=false accepted against running daemon: %v", err)
	}
}

func TestDaemonServerRefusesInvalidRelayAutoPoliciesBeforeEngine(t *testing.T) {
	cases := []NetworkPolicy{
		LoopbackPolicy(),
	}
	cases[0].RelayAuto = true
	p := InternetPolicy()
	p.Listen = "127.0.0.1:0"
	p.NoAnnounce = true
	p.RelayAuto = true
	cases = append(cases, p)
	p2 := InternetPolicy()
	p2.Listen = "127.0.0.1:0"
	p2.RelayEndpoint = "relay.example:7443"
	p2.RelayAuto = true
	cases = append(cases, p2)

	for _, policy := range cases {
		opts := []ServeOption{WithNetworkPolicy(policy), WithAnnouncer(newRecordingAnnouncer()), WithNATMapper(relayAutoTestNAT{})}
		s, err := newServer(t.TempDir(), opts...)
		if s != nil {
			t.Fatal("newServer returned non-nil server for invalid policy")
		}
		if err == nil || !strings.Contains(err.Error(), "relay-auto") {
			t.Fatalf("newServer(%+v) error = %v, want relay-auto refusal", policy, err)
		}
	}
}

var _ torrentx.NATMapper = relayAutoTestNAT{}
