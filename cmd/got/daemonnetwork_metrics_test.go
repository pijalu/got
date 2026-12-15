// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

// TestMetricsListenFlagDefaultsOff is the CLI half of --metrics-listen: the flag
// exists, it names no listener unless the operator does, an explicit empty value
// is how a saved endpoint is turned off, and the detached child is told the same
// thing so a handoff cannot start a daemon that serves a different posture.
func TestMetricsListenFlagDefaultsOff(t *testing.T) {
	unset := parseNetworkFlags(t)
	if unset.MetricsListen != "" || unset.ClearMetrics {
		t.Fatalf("an unnamed flag produced override %+v", unset)
	}

	named := parseNetworkFlags(t, "--metrics-listen", "9719")
	if named.MetricsListen != "9719" || named.ClearMetrics {
		t.Fatalf("--metrics-listen produced override %+v", named)
	}
	if !containsArg(named.ChildArgs(), "--metrics-listen=9719") {
		t.Fatalf("child arguments %v do not carry the metrics endpoint", named.ChildArgs())
	}

	cleared := parseNetworkFlags(t, "--metrics-listen=")
	if !cleared.ClearMetrics || cleared.MetricsListen != "" {
		t.Fatalf("--metrics-listen= produced override %+v, want an explicit clear", cleared)
	}
	if !containsArg(cleared.ChildArgs(), "--metrics-listen=") {
		t.Fatalf("child arguments %v do not carry the explicit clear", cleared.ChildArgs())
	}
}

// TestMetricsListenEnvironmentReachesOverrides proves GOT_METRICS_LISTEN is the
// flag's environment form, that the flag wins when both are set, and that an
// empty variable is the explicit clear.
func TestMetricsListenEnvironmentReachesOverrides(t *testing.T) {
	t.Setenv(daemon.EnvMetricsListen, "127.0.0.1:9719")
	env := daemon.OverridesFromEnv()
	if env.MetricsListen != "127.0.0.1:9719" {
		t.Fatalf("GOT_METRICS_LISTEN produced override %+v", env)
	}
	merged := mergeOverrides(env, daemon.PolicyOverrides{MetricsListen: "127.0.0.1:9999"})
	if merged.MetricsListen != "127.0.0.1:9999" {
		t.Fatalf("the flag did not win over GOT_METRICS_LISTEN: %+v", merged)
	}
	if merged = mergeOverrides(env, daemon.PolicyOverrides{}); merged.MetricsListen != "127.0.0.1:9719" {
		t.Fatalf("GOT_METRICS_LISTEN was lost when no flag named it: %+v", merged)
	}

	t.Setenv(daemon.EnvMetricsListen, "")
	if cleared := daemon.OverridesFromEnv(); !cleared.ClearMetrics {
		t.Fatalf("an empty GOT_METRICS_LISTEN produced override %+v, want an explicit clear", cleared)
	}
}
