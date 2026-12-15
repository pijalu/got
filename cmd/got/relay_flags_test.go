// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

func TestDaemonStartExplicitEmptyRelayRequestsDirectMode(t *testing.T) {
	flags := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
	network := registerNetworkFlags(flags)
	if err := flags.Parse([]string{"--relay="}); err != nil {
		t.Fatal(err)
	}
	ov := network.overrides(flags)
	if !ov.ClearRelay {
		t.Fatal("daemon start --relay= did not preserve the explicit direct-mode override")
	}
	if args := strings.Join(ov.ChildArgs(), " "); args != "--relay=" {
		t.Fatalf("detached direct-mode arguments = %q, want --relay=", args)
	}
	t.Setenv("GOT_RELAY", "env.example:7443")
	t.Setenv("GOT_RELAY_KEY_FILE", "/env/relay.key")
	merged := mergeOverrides(daemon.OverridesFromEnv(), ov)
	if !merged.ClearRelay || merged.RelayEndpoint != "" || merged.RelayKeyFile != "" {
		t.Fatalf("explicit direct mode inherited environment relay: %+v", merged)
	}
}

func TestRelayHelpIsPublisherOnly(t *testing.T) {
	for _, command := range []string{"publish", "serve", "seed", "daemon"} {
		text := strings.Join(helpTopics[command].flags, "\n")
		if !strings.Contains(text, "--relay HOST:PORT") || !strings.Contains(text, "--relay-key-file PATH") {
			t.Fatalf("%s help omits relay configuration:\n%s", command, text)
		}
	}
	for _, command := range []string{"clone", "pull", "resolve"} {
		if text := strings.Join(helpTopics[command].flags, "\n"); strings.Contains(text, "--relay") {
			t.Fatalf("consumer %s help advertises publisher relay credentials", command)
		}
	}
}

func TestRelayFlagsArePublisherOnlyAndOverrideEnvironment(t *testing.T) {
	t.Setenv("GOT_RELAY", "env.example:7443")
	t.Setenv("GOT_RELAY_KEY_FILE", "/env/relay.key")
	var publisher dhtFlags
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	publisher.register(flags, true)
	if err := flags.Parse([]string{"--relay", "flag.example:7443", "--relay-key-file", "/flag/relay.key"}); err != nil {
		t.Fatal(err)
	}
	endpoint, keyFile := relayFromDHTFlags(&publisher)
	if endpoint != "flag.example:7443" || keyFile != "/flag/relay.key" {
		t.Fatalf("publisher relay flags = %q, %q", endpoint, keyFile)
	}
	ov := mergeOverrides(daemon.OverridesFromEnv(), networkOverridesFromDHTFlags(&publisher))
	if ov.RelayEndpoint != "flag.example:7443" || ov.RelayKeyFile != "/flag/relay.key" {
		t.Fatalf("handoff relay policy = %+v", ov)
	}

	var consumer dhtFlags
	consumerFlags := flag.NewFlagSet("clone", flag.ContinueOnError)
	consumer.register(consumerFlags, false)
	if err := consumerFlags.Parse([]string{"--relay", "relay.example:7443"}); err == nil {
		t.Fatal("consumer command accepted publisher relay credentials")
	}
}
