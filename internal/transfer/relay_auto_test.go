// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package transfer_test

import (
	"strings"
	"testing"

	"github.com/pijalu/got/internal/transfer"
)

func TestTransferNewWiresRelayAutoIntoPeerConfig(t *testing.T) {
	// Control: NoAnnounce alone on a public peer is valid, so a refusal in the
	// cases below proves Config.RelayAuto reached PeerConfig.RelayAuto.
	control, err := transfer.New(transfer.Config{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		NoAnnounce: true, NATMapper: &fakeNAT{}, RelayBootstrap: []string{"127.0.0.1:1"},
	})
	if err != nil {
		t.Fatalf("control transfer.New without RelayAuto failed: %v", err)
	}
	_ = control.Close()

	cases := []struct {
		name string
		cfg  transfer.Config
		want string
	}{
		{"no-announce conflict", transfer.Config{
			DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
			RelayAuto: true, NoAnnounce: true, NATMapper: &fakeNAT{}, RelayBootstrap: []string{"127.0.0.1:1"},
		}, "relay-auto cannot be combined with --no-announce"},
		{"explicit relay conflict", transfer.Config{
			DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
			RelayAuto: true, RelayEndpoint: "127.0.0.1:7443", NATMapper: &fakeNAT{}, RelayBootstrap: []string{"127.0.0.1:1"},
		}, "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin"},
		{"advertise conflict", transfer.Config{
			DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
			RelayAuto: true, Advertise: "203.0.113.9", NATMapper: &fakeNAT{}, RelayBootstrap: []string{"127.0.0.1:1"},
		}, "relay-auto cannot be combined with --advertise"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := transfer.New(tc.cfg)
			if engine != nil {
				_ = engine.Close()
				t.Fatal("invalid relay-auto config returned an engine")
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("transfer.New error = %v, want substring %q", err, tc.want)
			}
		})
	}

	engine, err := transfer.New(transfer.Config{
		DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Public: true,
		RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"}, NATMapper: &fakeNAT{},
	})
	if err != nil {
		t.Fatalf("valid relay-auto transfer.New failed: %v", err)
	}
	defer func() { _ = engine.Close() }()
	endpoint, connected, registered := engine.RelayState()
	if endpoint != "" || connected || registered != 0 {
		t.Fatalf("idle auto-relay engine reported relay state %q, %v, %d", endpoint, connected, registered)
	}
}
