// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"encoding/json"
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

// This file holds the permanent production-path handoff test for item 8
// (bugs.md §8): a publication handed to the detached daemon must stay
// Internet-public after the CLI that started it exits. The audit that opened
// the defect ran this scenario as a temporary overlay; this test makes it the
// standing baseline, over a private routable DHT, with no pointer, magnet,
// peer hint, or shared consumer cache anywhere in the consumer path.
//
// The consumer holds only the signed repository name. Everything else — the
// swarm, the peers, the item — must already be in place because the daemon
// kept publishing them. Until the daemon owns its listener profile, its peer
// announcer, and the signed name item, this test is the RED baseline the fix
// phases turn green.

// routableDHTRelay starts the private DHT rendezvous on a non-loopback
// address, which is what makes the swarm addresses announced around it
// routable rather than loopback-only. The relay is discovery-only storage: it
// never carries content.
func routableDHTRelay(t *testing.T) string {
	t.Helper()
	host := primaryRoutableHost()
	if host == "" {
		t.Skipf("no non-loopback address on this host: the handoff test needs a routable network to prove announced addresses are dialable")
	}
	node, err := dhtx.New(dhtx.Config{ListenAddr: net.JoinHostPort(host, "0")})
	if err != nil {
		t.Fatalf("start routable dht relay: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })
	return node.Addr()
}

// primaryRoutableHost reports a non-loopback IPv4 address of this host, the
// way the kernel would source traffic bound for the internet. No packet is
// sent. Empty means the host has no route that names a machine.
func primaryRoutableHost() string {
	conn, err := net.DialTimeout("udp4", "203.0.113.1:9", 2*time.Second)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	udp, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || udp.IP == nil || udp.IP.IsLoopback() || udp.IP.IsUnspecified() {
		return ""
	}
	return udp.IP.String()
}

// publisherEnv is the environment the publishing CLI runs under: daemon
// handoff enabled into a private state dir, discovery on against the private
// relay, and its own cache root. The detached daemon inherits the DHT and
// cache settings (the sanitizer only drops daemon-client variables), so the
// handoff contract under test is the one the environment describes.
func handoffPublisherEnv(h *harness, relay, stateDir string) []string {
	trackDaemonDir(h.t, stateDir)
	return envWith(h.gitEnv(),
		"GOT_NO_DAEMON=",
		"GOT_DAEMON_ENDPOINT=",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+relay,
		"GOT_DAEMON_STATE_DIR="+stateDir,
		"GOT_CACHE="+filepath.Join(h.root, "publisher-cache"),
	)
}

// daemonEnv is the client environment for `got daemon …` against the state
// dir the publisher's handoff started.
func daemonEnv(h *harness, stateDir string) []string {
	return envWith(h.gitEnv(), "GOT_DAEMON_STATE_DIR="+stateDir, "GOT_DAEMON_ENDPOINT=")
}

// daemonStatusDoc mirrors the fields of `got daemon status --json` this file
// reads.
type daemonStatusDoc struct {
	Running    bool     `json:"running"`
	SwarmAddrs []string `json:"swarmAddrs"`
}

// runDaemonJSON runs one daemon subcommand that prints JSON and decodes it.
func runDaemonJSON(t *testing.T, env []string, args ...string) ([]byte, error) {
	t.Helper()
	trackDaemonEnv(t, env, args...)
	cmd := exec.Command(filepath.Join(binaries, "got"), args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return out, err
}

// interrupt sends the graceful-exit signal (ctrl-c) to a process.
func (p *process) interrupt() {
	p.t.Helper()
	if p.cmd.Process == nil {
		p.t.Fatal("interrupt: process already gone")
	}
	if err := p.cmd.Process.Signal(os.Interrupt); err != nil {
		p.t.Fatalf("interrupt %s: %v", filepath.Base(p.cmd.Path), err)
	}
}

// TestE2EHandoffNameOnlyCloneAfterPublisherExits is the item-8 baseline: the
// foreground publisher exits normally after handing the publication to the
// detached daemon, and a fresh consumer holding only `got1…` still clones —
// git fsck --strict clean, HEAD and refs exactly the signed ones, with the
// daemon's upload counters as evidence the bytes moved after the CLI was gone.
//
// RED until the daemon binds a public-capable listener, announces its seeds
// through a DHT announcer of its own, and maintains the signed name item:
// today the handoff daemon stays loopback-only and silent, so the consumer's
// bounded fetch finds nobody.
func TestE2EHandoffNameOnlyCloneAfterPublisherExits(t *testing.T) {
	if testing.Short() {
		t.Skip("handoff E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "handoff.txt", "daemon handoff payload\n", "handoff commit")
	relay := routableDHTRelay(t)
	stateDir := filepath.Join(h.root, "daemon-state")

	publisher := publishAndHandOff(t, h, relay, stateDir)
	assertDaemonAliveAfterHandoff(t, h, stateDir)
	wantHead := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "HEAD"))
	wantMain := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "refs/heads/main"))
	cloneAndVerifyHandoff(t, h, relay, publisher, wantHead, wantMain)
	assertDaemonUploadedTheClone(t, h, stateDir)
}

// TestE2EHandoffPackedCloneAfterPublisherExits proves that the packed locator
// printed by a returning publish names the live daemon, not its closing
// foreground listener. No DHT, pointer file, manual peer, or shared cache is used.
func TestE2EHandoffPackedCloneAfterPublisherExits(t *testing.T) {
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "handoff.txt", "daemon handoff payload\n", "handoff commit")
	relay := routableDHTRelay(t)
	head := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "HEAD"))
	mainOID := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "refs/heads/main"))
	stateDir := filepath.Join(h.root, "publisher-daemon")
	publisher := startProcess(t, handoffPublisherEnv(h, relay, stateDir), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay)
	if err := publisher.waitForOutput("daemon is seeding repository; publish complete", 90*time.Second); err != nil {
		t.Fatalf("packed publish never completed its daemon handoff: %v\n%s", err, publisher.output())
	}
	if err := publisher.wait(); err != nil {
		t.Fatalf("packed publisher did not exit: %v\n%s", err, publisher.output())
	}
	var packed string
	for _, line := range strings.Split(publisher.output(), "\n") {
		if strings.HasPrefix(line, "packed gotp1:") {
			packed = strings.TrimSpace(strings.TrimPrefix(line, "packed "))
		}
	}
	if packed == "" {
		t.Fatalf("publisher printed no packed locator:\n%s", publisher.output())
	}
	cloneEnv := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=1", "GOT_DHT=off", "GOT_NO_TRACKER=1",
		"GOT_CACHE="+filepath.Join(h.root, "packed-consumer-cache"), "GOT_FETCH_TIMEOUT=60s")
	cloneDir := filepath.Join(h.root, "packed-handoff-clone")
	if out, err := runGot(t, cloneEnv, "clone", "--offline", packed, cloneDir); err != nil {
		status, _ := runGot(t, daemonEnv(h, stateDir), "daemon", "status")
		repositories, _ := runGot(t, daemonEnv(h, stateDir), "daemon", "repo", "list")
		t.Fatalf("packed-only clone after publisher exit: %v\n%s\npublisher:\n%s\ndaemon:\n%s\nrepositories:\n%s", err, out, publisher.output(), status, repositories)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("packed handoff clone HEAD = %s, want %s", got, head)
	}
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "refs/heads/main")); got != mainOID {
		t.Fatalf("packed handoff clone main = %s, want %s", got, mainOID)
	}
	assertDaemonUploadedTheClone(t, h, stateDir)
}

// publishAndHandOff waits for the daemon's verified seeding handoff and the
// publisher's natural exit, then proves the signed name item landed on the relay.
func publishAndHandOff(t *testing.T, h *harness, relay, stateDir string) *process {
	t.Helper()
	publisher := startProcess(t, handoffPublisherEnv(h, relay, stateDir), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay)
	if err := publisher.waitForOutput("daemon is seeding repository; publish complete", 90*time.Second); err != nil {
		t.Fatalf("publish never completed its daemon handoff: %v\n%s", err, publisher.output())
	}
	if err := publisher.wait(); err != nil {
		t.Fatalf("publisher did not exit after the daemon handoff: %v\n%s", err, publisher.output())
	}
	waitForItem(t, relay, h.pubKey, 1)
	if strings.Contains(publisher.output(), "dht item not published") {
		t.Fatalf("publisher failed to publish the name item:\n%s", publisher.output())
	}
	return publisher
}

// assertDaemonAliveAfterHandoff demands the detached daemon answer status and
// report itself running once the publisher is gone.
func assertDaemonAliveAfterHandoff(t *testing.T, h *harness, stateDir string) {
	t.Helper()
	out, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "status", "--json")
	if err != nil {
		t.Fatalf("daemon status after publisher exit: %v\n%s", err, out)
	}
	var st daemonStatusDoc
	if err := json.Unmarshal(out, &st); err != nil {
		t.Fatalf("decode daemon status: %v\n%s", err, out)
	}
	if !st.Running {
		t.Fatalf("daemon is not running after the publisher exited:\n%s", out)
	}
}

// cloneAndVerifyHandoff clones by bare name into a fresh cache — no pointer,
// no magnet, no peer hint, no shared cache — and verifies the result: the
// payload file present, fsck --strict clean, HEAD and refs/heads/main exactly
// the signed ones.
func cloneAndVerifyHandoff(t *testing.T, h *harness, relay string, publisher *process, wantHead, wantMain string) {
	t.Helper()
	cloneEnv := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=1",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+relay,
		"GOT_CACHE="+filepath.Join(h.root, "consumer-cache"),
		"GOT_FETCH_TIMEOUT=60s",
	)
	cloneDir := filepath.Join(h.root, "handoff-clone")
	if out, err := h.gitWithEnv(cloneEnv, h.root, "clone", "got::"+h.pubKey, cloneDir); err != nil {
		t.Fatalf("name-only clone after publisher handoff: %v\n%s\npublisher:\n%s", err, out, publisher.output())
	}
	if _, err := os.Stat(filepath.Join(cloneDir, "handoff.txt")); err != nil {
		t.Fatalf("handoff clone is missing handoff.txt: %v", err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != wantHead {
		t.Fatalf("handoff clone HEAD = %s, want the signed %s", head, wantHead)
	}
	if main := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "refs/heads/main")); main != wantMain {
		t.Fatalf("handoff clone refs/heads/main = %s, want the signed %s", main, wantMain)
	}
}

// assertDaemonUploadedTheClone reads the daemon's statistics and demands the
// verified upload counters prove the bytes moved from the daemon, not from
// some process that already left.
func assertDaemonUploadedTheClone(t *testing.T, h *harness, stateDir string) {
	t.Helper()
	out, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "statistics", "--json")
	if err != nil {
		t.Fatalf("daemon statistics after clone: %v\n%s", err, out)
	}
	var stats daemonStatisticsDoc
	if err := json.Unmarshal(out, &stats); err != nil {
		t.Fatalf("decode daemon statistics: %v\n%s", err, out)
	}
	if stats.VerifiedBytesUploaded <= 0 {
		t.Fatalf("daemon uploaded no verified bytes to the clone: %s", out)
	}
}
