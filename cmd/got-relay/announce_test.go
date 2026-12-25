// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/relaydir"
)

type announceRefusalCase struct {
	name string
	args []string
	want string
}

func announceRefusalTable() []announceRefusalCase {
	return []announceRefusalCase{
		{"port without announce", []string{"-announce-port", "7443"}, "-announce-port requires -announce"},
		{"bootstrap without announce", []string{"-announce-bootstrap", "127.0.0.1:6881"}, "-announce-bootstrap requires -announce"},
		{"bootstrap equals without announce", []string{"-announce-bootstrap=127.0.0.1:6881"}, "-announce-bootstrap requires -announce"},
		{"listen without announce", []string{"-announce-listen", "127.0.0.1:0"}, "-announce-listen requires -announce"},
		{"interval default without announce", []string{"-announce-interval", "20m"}, "-announce-interval requires -announce"},
		{"interval default equals without announce", []string{"-announce-interval=20m"}, "-announce-interval requires -announce"},
		{"interval zero without announce", []string{"-announce-interval=0"}, "-announce-interval requires -announce"},
		{"interval negative without announce", []string{"-announce-interval", "-1s"}, "-announce-interval requires -announce"},
		{
			"subflag refusal order port first",
			[]string{"-announce-port", "1", "-announce-bootstrap", "127.0.0.1:6881", "-announce-listen", ":1", "-announce-interval", "1m"},
			"-announce-port requires -announce",
		},
		{
			"subflag refusal order bootstrap second",
			[]string{"-announce-bootstrap", "127.0.0.1:6881", "-announce-listen", ":1", "-announce-interval", "1m"},
			"-announce-bootstrap requires -announce",
		},
		{
			"subflag refusal order listen third",
			[]string{"-announce-listen", ":1", "-announce-interval", "1m"},
			"-announce-listen requires -announce",
		},
		{
			"keygen with announce",
			[]string{"-announce", "-keygen", "unused-announce-keygen.key"},
			"-announce cannot be combined with -keygen",
		},
		{
			"key-file with announce",
			[]string{"-announce", "-key-file", "unused-announce-key.key", "-listen", "0.0.0.0:0"},
			"-announce cannot be combined with -key-file: directory relays must be public",
		},
		{
			"key-file beats loopback listen",
			[]string{"-announce", "-key-file", "unused-announce-key.key", "-listen", "127.0.0.1:0"},
			"-announce cannot be combined with -key-file: directory relays must be public",
		},
		{"loopback listen 127", []string{"-announce", "-listen", "127.0.0.1:0"}, "-announce cannot announce a loopback-only -listen address"},
		{"loopback listen 127 subnet", []string{"-announce", "-listen", "127.42.0.9:7443"}, "-announce cannot announce a loopback-only -listen address"},
		{"loopback listen ipv6", []string{"-announce", "-listen", "[::1]:7443"}, "-announce cannot announce a loopback-only -listen address"},
		{"loopback listen unsplittable ipv6", []string{"-announce", "-listen", "::1"}, "-announce cannot announce a loopback-only -listen address"},
		{"loopback listen localhost", []string{"-announce", "-listen", "localhost:7443"}, "-announce cannot announce a loopback-only -listen address"},
		{"port negative", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-port", "-1"}, "-announce-port must be between 1 and 65535"},
		{"port above 65535", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-port", "65536"}, "-announce-port must be between 1 and 65535"},
		{"port beats interval", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-port", "70000", "-announce-interval", "0"}, "-announce-port must be between 1 and 65535"},
		{"interval zero", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-interval", "0"}, "-announce-interval must be positive"},
		{"interval negative", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-interval", "-5s"}, "-announce-interval must be positive"},
		{"interval beats bad bootstrap", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-interval", "0", "-announce-bootstrap", "bad"}, "-announce-interval must be positive"},
		{"bootstrap missing port", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "127.0.0.1"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap port zero", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "127.0.0.1:0"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap port high", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "127.0.0.1:99999"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap empty host", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", ":6881"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap non decimal port", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "127.0.0.1:+80"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap second entry bad", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "127.0.0.1:6881, , 127.0.0.1:0"}, "-announce-bootstrap entries must be host:port"},
		{"bootstrap beats bad announce listen", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap", "bad", "-announce-listen", "bad"}, "-announce-bootstrap entries must be host:port"},
		{"announce-listen bad text", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-listen", "bad-listen"}, "-announce-listen must be a valid UDP host:port"},
		{"announce-listen missing port", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-listen", "127.0.0.1"}, "-announce-listen must be a valid UDP host:port"},
		{"announce-listen bad port", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-listen", "127.0.0.1:abc"}, "-announce-listen must be a valid UDP host:port"},
		{"announce-listen high port", []string{"-announce", "-listen", "0.0.0.0:0", "-announce-listen", "127.0.0.1:70000"}, "-announce-listen must be a valid UDP host:port"},
	}
}

func TestAnnounceRefusalsBeforeKeygenListenOrDetach(t *testing.T) {
	for _, tc := range announceRefusalTable() {
		t.Run(tc.name, func(t *testing.T) {
			checkRefusalModes(t, tc.args, tc.want, false)
		})
	}
}

func TestAnnounceRefusalsBeforeDetachedFork(t *testing.T) {
	for _, tc := range announceRefusalTable() {
		t.Run(tc.name, func(t *testing.T) {
			checkRefusalModes(t, tc.args, tc.want, true)
		})
	}
}

func checkRefusalModes(t *testing.T, baseArgs []string, want string, detachedOnly bool) {
	t.Helper()
	modes := [][]string{{"-foreground"}}
	if detachedOnly {
		modes = [][]string{nil}
	}
	for _, extra := range modes {
		work := t.TempDir()
		logPath := filepath.Join(work, "must-not-exist.log")
		keygenPath := filepath.Join(work, "unused-announce-keygen.key")
		args := substituteKeygenPath(baseArgs, keygenPath)
		args = append(args, "-log-file", logPath)
		args = append(args, extra...)
		err := runWithTimeout(args)
		assertRefusalError(t, err, want, keygenPath, logPath, len(extra) == 0)
	}
}

func substituteKeygenPath(args []string, keygenPath string) []string {
	out := append([]string(nil), args...)
	for i, arg := range out {
		if arg == "-keygen" && i+1 < len(out) {
			out[i+1] = keygenPath
		}
	}
	return out
}

func runWithTimeout(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return run(ctx, args, io.Discard)
}

func assertRefusalError(t *testing.T, err error, want, keygenPath, logPath string, detached bool) {
	t.Helper()
	if err == nil {
		t.Fatalf("run(%q) = nil error, want %q refusal", want, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err, want)
	}
	// Spec literal substring "valid UDP host:port" carries uppercase UDP.
	lowerable := strings.ReplaceAll(err.Error(), "UDP", "")
	if strings.ToLower(lowerable) != lowerable || strings.HasSuffix(err.Error(), ".") {
		t.Fatalf("error %q is not all lowercase without trailing period", err)
	}
	if detached && strings.Contains(err.Error(), "startup failed") {
		t.Fatalf("refusal came from forked child instead of synchronous validation: %v", err)
	}
	if _, statErr := os.Stat(keygenPath); !os.IsNotExist(statErr) {
		t.Fatalf("refused -keygen created key file %s", keygenPath)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("refused invocation created detached log %s", logPath)
	}
}

func TestAnnounceKeyFileRefusalUsesRealKeyAndBeforeListen(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "real-publisher.key")
	if err := gotrelay.GenerateKeyFile(keyPath); err != nil {
		t.Fatalf("GenerateKeyFile: %v", err)
	}
	for _, listen := range []string{"127.0.0.1:0", "0.0.0.0:0"} {
		args := []string{"-foreground", "-announce", "-key-file", keyPath, "-listen", listen}
		err := runWithTimeout(args)
		if err == nil || !strings.Contains(err.Error(), "-announce cannot be combined with -key-file: directory relays must be public") {
			t.Fatalf("-key-file refusal for %s = %v", listen, err)
		}
	}
	// Nonexistent key path must give the same refusal (never LoadKeyFile error).
	missing := filepath.Join(t.TempDir(), "missing.key")
	err := runWithTimeout([]string{"-foreground", "-announce", "-key-file", missing, "-listen", "0.0.0.0:0"})
	if err == nil || !strings.Contains(err.Error(), "-announce cannot be combined with -key-file: directory relays must be public") {
		t.Fatalf("missing -key-file refusal = %v, want public-directory refusal", err)
	}
}

func parseAnnouncePlan(t *testing.T, args []string) (announcePlan, error) {
	t.Helper()
	flags := flag.NewFlagSet("got-relay", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	rf := registerRelayFlags(flags)
	af := registerAnnounceFlags(flags)
	if err := flags.Parse(args); err != nil {
		t.Fatalf("parse flags %v: %v", args, err)
	}
	return prepareAnnounce(af, announceInputs{
		listen: *rf.listen, keyFile: *rf.keyFile, keygen: *rf.keygen, visited: visitedFlags(flags),
	})
}

type announcePlanCase struct {
	name         string
	env          string
	args         []string
	wantEnabled  bool
	wantGlobal   bool
	wantBoot     []string
	wantPort     int
	wantListen   string
	wantInterval time.Duration
	wantErrSub   string
}

func announcePlanCases() []announcePlanCase {
	return []announcePlanCase{
		{name: "ambient env ignored without announce", env: "not-even-a-host-port"},
		{name: "explicit zero and empty subflags without announce", args: []string{"-announce-port=0", "-announce-bootstrap=", "-announce-listen="}},
		{
			name: "public routers default when env and flag unset", env: "",
			args:        []string{"-announce", "-listen", "0.0.0.0:0"},
			wantEnabled: true, wantGlobal: true, wantInterval: relaydir.DefaultAnnounceInterval,
		},
		{
			name: "unset flag reads GOT_DHT_BOOTSTRAP without global fallback", env: "127.0.0.1:6881, [::1]:6882\t127.0.0.2:6883\n",
			args:        []string{"-announce", "-listen", "0.0.0.0:0"},
			wantEnabled: true, wantGlobal: false, wantBoot: []string{"127.0.0.1:6881", "[::1]:6882", "127.0.0.2:6883"},
			wantInterval: relaydir.DefaultAnnounceInterval,
		},
		{
			name: "explicit empty flag beats non-empty env", env: "127.0.0.1:6881",
			args:        []string{"-announce", "-listen", "0.0.0.0:0", "-announce-bootstrap="},
			wantEnabled: true, wantGlobal: true, wantInterval: relaydir.DefaultAnnounceInterval,
		},
		{
			name: "explicit non-empty flag beats env", env: "127.0.0.1:6881",
			args:        []string{"-announce", "-listen", "0.0.0.0:0", "-announce-port", "443", "-announce-listen", "127.0.0.1:0", "-announce-interval", "5m", "-announce-bootstrap", "127.0.0.9:16991, 127.0.0.8:16992"},
			wantEnabled: true, wantGlobal: false, wantBoot: []string{"127.0.0.9:16991", "127.0.0.8:16992"},
			wantPort: 443, wantListen: "127.0.0.1:0", wantInterval: 5 * time.Minute,
		},
		{
			name: "bad GOT_DHT_BOOTSTRAP refused when announce on", env: "127.0.0.1:0",
			args:       []string{"-announce", "-listen", "0.0.0.0:0"},
			wantErrSub: "-announce-bootstrap entries must be host:port",
		},
	}
}

func TestPrepareAnnounceEnvAndExplicitFlagRules(t *testing.T) {
	for _, tc := range announcePlanCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOT_DHT_BOOTSTRAP", tc.env)
			plan, err := parseAnnouncePlan(t, tc.args)
			assertPlanResult(t, tc, plan, err)
		})
	}
}

func assertPlanResult(t *testing.T, tc announcePlanCase, plan announcePlan, err error) {
	t.Helper()
	if tc.wantErrSub != "" {
		if err == nil || !strings.Contains(err.Error(), tc.wantErrSub) {
			t.Fatalf("error = %v, want substring %q", err, tc.wantErrSub)
		}
		return
	}
	if err != nil {
		t.Fatalf("prepareAnnounce = %v, want nil", err)
	}
	if plan.enabled != tc.wantEnabled || plan.globalBootstrap != tc.wantGlobal || !slices.Equal(plan.bootstrap, tc.wantBoot) {
		t.Fatalf("plan = %+v, want enabled=%v global=%v boot=%v", plan, tc.wantEnabled, tc.wantGlobal, tc.wantBoot)
	}
	if tc.wantEnabled {
		wantInterval := tc.wantInterval
		if plan.port != tc.wantPort || plan.listen != tc.wantListen || plan.interval != wantInterval {
			t.Fatalf("plan values = %+v, want port=%d listen=%q interval=%s", plan, tc.wantPort, tc.wantListen, wantInterval)
		}
	}
}

func TestPrepareAnnounceListenHostPolicy(t *testing.T) {
	allowed := []string{":0", "0.0.0.0:0", "[::]:0", "0.0.0.0:7443", "203.0.113.10:7443"}
	for _, listen := range allowed {
		if _, err := parseAnnouncePlan(t, []string{"-announce", "-listen", listen}); err != nil {
			t.Errorf("-listen %s refused: %v", listen, err)
		}
	}
	for _, listen := range []string{"LocalHost:7443", "127.1.2.3:0", "[::1]:0"} {
		_, err := parseAnnouncePlan(t, []string{"-announce", "-listen", listen})
		if err == nil || !strings.Contains(err.Error(), "-announce cannot announce a loopback-only -listen address") {
			t.Errorf("-listen %s error = %v, want loopback refusal", listen, err)
		}
	}
}

func TestSplitAnnounceBootstrapSeparators(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{" , \t\n ", nil},
		{"127.0.0.1:1", []string{"127.0.0.1:1"}},
		{"127.0.0.1:1,127.0.0.2:2", []string{"127.0.0.1:1", "127.0.0.2:2"}},
		{" , 127.0.0.1:1 ,,\t127.0.0.2:2\n[::1]:3 ", []string{"127.0.0.1:1", "127.0.0.2:2", "[::1]:3"}},
	}
	for _, tc := range cases {
		if got := splitAnnounceBootstrap(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("splitAnnounceBootstrap(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

func TestDefaultRelaySendsNoDHTTraffic(t *testing.T) {
	root := startAnnounceTestDHT(t, nil)
	t.Setenv("GOT_DHT_BOOTSTRAP", root.loopbackAddr())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	output := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-foreground", "-listen", "127.0.0.1:0"}, output)
	}()
	waitForListenerLine(t, output)
	// Explicit zero subflags are also accepted without -announce on a live server.
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("plain relay returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("plain relay did not stop on ctx cancellation")
	}
	if got := root.queryCount(); got != 0 {
		t.Fatalf("plain got-relay without -announce sent %d DHT queries, want 0", got)
	}
}
