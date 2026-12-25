// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/dhtx"
)

func unsetRelayAutoEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func requireErrSubstrings(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %v, got nil", wants)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %v missing substring %q", err, want)
		}
	}
}

func requireBadPolicyErr(t *testing.T, err error, wants ...string) {
	t.Helper()
	if !errors.Is(err, ErrBadNetworkPolicy) {
		t.Fatalf("error %v is not ErrBadNetworkPolicy", err)
	}
	requireErrSubstrings(t, err, wants...)
}

func requireResolvedRelayAuto(t *testing.T, root string, ov PolicyOverrides, want bool) NetworkPolicy {
	t.Helper()
	p, err := ResolveNetworkPolicy(root, ov)
	if err != nil || p.RelayAuto != want {
		t.Fatalf("ResolveNetworkPolicy(%+v) = RelayAuto %v, err %v; want RelayAuto %v", ov, p.RelayAuto, err, want)
	}
	return p
}

func saveRelayAutoNetwork(t *testing.T, root string, p NetworkPolicy) {
	t.Helper()
	if err := SaveConfig(root, &Config{Format: FormatVersion, Network: &p}); err != nil {
		t.Fatal(err)
	}
}

func readSavedDaemonJSON(t *testing.T, root string) (string, Config) {
	t.Helper()
	raw, err := os.ReadFile(NewLayout(root).Config)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("decode daemon.json: %v", err)
	}
	return string(raw), cfg
}

func TestRelayAutoValidateRefusalsAndOrder(t *testing.T) {
	base := InternetPolicy()
	base.RelayAuto = true
	if err := base.Validate(); err != nil {
		t.Fatalf("valid relay-auto internet policy refused: %v", err)
	}
	const relayConflict = "relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin"
	const advConflict = "relay-auto cannot be combined with --advertise"
	const loopConflict = "relay-auto cannot be used with the loopback profile"
	const dhtConflict = "relay-auto requires the DHT (incompatible with --offline)"
	cases := []struct {
		name string
		mut  func(*NetworkPolicy)
		want string
	}{
		{"relay endpoint", func(p *NetworkPolicy) { p.RelayEndpoint = "relay.example:7443" }, relayConflict},
		{"relay key file", func(p *NetworkPolicy) { p.RelayKeyFile = "/tmp/relay.key" }, relayConflict},
		{"relay cert pin", func(p *NetworkPolicy) { p.RelayCertPin = strings.Repeat("a", 64) }, relayConflict},
		{"advertise", func(p *NetworkPolicy) { p.Advertise = "203.0.113.5" }, advConflict},
		{"loopback profile beats offline", func(p *NetworkPolicy) { *p = LoopbackPolicy(); p.RelayAuto = true }, loopConflict},
		{"offline dht off beats no-announce", func(p *NetworkPolicy) { p.DHT = DHTOff; p.NoAnnounce = true }, dhtConflict},
		{"no-announce", func(p *NetworkPolicy) { p.NoAnnounce = true }, "relay-auto cannot be combined with --no-announce"},
		{"relay beats advertise and offline", func(p *NetworkPolicy) {
			p.RelayKeyFile = "/k"
			p.Advertise = "203.0.113.5"
			p.DHT = DHTOff
		}, relayConflict},
		{"advertise beats loopback", func(p *NetworkPolicy) {
			*p = LoopbackPolicy()
			p.RelayAuto = true
			p.Advertise = "203.0.113.5"
		}, advConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			tc.mut(&p)
			requireBadPolicyErr(t, p.Validate(), tc.want)
		})
	}
}

func TestRelayAutoClearRelaySemantics(t *testing.T) {
	savedAuto := NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayAuto: true}

	cleared, err := applyOverrides(savedAuto, PolicyOverrides{ClearRelay: true})
	if err != nil || cleared.RelayAuto || cleared.RelayEndpoint != "" || cleared.RelayKeyFile != "" || cleared.RelayCertPin != "" {
		t.Fatalf("ClearRelay on saved auto = %+v, %v", cleared, err)
	}

	_, err = applyOverrides(savedAuto, PolicyOverrides{ClearRelay: true, RelayAuto: boolPtr(true)})
	requireBadPolicyErr(t, err,
		"explicit relay disable cannot be combined with",
		"explicit relay disable cannot be combined with --relay-auto")

	off, err := applyOverrides(savedAuto, PolicyOverrides{ClearRelay: true, RelayAuto: boolPtr(false)})
	if err != nil || off.RelayAuto {
		t.Fatalf("ClearRelay + RelayAuto=false = %+v, %v", off, err)
	}

	_, err = applyOverrides(InternetPolicy(), PolicyOverrides{ClearRelay: true, RelayEndpoint: "r:1"})
	requireBadPolicyErr(t, err, "explicit relay disable cannot be combined with")
	_, err = applyOverrides(InternetPolicy(), PolicyOverrides{ClearRelay: true, RelayKeyFile: "/k"})
	requireBadPolicyErr(t, err, "explicit relay disable cannot be combined with")
	_, err = applyOverrides(InternetPolicy(), PolicyOverrides{ClearRelay: true, RelayCertPin: "pin"})
	requireBadPolicyErr(t, err, "explicit relay disable cannot be combined with")
}

func TestRelayAutoApplyOverridesPrecedence(t *testing.T) {
	savedAuto := NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayAuto: true}
	cases := []struct {
		name      string
		base      NetworkPolicy
		ov        PolicyOverrides
		wantAuto  bool
		wantRelay string
		wantErr   string
	}{
		{"omitted keeps saved true", savedAuto, PolicyOverrides{}, true, "", ""},
		{"explicit false disables saved", savedAuto, PolicyOverrides{RelayAuto: boolPtr(false)}, false, "", ""},
		{"explicit true enables default", InternetPolicy(), PolicyOverrides{RelayAuto: boolPtr(true)}, true, "", ""},
		{"named relay switches auto off", savedAuto, PolicyOverrides{RelayEndpoint: "relay.example:7443"}, false, "relay.example:7443", ""},
		{"named relay plus auto true refused by Validate", InternetPolicy(),
			PolicyOverrides{RelayEndpoint: "relay.example:7443", RelayAuto: boolPtr(true)}, false, "",
			"relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := applyOverrides(tc.base, tc.ov)
			if tc.wantErr != "" {
				requireBadPolicyErr(t, err, tc.wantErr)
				return
			}
			if err != nil || got.RelayAuto != tc.wantAuto || got.RelayEndpoint != tc.wantRelay {
				t.Fatalf("applyOverrides = %+v, %v; want RelayAuto=%v RelayEndpoint=%q", got, err, tc.wantAuto, tc.wantRelay)
			}
		})
	}
}

func assertEnvRelayAutoCase(t *testing.T, value string, want bool) {
	t.Helper()
	t.Setenv(EnvRelayAuto, value)
	ov := OverridesFromEnv()
	if ov.RelayAuto == nil || *ov.RelayAuto != want || ov.Empty() {
		t.Fatalf("GOT_RELAY_AUTO=%q OverridesFromEnv = %+v, want non-nil %v and non-empty", value, ov, want)
	}
	requireResolvedRelayAuto(t, t.TempDir(), PolicyOverrides{}, want)
	requireResolvedRelayAuto(t, t.TempDir(), PolicyOverrides{RelayAuto: boolPtr(!want)}, !want)
}

func TestRelayAutoEnvOverridesAndFirstStartPrecedence(t *testing.T) {
	unsetRelayAutoEnv(t, EnvRelayAuto)
	t.Setenv(dhtx.EnvDHT, "on")
	if ov := OverridesFromEnv(); ov.RelayAuto != nil {
		t.Fatalf("unset %s produced override %+v", EnvRelayAuto, ov.RelayAuto)
	}
	for _, value := range []string{"1", "true", "TRUE", "yes", "on", "On"} {
		assertEnvRelayAutoCase(t, value, true)
	}
	for _, value := range []string{"0", "false", "off", "no", ""} {
		assertEnvRelayAutoCase(t, value, false)
	}
}

func TestRelayAutoPersistenceAndReload(t *testing.T) {
	t.Setenv(dhtx.EnvDHT, "on")
	root := t.TempDir()
	enabled := requireResolvedRelayAuto(t, root, PolicyOverrides{RelayAuto: boolPtr(true)}, true)
	saveRelayAutoNetwork(t, root, enabled)

	raw, persisted := readSavedDaemonJSON(t, root)
	if persisted.Network == nil || !persisted.Network.RelayAuto || !strings.Contains(raw, `"relayAuto": true`) {
		t.Fatalf("daemon.json missing relayAuto:true: %s", raw)
	}

	// Omitted override reloads saved true even when env now says false.
	t.Setenv(EnvRelayAuto, "false")
	requireResolvedRelayAuto(t, root, PolicyOverrides{}, true)

	// Explicit false persists via omitempty and reloads false with env unset.
	disabled := requireResolvedRelayAuto(t, root, PolicyOverrides{RelayAuto: boolPtr(false)}, false)
	saveRelayAutoNetwork(t, root, disabled)
	raw, _ = readSavedDaemonJSON(t, root)
	if strings.Contains(raw, `"relayAuto"`) {
		t.Fatalf("relayAuto false not omitted by omitempty: %s", raw)
	}
	unsetRelayAutoEnv(t, EnvRelayAuto)
	requireResolvedRelayAuto(t, root, PolicyOverrides{}, false)
}

func TestRelayAutoChildArgsAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		val  bool
		want string
	}{{true, "--relay-auto=true"}, {false, "--relay-auto=false"}} {
		ov := PolicyOverrides{RelayAuto: boolPtr(tc.val)}
		if ov.Empty() {
			t.Fatalf("ov with RelayAuto=%v reported Empty()=true", tc.val)
		}
		args := ov.ChildArgs()
		if len(args) != 1 || args[0] != tc.want {
			t.Fatalf("ChildArgs = %v, want [%s]", args, tc.want)
		}
		fs := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
		parsed := fs.Bool("relay-auto", false, "")
		if err := fs.Parse(args); err != nil || *parsed != tc.val {
			t.Fatalf("child arg parse %v -> %v, %v", args, *parsed, err)
		}
		saved := InternetPolicy()
		saved.RelayAuto = !tc.val
		got, err := applyOverrides(saved, PolicyOverrides{RelayAuto: boolPtr(*parsed)})
		if err != nil || got.RelayAuto != tc.val {
			t.Fatalf("child resolved RelayAuto = %v, %v; want %v", got.RelayAuto, err, tc.val)
		}
	}

	if clearArgs := strings.Join(PolicyOverrides{ClearRelay: true}.ChildArgs(), " "); clearArgs != "--relay=" {
		t.Fatalf("ClearRelay ChildArgs = %q", clearArgs)
	}
	saved := NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn, RelayAuto: true}
	childClear, err := applyOverrides(saved, PolicyOverrides{ClearRelay: true})
	if err != nil || childClear.RelayAuto {
		t.Fatalf("child ClearRelay kept auto: %+v, %v", childClear, err)
	}
}

func TestRelayAutoCheckNetworkPolicyMatches(t *testing.T) {
	root := t.TempDir()
	saved := InternetPolicy()
	saved.RelayAuto = true
	saveRelayAutoNetwork(t, root, saved)

	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{}); err != nil {
		t.Fatalf("empty override rejected against saved auto: %v", err)
	}
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayAuto: boolPtr(true)}); err != nil {
		t.Fatalf("matching RelayAuto=true rejected: %v", err)
	}

	cases := []struct {
		ov   PolicyOverrides
		want string
	}{
		{PolicyOverrides{RelayAuto: boolPtr(false)}, "relay auto is on but this request disables it"},
		{PolicyOverrides{RelayEndpoint: "relay.example:7443"}, "relay auto is on but this request names a relay endpoint"},
		{PolicyOverrides{ClearRelay: true}, "relay is configured but this request names --relay="},
	}
	for _, tc := range cases {
		err := CheckNetworkPolicyMatches(root, tc.ov)
		requireErrSubstrings(t, err, tc.want, "relay auto")
	}

	// Saved direct-only policy refuses explicit enable, accepts matching false.
	saved.RelayAuto = false
	saveRelayAutoNetwork(t, root, saved)
	requireErrSubstrings(t, CheckNetworkPolicyMatches(root, PolicyOverrides{RelayAuto: boolPtr(true)}),
		"relay auto is off but this request enables it")
	if err := CheckNetworkPolicyMatches(root, PolicyOverrides{RelayAuto: boolPtr(false)}); err != nil {
		t.Fatalf("matching false rejected: %v", err)
	}
}

func TestRelayAutoConflictHelperAndDescribe(t *testing.T) {
	direct := NetworkPolicy{Profile: ProfileInternet, Listen: ":0", DHT: DHTOn}
	if c := relayAutoConflict(PolicyOverrides{RelayAuto: boolPtr(false)}, direct); c != "" {
		t.Fatalf("matching false conflict = %q", c)
	}
	if c := relayAutoConflict(PolicyOverrides{RelayEndpoint: "r:1"}, direct); c != "" {
		t.Fatalf("named relay with saved auto off conflict = %q", c)
	}
	if d := direct.Describe(); strings.Contains(d, "relay auto") {
		t.Fatalf("Describe on direct policy mentions relay auto: %q", d)
	}
	auto := direct
	auto.RelayAuto = true
	if d := auto.Describe(); !strings.Contains(d, "relay auto") {
		t.Fatalf("Describe on auto policy omits relay auto: %q", d)
	}
}
