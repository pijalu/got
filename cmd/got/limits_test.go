// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"testing"

	"github.com/pijalu/got/internal/torrentx"
)

// resolveLimitFlags parses one command line and reports the limits it resolves to.
func resolveLimitFlags(t *testing.T, args ...string) (torrentx.Limits, error) {
	t.Helper()
	fs := newFlagSet("serve")
	var flags limitFlags
	flags.register(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return flags.resolve()
}

// TestMaxTotalPeersFlagSetsTheClientWideBudget proves the operator's flag reaches the
// client-wide budget, not the per-torrent cap it must not be confused with: the two mean
// different things and a flag that landed in the wrong field would multiply by the chunk
// count, which is the defect this surface exists to remove.
func TestMaxTotalPeersFlagSetsTheClientWideBudget(t *testing.T) {
	t.Setenv(torrentx.EnvMaxTotalPeers, "")
	limits, err := resolveLimitFlags(t, "--max-total-peers", "40")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if limits.TotalPeers != 40 || limits.PeersPerTorrent != 0 {
		t.Fatalf("limits %+v, want 40 peers for the whole client and no per-torrent cap", limits)
	}
	if got := limits.String(); got != "peers 40 total" {
		t.Fatalf("the seeder header would print %q, want the global budget", got)
	}
}

// TestMaxTotalPeersFlagBeatsTheEnvironment proves the usual precedence on the new
// surface: a one-off flag wins over the cap a service unit exported.
func TestMaxTotalPeersFlagBeatsTheEnvironment(t *testing.T) {
	t.Setenv(torrentx.EnvMaxTotalPeers, "40")
	limits, err := resolveLimitFlags(t, "--max-total-peers", "12")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if limits.TotalPeers != 12 {
		t.Fatalf("TotalPeers = %d, want the flag's 12 over the environment's 40", limits.TotalPeers)
	}
}

// TestMaxTotalPeersFlagRefusesNonsense proves a malformed budget is rejected instead of
// silently meaning unlimited, which is the one answer it must never be.
func TestMaxTotalPeersFlagRefusesNonsense(t *testing.T) {
	for _, value := range []string{"lots", "-1"} {
		if _, err := resolveLimitFlags(t, "--max-total-peers", value); err == nil {
			t.Fatalf("--max-total-peers %s was accepted", value)
		}
	}
}
