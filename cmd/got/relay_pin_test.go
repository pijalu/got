// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/publish"
)

func TestRelayCertPinFlagIsPublisherOnlyAndResolvesEnvironment(t *testing.T) {
	pinFlag := strings.Repeat("31", 32)
	pinEnv := strings.Repeat("42", 32)
	t.Setenv(daemon.EnvRelayCertPin, pinEnv)

	var publisher dhtFlags
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	publisher.register(flags, true)
	if err := flags.Parse([]string{"--relay", "relay.example:7443", "--relay-cert-pin", pinFlag}); err != nil {
		t.Fatalf("publisher --relay-cert-pin parse failed: %v", err)
	}
	if got := relayCertPinFromDHTFlags(&publisher); got != pinFlag {
		t.Fatalf("flag pin = %q, want %q", got, pinFlag)
	}
	ov := networkOverridesFromDHTFlags(&publisher)
	if ov.RelayCertPin != pinFlag {
		t.Fatalf("networkOverridesFromDHTFlags pin = %q, want %q", ov.RelayCertPin, pinFlag)
	}
	merged := mergeOverrides(daemon.OverridesFromEnv(), ov)
	if merged.RelayCertPin != pinFlag {
		t.Fatalf("merged override pin = %q, want flag pin %q", merged.RelayCertPin, pinFlag)
	}

	// Flag omitted falls back to GOT_RELAY_CERT_PIN; explicit flag beats env.
	var envOnly dhtFlags
	envFlags := flag.NewFlagSet("serve", flag.ContinueOnError)
	envOnly.register(envFlags, true)
	if err := envFlags.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if got := relayCertPinFromDHTFlags(&envOnly); got != pinEnv {
		t.Fatalf("environment pin = %q, want %q", got, pinEnv)
	}

	var consumer dhtFlags
	consumerFlags := flag.NewFlagSet("clone", flag.ContinueOnError)
	consumer.register(consumerFlags, false)
	if err := consumerFlags.Parse([]string{"--relay-cert-pin", pinFlag}); err == nil {
		t.Fatal("consumer command accepted --relay-cert-pin")
	}
	for _, command := range []string{"publish", "serve", "seed", "daemon"} {
		if text := strings.Join(helpTopics[command].flags, "\n"); !strings.Contains(text, "--relay-cert-pin") {
			t.Fatalf("%s help omits --relay-cert-pin:\n%s", command, text)
		}
	}
	for _, command := range []string{"clone", "pull", "resolve"} {
		if text := strings.Join(helpTopics[command].flags, "\n"); strings.Contains(text, "--relay-cert-pin") {
			t.Fatalf("consumer %s help advertises --relay-cert-pin", command)
		}
	}
}

func TestDaemonRelayCertPinFlagOverridesAndForegroundHandoff(t *testing.T) {
	pin := strings.Repeat("53", 32)
	fs := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
	network := registerNetworkFlags(fs)
	if err := fs.Parse([]string{"--relay", "relay.example:7443", "--relay-cert-pin", pin}); err != nil {
		t.Fatalf("daemon start --relay-cert-pin parse failed: %v", err)
	}
	ov := network.overrides(fs)
	if ov.RelayCertPin != pin {
		t.Fatalf("daemon override pin = %q, want %q", ov.RelayCertPin, pin)
	}

	clearFS := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
	clearNetwork := registerNetworkFlags(clearFS)
	if err := clearFS.Parse([]string{"--relay-cert-pin="}); err != nil {
		t.Fatalf("explicit empty --relay-cert-pin= failed: %v", err)
	}
	clearOv := clearNetwork.overrides(clearFS)
	if !clearOv.ClearRelayCertPin || clearOv.Empty() {
		t.Fatalf("explicit --relay-cert-pin= did not request pin clear: %+v", clearOv)
	}

	publishOpts := publish.Options{
		RelayEndpoint: "relay.example:7443", RelayKeyFile: "/k", RelayCertPin: pin,
	}
	if stripped := publishSeedOptions(publishOpts, true); stripped.RelayCertPin != "" || stripped.RelayEndpoint != "" {
		t.Fatalf("publish handoff did not strip pin with relay pair: %+v", stripped)
	}
	if kept := publishSeedOptions(publishOpts, false); kept.RelayCertPin != pin {
		t.Fatalf("foreground keep lost pin: %+v", kept)
	}
}
