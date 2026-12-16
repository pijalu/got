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

func TestRelayNetworkPolicyResolutionPersistenceAndForwarding(t *testing.T) {
	root := t.TempDir()
	keyPath := filepath.Join(root, "publisher-relay.key")
	ov := PolicyOverrides{RelayEndpoint: "relay.example:7443", RelayKeyFile: keyPath}
	policy, err := ResolveNetworkPolicy(root, ov)
	if err != nil {
		t.Fatal(err)
	}
	if policy.RelayEndpoint != ov.RelayEndpoint || policy.RelayKeyFile != keyPath {
		t.Fatalf("resolved relay policy = %+v", policy)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &policy}); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Network, &policy) {
		t.Fatalf("saved relay policy = %+v, want %+v", loaded.Network, policy)
	}
	data, err := os.ReadFile(NewLayout(root).Config)
	if err != nil {
		t.Fatal(err)
	}
	requirePersistedRelayPath(t, data, keyPath)
	requireRelayChildArgs(t, ov, keyPath)
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayEndpoint: "other.example:7443"}); err == nil {
		t.Fatal("running daemon accepted a different relay endpoint")
	}
}

func requirePersistedRelayPath(t *testing.T, data []byte, keyPath string) {
	t.Helper()
	var persisted Config
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("decode persisted relay policy: %v", err)
	}
	if strings.Contains(string(data), "key material") || persisted.Network == nil || persisted.Network.RelayKeyFile != keyPath {
		t.Fatalf("persisted config does not contain exactly the non-secret path: %s", data)
	}
}

func requireRelayChildArgs(t *testing.T, ov PolicyOverrides, keyPath string) {
	t.Helper()
	joined := strings.Join(ov.ChildArgs(), " ")
	for _, want := range []string{"--relay=relay.example:7443", "--relay-key-file=" + keyPath} {
		if !strings.Contains(joined, want) {
			t.Fatalf("child args %q missing %q", joined, want)
		}
	}
}

func TestRelayNetworkPolicyExplicitEmptyDisablesSavedPair(t *testing.T) {
	root := t.TempDir()
	enabled, err := ResolveNetworkPolicy(root, PolicyOverrides{
		RelayEndpoint: "relay.example:7443",
		RelayKeyFile:  "/private/relay.key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &enabled}); err != nil {
		t.Fatal(err)
	}

	disable := PolicyOverrides{ClearRelay: true}
	if disable.Empty() {
		t.Fatal("explicit relay disable is treated as no override")
	}
	if err := CheckNetworkPolicyMatches(root, disable); err == nil {
		t.Fatal("running relay daemon silently accepted a direct-only handoff")
	}
	disabled, err := ResolveNetworkPolicy(root, disable)
	if err != nil {
		t.Fatal(err)
	}
	if disabled.RelayEndpoint != "" || disabled.RelayKeyFile != "" {
		t.Fatalf("explicit empty relay left saved configuration: %+v", disabled)
	}
	if _, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearRelay: true, RelayKeyFile: "/other.key"}); err == nil {
		t.Fatal("accepted ambiguous relay disable plus key path")
	}
}

func TestRelayNetworkPolicyRefusesIncompleteOrConflictingConfiguration(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "relay.key")
	cases := []NetworkPolicy{
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayEndpoint: "0.0.0.0:7443", RelayKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayEndpoint: "relay.example:0", RelayKeyFile: keyPath},
		{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayEndpoint: "relay.example:7443", RelayKeyFile: keyPath, Advertise: "203.0.113.1"},
	}
	for _, policy := range cases {
		if err := policy.Validate(); err == nil {
			t.Fatalf("accepted invalid relay policy %+v", policy)
		}
	}
	// An endpoint with no key file is a public relay, which is the default
	// posture rather than an incomplete configuration.
	if err := (NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayEndpoint: "relay.example:7443"}).Validate(); err != nil {
		t.Fatalf("public relay endpoint was refused: %v", err)
	}
}

func TestRelayOverridesFromEnvironment(t *testing.T) {
	t.Setenv(EnvRelay, "relay.example:7443")
	t.Setenv(EnvRelayKeyFile, "/private/relay.key")
	ov := OverridesFromEnv()
	if ov.RelayEndpoint != "relay.example:7443" || ov.RelayKeyFile != "/private/relay.key" {
		t.Fatalf("relay environment overrides = %+v", ov)
	}

	t.Setenv(EnvRelay, "")
	t.Setenv(EnvRelayKeyFile, "")
	if ov := OverridesFromEnv(); !ov.ClearRelay {
		t.Fatal("explicitly empty GOT_RELAY did not request direct mode")
	}
}
