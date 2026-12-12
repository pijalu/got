// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"strings"
	"testing"
)

// TestSuperSeedFirstStartReadsEnvironment is the environment half of the P3
// opt-in: a fresh state root takes GOT_SUPER_SEED, and anything but a truthy
// value leaves the daemon uploading every piece to every peer.
func TestSuperSeedFirstStartReadsEnvironment(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_SUPER_SEED=1")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve GOT_SUPER_SEED=1 policy: %v", err)
	}
	if !policy.SuperSeed {
		t.Fatalf("GOT_SUPER_SEED=1 did not enable super-seeding: %+v", policy)
	}
	if !strings.Contains(policy.Describe(), "super-seed") {
		t.Fatalf("describe omits super-seeding: %q", policy.Describe())
	}

	for _, value := range []string{"", "0", "false", "no", "off"} {
		envTest(t, "GOT_SUPER_SEED="+value)
		policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
		if err != nil {
			t.Fatalf("resolve GOT_SUPER_SEED=%q policy: %v", value, err)
		}
		if policy.SuperSeed {
			t.Fatalf("GOT_SUPER_SEED=%q enabled super-seeding: %+v", value, policy)
		}
	}
}

// TestSuperSeedSavedValueReloadsAndExplicitReplaces pins the same precedence
// every other explicit field obeys: a later start of a configured daemon
// reloads what was saved, and an explicit flag replaces exactly that field.
func TestSuperSeedSavedValueReloadsAndExplicitReplaces(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_SUPER_SEED=")
	on := true
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{SuperSeed: &on})
	if err != nil {
		t.Fatalf("resolve initial policy: %v", err)
	}
	if !saved.SuperSeed {
		t.Fatal("explicit --super-seed did not enable super-seeding")
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	envTest(t, "GOT_SUPER_SEED=")
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve saved policy: %v", err)
	}
	if !reloaded.SuperSeed {
		t.Fatalf("the saved super-seeding policy was dropped: %+v", reloaded)
	}

	off := false
	replaced, err := ResolveNetworkPolicy(root, PolicyOverrides{SuperSeed: &off})
	if err != nil {
		t.Fatalf("resolve replacing policy: %v", err)
	}
	if replaced.SuperSeed {
		t.Fatalf("an explicit --super-seed=false did not replace the saved policy: %+v", replaced)
	}
}

// TestSuperSeedConflictNamesTheDisagreement is what a second start of a running
// daemon reads: a request that contradicts the policy being served is refused
// with both states spelled out, never silently accepted.
func TestSuperSeedConflictNamesTheDisagreement(t *testing.T) {
	on, off := true, false
	saved := InternetPolicy()
	saved.SuperSeed = true
	if c := superSeedConflict(PolicyOverrides{SuperSeed: &off}, saved); !strings.Contains(c, "super-seeding is on") {
		t.Fatalf("disabling conflict = %q, want it to name the running policy", c)
	}
	if c := superSeedConflict(PolicyOverrides{SuperSeed: &on}, saved); c != "" {
		t.Fatalf("matching request reported a conflict: %q", c)
	}
	quiet := InternetPolicy()
	if c := superSeedConflict(PolicyOverrides{SuperSeed: &on}, quiet); !strings.Contains(c, "super-seeding is off") {
		t.Fatalf("enabling conflict = %q, want it to name the running policy", c)
	}
}
