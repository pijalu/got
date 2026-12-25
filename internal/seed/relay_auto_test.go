// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package seed

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestServeWiresRelayAutoIntoTransferConfig(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	root := t.TempDir()
	// PeerConfig refuses RelayAuto with NoAnnounce inside transfer.New, proving
	// Options.RelayAuto reached transfer.Config.RelayAuto. The failure must also
	// release the cache lock so the next Serve on the same root can proceed.
	failed, err := Serve(ctx, Options{
		CacheRoot: root, ListenAddr: "127.0.0.1:0", NoTrackers: true,
		NoAnnounce: true, RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"},
	})
	if failed != nil {
		failed.Close()
		t.Fatal("Serve with RelayAuto and NoAnnounce returned a server")
	}
	if err == nil || !strings.Contains(err.Error(), "relay-auto cannot be combined with --no-announce") {
		t.Fatalf("Serve refusal error = %v, want relay-auto --no-announce conflict", err)
	}

	server, err := Serve(ctx, Options{
		CacheRoot: root, ListenAddr: "127.0.0.1:0", NoTrackers: true,
		NoAnnounce: false, RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"},
	})
	if err != nil {
		t.Fatalf("Serve with valid RelayAuto (and released lock) failed: %v", err)
	}
	server.Close()
}
