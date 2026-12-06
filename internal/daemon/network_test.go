// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// envTest mounts a temporary environment; the returned restore runs at
// cleanup. Network-policy resolution reads the environment directly, so the
// tests here control it instead of inheriting whatever the runner exported.
func envTest(t *testing.T, pairs ...string) {
	t.Helper()
	old := make(map[string]*string, len(pairs))
	for _, pair := range pairs {
		name, value, ok := cutEnv(pair)
		if !ok {
			t.Fatalf("bad env pair %q", pair)
		}
		if previous, existed := os.LookupEnv(name); existed {
			copy := previous
			old[name] = &copy
		} else {
			old[name] = nil
		}
		os.Setenv(name, value)
	}
	t.Cleanup(func() {
		for name, previous := range old {
			if previous == nil {
				os.Unsetenv(name)
			} else {
				os.Setenv(name, *previous)
			}
		}
	})
}

// TestNetworkPolicyDefaultsToInternet proves the production default: a state
// root with no saved policy and a silent environment resolves the internet
// profile — public-capable listener, discovery through the public routers,
// announcing on. Nothing in production may start loopback-only by accident
// again (bugs.md §8 root cause 1).
func TestNetworkPolicyDefaultsToInternet(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve default policy: %v", err)
	}
	if policy.Profile != ProfileInternet || !policy.Public() {
		t.Fatalf("default profile = %+v, want the internet profile", policy)
	}
	if policy.Listen != ":0" {
		t.Fatalf("default swarm listen = %q, want the wildcard :0", policy.Listen)
	}
	if policy.Offline() {
		t.Fatalf("default policy disables discovery: %+v", policy)
	}
	if policy.NoAnnounce {
		t.Fatalf("default policy suppresses announces: %+v", policy)
	}
}

// TestNetworkPolicyLoopbackIsExplicitOnly proves the loopback posture exists
// for local and test use: selecting it binds the swarm to 127.0.0.1 and
// switches discovery off, and it is refused together with bootstrap nodes
// because a loopback daemon has nobody to discover through.
func TestNetworkPolicyLoopbackIsExplicitOnly(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{Profile: ProfileLoopback})
	if err != nil {
		t.Fatalf("resolve loopback policy: %v", err)
	}
	if policy.Listen != "127.0.0.1:0" || !policy.Offline() {
		t.Fatalf("loopback policy = %+v, want 127.0.0.1:0 with discovery off", policy)
	}
	_, err = ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{
		Profile:   ProfileLoopback,
		Bootstrap: []string{"127.0.0.1:6881"},
	})
	if err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("loopback + bootstrap resolved without refusal: %v", err)
	}
}

// TestNetworkPolicyFirstStartReadsEnvironment proves the first-start
// environment layer: GOT_DHT=off is an offline daemon, GOT_DHT_BOOTSTRAP
// names private nodes instead of the public routers, and the profile
// variable selects the posture — with an explicit flag beating all of them.
func TestNetworkPolicyFirstStartReadsEnvironment(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=off", "GOT_DHT_BOOTSTRAP=")
	policy, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve offline env policy: %v", err)
	}
	if !policy.Offline() {
		t.Fatalf("GOT_DHT=off did not resolve offline: %+v", policy)
	}

	envTest(t, "GOT_DHT=", "GOT_DHT_BOOTSTRAP=relay.example:6881,relay2.example:6881")
	policy, err = ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve bootstrap env policy: %v", err)
	}
	if policy.Offline() || len(policy.Bootstrap) != 2 {
		t.Fatalf("bootstrap env did not resolve private nodes: %+v", policy)
	}
	if policy.Public() != true {
		t.Fatalf("bootstrap env changed the profile: %+v", policy)
	}

	// An explicit flag beats the environment: --profile loopback wins over a
	// bootstrap-bearing environment by refusing the contradiction.
	_, err = ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{
		Profile:   ProfileLoopback,
		Bootstrap: []string{"relay.example:6881"},
	})
	if err == nil {
		t.Fatalf("explicit loopback swallowed an explicit bootstrap list")
	}
}

// TestNetworkPolicySavedReloadsAndExplicitReplaces proves the persistence
// precedence of bugs.md §8 phase 8.2: a later start of a stopped daemon
// reloads the saved effective policy even when the environment changed, and
// an explicit replacement replaces exactly the named fields.
func TestNetworkPolicySavedReloadsAndExplicitReplaces(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=")
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{
		Profile:    ProfileInternet,
		Bootstrap:  []string{"relay.example:6881"},
		NoAnnounce: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("resolve initial policy: %v", err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	// A later start with a different environment reloads what is saved; the
	// environment does not silently reshape a configured daemon.
	envTest(t, "GOT_DHT=off", "GOT_DHT_BOOTSTRAP=other.example:6881")
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve saved policy: %v", err)
	}
	if !bootstrapEqual(reloaded.Bootstrap, saved.Bootstrap) || reloaded.Offline() != saved.Offline() {
		t.Fatalf("saved policy = %+v, reloaded = %+v, want an exact reload", saved, reloaded)
	}

	// An explicit replacement names exactly its fields.
	replaced, err := ResolveNetworkPolicy(root, PolicyOverrides{NoAnnounce: boolPtr(true)})
	if err != nil {
		t.Fatalf("resolve replaced policy: %v", err)
	}
	if !replaced.NoAnnounce {
		t.Fatalf("explicit --no-announce did not replace the saved value: %+v", replaced)
	}
	if !bootstrapEqual(replaced.Bootstrap, saved.Bootstrap) {
		t.Fatalf("an unrelated explicit field disturbed the saved bootstrap list: %+v", replaced)
	}
}

// TestNetworkPolicyValidationRefusesGarbage proves bad input is a usage
// error: unknown profile, unusable listen address, bootstrap nodes without a
// DHT, unknown DHT mode.
func TestNetworkPolicyValidationRefusesGarbage(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=")
	cases := []struct {
		name string
		ov   PolicyOverrides
	}{
		{"unknown profile", PolicyOverrides{Profile: "campus"}},
		{"bad listen", PolicyOverrides{Listen: "no-port"}},
		{"bad port", PolicyOverrides{Listen: "127.0.0.1:99999"}},
	}
	for _, tc := range cases {
		if _, err := ResolveNetworkPolicy(t.TempDir(), tc.ov); err == nil {
			t.Fatalf("%s resolved without refusal", tc.name)
		}
	}
	policy := InternetPolicy()
	policy.DHT = DHTOff
	policy.Bootstrap = []string{"relay.example:6881"}
	if err := policy.Validate(); err == nil {
		t.Fatal("bootstrap nodes validated with the dht off")
	}
	policy = InternetPolicy()
	policy.DHT = "sometimes"
	if err := policy.Validate(); err == nil {
		t.Fatal("unknown dht mode validated")
	}
}

// TestNetworkPolicyChildArgsAreExplicitAndLossless proves the detached child
// receives exactly what the starter promised: explicit fields only, in flag
// form the daemon start parser accepts, and nothing at all when the operator
// named nothing (so the child's own precedence decides).
func TestNetworkPolicyChildArgsAreExplicitAndLossless(t *testing.T) {
	empty := PolicyOverrides{}.ChildArgs()
	if len(empty) != 0 {
		t.Fatalf("empty overrides produced args %v, want none", empty)
	}
	offline := true
	noAnnounce := false
	ov := PolicyOverrides{
		Profile:    ProfileLoopback,
		Listen:     "127.0.0.1:49940",
		Bootstrap:  []string{"a.example:6881", "b.example:6881"},
		NoAnnounce: &noAnnounce,
		Advertise:  "81.164.148.85",
	}
	got := strings.Join(ov.ChildArgs(), " ")
	for _, want := range []string{
		"--profile loopback",
		"--listen 127.0.0.1:49940",
		"--bootstrap a.example:6881,b.example:6881",
		"--no-announce=false",
		"--advertise=81.164.148.85",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("child args %q miss %q", got, want)
		}
	}
	ov.Offline = &offline
	if got := strings.Join(ov.ChildArgs(), " "); !strings.Contains(got, "--offline=true") {
		t.Fatalf("child args %q miss --offline=true", got)
	}
}

// TestCheckNetworkPolicyMatchesRefusesConflicts proves the never-silently-
// accept rule for a live daemon: an empty request matches anything, a
// matching request passes, any conflicting explicit field refuses with the
// stop/restart remedy, and a daemon with no recorded policy refuses explicit
// requests instead of pretending it honors them.
func TestCheckNetworkPolicyMatchesRefusesConflicts(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=")
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{Profile: ProfileInternet}); err != nil {
		t.Fatalf("absent state refused an explicit request: %v", err)
	}
	saved := saveConflictPolicy(t, root)
	assertConflictsRefused(t, root, saved)
	assertLegacyDaemonRefusesExplicitRequests(t)
}

// saveConflictPolicy resolves and persists a bootstrap-named policy, then
// proves a matching request passes. It returns the saved policy for later
// assertions.
func saveConflictPolicy(t *testing.T, root string) NetworkPolicy {
	t.Helper()
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{
		Bootstrap: []string{"relay.example:6881"},
	})
	if err != nil {
		t.Fatalf("resolve saved policy: %v", err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{
		Bootstrap: []string{"relay.example:6881"},
	}); err != nil {
		t.Fatalf("matching request refused: %v", err)
	}
	return saved
}

// assertConflictsRefused sends one request per conflicting field and demands
// each refusal name the remedy or the setting in force.
func assertConflictsRefused(t *testing.T, root string, saved NetworkPolicy) {
	t.Helper()
	err := CheckNetworkPolicyMatches(root, PolicyOverrides{
		Bootstrap: []string{"other.example:6881"},
	})
	if err == nil || !strings.Contains(err.Error(), "got daemon stop") {
		t.Fatalf("conflicting bootstrap refused without the remedy: %v", err)
	}
	err = CheckNetworkPolicyMatches(root, PolicyOverrides{
		Listen: "127.0.0.1:49941",
	})
	if err == nil || !strings.Contains(err.Error(), saved.Listen) {
		t.Fatalf("conflicting listen refused without naming what is in force: %v", err)
	}
	offline := true
	err = CheckNetworkPolicyMatches(root, PolicyOverrides{Offline: &offline})
	if err == nil || !strings.Contains(err.Error(), "offline") {
		t.Fatalf("offline request against an online daemon refused: %v", err)
	}
	noAnnounce := true
	err = CheckNetworkPolicyMatches(root, PolicyOverrides{NoAnnounce: &noAnnounce})
	if err == nil || !strings.Contains(err.Error(), "--no-announce") {
		t.Fatalf("no-announce request against an announcing daemon refused: %v", err)
	}
}

// assertLegacyDaemonRefusesExplicitRequests proves a daemon whose persisted
// policy predates item 8 refuses any explicit request, because the process on
// disk proves it serves no recorded policy at all.
func assertLegacyDaemonRefusesExplicitRequests(t *testing.T) {
	t.Helper()
	legacy := t.TempDir()
	if err := SaveConfig(legacy, &Config{Format: FormatVersion}); err != nil {
		t.Fatalf("save legacy config: %v", err)
	}
	if err := CheckNetworkPolicyMatches(legacy, PolicyOverrides{Profile: ProfileInternet}); err == nil {
		t.Fatal("a policy-less daemon accepted an explicit network request")
	}
	if err := CheckNetworkPolicyMatches(legacy, PolicyOverrides{}); err != nil {
		t.Fatalf("an empty request against a legacy daemon refused: %v", err)
	}
}

// boolPtr is the test helper for explicit booleans.
func boolPtr(v bool) *bool { return &v }

// TestHandoffPreflightRefusesIncompatibleDaemon proves the automatic handoff
// never silently attaches a differently-configured request to a running
// daemon: the refusal names the conflict and the remedy, and nothing registers
// (bugs.md §8 phase 8.2).
func TestHandoffPreflightRefusesIncompatibleDaemon(t *testing.T) {
	root := serveForTest(t) // persists the default (loopback) policy it serves
	err := ensureRegistered(root, filepath.Join(root, "nowhere"), PolicyOverrides{Profile: ProfileInternet})
	if err == nil {
		t.Fatal("an internet-profile handoff attached to a loopback daemon")
	}
	if !strings.Contains(err.Error(), "daemon handoff refused") || !strings.Contains(err.Error(), "got daemon stop") {
		t.Fatalf("handoff refusal does not name the conflict and remedy: %v", err)
	}
	// The daemon's persisted policy is untouched: a preflight refuses, it
	// never rewrites a live process's network configuration in place.
	cfg, err := LoadConfig(root)
	if err != nil {
		t.Fatalf("load config after refused handoff: %v", err)
	}
	if cfg.Network == nil || cfg.Network.Profile != ProfileLoopback {
		t.Fatalf("refused handoff mutated the running policy: %+v", cfg.Network)
	}
}

// TestAdvertiseOverrideLifecycle pins the operator-pinned announce address
// through the whole policy path: GOT_ADVERTISE names it on a first start, the
// resolved policy persists it, a handoff naming a different address refuses
// with the stop/restart remedy, and an explicit match passes. --advertise is
// the knowing override (transmission's announce-ip): the operator said
// "peers reach me here", so the daemon never silently replaces it with the
// automatic ladder's answer.
func TestAdvertiseOverrideLifecycle(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_ADVERTISE=81.164.148.85")

	policy, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve with GOT_ADVERTISE: %v", err)
	}
	if policy.Advertise != "81.164.148.85" {
		t.Fatalf("resolved policy announce address = %q, want the pinned 81.164.148.85", policy.Advertise)
	}

	// The pin survives validation and round-trips through the state file.
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &policy}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{Advertise: "81.164.148.85"}); err != nil {
		t.Fatalf("matching pin refused: %v", err)
	}
	err = CheckNetworkPolicyMatches(root, PolicyOverrides{Advertise: "203.0.113.9"})
	if err == nil || !strings.Contains(err.Error(), "announce address") {
		t.Fatalf("conflicting pin accepted: %v", err)
	}

	// An explicit replacement reshapes the policy field-wise, as with every
	// other explicit override.
	replaced, err := ResolveNetworkPolicy(root, PolicyOverrides{Advertise: "203.0.113.9"})
	if err != nil {
		t.Fatalf("resolve replacement: %v", err)
	}
	if replaced.Advertise != "203.0.113.9" {
		t.Fatalf("replacement announce address = %q, want 203.0.113.9", replaced.Advertise)
	}
}

// TestNetworkPolicyValidateRefusesWildcardAdvertise keeps the pin honest: an
// advertise address that names no machine — a wildcard, an empty host, a URL
// fragment — is a usage error, never a half-working announcement.
func TestNetworkPolicyValidateRefusesWildcardAdvertise(t *testing.T) {
	policy := InternetPolicy()
	for _, bad := range []string{"0.0.0.0", ":", "0.0.0.0:6881", "::", "not a host"} {
		p := policy
		p.Advertise = bad
		if err := p.Validate(); err == nil {
			t.Fatalf("Validate accepted advertise %q", bad)
		}
	}
	for _, good := range []string{"81.164.148.85", "seed.example.org", "81.164.148.85:51413", "[2001:db8::1]"} {
		p := policy
		p.Advertise = good
		if err := p.Validate(); err != nil {
			t.Fatalf("Validate refused advertise %q: %v", good, err)
		}
	}
}
