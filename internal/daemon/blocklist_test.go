// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlocklistFirstStartReadsEnvironment is the environment half of
// --blocklist: a fresh state root takes GOT_BLOCKLIST, and an unset variable
// leaves the daemon unlisted.
func TestBlocklistFirstStartReadsEnvironment(t *testing.T) {
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_BLOCKLIST=/etc/got/blocklist.txt")
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve GOT_BLOCKLIST policy: %v", err)
	}
	if policy.Blocklist != "/etc/got/blocklist.txt" {
		t.Fatalf("GOT_BLOCKLIST did not reach the policy: %+v", policy)
	}
	if !strings.Contains(policy.Describe(), "blocklist /etc/got/blocklist.txt") {
		t.Fatalf("describe omits the blocklist: %q", policy.Describe())
	}

	envTest(t, "GOT_BLOCKLIST=")
	bare, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve unlisted policy: %v", err)
	}
	if bare.Blocklist != "" {
		t.Fatalf("an unset GOT_BLOCKLIST named %q", bare.Blocklist)
	}
}

// TestBlocklistSavedValueReloadsAndExplicitReplaces pins the precedence every
// explicit field obeys: a later start reloads the saved blocklist, an explicit
// flag replaces it, and an explicit empty value removes it.
func TestBlocklistSavedValueReloadsAndExplicitReplaces(t *testing.T) {
	root := t.TempDir()
	envTest(t, "GOT_DAEMON_PROFILE=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_BLOCKLIST=")
	saved, err := ResolveNetworkPolicy(root, PolicyOverrides{Blocklist: "/saved/blocklist.txt"})
	if err != nil {
		t.Fatalf("resolve initial policy: %v", err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil {
		t.Fatalf("resolve saved policy: %v", err)
	}
	if reloaded.Blocklist != "/saved/blocklist.txt" {
		t.Fatalf("the saved blocklist was dropped: %+v", reloaded)
	}

	replaced, err := ResolveNetworkPolicy(root, PolicyOverrides{Blocklist: "/new/blocklist.txt"})
	if err != nil {
		t.Fatalf("resolve replacing policy: %v", err)
	}
	if replaced.Blocklist != "/new/blocklist.txt" {
		t.Fatalf("an explicit --blocklist did not replace the saved policy: %+v", replaced)
	}

	cleared, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearBlocklist: true})
	if err != nil {
		t.Fatalf("resolve clearing policy: %v", err)
	}
	if cleared.Blocklist != "" {
		t.Fatalf("an explicit --blocklist= did not clear the saved blocklist: %+v", cleared)
	}
}

// TestBlocklistConflictNamesTheDisagreement is what a second start of a running
// daemon reads: a request that contradicts the blocklist being served is
// refused with both states spelled out, never silently accepted.
func TestBlocklistConflictNamesTheDisagreement(t *testing.T) {
	saved := InternetPolicy()
	saved.Blocklist = "/saved/blocklist.txt"
	conflicts := policyConflicts(PolicyOverrides{Blocklist: "/other.txt"}, saved)
	if len(conflicts) != 1 || !strings.Contains(conflicts[0], "/saved/blocklist.txt") ||
		!strings.Contains(conflicts[0], "/other.txt") {
		t.Fatalf("replacing conflict = %v, want both paths named", conflicts)
	}
	if got := policyConflicts(PolicyOverrides{ClearBlocklist: true}, saved); len(got) != 1 ||
		!strings.Contains(got[0], "blocklist is configured") {
		t.Fatalf("clearing conflict = %v, want it to name the running policy", got)
	}
	if got := policyConflicts(PolicyOverrides{Blocklist: "/saved/blocklist.txt"}, saved); len(got) != 0 {
		t.Fatalf("matching request reported conflicts: %v", got)
	}
	if got := policyConflicts(PolicyOverrides{ClearBlocklist: true}, InternetPolicy()); len(got) != 0 {
		t.Fatalf("clearing an unset blocklist reported conflicts: %v", got)
	}
}

// TestBlocklistChildArgsCarryTheFile proves a detached child resolves the same
// blocklist its starter promised, including the explicit-empty clear.
func TestBlocklistChildArgsCarryTheFile(t *testing.T) {
	args := PolicyOverrides{Blocklist: "/a/blocklist.txt"}.ChildArgs()
	if !containsPolicyArg(args, "--blocklist=/a/blocklist.txt") {
		t.Fatalf("child arguments %v do not carry the blocklist", args)
	}
	clearArgs := PolicyOverrides{ClearBlocklist: true}.ChildArgs()
	if !containsPolicyArg(clearArgs, "--blocklist=") {
		t.Fatalf("child arguments %v do not carry the explicit clear", clearArgs)
	}
}

// containsPolicyArg reports whether one exact argument is present.
func containsPolicyArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

// TestLoadBlocklistRefusesAMalformedFile is the fail-closed half: a daemon told
// to refuse peers from a blocklist must not start while filtering nothing. The
// error names the file and the line.
func TestLoadBlocklistRefusesAMalformedFile(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(bad, []byte("127.0.0.2\nnot-an-address\n"), 0o600); err != nil {
		t.Fatalf("write blocklist: %v", err)
	}
	_, err := loadBlocklist(bad)
	if err == nil {
		t.Fatal("a malformed blocklist loaded, want a refusal")
	}
	if !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error %q does not name the file and line", err)
	}
	if _, err := loadBlocklist(filepath.Join(dir, "missing.txt")); err == nil {
		t.Fatal("a missing blocklist loaded, want a refusal")
	}
}

// TestLoadBlocklistPassesAValidFile is the other half: a well-formed file
// becomes a ranger that answers for the listed ranges, and an empty path means
// no blocklist at all rather than an error.
func TestLoadBlocklistPassesAValidFile(t *testing.T) {
	none, err := loadBlocklist("")
	if err != nil || none != nil {
		t.Fatalf("empty path = (%v, %v), want (nil, nil)", none, err)
	}
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte("127.0.0.2\n198.51.100.0/24\n"), 0o600); err != nil {
		t.Fatalf("write blocklist: %v", err)
	}
	list, err := loadBlocklist(path)
	if err != nil {
		t.Fatalf("loadBlocklist: %v", err)
	}
	if list.NumRanges() != 2 {
		t.Fatalf("ranger holds %d ranges, want 2", list.NumRanges())
	}
}
