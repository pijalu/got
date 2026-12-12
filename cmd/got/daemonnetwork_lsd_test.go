// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

// TestLocalDiscoveryFlagDefaultsOff is the CLI half of the opt-in: the flag
// exists, it is off when nobody names it, and naming it produces an explicit
// override the saved-policy layer can compare.
func TestLocalDiscoveryFlagDefaultsOff(t *testing.T) {
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	flags := registerNetworkFlags(fs)
	if fs.Lookup("local-discovery") == nil {
		t.Fatal("--local-discovery is not registered")
	}
	if err := fs.Parse(nil); err != nil {
		t.Fatalf("parse no flags: %v", err)
	}
	if flags.localDiscovery {
		t.Fatal("--local-discovery defaults to on")
	}
	if ov := flags.overrides(fs); ov.LocalDiscovery != nil {
		t.Fatalf("an unnamed flag produced an explicit override %v", *ov.LocalDiscovery)
	}

	fresh := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	on := registerNetworkFlags(fresh)
	if err := fresh.Parse([]string{"--local-discovery"}); err != nil {
		t.Fatalf("parse --local-discovery: %v", err)
	}
	ov := on.overrides(fresh)
	if ov.LocalDiscovery == nil || !*ov.LocalDiscovery {
		t.Fatalf("--local-discovery produced override %v, want true", ov.LocalDiscovery)
	}

	// An explicit false is meaningful: it turns a saved local discovery off.
	off := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	explicit := registerNetworkFlags(off)
	if err := off.Parse([]string{"--local-discovery=false"}); err != nil {
		t.Fatalf("parse --local-discovery=false: %v", err)
	}
	ov = explicit.overrides(off)
	if ov.LocalDiscovery == nil || *ov.LocalDiscovery {
		t.Fatalf("--local-discovery=false produced override %v, want an explicit false", ov.LocalDiscovery)
	}
}

// TestLocalDiscoveryEnvironmentReachesOverrides proves GOT_LSD is the flag's
// environment form, and that the flag wins when both are set.
func TestLocalDiscoveryEnvironmentReachesOverrides(t *testing.T) {
	t.Setenv(daemon.EnvLocalDiscovery, "1")
	env := daemon.OverridesFromEnv()
	if env.LocalDiscovery == nil || !*env.LocalDiscovery {
		t.Fatalf("GOT_LSD=1 produced override %v, want true", env.LocalDiscovery)
	}
	merged := mergeOverrides(env, daemon.PolicyOverrides{LocalDiscovery: boolPtr(false)})
	if merged.LocalDiscovery == nil || *merged.LocalDiscovery {
		t.Fatalf("the flag did not win over GOT_LSD: %v", merged.LocalDiscovery)
	}
	merged = mergeOverrides(env, daemon.PolicyOverrides{})
	if merged.LocalDiscovery == nil || !*merged.LocalDiscovery {
		t.Fatalf("GOT_LSD was lost when no flag named it: %v", merged.LocalDiscovery)
	}
}

// TestDaemonStatusReportsLSDState is the status half of the gate: an operator
// reading `got daemon status` can tell whether LAN announces are why peers
// appeared, and the JSON document always carries the answer.
func TestDaemonStatusReportsLSDState(t *testing.T) {
	off := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1})
	if !strings.Contains(off, "lsd: off") {
		t.Fatalf("status with local discovery off lacks \"lsd: off\":\n%s", off)
	}
	on := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1, LocalDiscovery: true})
	if !strings.Contains(on, "lsd: on") {
		t.Fatalf("status with local discovery on lacks \"lsd: on\":\n%s", on)
	}

	for _, state := range []bool{false, true} {
		raw, err := json.Marshal(daemonStatusJSON{Running: true, LocalDiscovery: state})
		if err != nil {
			t.Fatalf("marshal status: %v", err)
		}
		var shape map[string]any
		if err := json.Unmarshal(raw, &shape); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		if got, ok := shape["localDiscovery"]; !ok || got != state {
			t.Fatalf("localDiscovery=%t status document = %v, want the field present as %t", state, shape, state)
		}
	}
}

// boolPtr is the shared explicit-boolean helper for these tests.
func boolPtr(v bool) *bool { return &v }
