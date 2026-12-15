// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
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

// TestAltSpeedFlagsBuildAWindow proves the alt-speed flags reach the window the peer
// reads: a reduced cap with a schedule has to land in the limits the seeder is built
// with, or the schedule would be a flag nobody serves under.
func TestAltSpeedFlagsBuildAWindow(t *testing.T) {
	clearQoSEnv(t)
	limits, err := resolveLimitFlags(t,
		"--max-upload", "1M",
		"--alt-speed-upload", "64k",
		"--alt-speed-start", "22:00", "--alt-speed-end", "06:00")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if limits.UploadBytesPerSecond != 1<<20 {
		t.Fatalf("the ordinary cap is %d, want 1M", limits.UploadBytesPerSecond)
	}
	window := limits.AltSpeed
	if window.Start != "22:00" || window.End != "06:00" || window.UploadBytesPerSecond != 64<<10 {
		t.Fatalf("alt-speed window is %+v, want 22:00-06:00 at 64k up", window)
	}
	if !strings.Contains(limits.String(), "alt-speed 22:00-06:00") {
		t.Fatalf("the seeder header would print %q, want the window named", limits.String())
	}
}

// TestAltSpeedFlagsRefuseHalfAWindow proves a schedule that cannot work is a usage
// error: a reduced cap with no times would never apply, and times with no reduced cap
// would change nothing.
func TestAltSpeedFlagsRefuseHalfAWindow(t *testing.T) {
	clearQoSEnv(t)
	cases := [][]string{
		{"--alt-speed-start", "22:00"},
		{"--alt-speed-upload", "64k"},
		{"--alt-speed-upload", "64k", "--alt-speed-start", "22:00"},
		{"--alt-speed-upload", "64k", "--alt-speed-start", "25:00", "--alt-speed-end", "06:00"},
		{"--alt-speed-upload", "64k", "--alt-speed-start", "06:00", "--alt-speed-end", "06:00"},
	}
	for _, args := range cases {
		if _, err := resolveLimitFlags(t, args...); err == nil {
			t.Fatalf("%v was accepted", args)
		}
	}
}

// TestApplyOntoChangesOnlyTheNamedCap is the runtime half of the flag vocabulary: `got
// daemon limits --max-upload 64k` must move that cap and leave the download cap, the
// peer budget and the schedule exactly as the daemon reported them.
func TestApplyOntoChangesOnlyTheNamedCap(t *testing.T) {
	fs := newFlagSet("daemon limits")
	var flags limitFlags
	flags.register(fs)
	if err := fs.Parse([]string{"--max-upload", "64k"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	inForce := torrentx.Limits{
		UploadBytesPerSecond:   1 << 20,
		DownloadBytesPerSecond: 2 << 20,
		TotalPeers:             40,
		AltSpeed: torrentx.AltSpeedWindow{
			Start: "22:00", End: "06:00", UploadBytesPerSecond: 8 << 10,
		},
	}
	if err := flags.applyOnto(&inForce); err != nil {
		t.Fatalf("applyOnto: %v", err)
	}
	if inForce.UploadBytesPerSecond != 64<<10 {
		t.Fatalf("upload is %d, want the named 64k", inForce.UploadBytesPerSecond)
	}
	if inForce.DownloadBytesPerSecond != 2<<20 || inForce.TotalPeers != 40 {
		t.Fatalf("a named upload cap moved the rest: %+v", inForce)
	}
	if inForce.AltSpeed.Start != "22:00" || inForce.AltSpeed.UploadBytesPerSecond != 8<<10 {
		t.Fatalf("a named upload cap moved the schedule: %+v", inForce.AltSpeed)
	}
}

// TestQoSFlagsForwardOnlyWhatWasNamed is the detached-daemon half: the child re-runs
// `daemon start --foreground`, so a cap the operator typed has to ride the command line
// while a flag nobody gave must not be invented there.
func TestQoSFlagsForwardOnlyWhatWasNamed(t *testing.T) {
	fs := newFlagSet("daemon start")
	qos := registerQoSFlags(fs)
	if err := fs.Parse([]string{"--max-upload", "64k", "--alt-speed-start", "22:00", "--alt-speed-end", "06:00", "--alt-speed-upload", "8k"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	qos.capture(fs)
	if !qos.explicit() {
		t.Fatal("a start that named caps is not explicit")
	}
	child := qos.childArgs()
	want := []string{"--max-upload=64k", "--alt-speed-upload=8k", "--alt-speed-start=22:00", "--alt-speed-end=06:00"}
	if strings.Join(child, " ") != strings.Join(want, " ") {
		t.Fatalf("the detached child would run with %v, want %v", child, want)
	}

	bare := newFlagSet("daemon start")
	plain := registerQoSFlags(bare)
	if err := bare.Parse(nil); err != nil {
		t.Fatalf("parse: %v", err)
	}
	plain.capture(bare)
	if plain.explicit() || len(plain.childArgs()) != 0 {
		t.Fatalf("a start that named nothing forwarded %v", plain.childArgs())
	}
}

// TestQoSFlagsIgnoreOtherCommandsFlags is the bug this type had: `daemon start` shares
// one parser with --foreground, the remote flags, and the network policy, so recording
// every visited flag made a plain `daemon start --foreground` look like an explicit
// bandwidth choice and wiped the policy a previous daemon had saved.
func TestQoSFlagsIgnoreOtherCommandsFlags(t *testing.T) {
	fs := newFlagSet("daemon start")
	qos := registerQoSFlags(fs)
	_ = fs.Bool("foreground", false, "run in this terminal")
	if err := fs.Parse([]string{"--foreground"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	qos.capture(fs)
	if qos.explicit() {
		t.Fatal("a start that named only --foreground reads as an explicit bandwidth policy")
	}
	if child := qos.childArgs(); len(child) != 0 {
		t.Fatalf("a start that named no cap forwarded %v", child)
	}
}

// TestDaemonLimitsRegistersEveryCap proves `got daemon limits` accepts the same flag
// names the direct-mode commands do, so one vocabulary covers both surfaces.
func TestDaemonLimitsRegistersEveryCap(t *testing.T) {
	fs := newFlagSet("daemon limits")
	registerQoSFlags(fs)
	_ = fs.Bool("json", false, "json")
	_ = fs.String("repository", "", "repository")
	for _, name := range []string{
		"max-upload", "max-download", "max-peers", "max-total-peers",
		"alt-speed-upload", "alt-speed-download", "alt-speed-start", "alt-speed-end",
	} {
		if fs.Lookup(name) == nil {
			t.Errorf("daemon limits has no --%s flag", name)
		}
	}
}

// clearQoSEnv unsets every bandwidth variable so a flag test reads its own flags and
// not whatever the machine exported.
func clearQoSEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		torrentx.EnvMaxUpload, torrentx.EnvMaxDownload,
		torrentx.EnvMaxPeers, torrentx.EnvMaxTotalPeers,
		torrentx.EnvAltSpeedUpload, torrentx.EnvAltSpeedDownload,
		torrentx.EnvAltSpeedStart, torrentx.EnvAltSpeedEnd,
	} {
		t.Setenv(name, "")
	}
}
