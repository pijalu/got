// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// parseNetworkFlags parses daemon-start arguments and returns the overrides
// they name, refusing to run if --blocklist was not registered at all.
func parseNetworkFlags(t *testing.T, args ...string) daemon.PolicyOverrides {
	t.Helper()
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	flags := registerNetworkFlags(fs)
	if fs.Lookup("blocklist") == nil {
		t.Fatal("--blocklist is not registered")
	}
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return flags.overrides(fs)
}

// TestBlocklistFlagDefaultsOff is the CLI half of --blocklist: the flag exists,
// it names no file unless the operator does, an explicit empty value is the way
// to turn a saved blocklist off, and the detached child is told the same thing.
func TestBlocklistFlagDefaultsOff(t *testing.T) {
	unset := parseNetworkFlags(t)
	if unset.Blocklist != "" || unset.ClearBlocklist {
		t.Fatalf("an unnamed flag produced override %+v", unset)
	}
	if len(unset.ChildArgs()) != 0 {
		t.Fatalf("an unnamed flag produced child arguments %v", unset.ChildArgs())
	}

	named := parseNetworkFlags(t, "--blocklist", "/etc/got/blocklist.txt")
	if named.Blocklist != "/etc/got/blocklist.txt" || named.ClearBlocklist {
		t.Fatalf("--blocklist produced override %+v", named)
	}
	if !containsArg(named.ChildArgs(), "--blocklist=/etc/got/blocklist.txt") {
		t.Fatalf("child arguments %v do not carry the blocklist", named.ChildArgs())
	}

	// An explicit empty value turns a saved blocklist off.
	cleared := parseNetworkFlags(t, "--blocklist=")
	if !cleared.ClearBlocklist || cleared.Blocklist != "" {
		t.Fatalf("--blocklist= produced override %+v, want an explicit clear", cleared)
	}
	if !containsArg(cleared.ChildArgs(), "--blocklist=") {
		t.Fatalf("child arguments %v do not carry the explicit clear", cleared.ChildArgs())
	}
}

// TestBlocklistEnvironmentReachesOverrides proves GOT_BLOCKLIST is the flag's
// environment form, that the flag wins when both are set, and that an empty
// variable is the explicit clear.
func TestBlocklistEnvironmentReachesOverrides(t *testing.T) {
	t.Setenv(daemon.EnvBlocklist, "/etc/got/blocklist.txt")
	env := daemon.OverridesFromEnv()
	if env.Blocklist != "/etc/got/blocklist.txt" {
		t.Fatalf("GOT_BLOCKLIST produced override %+v", env)
	}
	merged := mergeOverrides(env, daemon.PolicyOverrides{Blocklist: "/other.txt"})
	if merged.Blocklist != "/other.txt" {
		t.Fatalf("the flag did not win over GOT_BLOCKLIST: %+v", merged)
	}
	if merged = mergeOverrides(env, daemon.PolicyOverrides{}); merged.Blocklist != "/etc/got/blocklist.txt" {
		t.Fatalf("GOT_BLOCKLIST was lost when no flag named it: %+v", merged)
	}

	t.Setenv(daemon.EnvBlocklist, "")
	if cleared := daemon.OverridesFromEnv(); !cleared.ClearBlocklist {
		t.Fatalf("an empty GOT_BLOCKLIST did not clear a saved blocklist: %+v", cleared)
	}
}

// TestDaemonStatusReportsBannedPeerIPs is the status half: an operator reading
// `got daemon status` sees the addresses the client banned for serving bad
// bytes, and the JSON document carries them. An ordinary daemon prints nothing
// about bans, because it has none.
func TestDaemonStatusReportsBannedPeerIPs(t *testing.T) {
	quiet := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1})
	if strings.Contains(quiet, "banned peer IPs") {
		t.Fatalf("status for a daemon with no bans mentions bans:\n%s", quiet)
	}
	named := captureDaemonStatusText(t, daemonStatusJSON{
		Running:       true,
		PID:           1,
		BannedPeerIPs: []string{"127.0.0.1", "192.0.2.7"},
	})
	if !strings.Contains(named, "banned peer IPs: 127.0.0.1, 192.0.2.7") {
		t.Fatalf("status lacks the banned addresses:\n%s", named)
	}

	raw, err := json.Marshal(daemonStatusJSON{Running: true, PID: 1, BannedPeerIPs: []string{"127.0.0.1"}})
	if err != nil {
		t.Fatalf("marshal status: %v", err)
	}
	var shape map[string]any
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	list, ok := shape["bannedPeerIps"].([]any)
	if !ok || len(list) != 1 || list[0] != "127.0.0.1" {
		t.Fatalf("bannedPeerIps status document = %v, want [127.0.0.1]", shape["bannedPeerIps"])
	}

	empty, err := json.Marshal(daemonStatusJSON{Running: true, PID: 1})
	if err != nil {
		t.Fatalf("marshal status: %v", err)
	}
	if strings.Contains(string(empty), "bannedPeerIps") {
		t.Fatalf("a daemon with no bans wrote %s, want the field omitted", empty)
	}
}

// TestStatisticsReportBannedPeerIPs is the statistics half: the counters JSON
// carries the banned addresses in both wire shapes, and the text output names
// them only when there is at least one.
func TestStatisticsReportBannedPeerIPs(t *testing.T) {
	stats := &gotdv1.StatisticsReply{BannedPeerIps: []string{"127.0.0.1"}}
	for _, local := range []bool{true, false} {
		raw, err := json.Marshal(daemonStatisticsJSON(stats, local))
		if err != nil {
			t.Fatalf("marshal statistics (local=%t): %v", local, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("unmarshal statistics (local=%t): %v", local, err)
		}
		list, ok := doc["banned_peer_ips"].([]any)
		if !ok || len(list) != 1 || list[0] != "127.0.0.1" {
			t.Fatalf("statistics (local=%t) banned_peer_ips = %v, want [127.0.0.1]", local, doc["banned_peer_ips"])
		}
	}

	named := captureStatisticsText(t, &gotdv1.StatisticsReply{BannedPeerIps: []string{"127.0.0.1", "192.0.2.7"}})
	if !strings.Contains(named, "banned peers 2: 127.0.0.1, 192.0.2.7") {
		t.Fatalf("statistics text lacks the banned peers:\n%s", named)
	}
	quiet := captureStatisticsText(t, &gotdv1.StatisticsReply{})
	if strings.Contains(quiet, "banned peers") {
		t.Fatalf("statistics text mentions bans when there are none:\n%s", quiet)
	}
}

// captureStatisticsText runs the text renderer against a captured stdout.
func captureStatisticsText(t *testing.T, stats *gotdv1.StatisticsReply) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "statistics-text")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = file
	printDaemonStatistics(stats)
	os.Stdout = original
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
