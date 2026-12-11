// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

func TestDaemonStartExplicitEmptyProxyRequestsDirectMode(t *testing.T) {
	flags := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
	network := registerNetworkFlags(flags)
	if err := flags.Parse([]string{"--proxy="}); err != nil {
		t.Fatal(err)
	}
	ov := network.overrides(flags)
	if !ov.ClearProxy {
		t.Fatal("daemon start --proxy= did not preserve the explicit direct-mode override")
	}
	if args := strings.Join(ov.ChildArgs(), " "); args != "--proxy=" {
		t.Fatalf("detached direct-mode arguments = %q, want --proxy=", args)
	}
	t.Setenv("GOT_PROXY", "env.example:7443")
	t.Setenv("GOT_PROXY_KEY_FILE", "/env/proxy.key")
	merged := mergeOverrides(daemon.OverridesFromEnv(), ov)
	if !merged.ClearProxy || merged.ProxyEndpoint != "" || merged.ProxyKeyFile != "" {
		t.Fatalf("explicit direct mode inherited environment proxy: %+v", merged)
	}
}

func TestProxyHelpIsPublisherOnly(t *testing.T) {
	for _, command := range []string{"publish", "serve", "seed", "daemon"} {
		text := strings.Join(helpTopics[command].flags, "\n")
		if !strings.Contains(text, "--proxy HOST:PORT") || !strings.Contains(text, "--proxy-key-file PATH") {
			t.Fatalf("%s help omits proxy configuration:\n%s", command, text)
		}
	}
	for _, command := range []string{"clone", "pull", "resolve"} {
		if text := strings.Join(helpTopics[command].flags, "\n"); strings.Contains(text, "--proxy") {
			t.Fatalf("consumer %s help advertises publisher proxy credentials", command)
		}
	}
}

func TestProxyFlagsArePublisherOnlyAndOverrideEnvironment(t *testing.T) {
	t.Setenv("GOT_PROXY", "env.example:7443")
	t.Setenv("GOT_PROXY_KEY_FILE", "/env/proxy.key")
	var publisher dhtFlags
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	publisher.register(flags, true)
	if err := flags.Parse([]string{"--proxy", "flag.example:7443", "--proxy-key-file", "/flag/proxy.key"}); err != nil {
		t.Fatal(err)
	}
	endpoint, keyFile := proxyFromDHTFlags(&publisher)
	if endpoint != "flag.example:7443" || keyFile != "/flag/proxy.key" {
		t.Fatalf("publisher proxy flags = %q, %q", endpoint, keyFile)
	}
	ov := mergeOverrides(daemon.OverridesFromEnv(), networkOverridesFromDHTFlags(&publisher))
	if ov.ProxyEndpoint != "flag.example:7443" || ov.ProxyKeyFile != "/flag/proxy.key" {
		t.Fatalf("handoff proxy policy = %+v", ov)
	}

	var consumer dhtFlags
	consumerFlags := flag.NewFlagSet("clone", flag.ContinueOnError)
	consumer.register(consumerFlags, false)
	if err := consumerFlags.Parse([]string{"--proxy", "proxy.example:7443"}); err == nil {
		t.Fatal("consumer command accepted publisher proxy credentials")
	}
}
