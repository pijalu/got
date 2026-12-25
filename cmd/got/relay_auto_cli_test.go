// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/publish"
)

func TestForegroundRelayAutoRefusalsBeforeStaging(t *testing.T) {
	sentinel := errors.New("stub publish called")
	cases := []struct {
		name    string
		envAuto string
		envDHT  string
		args    []string
		want    string
	}{
		{"flag offline", "", "", []string{"--relay-auto", "--offline"}, "relay-auto requires the DHT (incompatible with --offline)"},
		{"flag and GOT_DHT off", "", "off", []string{"--relay-auto"}, "relay-auto requires the DHT (incompatible with --offline)"},
		{"env auto with --offline", "1", "on", []string{"--offline"}, "relay-auto requires the DHT (incompatible with --offline)"},
		{"flag no-announce", "", "", []string{"--relay-auto", "--no-announce"}, "relay-auto cannot be combined with --no-announce"},
		{"flag announce=false", "", "", []string{"--relay-auto", "--announce=false"}, "relay-auto cannot be combined with --no-announce"},
		{"env auto with --no-announce", "true", "on", []string{"--no-announce"}, "relay-auto cannot be combined with --no-announce"},
		{"offline before no-announce", "", "", []string{"--relay-auto", "--offline", "--no-announce"}, "relay-auto requires the DHT (incompatible with --offline)"},
	}
	for _, command := range []string{"publish", "serve"} {
		for _, tc := range cases {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				t.Setenv(daemon.EnvRelayAuto, tc.envAuto)
				t.Setenv(dhtx.EnvDHT, tc.envDHT)
				called := false
				err := runSeedCommand(tc.args, command, func(context.Context, publish.Options) (*publish.Result, error) {
					called = true
					return nil, sentinel
				})
				if called {
					t.Fatal("publisher started despite invalid --relay-auto combination")
				}
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("runSeedCommand error = %v, want substring %q", err, tc.want)
				}
			})
		}
	}
}

func setupForegroundRelayAutoEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"GOT_DAEMON", "GOT_NO_DAEMON", "GOT_DAEMON_ENDPOINT"} {
		unsetFlagEnv(t, key)
	}
	t.Setenv("GOT_NO_TRACKER", "")
	t.Setenv(dhtx.EnvDHT, "on")
}

func TestForegroundRelayAutoOptionsPassThrough(t *testing.T) {
	setupForegroundRelayAutoEnv(t)
	t.Setenv(dhtx.EnvBootstrap, "127.0.0.1:16901")
	t.Setenv(daemon.EnvRelayAuto, "0")
	sentinel := errors.New("stop after options resolved")

	// Explicit --no-daemon keeps publisher in foreground: RelayAuto stays on.
	t.Setenv(daemon.EnvRelayAuto, "yes")
	var gotOpts publish.Options
	called := false
	err := runSeedCommand(
		[]string{"--no-daemon", "--no-tracker", "--bootstrap", "127.0.0.1:16902"}, "publish",
		func(_ context.Context, opts publish.Options) (*publish.Result, error) {
			called = true
			gotOpts = opts
			return nil, sentinel
		})
	if !called || !errors.Is(err, sentinel) {
		t.Fatalf("valid foreground relay-auto did not reach publisher: called=%v err=%v", called, err)
	}
	if !gotOpts.RelayAuto || !reflect.DeepEqual(gotOpts.RelayBootstrap, []string{"127.0.0.1:16902"}) {
		t.Fatalf("publish.Options relay auto = %v bootstrap %v", gotOpts.RelayAuto, gotOpts.RelayBootstrap)
	}

	// GOT_RELAY_AUTO env enables serve without flag, sharing GOT_DHT_BOOTSTRAP.
	t.Setenv(daemon.EnvRelayAuto, "on")
	called = false
	err = runSeedCommand([]string{"--no-daemon", "--no-tracker"}, "serve",
		func(_ context.Context, opts publish.Options) (*publish.Result, error) {
			called = true
			gotOpts = opts
			return nil, sentinel
		})
	if !called || !errors.Is(err, sentinel) {
		t.Fatalf("GOT_RELAY_AUTO serve did not reach publisher: called=%v err=%v", called, err)
	}
	if !gotOpts.RelayAuto || !reflect.DeepEqual(gotOpts.RelayBootstrap, []string{"127.0.0.1:16901"}) {
		t.Fatalf("serve Options relay auto = %v bootstrap %v", gotOpts.RelayAuto, gotOpts.RelayBootstrap)
	}

}

func TestPublishHandoffStripsForegroundRelayAuto(t *testing.T) {
	setupForegroundRelayAutoEnv(t)
	// Local daemon handoff for `got publish` strips foreground RelayAuto so only
	// the daemon's session runs auto-relay.
	t.Setenv(daemon.EnvRelayAuto, "1")
	sentinel := errors.New("stop after options resolved")
	var gotOpts publish.Options
	called := false
	err := runSeedCommand([]string{"--no-tracker"}, "publish",
		func(_ context.Context, opts publish.Options) (*publish.Result, error) {
			called = true
			gotOpts = opts
			return nil, sentinel
		})
	if !called || !errors.Is(err, sentinel) {
		t.Fatalf("local-handoff publish did not reach stub: called=%v err=%v", called, err)
	}
	if gotOpts.RelayAuto {
		t.Fatalf("local daemon handoff left foreground RelayAuto enabled: %+v", gotOpts)
	}
}

func TestSeedCommandRelayAutoRefusalsAndRegistrationOverrides(t *testing.T) {
	t.Setenv(dhtx.EnvDHT, "on")
	cases := []struct {
		name    string
		envAuto string
		envDHT  string
		args    []string
		want    string
	}{
		{"offline flag", "", "on", []string{"--relay-auto", "--offline"}, "relay-auto requires the DHT (incompatible with --offline)"},
		{"GOT_DHT off env", "1", "off", nil, "relay-auto requires the DHT (incompatible with --offline)"},
		{"no-announce flag", "", "on", []string{"--relay-auto", "--no-announce"}, "relay-auto cannot be combined with --no-announce"},
		{"announce false", "", "on", []string{"--relay-auto", "--announce=false"}, "relay-auto cannot be combined with --no-announce"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(daemon.EnvRelayAuto, tc.envAuto)
			t.Setenv(dhtx.EnvDHT, tc.envDHT)
			args := append([]string{}, tc.args...)
			_, err := parseSeedArgs(args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseSeedArgs error = %v, want %q", err, tc.want)
			}
			err = runSeedCache(append(append([]string{}, args...), "--no-daemon"))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("runSeedCache error = %v, want %q", err, tc.want)
			}
		})
	}

	// Valid `got seed --relay-auto` resolves foreground RelayAuto and handoff ov.
	t.Setenv(daemon.EnvRelayAuto, "0")
	in, err := parseSeedArgs([]string{"--relay-auto", "--bootstrap", "127.0.0.1:16903", "--no-daemon"})
	if err != nil {
		t.Fatal(err)
	}
	if !relayAutoFromDHTFlags(&in.flags) {
		t.Fatal("parsed seed --relay-auto did not resolve true")
	}
	if got := relayBootstrapFromDHTFlags(&in.flags); len(got) != 1 || got[0] != "127.0.0.1:16903" {
		t.Fatalf("seed RelayBootstrap = %v", got)
	}
	network := mergeOverrides(daemon.OverridesFromEnv(), networkOverridesFromDHTFlags(&in.flags))
	if network.RelayAuto == nil || !*network.RelayAuto {
		t.Fatalf("seed handoff overrides missing RelayAuto=true: %+v", network)
	}
}
