// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"strings"
	"testing"
)

func TestAddrScopeDoesNotCallCarrierGradeNATPublic(t *testing.T) {
	cases := map[string]string{
		"100.64.0.1:6881":            "private",
		"100.127.255.254:6881":       "private",
		"100.128.0.1:6881":           "public",
		"192.168.0.137:6881":         "private",
		"8.8.8.8:6881":               "public",
		"[fc00::1]:6881":             "private",
		"[2a02:1811:2c0b:d200::1]:1": "public",
		"seed.example.com:6881":      "public",
	}
	for addr, want := range cases {
		if got := addrScope(addr); got != want {
			t.Errorf("addrScope(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestDaemonStatusExplainsPrivateOnlyAdvertisement(t *testing.T) {
	out := captureDaemonStatusText(t, daemonStatusJSON{
		Running:    true,
		SwarmAddrs: []string{"192.168.0.137:6881"},
		SwarmBinds: []string{"[::]:6881"},
	})
	for _, want := range []string{"private-only", "forward", "--advertise", "GOT_ADVERTISE"} {
		if !strings.Contains(out, want) {
			t.Errorf("private-only status lacks %q:\n%s", want, out)
		}
	}
}

func TestDaemonStatusDoesNotInventForwardingWarningForLoopback(t *testing.T) {
	out := captureDaemonStatusText(t, daemonStatusJSON{
		Running:    true,
		SwarmAddrs: []string{"127.0.0.1:6881"},
		SwarmBinds: []string{"127.0.0.1:6881"},
	})
	if strings.Contains(out, "forward") || strings.Contains(out, "private-only") {
		t.Fatalf("loopback status received an Internet-forwarding warning:\n%s", out)
	}
	bindOnly := captureDaemonStatusText(t, daemonStatusJSON{
		Running: true, SwarmBinds: []string{"127.0.0.1:6881"},
	})
	if strings.Contains(bindOnly, "forward") || strings.Contains(bindOnly, "private-only") {
		t.Fatalf("loopback-only bind received an Internet-forwarding warning:\n%s", bindOnly)
	}
}

func TestSwarmDiagnosticsAreStructuredForLocalAndRemoteJSON(t *testing.T) {
	private := withSwarmDiagnostics(daemonStatusJSON{
		Running: true, SwarmAddrs: []string{"100.64.0.1:6881"}, SwarmBinds: []string{"[::]:6881"},
	})
	if private.SwarmReachability != "private-only" || private.SwarmDiagnostic == "" {
		t.Fatalf("CGNAT JSON diagnostics = %+v", private)
	}
	public := withSwarmDiagnostics(daemonStatusJSON{
		Running: true, SwarmAddrs: []string{"[2a02:1811:2c0b:d200::1]:6881"},
	})
	if public.SwarmReachability != "public" || public.SwarmDiagnostic != "" {
		t.Fatalf("public JSON diagnostics = %+v", public)
	}
}

func captureDaemonStatusText(t *testing.T, st daemonStatusJSON) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "status-text")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = file
	printDaemonStatusText("test-state", st)
	os.Stdout = original
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
