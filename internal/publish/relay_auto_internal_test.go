// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"reflect"
	"testing"
)

func TestPublishPeerConfigCarriesRelayAutoAndBootstrap(t *testing.T) {
	bootstrap := []string{"127.0.0.1:6881", "127.0.0.1:6882"}
	opts := Options{
		ListenAddr:     "127.0.0.1:0",
		RelayAuto:      true,
		RelayBootstrap: bootstrap,
	}
	cfg := publishPeerConfig(t.TempDir(), opts)
	if !cfg.RelayAuto {
		t.Fatal("publishPeerConfig dropped Options.RelayAuto")
	}
	if !reflect.DeepEqual(cfg.RelayBootstrap, bootstrap) {
		t.Fatalf("publishPeerConfig RelayBootstrap = %v, want %v", cfg.RelayBootstrap, bootstrap)
	}
	if !cfg.Public || cfg.NoAnnounce {
		t.Fatalf("unexpected public/no-announce posture: %+v", cfg)
	}
	if cfg.IPBlocklist != nil {
		t.Fatal("publishPeerConfig must not add a foreground blocklist policy")
	}

	opts.RelayAuto = false
	opts.RelayBootstrap = nil
	cfg = publishPeerConfig(t.TempDir(), opts)
	if cfg.RelayAuto || len(cfg.RelayBootstrap) != 0 {
		t.Fatalf("disabled Options kept relay auto in PeerConfig: %+v", cfg)
	}
}
