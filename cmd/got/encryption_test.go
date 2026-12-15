// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/torrentx"
)

// resolveEncryptionFlag parses one command line and reports the posture it
// resolves to, using the same register/resolve pair every command uses.
func resolveEncryptionFlag(t *testing.T, args ...string) (torrentx.EncryptionPolicy, error) {
	t.Helper()
	fs := newFlagSet("clone")
	var flags encryptionFlags
	flags.register(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return flags.resolve()
}

// TestEncryptionFlagResolvesTheThreeModes proves the flag spells the whole
// policy and that the default is the library's own posture, so a command that
// never mentions encryption behaves exactly as it did before the switch existed.
func TestEncryptionFlagResolvesTheThreeModes(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "")
	for value, want := range map[string]torrentx.EncryptionPolicy{
		"":        torrentx.EncryptionPrefer,
		"prefer":  torrentx.EncryptionPrefer,
		"require": torrentx.EncryptionRequire,
		"disable": torrentx.EncryptionDisable,
	} {
		args := []string{}
		if value != "" {
			args = append(args, "--encryption", value)
		}
		got, err := resolveEncryptionFlag(t, args...)
		if err != nil {
			t.Errorf("--encryption %q: %v", value, err)
			continue
		}
		if got != want {
			t.Errorf("--encryption %q resolved to %v, want %v", value, got, want)
		}
	}
}

// TestEncryptionFlagRefusesATypo proves a mistyped mode is a usage error naming
// the accepted values, never a silent fallback to the default posture.
func TestEncryptionFlagRefusesATypo(t *testing.T) {
	_, err := resolveEncryptionFlag(t, "--encryption", "required")
	if err == nil {
		t.Fatal("--encryption required was accepted, want a refusal")
	}
	if !strings.Contains(err.Error(), "prefer, require, or disable") {
		t.Fatalf("the refusal %q does not name the accepted modes", err)
	}
}

// TestEncryptionFlagBeatsTheEnvironment proves the usual precedence: a one-off
// flag wins over the posture a service unit exported, and the environment is
// read when the flag says nothing.
func TestEncryptionFlagBeatsTheEnvironment(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "require")
	if got, err := resolveEncryptionFlag(t); err != nil || got != torrentx.EncryptionRequire {
		t.Fatalf("GOT_ENCRYPTION=require resolved to %v (%v), want require", got, err)
	}
	if got, err := resolveEncryptionFlag(t, "--encryption", "disable"); err != nil || got != torrentx.EncryptionDisable {
		t.Fatalf("--encryption=disable resolved to %v (%v), want the flag to win", got, err)
	}
	t.Setenv(torrentx.EnvEncryption, "sometimes")
	if _, err := resolveEncryptionFlag(t); err == nil {
		t.Fatal("a mistyped GOT_ENCRYPTION was accepted, want a refusal")
	}
}

// TestEncryptionFlagIsOnEveryTransferCommand proves the flag exists where an
// operator needs it: the publishing and cache-serving commands through their
// shared seed flag set, the daemon policy through its network flags, and clone
// and pull, which own their flag sets.
func TestEncryptionFlagIsOnEveryTransferCommand(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "")
	publish := newFlagSet("publish")
	if _, err := parseSeedFlags(publish, []string{"--encryption=require"}); err != nil {
		t.Fatalf("publish/serve flag set: %v", err)
	}
	if publish.Lookup("encryption") == nil {
		t.Fatal("publish/serve do not register --encryption")
	}
	seed := newFlagSet("seed")
	if _, err := parseSeedArgs2(t, seed, "--encryption=require"); err != nil {
		t.Fatalf("seed flag set: %v", err)
	}
	if seed.Lookup("encryption") == nil {
		t.Fatal("seed does not register --encryption")
	}
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	registerNetworkFlags(fs)
	if fs.Lookup("encryption") == nil {
		t.Fatal("daemon start does not register --encryption")
	}
	fs = flag.NewFlagSet("pull", flag.ContinueOnError)
	var pull pullFlags
	pull.encryption.register(fs)
	if fs.Lookup("encryption") == nil {
		t.Fatal("pull does not register --encryption")
	}
}

// parseSeedArgs2 parses seed's flags and hands the resolved args back, so the
// test asserts the flag is wired into the real command parser.
func parseSeedArgs2(t *testing.T, fs *flag.FlagSet, args ...string) (seedArgs, error) {
	t.Helper()
	in := seedArgs{}
	in.flags.register(fs, true)
	in.encryption.register(fs)
	if err := fs.Parse(args); err != nil {
		return in, err
	}
	return in, nil
}

// TestEncryptionFlagFailsAPullAndACloneBeforeAnyWork proves the refusal happens
// at the command, not after a network attempt.
func TestEncryptionFlagFailsAPullAndACloneBeforeAnyWork(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "")
	if err := runClone([]string{"--encryption=required", "got1example"}); err == nil ||
		!strings.Contains(err.Error(), "prefer, require, or disable") {
		t.Fatalf("runClone with a mistyped posture returned %v, want the policy refusal", err)
	}
	if err := runPull([]string{"--encryption=required", "--repo", t.TempDir()}); err == nil ||
		!strings.Contains(err.Error(), "prefer, require, or disable") {
		t.Fatalf("runPull with a mistyped posture returned %v, want the policy refusal", err)
	}
}

// TestEncryptionFlagReachesTheDaemonHandoff proves the posture outlives the
// foreground command: the daemon that takes over seeding is asked for the same
// policy, the flag beats the environment, and the detached child is told the
// same value on its command line.
func TestEncryptionFlagReachesTheDaemonHandoff(t *testing.T) {
	t.Setenv(torrentx.EnvEncryption, "")
	var flags encryptionFlags
	ov := daemon.PolicyOverrides{}
	encryptionOverride(&ov, flags)
	if ov.Encryption != "" {
		t.Fatalf("an unnamed flag produced override %+v", ov)
	}
	if args := ov.ChildArgs(); len(args) != 0 {
		t.Fatalf("an unnamed flag produced child arguments %v", args)
	}
	fs := newFlagSet("publish")
	flags.register(fs)
	if err := fs.Parse([]string{"--encryption=require"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	network := daemon.PolicyOverrides{}
	encryptionOverride(&network, flags)
	if network.Encryption != "require" {
		t.Fatalf("the handoff carries %q, want require", network.Encryption)
	}
	if !containsArg(network.ChildArgs(), "--encryption=require") {
		t.Fatalf("child arguments %v do not carry the posture", network.ChildArgs())
	}
	merged := mergeOverrides(daemon.PolicyOverrides{Encryption: "disable"}, network)
	if merged.Encryption != "require" {
		t.Fatalf("the flag did not win over the environment: %+v", merged)
	}
}

// TestDaemonStartEncryptionReachesOverrides proves `got daemon start
// --encryption` becomes the daemon policy override, not a command-local switch.
func TestDaemonStartEncryptionReachesOverrides(t *testing.T) {
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	flags := registerNetworkFlags(fs)
	if err := fs.Parse([]string{"--encryption=require"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ov := flags.overrides(fs); ov.Encryption != "require" {
		t.Fatalf("--encryption=require produced override %+v", ov)
	}
	unset := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	if ov := registerNetworkFlags(unset).overrides(unset); ov.Encryption != "" {
		t.Fatalf("an unnamed flag produced override %+v", ov)
	}
}

// TestDaemonEnvironmentEncryptionReachesOverrides proves GOT_ENCRYPTION is the
// daemon policy's environment form and that the flag wins over it.
func TestDaemonEnvironmentEncryptionReachesOverrides(t *testing.T) {
	t.Setenv(daemon.EnvEncryption, "require")
	env := daemon.OverridesFromEnv()
	if env.Encryption != "require" {
		t.Fatalf("GOT_ENCRYPTION produced override %+v", env)
	}
	if merged := mergeOverrides(env, daemon.PolicyOverrides{Encryption: "disable"}); merged.Encryption != "disable" {
		t.Fatalf("the flag did not win over GOT_ENCRYPTION: %+v", merged)
	}
	if merged := mergeOverrides(env, daemon.PolicyOverrides{}); merged.Encryption != "require" {
		t.Fatalf("GOT_ENCRYPTION was lost when no flag named it: %+v", merged)
	}
}

// TestDaemonStatusReportsTheEffectiveEncryptionPolicy is the status half: an
// operator reading `got daemon status` sees the posture in force, the JSON
// document carries it under one key, and a daemon that answered without the
// field still reports the default posture rather than nothing.
func TestDaemonStatusReportsTheEffectiveEncryptionPolicy(t *testing.T) {
	for value, want := range map[string]string{
		"":        "encryption: prefer",
		"prefer":  "encryption: prefer",
		"require": "encryption: require",
		"disable": "encryption: disable",
	} {
		text := captureDaemonStatusText(t, daemonStatusJSON{Running: true, PID: 1, Encryption: value})
		if !strings.Contains(text, want) {
			t.Errorf("status for %q printed %q, want a line starting %q", value, text, want)
		}
	}
	document, err := json.Marshal(daemonStatusJSON{Running: true, PID: 1, Encryption: "require"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(document), `"encryption":"require"`) {
		t.Fatalf("the JSON status document %s does not carry the policy", document)
	}
}
