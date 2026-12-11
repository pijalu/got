// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProxyNetworkPolicyResolutionPersistenceAndForwarding(t *testing.T) {
	root := t.TempDir()
	keyPath := filepath.Join(root, "publisher-proxy.key")
	ov := PolicyOverrides{ProxyEndpoint: "proxy.example:7443", ProxyKeyFile: keyPath}
	policy, err := ResolveNetworkPolicy(root, ov)
	if err != nil {
		t.Fatal(err)
	}
	if policy.ProxyEndpoint != ov.ProxyEndpoint || policy.ProxyKeyFile != keyPath {
		t.Fatalf("resolved proxy policy = %+v", policy)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &policy}); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Network, &policy) {
		t.Fatalf("saved proxy policy = %+v, want %+v", loaded.Network, policy)
	}
	data, err := os.ReadFile(NewLayout(root).Config)
	if err != nil {
		t.Fatal(err)
	}
	requirePersistedProxyPath(t, data, keyPath)
	requireProxyChildArgs(t, ov, keyPath)
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{ProxyEndpoint: "other.example:7443"}); err == nil {
		t.Fatal("running daemon accepted a different proxy endpoint")
	}
}

func requirePersistedProxyPath(t *testing.T, data []byte, keyPath string) {
	t.Helper()
	var persisted Config
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("decode persisted proxy policy: %v", err)
	}
	if strings.Contains(string(data), "key material") || persisted.Network == nil || persisted.Network.ProxyKeyFile != keyPath {
		t.Fatalf("persisted config does not contain exactly the non-secret path: %s", data)
	}
}

func requireProxyChildArgs(t *testing.T, ov PolicyOverrides, keyPath string) {
	t.Helper()
	joined := strings.Join(ov.ChildArgs(), " ")
	for _, want := range []string{"--proxy=proxy.example:7443", "--proxy-key-file=" + keyPath} {
		if !strings.Contains(joined, want) {
			t.Fatalf("child args %q missing %q", joined, want)
		}
	}
}

func TestProxyNetworkPolicyExplicitEmptyDisablesSavedPair(t *testing.T) {
	root := t.TempDir()
	enabled, err := ResolveNetworkPolicy(root, PolicyOverrides{
		ProxyEndpoint: "proxy.example:7443",
		ProxyKeyFile:  "/private/proxy.key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &enabled}); err != nil {
		t.Fatal(err)
	}

	disable := PolicyOverrides{ClearProxy: true}
	if disable.Empty() {
		t.Fatal("explicit proxy disable is treated as no override")
	}
	if err := CheckNetworkPolicyMatches(root, disable); err == nil {
		t.Fatal("running proxy daemon silently accepted a direct-only handoff")
	}
	disabled, err := ResolveNetworkPolicy(root, disable)
	if err != nil {
		t.Fatal(err)
	}
	if disabled.ProxyEndpoint != "" || disabled.ProxyKeyFile != "" {
		t.Fatalf("explicit empty proxy left saved configuration: %+v", disabled)
	}
	if _, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearProxy: true, ProxyKeyFile: "/other.key"}); err == nil {
		t.Fatal("accepted ambiguous proxy disable plus key path")
	}
}

func TestProxyNetworkPolicyRefusesIncompleteOrConflictingConfiguration(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "proxy.key")
	cases := []NetworkPolicy{
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, ProxyEndpoint: "proxy.example:7443"},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, ProxyKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, ProxyEndpoint: "0.0.0.0:7443", ProxyKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, ProxyEndpoint: "proxy.example:0", ProxyKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, ProxyEndpoint: "proxy.example:7443", ProxyKeyFile: keyPath, Advertise: "203.0.113.1"},
	}
	for _, policy := range cases {
		if err := policy.Validate(); err == nil {
			t.Fatalf("accepted invalid proxy policy %+v", policy)
		}
	}
}

func TestProxyOverridesFromEnvironment(t *testing.T) {
	t.Setenv(EnvProxy, "proxy.example:7443")
	t.Setenv(EnvProxyKeyFile, "/private/proxy.key")
	ov := OverridesFromEnv()
	if ov.ProxyEndpoint != "proxy.example:7443" || ov.ProxyKeyFile != "/private/proxy.key" {
		t.Fatalf("proxy environment overrides = %+v", ov)
	}

	t.Setenv(EnvProxy, "")
	t.Setenv(EnvProxyKeyFile, "")
	if ov := OverridesFromEnv(); !ov.ClearProxy {
		t.Fatal("explicitly empty GOT_PROXY did not request direct mode")
	}
}
