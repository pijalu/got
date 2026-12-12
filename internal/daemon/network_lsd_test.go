// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"strings"
	"testing"
)

// TestLSDFirstStartReadsEnvironment is the environment half of the opt-in: a
// fresh state root takes GOT_LSD, and an absent or false value leaves the one
// broadcasting carrier off.
func TestLSDFirstStartReadsEnvironment(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_LSD=1")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve GOT_LSD=1 policy: %v", err)
	}
	if !policy.LocalDiscovery {
		t.Fatalf("GOT_LSD=1 did not enable local discovery: %+v", policy)
	}
	if !strings.Contains(policy.Describe(), "local discovery") {
		t.Fatalf("describe omits local discovery: %q", policy.Describe())
	}

	for _, value := range []string{"", "0", "false", "no", "off"} {
		envTest(t, "GOT_LSD="+value)
		policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
		if err != nil {
			t.Fatalf("resolve GOT_LSD=%q policy: %v", value, err)
		}
		if policy.LocalDiscovery {
			t.Fatalf("GOT_LSD=%q enabled local discovery: %+v", value, policy)
		}
	}
	for _, value := range []string{"1", "true", "yes", "on", "TRUE"} {
		envTest(t, "GOT_LSD="+value)
		policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
		if err != nil {
			t.Fatalf("resolve GOT_LSD=%q policy: %v", value, err)
		}
		if !policy.LocalDiscovery {
			t.Fatalf("GOT_LSD=%q did not enable local discovery", value)
		}
	}
}

// TestLSDSavedValueReloadsAndExplicitReplaces pins the same precedence every
// other network field obeys: a later start of a configured daemon reloads what
// was saved (the environment does not reshape it), and an explicit flag replaces
// exactly the named field.
func TestLSDSavedValueReloadsAndExplicitReplaces(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_LSD=")
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{LocalDiscovery: boolPtr(true)})
	if err != nil {
		t.Fatalf("resolve initial policy: %v", err)
	}
	if !saved.LocalDiscovery {
		t.Fatal("explicit --local-discovery did not enable local discovery")
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	envTest(t, "GOT_LSD=")
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve saved policy: %v", err)
	}
	if !reloaded.LocalDiscovery {
		t.Fatalf("a saved local discovery did not reload: %+v", reloaded)
	}

	disabled, err := ResolveNetworkPolicy(root, PolicyOverrides{LocalDiscovery: boolPtr(false)})
	if err != nil {
		t.Fatalf("resolve disabled policy: %v", err)
	}
	if disabled.LocalDiscovery {
		t.Fatalf("explicit --local-discovery=false did not replace the saved value: %+v", disabled)
	}
}

// TestLSDIsRefusedWhereThereIsNoDiscovery keeps the promise of the other
// postures: a loopback or offline daemon has no discovery at all, so asking it to
// multicast is a contradiction, not a setting to store.
func TestLSDIsRefusedWhereThereIsNoDiscovery(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_LSD=")
	_, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{
		Profile:        ProfileLoopback,
		LocalDiscovery: boolPtr(true),
	})
	if err == nil || !strings.Contains(err.Error(), "local discovery") {
		t.Fatalf("loopback profile accepted local discovery: %v", err)
	}
	_, err = ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{
		Offline:        boolPtr(true),
		LocalDiscovery: boolPtr(true),
	})
	if err == nil || !strings.Contains(err.Error(), "local discovery") {
		t.Fatalf("offline policy accepted local discovery: %v", err)
	}
}

// TestLSDChildArgsAndConflict proves the detached child hears the switch in flag
// form, and that a running daemon's different state is refused rather than
// silently ignored.
func TestLSDChildArgsAndConflict(t *testing.T) {
	on := true
	ov := PolicyOverrides{LocalDiscovery: &on}
	if got := strings.Join(ov.ChildArgs(), " "); !strings.Contains(got, "--local-discovery=true") {
		t.Fatalf("child args %q miss --local-discovery=true", got)
	}
	saved := InternetPolicy()
	if conflict := localDiscoveryConflict(ov, saved); conflict == "" {
		t.Fatal("enabling local discovery against a daemon that has it off was accepted")
	}
	saved.LocalDiscovery = true
	if conflict := localDiscoveryConflict(ov, saved); conflict != "" {
		t.Fatalf("matching local discovery reported a conflict: %q", conflict)
	}
	if conflict := localDiscoveryConflict(PolicyOverrides{LocalDiscovery: boolPtr(false)}, saved); conflict == "" {
		t.Fatal("disabling local discovery against a daemon that has it on was accepted")
	}
	if conflict := localDiscoveryConflict(PolicyOverrides{}, saved); conflict != "" {
		t.Fatalf("an unnamed local discovery produced a conflict: %q", conflict)
	}
}
