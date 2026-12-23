// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/publish"
)

func TestE2ECloneThroughOnlyGotRelayHint(t *testing.T) {
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "proxied.txt", "proxied payload\n", "relay publication")
	relay, keyPath := startE2ERelay(t, h)
	result, err := publish.Publish(context.Background(), publish.Options{
		RepoPath: h.repoDir, PointerPath: h.pointer, ListenAddr: "127.0.0.1:0",
		RelayEndpoint: relay.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("publish through got-relay: %v", err)
	}
	t.Cleanup(result.Seeder.Close)
	cloneThroughRelayOnly(t, h, relay, result)
	if got := relay.Stats().PublisherSessions; got != 1 {
		t.Fatalf("publisher sessions = %d, want 1", got)
	}
}

// TestE2EPublicRelayCarriesAKeylessPublisher is the default relay posture:
// nobody holds a key, and the publication still reaches a consumer that starts
// from the beacon and the relay endpoint alone.
func TestE2EPublicRelayCarriesAKeylessPublisher(t *testing.T) {
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "proxied.txt", "proxied payload\n", "public relay publication")
	relay := startE2EPublicRelay(t)
	result, err := publish.Publish(context.Background(), publish.Options{
		RepoPath: h.repoDir, PointerPath: h.pointer, ListenAddr: "127.0.0.1:0",
		RelayEndpoint: relay.Addr().String(),
	})
	if err != nil {
		t.Fatalf("publish through a public got-relay: %v", err)
	}
	t.Cleanup(result.Seeder.Close)
	cloneThroughRelayOnly(t, h, relay, result)
	if got := relay.Stats().PublisherSessions; got != 1 {
		t.Fatalf("publisher sessions = %d, want 1", got)
	}
}

func TestE2EDaemonSeedsTwoTorrentsThroughOneRelaySession(t *testing.T) {
	if testing.Short() {
		t.Skip("daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "proxied.txt", "proxied payload\n", "daemon relay publication")
	published := h.publish()
	relay, keyPath := startE2ERelay(t, h)
	daemonRoot := filepath.Join(h.root, "relay-daemon")
	d := startDaemon(t, filepath.Join(binaries, "got"), filepath.Join(daemonRoot, "state"),
		"GOT_CACHE="+filepath.Join(daemonRoot, "cache"),
		"GOT_RELAY="+relay.Addr().String(), "GOT_RELAY_KEY_FILE="+keyPath)
	gitDir := strings.TrimSpace(gittest.Git(t, h.repoDir, "rev-parse", "--absolute-git-dir"))
	if out, err := d.runGot("daemon", "repo", "add", gitDir); err != nil {
		t.Fatalf("register relay publisher: %v\n%s", err, out)
	}
	waitForDaemonRelay(t, d, relay.Addr().String(), 2)
	published.Seeder.Close()
	cloneThroughRelayOnly(t, h, relay, published)
	stats := relay.Stats()
	if stats.PublisherSessions != 1 || stats.IdleRegistrations != 2 {
		t.Fatalf("daemon relay stats = %+v, want one session and two routes", stats)
	}
}

func TestE2EPublishRelayHandsOffToDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "relay-handoff.txt", "publish relay handoff payload\n", "relay handoff")
	relay, keyPath := startE2ERelay(t, h)
	stateDir := filepath.Join(h.root, "publish-relay-daemon-state")
	trackDaemonDir(t, stateDir)
	env := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=",
		"GOT_DAEMON_ENDPOINT=",
		"GOT_DAEMON_STATE_DIR="+stateDir,
		"GOT_CACHE="+filepath.Join(h.root, "publish-relay-cache"),
		"GOT_DHT=off",
	)
	pub := startProcess(t, env, filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--listen", "127.0.0.1:0",
		"--relay", relay.Addr().String(), "--relay-key-file", keyPath)
	if err := pub.waitForOutput("daemon is seeding repository; publish complete", 25*time.Second); err != nil {
		t.Fatalf("got publish --relay did not hand off to local daemon: %v\n%s", err, pub.output())
	}
	if err := pub.wait(); err != nil {
		t.Fatalf("publisher did not exit after handoff: %v\n%s", err, pub.output())
	}

	statusOut, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "status", "--json")
	if err != nil {
		t.Fatalf("daemon status after relay publish handoff: %v\n%s", err, statusOut)
	}
	var status struct {
		RelayEndpoint   string `json:"relayEndpoint"`
		RelayConnected  bool   `json:"relayConnected"`
		RelayRegistered int    `json:"relayRegisteredHashes"`
		Conflicts       int    `json:"relayRouteConflicts"`
	}
	if err := json.Unmarshal(statusOut, &status); err != nil {
		t.Fatalf("decode daemon status: %v\n%s", err, statusOut)
	}
	if status.RelayEndpoint != relay.Addr().String() || !status.RelayConnected || status.RelayRegistered < 2 || status.Conflicts != 0 {
		t.Fatalf("daemon relay status after handoff = %+v, want relay %s connected with >=2 routes and 0 conflicts",
			status, relay.Addr())
	}
	if got := relay.Stats().PublisherSessions; got != 1 {
		t.Fatalf("relay publisher sessions after handoff = %d, want 1 (only daemon session)", got)
	}
}

func startE2ERelay(t *testing.T, h *harness) (*gotrelay.Server, string) {
	t.Helper()
	keyPath := filepath.Join(h.root, "relay.key")
	if err := gotrelay.GenerateKeyFile(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	return startE2ERelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0", Key: key}), keyPath
}

// startE2EPublicRelay runs the default posture: a relay with no publisher key at
// all, which any publisher may use.
func startE2EPublicRelay(t *testing.T) *gotrelay.Server {
	t.Helper()
	return startE2ERelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"})
}

func startE2ERelayWithConfig(t *testing.T, cfg gotrelay.Config) *gotrelay.Server {
	t.Helper()
	relay, err := gotrelay.Listen(cfg)
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- relay.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = relay.Close()
		if err := <-serveDone; err != nil {
			t.Error(err)
		}
	})
	return relay
}

func cloneThroughRelayOnly(t *testing.T, h *harness, relay *gotrelay.Server, result *publish.Result) {
	t.Helper()
	relayOnly, err := magnet.New(result.SnapshotArtifact.InfoHash, result.SnapshotArtifact.Name,
		result.SnapshotArtifact.Size, []string{relay.Addr().String()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := magnet.Parse(relayOnly.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Peers) != 1 || parsed.Peers[0] != relay.Addr().String() {
		t.Fatalf("test locator is not relay-only: %v", parsed.Peers)
	}
	cloneDir := filepath.Join(h.root, "relay-clone")
	consumerEnv := envWith(h.gitEnv(), "GOT_CACHE="+filepath.Join(h.root, "fresh-relay-consumer-cache"))
	clone := startProcess(t, consumerEnv, filepath.Join(binaries, "got"),
		"clone", "--magnet", relayOnly.String(), cloneDir)
	if err := clone.wait(); err != nil {
		t.Fatalf("relay-only clone: %v\n%s", err, clone.output())
	}
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != result.Snapshot.Head.OID {
		t.Fatalf("clone HEAD = %s, want %s", head, result.Snapshot.Head.OID)
	}
	content, err := os.ReadFile(filepath.Join(cloneDir, "proxied.txt"))
	if err != nil || string(content) != "proxied payload\n" {
		t.Fatalf("proxied content = %q, %v", content, err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func waitForDaemonRelay(t *testing.T, d *daemonProc, endpoint string, routes int32) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		status, err := d.status()
		if err == nil && status.RelayConnected && status.RelayRegisteredHashes == routes {
			if status.RelayEndpoint != endpoint {
				t.Fatalf("relay endpoint = %q, want %q", status.RelayEndpoint, endpoint)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	status, err := d.status()
	t.Fatalf("daemon relay never became ready: %+v, %v", status, err)
}
