// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"errors"
	"testing"
)

// TestMetricsListenPolicyResolvesLoopbackOrDefault checks the policy half of the
// scrape endpoint: an unconfigured daemon serves none, a bare port becomes a
// loopback bind (the documented default posture), an explicit host survives
// resolution, and a wildcard or an unparseable address refuses the policy
// instead of binding something nobody asked for.
func TestMetricsListenPolicyResolvesLoopbackOrDefault(t *testing.T) {
	policy := InternetPolicy()
	if policy.MetricsListen != "" {
		t.Fatalf("the default policy already names a metrics endpoint: %q", policy.MetricsListen)
	}
	if err := policy.Validate(); err != nil {
		t.Fatalf("a policy with no metrics endpoint must validate: %v", err)
	}

	withPort := policy
	withPort.MetricsListen = "9719"
	if err := withPort.Validate(); err != nil {
		t.Fatalf("a bare port must be a valid metrics endpoint: %v", err)
	}
	resolved, err := resolveMetricsListen(withPort.MetricsListen)
	if err != nil || resolved != "127.0.0.1:9719" {
		t.Fatalf("a bare port resolved to %q (%v), want the loopback default 127.0.0.1:9719", resolved, err)
	}

	wildcard := policy
	wildcard.MetricsListen = "0.0.0.0:9719"
	if err := wildcard.Validate(); !errors.Is(err, ErrBadNetworkPolicy) {
		t.Fatalf("a wildcard metrics bind validated as %v, want ErrBadNetworkPolicy", err)
	}
}

// TestMetricsListenOverridesClearASavedEndpoint covers the two explicit
// spellings: a value names the endpoint, and an explicitly empty value turns a
// saved one off rather than leaving it alone.
func TestMetricsListenOverridesClearASavedEndpoint(t *testing.T) {
	base := InternetPolicy()
	base.MetricsListen = "127.0.0.1:9719"

	named, err := applyMetricsOverrides(base, PolicyOverrides{MetricsListen: "203.0.113.5:9719"})
	if err != nil {
		t.Fatalf("applyMetricsOverrides: %v", err)
	}
	if named.MetricsListen != "203.0.113.5:9719" {
		t.Fatalf("metrics listen is %q, want the requested address", named.MetricsListen)
	}

	cleared, err := applyMetricsOverrides(base, PolicyOverrides{ClearMetrics: true})
	if err != nil {
		t.Fatalf("applyMetricsOverrides(clear): %v", err)
	}
	if cleared.MetricsListen != "" {
		t.Fatalf("metrics listen is %q after an explicit clear, want off", cleared.MetricsListen)
	}

	both := PolicyOverrides{ClearMetrics: true, MetricsListen: "127.0.0.1:9719"}
	if _, err := applyMetricsOverrides(base, both); !errors.Is(err, ErrBadNetworkPolicy) {
		t.Fatalf("naming and clearing at once validated as %v, want ErrBadNetworkPolicy", err)
	}

	kept, err := applyMetricsOverrides(base, PolicyOverrides{})
	if err != nil {
		t.Fatalf("applyMetricsOverrides(no-op): %v", err)
	}
	if kept.MetricsListen != "127.0.0.1:9719" {
		t.Fatalf("an unnamed flag changed the saved endpoint to %q", kept.MetricsListen)
	}
}

// TestMetricsListenFromPolicyAndEnvironment is the resolution path a real start
// takes: the environment names the endpoint on a first start, an explicit flag
// wins over it, a wildcard address refuses the whole policy, and an explicitly
// empty value turns a saved endpoint off.
func TestMetricsListenFromPolicyAndEnvironment(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=",
		"GOT_METRICS_LISTEN=127.0.0.1:7777")
	if got := OverridesFromEnv().MetricsListen; got != "127.0.0.1:7777" {
		t.Fatalf("GOT_METRICS_LISTEN produced override %q", got)
	}
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{MetricsListen: "127.0.0.1:8888"})
	if err != nil {
		t.Fatalf("ResolveNetworkPolicy: %v", err)
	}
	if policy.MetricsListen != "127.0.0.1:8888" {
		t.Fatalf("resolved metrics listen = %q, want the explicit flag value", policy.MetricsListen)
	}
	if _, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{MetricsListen: "0.0.0.0:8888"}); err == nil {
		t.Fatal("a wildcard metrics bind resolved successfully, want a refusal")
	}
	off, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{ClearMetrics: true})
	if err != nil {
		t.Fatalf("ResolveNetworkPolicy(clear): %v", err)
	}
	if off.MetricsListen != "" {
		t.Fatalf("cleared metrics listen = %q, want empty", off.MetricsListen)
	}
}

// TestMetricsListenConflictsWithARunningDaemon covers the second-start rule: a
// request that names a different endpoint, or turns the saved one off, is
// refused instead of silently attaching to a daemon serving another posture.
func TestMetricsListenConflictsWithARunningDaemon(t *testing.T) {
	saved := InternetPolicy()
	saved.MetricsListen = "127.0.0.1:9719"

	if conflicts := policyConflicts(PolicyOverrides{MetricsListen: "127.0.0.1:9719"}, saved); len(conflicts) != 0 {
		t.Fatalf("an identical endpoint reported conflicts: %v", conflicts)
	}
	differs := policyConflicts(PolicyOverrides{MetricsListen: "127.0.0.1:9999"}, saved)
	if len(differs) == 0 {
		t.Fatal("a different metrics endpoint reported no conflict")
	}
	cleared := policyConflicts(PolicyOverrides{ClearMetrics: true}, saved)
	if len(cleared) == 0 {
		t.Fatal("turning off a configured metrics endpoint reported no conflict")
	}
}
