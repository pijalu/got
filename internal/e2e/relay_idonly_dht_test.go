// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/gittest"
)

// nonLoopbackLocalIPv4 picks a local non-loopback IPv4 so the relay endpoint and
// the daemon's loopback-only direct listener sit on distinct IP addresses.
func nonLoopbackLocalIPv4(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatalf("InterfaceAddrs: %v", err)
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipnet.IP.To4()
		if ip != nil && ip.IsGlobalUnicast() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
			return ip.String()
		}
	}
	t.Skip("no non-loopback local IPv4 available to separate direct and relay paths")
	return ""
}

// startGotRelayProcess runs the real got-relay binary in foreground on lanIP:0
// and returns its "listening on" endpoint (lanIP:port).
func startGotRelayProcess(t *testing.T, h *harness, lanIP string) (*process, string) {
	t.Helper()
	relayProc := startProcess(t, h.gitEnv(), filepath.Join(binaries, "got-relay"),
		"-foreground", "-listen", net.JoinHostPort(lanIP, "0"))
	t.Cleanup(func() { relayProc.kill() })
	if err := relayProc.waitForOutput("listening on ", 15*time.Second); err != nil {
		t.Fatalf("got-relay never printed listening line: %v\n%s", err, relayProc.output())
	}
	for _, line := range strings.Split(relayProc.output(), "\n") {
		if strings.HasPrefix(line, "listening on ") {
			endpoint := strings.TrimSpace(strings.TrimPrefix(line, "listening on "))
			host, _, err := net.SplitHostPort(endpoint)
			if err != nil || host != lanIP {
				t.Fatalf("unexpected got-relay endpoint %q (want host %s): %v", endpoint, lanIP, err)
			}
			return relayProc, endpoint
		}
	}
	t.Fatalf("could not parse got-relay endpoint from:\n%s", relayProc.output())
	return nil, ""
}

// startRelayDHTPublisherDaemon starts a detached daemon with internet profile
// pinned to loopback swarm listen, DHT on against the private bootstrap, explicit
// GOT_RELAY, short GOT_DHT_ITEM_REFRESH, and a blocklist refusing 127.0.0.0/8 peer
// sockets so only connections arriving from the relay's non-loopback address
// (RemoteAddr on publisher-accepted relay streams) can serve BitTorrent bytes.
func startRelayDHTPublisherDaemon(t *testing.T, h *harness, relayEndpoint, dhtAddr string) *daemonProc {
	t.Helper()
	blocklistPath := filepath.Join(h.root, "daemon-direct-loopback.blocklist")
	if err := os.WriteFile(blocklistPath, []byte("127.0.0.0/8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(h.root, "relay-dht-daemon-state")
	trackDaemonDir(t, stateDir)
	env := envWith(os.Environ(),
		"GOT_DAEMON_STATE_DIR="+stateDir,
		"GOT_DAEMON_ENDPOINT=",
		"GOT_DAEMON_PROFILE=internet",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+dhtAddr,
		"GOT_RELAY="+relayEndpoint,
		"GOT_DHT_ITEM_REFRESH=2s",
		"GOT_BLOCKLIST="+blocklistPath,
		"GOT_NO_TRACKER=1",
		"GOT_CACHE="+filepath.Join(h.root, "relay-daemon-cache"),
	)
	bin := filepath.Join(binaries, "got")
	cmd := exec.Command(bin, "daemon", "start", "--listen", "127.0.0.1:0")
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("daemon start: %v\n%s", err, out)
	}
	d := &daemonProc{t: t, bin: bin, stateDir: stateDir, env: env}
	t.Cleanup(func() { waitForDaemonExit(t, d) })
	t.Cleanup(d.stop)
	d.waitReady()
	return d
}

func waitForRelayRouteMinimum(t *testing.T, d *daemonProc, endpoint string, minRoutes int32) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		st, err := d.status()
		if err == nil && st.RelayConnected && st.RelayEndpoint == endpoint && st.RelayRegisteredHashes >= minRoutes {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	st, err := d.status()
	t.Fatalf("daemon relay never reached %s with >=%d routes: %+v, %v", endpoint, minRoutes, st, err)
}

// requireDaemonPeerHintsOnDHT proves BEP-44 got/v1/peers carries relayEndpoint
// while BEP-5 get_peers only knows the daemon's direct loopback port.
func requireDaemonPeerHintsOnDHT(t *testing.T, h *harness, dhtAddr, relayEndpoint string, wantSeq int64, wantInfoHash string) {
	t.Helper()
	probe, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0", Bootstrap: []string{dhtAddr}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("start dht probe node: %v", err)
	}
	defer func() { _ = probe.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	item, err := probe.Item(ctx, h.pubKey)
	if err != nil {
		t.Fatalf("resolve BEP-44 name item for %s: %v", h.pubKey, err)
	}
	if item.Sequence != wantSeq || item.InfoHash != wantInfoHash {
		t.Fatalf("BEP-44 item seq/hash = %d/%s, want %d/%s", item.Sequence, item.InfoHash, wantSeq, wantInfoHash)
	}
	hints, err := probe.PeerHints(ctx, h.pubKey, item)
	if err != nil {
		t.Fatalf("read BEP-44 peer hints for %s: %v", h.pubKey, err)
	}
	if !containsString(hints, relayEndpoint) {
		t.Fatalf("BEP-44 peer hints %v do not carry relay endpoint %s", hints, relayEndpoint)
	}
	bep5Peers, err := probe.Peers(ctx, item.InfoHash)
	if err != nil {
		t.Fatalf("BEP-5 get_peers: %v", err)
	}
	if containsString(bep5Peers, relayEndpoint) {
		t.Fatalf("relay endpoint %s unexpectedly came from BEP-5 get_peers %v (want BEP-44 peer hints)", relayEndpoint, bep5Peers)
	}
	t.Logf("BEP-44 peer hints: %v; BEP-5 peers (blocked direct loopback only): %v", hints, bep5Peers)
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestE2EDaemonRelayIDOnlyDHTPeerHintsClone closes the got1 ID-only DHT-over-relay
// E2E coverage gap (#196): an explicitly relayed daemon publishes signed BEP-44
// name items and peer hints into a private DHT, and a consumer given only the
// got1 repo ID and GOT_DHT_BOOTSTRAP clones through the relay process.
func TestE2EDaemonRelayIDOnlyDHTPeerHintsClone(t *testing.T) {
	if testing.Short() {
		t.Skip("daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	wantContent := "id-only relay clone payload\n" + strings.Repeat("relay directory and hints proof line\n", 4096)
	gittest.Commit(t, h.repoDir, "relay-clone.txt", wantContent, "relay clone payload")
	published := h.publish()
	// Stop the foreground seeder so the explicit-relay daemon is the only seeder.
	published.Seeder.Close()
	wantHead := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "HEAD"))
	if published.Snapshot.Head.OID != wantHead {
		t.Fatalf("published head %s != repo HEAD %s", published.Snapshot.Head.OID, wantHead)
	}

	lanIP := nonLoopbackLocalIPv4(t)
	_, relayEndpoint := startGotRelayProcess(t, h, lanIP)
	dhtNode := dhtRelay(t)

	d := startRelayDHTPublisherDaemon(t, h, relayEndpoint, dhtNode.Addr())
	gitDir := strings.TrimSpace(gittest.Git(t, h.repoDir, "rev-parse", "--absolute-git-dir"))
	if out, err := d.runGot("daemon", "repo", "add", gitDir); err != nil {
		t.Fatalf("register publisher with daemon: %v\n%s", err, out)
	}
	wantRoutes := int32(len(published.Chunks) + 1)
	waitForRelayRouteMinimum(t, d, relayEndpoint, wantRoutes)
	waitForItem(t, dhtNode.Addr(), h.pubKey, published.Sequence)
	requireDaemonPeerHintsOnDHT(t, h, dhtNode.Addr(), relayEndpoint, published.Sequence, published.SnapshotArtifact.InfoHash)

	beforeStats, err := daemonStatistics(t, d)
	if err != nil {
		t.Fatalf("daemon statistics before clone: %v", err)
	}

	// Consumer gets ONLY the got1 repository ID and GOT_DHT_BOOTSTRAP: no pointer,
	// no magnet, no --peer, no GOT_PEERS, no webseed.
	cloneDir := filepath.Join(h.root, "id-only-relay-clone")
	consumerCache := filepath.Join(h.root, "id-only-relay-consumer-cache")
	consumerEnv := envWith(h.gitEnv(),
		"GOT_CACHE="+consumerCache,
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+dhtNode.Addr(),
		"GOT_NO_DAEMON=1",
		"GOT_DAEMON_ENDPOINT=",
		"GOT_PEERS=",
		"GOT_WEBSEED=",
		"GOT_FETCH_TIMEOUT=60s",
	)
	clone := startProcess(t, consumerEnv, filepath.Join(binaries, "got"), "clone", h.pubKey, cloneDir)
	if err := clone.wait(); err != nil {
		logData, _ := os.ReadFile(filepath.Join(d.stateDir, "daemon-startup.log"))
		t.Fatalf("got clone %s (ID-only over relay) failed: %v\nclone output:\n%s\ndaemon log:\n%s",
			h.pubKey, err, clone.output(), logData)
	}

	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != wantHead {
		t.Fatalf("clone HEAD = %s, want %s", head, wantHead)
	}
	gotFile, err := os.ReadFile(filepath.Join(cloneDir, "relay-clone.txt"))
	if err != nil || string(gotFile) != wantContent {
		t.Fatalf("cloned file content mismatch (len %d vs %d, err=%v)", len(gotFile), len(wantContent), err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")

	afterStats, err := daemonStatistics(t, d)
	if err != nil {
		t.Fatalf("daemon statistics after clone: %v", err)
	}
	if afterStats.VerifiedBytesUploaded <= beforeStats.VerifiedBytesUploaded {
		t.Fatalf("daemon uploaded no verified payload bytes during clone: before=%d after=%d",
			beforeStats.VerifiedBytesUploaded, afterStats.VerifiedBytesUploaded)
	}
}
