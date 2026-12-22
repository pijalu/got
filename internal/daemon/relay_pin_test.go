// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"strings"
	"testing"
)

func TestRelayCertPinPolicyValidation(t *testing.T) {
	pinA := strings.Repeat("01", 32)
	pinB := strings.Repeat("ab", 32)
	base := func(pin string) NetworkPolicy {
		return NetworkPolicy{
			Profile: ProfileInternet, Listen: ":0", DHT: DHTOn,
			RelayEndpoint: "relay.example:7443", RelayCertPin: pin,
		}
	}
	for _, valid := range []string{"", pinA, "sha256:" + strings.ToUpper(pinA), pinA + "," + pinB} {
		if err := base(valid).Validate(); err != nil {
			t.Errorf("valid pin %q refused: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"not-hex", pinA[:63], pinA + "0", strings.Repeat("z", 64),
		"sha256:", pinA + ",", "," + pinA, pinA + ",bad",
	} {
		if err := base(invalid).Validate(); err == nil {
			t.Errorf("malformed pin %q accepted by policy Validate", invalid)
		}
	}
	withoutEndpoint := base(pinA)
	withoutEndpoint.RelayEndpoint = ""
	if err := withoutEndpoint.Validate(); err == nil {
		t.Fatal("cert pin without relay endpoint accepted")
	}
	conflictingAdvertise := base(pinA)
	conflictingAdvertise.Advertise = "203.0.113.10"
	if err := conflictingAdvertise.Validate(); err == nil {
		t.Fatal("cert pin relay policy with advertise accepted")
	}
}

func TestRelayCertPinPolicyOverridesPersistenceAndMatches(t *testing.T) {
	pinA := strings.Repeat("11", 32)
	pinB := strings.Repeat("22", 32)
	root := t.TempDir()
	resolved, err := ResolveNetworkPolicy(root, PolicyOverrides{
		RelayEndpoint: "relay.example:7443", RelayKeyFile: "/tmp/relay.key", RelayCertPin: pinA,
	})
	if err != nil {
		t.Fatalf("ResolveNetworkPolicy with pin: %v", err)
	}
	if resolved.RelayCertPin != pinA {
		t.Fatalf("resolved pin = %q, want %q", resolved.RelayCertPin, pinA)
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &resolved}); err != nil {
		t.Fatal(err)
	}
	checkPinReloadAndOverride(t, root, pinA, pinB)
	checkPinPolicyMatches(t, root, pinA, pinB)
	checkPinClearSemantics(t, root, pinA)
	checkPinChildArgs(t, pinA)
}

func checkPinReloadAndOverride(t *testing.T, root, pinA, pinB string) {
	t.Helper()
	reloaded, err := ResolveNetworkPolicy(root, PolicyOverrides{})
	if err != nil || reloaded.RelayCertPin != pinA {
		t.Fatalf("saved pin not reloaded: pin=%q err=%v", reloaded.RelayCertPin, err)
	}
	updated, err := ResolveNetworkPolicy(root, PolicyOverrides{RelayCertPin: pinB})
	if err != nil || updated.RelayCertPin != pinB || updated.RelayEndpoint != "relay.example:7443" {
		t.Fatalf("pin-only override failed: policy=%+v err=%v", updated, err)
	}
}

func checkPinPolicyMatches(t *testing.T, root, pinA, pinB string) {
	t.Helper()
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayCertPin: pinB}); err == nil {
		t.Fatal("mismatched relay cert pin did not fail CheckNetworkPolicyMatches")
	} else if !strings.Contains(err.Error(), "pin") {
		t.Fatalf("pin conflict error does not name pin: %v", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayCertPin: pinA}); err != nil {
		t.Fatalf("matching relay cert pin refused: %v", err)
	}
}

func checkPinClearSemantics(t *testing.T, root, pinA string) {
	t.Helper()
	clearedPin, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearRelayCertPin: true})
	if err != nil || clearedPin.RelayCertPin != "" || clearedPin.RelayEndpoint != "relay.example:7443" || clearedPin.RelayKeyFile != "/tmp/relay.key" {
		t.Fatalf("ClearRelayCertPin did not clear only pin: policy=%+v err=%v", clearedPin, err)
	}
	if _, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearRelayCertPin: true, RelayCertPin: pinA}); err == nil {
		t.Fatal("accepted ClearRelayCertPin together with a new pin")
	}
	clearedAll, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearRelay: true})
	if err != nil || clearedAll.RelayEndpoint != "" || clearedAll.RelayKeyFile != "" || clearedAll.RelayCertPin != "" {
		t.Fatalf("ClearRelay left relay fields: %+v err=%v", clearedAll, err)
	}
	if _, err := ResolveNetworkPolicy(root, PolicyOverrides{ClearRelay: true, RelayCertPin: pinA}); err == nil {
		t.Fatal("accepted ClearRelay together with cert pin")
	}
}

func checkPinChildArgs(t *testing.T, pinA string) {
	t.Helper()
	args := strings.Join((PolicyOverrides{RelayEndpoint: "relay.example:7443", RelayCertPin: pinA}).ChildArgs(), " ")
	if !strings.Contains(args, "--relay-cert-pin="+pinA) {
		t.Fatalf("ChildArgs missing pin: %s", args)
	}
	clearArgs := strings.Join((PolicyOverrides{ClearRelayCertPin: true}).ChildArgs(), " ")
	if !strings.Contains(clearArgs, "--relay-cert-pin=") {
		t.Fatalf("ChildArgs missing explicit pin clear: %s", clearArgs)
	}
}
func TestRelayCertPinOverridesFromEnvironment(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	t.Setenv(EnvRelayCertPin, pin)
	if ov := OverridesFromEnv(); ov.RelayCertPin != pin {
		t.Fatalf("OverridesFromEnv pin = %q, want %q", ov.RelayCertPin, pin)
	}
	t.Setenv(EnvRelayCertPin, "")
	if ov := OverridesFromEnv(); !ov.ClearRelayCertPin {
		t.Fatal("explicitly empty GOT_RELAY_CERT_PIN did not request pin clear")
	}
}
