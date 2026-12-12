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

// TestSuperSeedFlagDefaultsOff is the CLI half of the P3 opt-in: the flag
// exists, it is off when nobody names it, and naming it produces an explicit
// override the saved-policy layer can compare.
func TestSuperSeedFlagDefaultsOff(t *testing.T) {
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	flags := registerNetworkFlags(fs)
	if fs.Lookup("super-seed") == nil {
		t.Fatal("--super-seed is not registered")
	}
	if err := fs.Parse(nil); err != nil {
		t.Fatalf("parse no flags: %v", err)
	}
	if flags.superSeed {
		t.Fatal("--super-seed defaults to on")
	}
	if ov := flags.overrides(fs); ov.SuperSeed != nil {
		t.Fatalf("an unnamed flag produced an explicit override %v", *ov.SuperSeed)
	}

	fresh := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	on := registerNetworkFlags(fresh)
	if err := fresh.Parse([]string{"--super-seed"}); err != nil {
		t.Fatalf("parse --super-seed: %v", err)
	}
	ov := on.overrides(fresh)
	if ov.SuperSeed == nil || !*ov.SuperSeed {
		t.Fatalf("--super-seed produced override %v, want true", ov.SuperSeed)
	}

	// An explicit false is meaningful: it turns a saved super-seeding policy off.
	off := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	explicit := registerNetworkFlags(off)
	if err := off.Parse([]string{"--super-seed=false"}); err != nil {
		t.Fatalf("parse --super-seed=false: %v", err)
	}
	ov = explicit.overrides(off)
	if ov.SuperSeed == nil || *ov.SuperSeed {
		t.Fatalf("--super-seed=false produced override %v, want an explicit false", ov.SuperSeed)
	}
}

// TestSuperSeedEnvironmentReachesOverrides proves GOT_SUPER_SEED is the flag's
// environment form, and that the flag wins when both are set.
func TestSuperSeedEnvironmentReachesOverrides(t *testing.T) {
	t.Setenv(daemon.EnvSuperSeed, "1")
	env := daemon.OverridesFromEnv()
	if env.SuperSeed == nil || !*env.SuperSeed {
		t.Fatalf("GOT_SUPER_SEED=1 produced override %v, want true", env.SuperSeed)
	}
	merged := mergeOverrides(env, daemon.PolicyOverrides{SuperSeed: boolPtr(false)})
	if merged.SuperSeed == nil || *merged.SuperSeed {
		t.Fatalf("the flag did not win over GOT_SUPER_SEED: %v", merged.SuperSeed)
	}
	merged = mergeOverrides(env, daemon.PolicyOverrides{})
	if merged.SuperSeed == nil || !*merged.SuperSeed {
		t.Fatalf("GOT_SUPER_SEED was lost when no flag named it: %v", merged.SuperSeed)
	}
	// The detached child is started from these arguments, so the choice has to
	// survive the child's sanitized environment.
	args := merged.ChildArgs()
	if !containsArg(args, "--super-seed=true") {
		t.Fatalf("child arguments %v do not carry the super-seed policy", args)
	}
}

// TestDaemonStatusReportsSuperSeeding is the status half of the gate: an
// operator reading `got daemon status` can tell whether the publisher is
// metering its uploads, and the JSON document always carries the answer.
func TestDaemonStatusReportsSuperSeeding(t *testing.T) {
	off := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1})
	if !strings.Contains(off, "super-seed: off") {
		t.Fatalf("status with super-seeding off lacks \"super-seed: off\":\n%s", off)
	}
	on := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1, SuperSeeding: true})
	if !strings.Contains(on, "super-seed: on") {
		t.Fatalf("status with super-seeding on lacks \"super-seed: on\":\n%s", on)
	}

	for _, state := range []bool{false, true} {
		raw, err := json.Marshal(daemonStatusJSON{Running: true, SuperSeeding: state})
		if err != nil {
			t.Fatalf("marshal status: %v", err)
		}
		var shape map[string]any
		if err := json.Unmarshal(raw, &shape); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		if got, ok := shape["superSeeding"]; !ok || got != state {
			t.Fatalf("superSeeding=%t status document = %v, want the field present as %t", state, shape, state)
		}
	}
}

// containsArg reports whether an argument list carries one exact value.
func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}
