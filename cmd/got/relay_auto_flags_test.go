// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/torrentx"
)

func unsetFlagEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func parseDaemonNetworkOverrides(t *testing.T, args ...string) daemon.PolicyOverrides {
	t.Helper()
	fs := flag.NewFlagSet("daemon-start", flag.ContinueOnError)
	f := registerNetworkFlags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	return f.overrides(fs)
}

func TestDaemonNetworkFlagsRelayAutoExplicitValues(t *testing.T) {
	unset := parseDaemonNetworkOverrides(t)
	if unset.RelayAuto != nil || !unset.Empty() {
		t.Fatalf("unset --relay-auto produced %+v", unset)
	}
	for _, tc := range []struct {
		args     []string
		want     bool
		wantArgs string
	}{
		{[]string{"--relay-auto"}, true, "--relay-auto=true"},
		{[]string{"--relay-auto=true"}, true, "--relay-auto=true"},
		{[]string{"--relay-auto=false"}, false, "--relay-auto=false"},
	} {
		ov := parseDaemonNetworkOverrides(t, tc.args...)
		if ov.RelayAuto == nil || *ov.RelayAuto != tc.want || ov.Empty() {
			t.Fatalf("args %v gave RelayAuto=%v, want %v", tc.args, ov.RelayAuto, tc.want)
		}
		if got := strings.Join(ov.ChildArgs(), " "); got != tc.wantArgs {
			t.Fatalf("args %v ChildArgs = %q, want %q", tc.args, got, tc.wantArgs)
		}
	}
}

func TestDaemonNetworkFlagsRelayAutoWithClearRelay(t *testing.T) {
	ov := parseDaemonNetworkOverrides(t, "--relay=", "--relay-auto=false")
	joined := strings.Join(ov.ChildArgs(), " ")
	if !ov.ClearRelay || !strings.Contains(joined, "--relay=") || !strings.Contains(joined, "--relay-auto=false") {
		t.Fatalf("combined direct + explicit auto false ChildArgs = %q", joined)
	}
	p, err := daemon.ResolveNetworkPolicy(t.TempDir(), ov)
	if err != nil || p.RelayAuto {
		t.Fatalf("--relay= --relay-auto=false resolved RelayAuto=%v err=%v", p.RelayAuto, err)
	}

	conflict := parseDaemonNetworkOverrides(t, "--relay=", "--relay-auto")
	_, err = daemon.ResolveNetworkPolicy(t.TempDir(), conflict)
	if err == nil || !strings.Contains(err.Error(), "explicit relay disable cannot be combined with --relay-auto") {
		t.Fatalf("--relay= with --relay-auto error = %v", err)
	}
}

func TestRelayAutoFlagOnlyOnPublisherCommands(t *testing.T) {
	var pub dhtFlags
	pubFS := flag.NewFlagSet("publish", flag.ContinueOnError)
	pub.register(pubFS, true)
	if err := pubFS.Parse([]string{"--relay-auto"}); err != nil || !pub.relayAuto {
		t.Fatalf("publisher --relay-auto parse: relayAuto=%v err=%v", pub.relayAuto, err)
	}

	var consumer dhtFlags
	consFS := flag.NewFlagSet("clone", flag.ContinueOnError)
	consumer.register(consFS, false)
	if err := consFS.Parse([]string{"--relay-auto"}); err == nil {
		t.Fatal("consumer dhtFlags accepted --relay-auto")
	}

	for _, command := range []string{"clone", "pull", "resolve"} {
		if err := run([]string{command, "--relay-auto"}); err == nil || !strings.Contains(err.Error(), "relay-auto") {
			t.Fatalf("got %s --relay-auto refused incorrectly: %v", command, err)
		}
	}
}

func TestRelayAutoHelpIsPublisherOnly(t *testing.T) {
	for _, command := range []string{"publish", "serve", "seed", "daemon"} {
		text := strings.Join(helpTopics[command].flags, "\n")
		if !strings.Contains(text, "--relay-auto") || !strings.Contains(text, "GOT_RELAY_AUTO") {
			t.Fatalf("%s help omits --relay-auto / GOT_RELAY_AUTO:\n%s", command, text)
		}
	}
	for _, command := range []string{"clone", "pull", "resolve"} {
		text := strings.Join(helpTopics[command].flags, "\n")
		usage := strings.Join(helpTopics[command].usage, "\n")
		if strings.Contains(text, "--relay") || strings.Contains(usage, "--relay") {
			t.Fatalf("consumer %s help mentions relay flags", command)
		}
	}
}

func TestRelayAutoFromDHTFlagsAndBootstrapResolution(t *testing.T) {
	unsetFlagEnv(t, daemon.EnvRelayAuto)
	if relayAutoFromDHTFlags(nil) || relayAutoFromDHTFlags(&dhtFlags{}) {
		t.Fatal("unset GOT_RELAY_AUTO enabled foreground relay auto")
	}
	t.Setenv(daemon.EnvRelayAuto, "YES")
	if !relayAutoFromDHTFlags(nil) || !relayAutoFromDHTFlags(&dhtFlags{}) {
		t.Fatal("GOT_RELAY_AUTO=YES did not enable foreground relay auto")
	}
	t.Setenv(daemon.EnvRelayAuto, "0")
	if relayAutoFromDHTFlags(&dhtFlags{}) {
		t.Fatal("GOT_RELAY_AUTO=0 enabled foreground relay auto")
	}
	if !relayAutoFromDHTFlags(&dhtFlags{relayAuto: true}) {
		t.Fatal("explicit --relay-auto flag lost to GOT_RELAY_AUTO=0")
	}
	t.Setenv(daemon.EnvRelayAuto, "")
	if relayAutoFromDHTFlags(&dhtFlags{}) {
		t.Fatal("empty present GOT_RELAY_AUTO enabled foreground relay auto")
	}

	// RelayBootstrap shares the exact DHT bootstrap resolution.
	t.Setenv(dhtx.EnvBootstrap, "127.0.0.1:9001,127.0.0.1:9002")
	got := relayBootstrapFromDHTFlags(&dhtFlags{})
	if !reflect.DeepEqual(got, []string{"127.0.0.1:9001", "127.0.0.1:9002"}) {
		t.Fatalf("env RelayBootstrap = %v", got)
	}
	got = relayBootstrapFromDHTFlags(&dhtFlags{bootstrap: "127.0.0.1:9003"})
	if !reflect.DeepEqual(got, []string{"127.0.0.1:9003"}) {
		t.Fatalf("flag RelayBootstrap = %v, want flag override", got)
	}
	if got := relayBootstrapFromDHTFlags(nil); !reflect.DeepEqual(got, []string{"127.0.0.1:9001", "127.0.0.1:9002"}) {
		t.Fatalf("nil flags RelayBootstrap = %v", got)
	}
}

func TestRelayAutoHandoffOverridesAndMerge(t *testing.T) {
	t.Setenv(daemon.EnvRelayAuto, "false")
	flagOn := networkOverridesFromDHTFlags(&dhtFlags{relayAuto: true})
	if flagOn.RelayAuto == nil || !*flagOn.RelayAuto {
		t.Fatalf("networkOverridesFromDHTFlags(true) = %+v", flagOn)
	}
	merged := mergeOverrides(daemon.OverridesFromEnv(), flagOn)
	if merged.RelayAuto == nil || !*merged.RelayAuto || !strings.Contains(strings.Join(merged.ChildArgs(), " "), "--relay-auto=true") {
		t.Fatalf("merged handoff overrides = %+v (args %v), want RelayAuto true", merged, merged.ChildArgs())
	}

	// Flag omitted: networkOverridesFromDHTFlags leaves RelayAuto nil so env decides.
	flagOmitted := networkOverridesFromDHTFlags(&dhtFlags{relayAuto: false})
	if flagOmitted.RelayAuto != nil {
		t.Fatalf("omitted --relay-auto set non-nil override: %+v", flagOmitted.RelayAuto)
	}
	t.Setenv(daemon.EnvRelayAuto, "1")
	merged = mergeOverrides(daemon.OverridesFromEnv(), flagOmitted)
	if merged.RelayAuto == nil || !*merged.RelayAuto {
		t.Fatalf("mergeOverrides did not fall back to env RelayAuto=true: %+v", merged)
	}
}

func TestPublishSeedOptionsStripsRelayAutoOnHandoff(t *testing.T) {
	orig := publish.Options{
		RelayAuto: true, RelayBootstrap: []string{"127.0.0.1:1"},
		RelayEndpoint: "r.example:1", RelayKeyFile: "/k", RelayCertPin: "pin",
	}
	kept := publishSeedOptions(orig, false)
	if !kept.RelayAuto || kept.RelayEndpoint != "r.example:1" {
		t.Fatalf("foreground opts mutated when not handing off: %+v", kept)
	}
	stripped := publishSeedOptions(orig, true)
	if stripped.RelayAuto || stripped.RelayEndpoint != "" || stripped.RelayKeyFile != "" || stripped.RelayCertPin != "" {
		t.Fatalf("handoff opts kept relay settings: %+v", stripped)
	}
}

func TestRestoreForegroundRelayFallbackAttachesAutoRelay(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	staging, err := artifact.NewDir(root)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "payload.txt")
	if err := os.WriteFile(src, []byte("relay auto fallback payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	desc, err := staging.Ingest(src, "payload.txt")
	if err != nil {
		t.Fatal(err)
	}
	seeder, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{
		DataDir: root, ListenAddr: "127.0.0.1:0",
	}, desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	defer seeder.Close()

	// Failed handoff with original foreground RelayAuto=true attaches auto-relay
	// without error (no warning on stderr).
	stderr := captureFallbackStderr(t, func() {
		restoreForegroundRelayFallback(ctx, &publish.Result{Seeder: seeder}, "", "", "", true, false, true, []string{"127.0.0.1:1"})
	})
	if stderr != "" {
		t.Fatalf("unexpected fallback warning on healthy AttachRelayAuto: %q", stderr)
	}

	// registered=true or handoff=false must be a no-op.
	stderr = captureFallbackStderr(t, func() {
		restoreForegroundRelayFallback(ctx, &publish.Result{Seeder: seeder}, "", "", "", true, true, true, nil)
		restoreForegroundRelayFallback(ctx, &publish.Result{Seeder: seeder}, "", "", "", false, false, true, nil)
	})
	if stderr != "" {
		t.Fatalf("no-op fallback emitted warnings: %q", stderr)
	}

	// Once an explicit relay is attached on the same peer, fallback auto attach
	// conflicts and must warn (never panic, never drop seeding).
	relay, err := gotrelay.Listen(gotrelay.Config{ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- relay.Serve(context.Background()) }()
	defer func() {
		_ = relay.Close()
		<-serveDone
	}()
	if err := seeder.AttachRelay(ctx, relay.Addr().String(), ""); err != nil {
		t.Fatalf("AttachRelay on test seeder: %v", err)
	}
	stderr = captureFallbackStderr(t, func() {
		restoreForegroundRelayFallback(ctx, &publish.Result{Seeder: seeder}, "", "", "", true, false, true, []string{"127.0.0.1:1"})
	})
	if !strings.Contains(stderr, "foreground relay fallback could not attach auto-relay") ||
		!strings.Contains(stderr, "relay-auto cannot be combined with") {
		t.Fatalf("expected auto-relay attach warning on conflicted peer, got stderr %q", stderr)
	}
	if len(seeder.Addrs()) == 0 {
		t.Fatal("seeder stopped serving after fallback attach refusal")
	}
}

func captureFallbackStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 4096)
		var out []byte
		for {
			n, rerr := r.Read(buf)
			out = append(out, buf[:n]...)
			if rerr != nil {
				done <- string(out)
				return
			}
		}
	}()
	fn()
	_ = w.Close()
	os.Stderr = orig
	text := <-done
	_ = r.Close()
	return text
}
