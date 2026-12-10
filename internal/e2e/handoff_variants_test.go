// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/gittest"
)

// The item-8 acceptance variants (bugs.md §8.7): the permanent handoff test
// proves the daemon stays Internet-public after a graceful ctrl-c; these
// variants prove the handoff survives what operators actually do to
// daemons — restart them, and kill them without warning. Every variant must
// leave the same contract standing: the name item resolves, the swarm serves,
// a name-only consumer clones the exact signed history.
//
// Short refresh intervals come from GOT_DHT_ITEM_REFRESH so the variants run
// in seconds instead of the production cadence.

// handoffRelayAndPublisher runs the common prologue: a routable DHT relay,
// a commit, a publishing CLI that hands off to its detached daemon, and the
// graceful interrupt. Returns the pieces every variant verifies against.
func handoffRelayAndPublisher(t *testing.T, h *harness, name string) (relay, stateDir, wantHead string) {
	t.Helper()
	gittest.Commit(t, h.repoDir, name+".txt", "handoff variant payload\n", name+" commit")
	relay = routableDHTRelay(t)
	stateDir = filepath.Join(h.root, "daemon-state")
	publisher := publishAndHandOff(t, h, relay, stateDir)
	wantHead = strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "HEAD"))
	_ = publisher
	return relay, stateDir, wantHead
}

// nameOnlyClone clones by the bare signed name against relay and verifies
// the shared contract: payload present, fsck --strict clean, HEAD exactly
// the signed one.
func nameOnlyClone(t *testing.T, h *harness, relay, wantHead, payload string) {
	t.Helper()
	cloneEnv := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=1",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+relay,
		"GOT_CACHE="+filepath.Join(h.root, "variant-cache"),
		"GOT_FETCH_TIMEOUT=60s",
	)
	cloneDir := filepath.Join(h.root, "variant-clone")
	if out, err := h.gitWithEnv(cloneEnv, h.root, "clone", "got::"+h.pubKey, cloneDir); err != nil {
		t.Fatalf("name-only clone: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(cloneDir, payload)); err != nil {
		t.Fatalf("variant clone is missing %s: %v", payload, err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != wantHead {
		t.Fatalf("variant clone HEAD = %s, want the signed %s", head, wantHead)
	}
}

// daemonStats reads the daemon's statistics through the CLI.
func daemonStats(t *testing.T, h *harness, stateDir string) daemonStatisticsDoc {
	t.Helper()
	out, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "statistics", "--json")
	if err != nil {
		t.Fatalf("daemon statistics: %v\n%s", err, out)
	}
	var stats daemonStatisticsDoc
	if err := json.Unmarshal(out, &stats); err != nil {
		t.Fatalf("decode daemon statistics: %v\n%s", err, out)
	}
	return stats
}

// waitForItemSequence blocks until the relay answers with the repository's
// signed item at exactly wantSequence — a stale or missing item fails.
func waitForItemSequence(t *testing.T, relay, repoID string, wantSequence int64) {
	t.Helper()
	node, err := dhtx.New(dhtx.Config{Bootstrap: []string{relay}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("start dht probe: %v", err)
	}
	defer func() { _ = node.Close() }()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		// A mutable item is keyed by repository; the sequence tells the
		// restart's re-publication apart from any stale entry.
		if item, err := node.Item(t.Context(), repoID); err == nil && item.Sequence == wantSequence {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("dht item for %s never reached sequence %d within 60s", repoID, wantSequence)
}

// repoRecord mirrors the fields of `got daemon repo list --json` entries
// the opt-out tests read.
type repoRecord struct {
	RepositoryId string `json:"repositoryId"`
	Kind         string `json:"kind"`
}

// daemonRepoList reads the daemon's registered sources through the CLI.
func daemonRepoList(t *testing.T, h *harness, stateDir string) []repoRecord {
	t.Helper()
	out, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "repo", "list", "--json")
	if err != nil {
		t.Fatalf("daemon repo list: %v\n%s", err, out)
	}
	var repos []repoRecord
	if err := json.Unmarshal(out, &repos); err != nil {
		t.Fatalf("decode daemon repo list: %v\n%s", err, out)
	}
	return repos
}

// daemonStatusAt reads the daemon's status document through the CLI.
func daemonStatusAt(t *testing.T, h *harness, stateDir string) daemonStatusDoc {
	t.Helper()
	out, err := runDaemonJSON(t, daemonEnv(h, stateDir), "daemon", "status", "--json")
	if err != nil {
		t.Fatalf("daemon status: %v\n%s", err, out)
	}
	var st daemonStatusDoc
	if err := json.Unmarshal(out, &st); err != nil {
		t.Fatalf("decode daemon status: %v\n%s", err, out)
	}
	return st
}

// swarmAddrPort returns the port segment of a swarm address, however the
// host part is spelled (IPv4, wildcard, or bracketed IPv6).
func swarmAddrPort(addr string) string {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return ""
	}
	return addr[i+1:]
}

// reservePort hands the test one currently free TCP port on the loopback
// interface for the publisher's fixed --listen. Another process could take
// it before the publisher binds — the usual TOCTOU of port reservation —
// but the window is human-scale and the failure mode (a listen refusal from
// the publisher itself) is loud, not silent.
func reservePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a fixed port: %v", err)
	}
	defer func() { _ = l.Close() }()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// stopDaemonCleanup drains a handoff-spawned daemon at test end: the daemon
// has no test-side process handle (it is a detached child), so the only
// lever is the product's own stop command. Failures are ignored — by
// cleanup time the assertion that mattered has already run.
func stopDaemonCleanup(t *testing.T, h *harness, stateDir string) {
	t.Helper()
	t.Cleanup(func() {
		cmd := exec.Command(filepath.Join(binaries, "got"), "daemon", "stop")
		cmd.Env = daemonEnv(h, stateDir)
		_, _ = cmd.CombinedOutput()
	})
}

// TestE2EHandoffSurvivesDaemonRestart kills the daemon the way a service
// manager does (SIGTERM) and starts it again against the same state root:
// recovery must re-seed the registry's cache and republish the same name
// item at the same sequence — no new publication, no new keys — and the
// consumer's name-only clone must succeed against the restarted daemon.
func TestE2EHandoffSurvivesDaemonRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("handoff variant E2E starts real subprocesses")
	}
	h := newHarness(t)
	relay, stateDir, wantHead := handoffRelayAndPublisher(t, h, "restart")

	// The daemon is the thing being restarted. `got daemon stop` is the
	// graceful drain a service manager's SIGTERM lands as: jobs finish or
	// cancel, state persists, the process exits — and only a graceful
	// exit removes the PID file, so its disappearance is the drain's
	// own receipt.
	stopDaemonAt(t, h, stateDir)
	waitDaemonGone(t, stateDir)

	// Restart against the same state root and cache root: the registry on
	// disk is the only thing that tells the fresh daemon what to re-seed.
	d := startDaemon(t, filepath.Join(binaries, "got"), stateDir,
		"GOT_DHT=on", "GOT_DHT_BOOTSTRAP="+relay,
		"GOT_CACHE="+filepath.Join(h.root, "publisher-cache"))
	_ = d

	// Recovery re-publishes the SAME item: same sequence, same key, no new
	// publication identity.
	waitForItemSequence(t, relay, h.pubKey, 1)

	deadline := time.Now().Add(60 * time.Second)
	for {
		if stats := daemonStats(t, h, stateDir); stats.Torrents > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("restarted daemon never mounted the handoff torrents: %+v", daemonStats(t, h, stateDir))
		}
		time.Sleep(300 * time.Millisecond)
	}
	nameOnlyClone(t, h, relay, wantHead, "restart.txt")
}

// TestE2EHandoffSurvivesDaemonCrash kills the daemon with SIGKILL — no
// drain, no counters flush, exactly a crash — and starts it again. Recovery
// must reconstruct from the state on disk: registry record, durable seed
// sources, and the signed name item at its original sequence.
func TestE2EHandoffSurvivesDaemonCrash(t *testing.T) {
	if testing.Short() {
		t.Skip("handoff variant E2E starts real subprocesses")
	}
	h := newHarness(t)
	relay, stateDir, wantHead := handoffRelayAndPublisher(t, h, "crash")

	// Crash: SIGKILL straight to the recorded PID — no drain, no counters
	// flush, exactly what a kernel OOM-kill looks like.
	killDaemonAt(t, h, stateDir)
	waitDaemonGone(t, stateDir)

	startDaemon(t, filepath.Join(binaries, "got"), stateDir,
		"GOT_DHT=on", "GOT_DHT_BOOTSTRAP="+relay,
		"GOT_CACHE="+filepath.Join(h.root, "publisher-cache"))
	waitForItemSequence(t, relay, h.pubKey, 1)
	nameOnlyClone(t, h, relay, wantHead, "crash.txt")
}

// TestE2EHandoffRefusesIncompatibleDaemon runs the §8.2 preflight end to end:
// a loopback daemon is already serving when a publisher asks for the
// Internet (bootstrap-named) handoff. The preflight must refuse before
// anything registers, the finished publication must stay intact in the
// foreground, and nothing may claim persistence that is not there — after
// the publisher exits, no daemon holds the seed and a name-only consumer
// finds the item but no swarm (bugs.md §8.7 opt-out matrix).
func TestE2EHandoffRefusesIncompatibleDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("handoff variant E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "refusal.txt", "incompatible daemon payload\n", "refusal commit")
	relay := routableDHTRelay(t)
	stateDir := filepath.Join(h.root, "daemon-state")

	// The wrong daemon is already up: loopback, discovery off — the shape
	// hermetic tests (and only hermetic tests) may use.
	startDaemon(t, filepath.Join(binaries, "got"), stateDir)

	publisher := startProcess(t, handoffPublisherEnv(h, relay, stateDir), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay)
	if err := publisher.waitForOutput("serving;", 90*time.Second); err != nil {
		t.Fatalf("publish never reached serving state: %v\n%s", err, publisher.output())
	}
	out := publisher.output()
	for _, want := range []string{
		"daemon registration after publish failed",
		"daemon handoff refused",
		"got daemon stop",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("refused handoff output misses %q:\n%s", want, out)
		}
	}

	// Nothing registered: the refusal happened before any claim, and the
	// daemon it refused against mounts nothing.
	if repos := daemonRepoList(t, h, stateDir); len(repos) != 0 {
		t.Fatalf("refused handoff still registered %v", repos)
	}
	if stats := daemonStats(t, h, stateDir); stats.Torrents != 0 {
		t.Fatalf("refused daemon mounts %d torrents; the handoff must serve nothing", stats.Torrents)
	}

	// The publication itself is intact: the foreground publisher owns the
	// signed name item while it serves.
	waitForItem(t, relay, h.pubKey, 1)

	publisher.interrupt()
	if err := publisher.wait(); err != nil {
		t.Fatalf("publisher did not exit cleanly after ctrl-c: %v\n%s", err, publisher.output())
	}

	// The absent claim stays absent after the exit: the daemon never took
	// the seed, so a name-only consumer finds the item but no swarm.
	if repos := daemonRepoList(t, h, stateDir); len(repos) != 0 {
		t.Fatalf("daemon registered the source after the refused handoff: %v", repos)
	}
	cloneEnv := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=1",
		"GOT_DHT=on",
		"GOT_DHT_BOOTSTRAP="+relay,
		"GOT_CACHE="+filepath.Join(h.root, "refusal-cache"),
		"GOT_FETCH_TIMEOUT=10s",
	)
	if out, err := h.gitWithEnv(cloneEnv, h.root, "clone", "got::"+h.pubKey, filepath.Join(h.root, "refusal-clone")); err == nil {
		t.Fatalf("clone succeeded with nothing serving after the refused handoff:\n%s", out)
	}
}

// TestE2EHandoffFixedForegroundPortDoesNotCollide pins the port boundary a
// fixed --listen must never break (bugs.md §8.7): the foreground publisher
// holds its exact port while the handoff daemon binds its own, both stay up
// through the overlap, and the daemon keeps the seed after the publisher
// exits. A regression that forwards the foreground port into the daemon
// would contend with the live publisher, fail the spawn, and lose the seed.
func TestE2EHandoffFixedForegroundPortDoesNotCollide(t *testing.T) {
	if testing.Short() {
		t.Skip("handoff variant E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "fixedport.txt", "fixed port payload\n", "fixed port commit")
	relay := routableDHTRelay(t)
	stateDir := filepath.Join(h.root, "daemon-state")
	fixed := reservePort(t)
	stopDaemonCleanup(t, h, stateDir)

	env := handoffPublisherEnv(h, relay, stateDir)
	publisher := startProcess(t, env, filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer, "--bootstrap", relay,
		"--listen", "127.0.0.1:"+fixed, "--no-daemon")
	if err := publisher.waitForOutput("serving;", 90*time.Second); err != nil {
		t.Fatalf("publish never reached serving state: %v\n%s", err, publisher.output())
	}
	if !strings.Contains(publisher.output(), "127.0.0.1:"+fixed) {
		t.Fatalf("publisher never announced its fixed listen port:\n%s", publisher.output())
	}
	waitForItem(t, relay, h.pubKey, 1)

	// Start and register the persistent owner explicitly beside the intentional
	// foreground publisher; its port must not inherit the foreground --listen.
	start := exec.Command(filepath.Join(binaries, "got"), "daemon", "start", "--bootstrap", relay)
	start.Env = env
	if out, err := start.CombinedOutput(); err != nil {
		t.Fatalf("start daemon beside fixed-port publisher: %v\n%s", err, out)
	}
	register := exec.Command(filepath.Join(binaries, "got"), "daemon", "repo", "add", filepath.Join(h.repoDir, ".git"))
	register.Env = env
	if out, err := register.CombinedOutput(); err != nil {
		t.Fatalf("register fixed-port publication with daemon: %v\n%s", err, out)
	}
	// The daemon is up beside the publisher, on its own port.
	st := daemonStatusAt(t, h, stateDir)
	if !st.Running || len(st.SwarmAddrs) == 0 {
		t.Fatalf("daemon not serving beside the fixed-port publisher: %+v", st)
	}
	for _, addr := range st.SwarmAddrs {
		if swarmAddrPort(addr) == fixed {
			t.Fatalf("daemon swarm address %s collided with the foreground port %s", addr, fixed)
		}
	}

	// The overlap ends the documented way; the daemon keeps the seed.
	publisher.interrupt()
	if err := publisher.wait(); err != nil {
		t.Fatalf("publisher did not exit cleanly after ctrl-c: %v\n%s", err, publisher.output())
	}
	wantHead := strings.TrimSpace(h.mustGit(h.repoDir, "rev-parse", "HEAD"))
	nameOnlyClone(t, h, relay, wantHead, "fixedport.txt")
}

// stopDaemonAt drains the handoff daemon through the product's own control
// plane: `got daemon stop` against the state dir.
func stopDaemonAt(t *testing.T, h *harness, stateDir string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(binaries, "got"), "daemon", "stop")
	cmd.Env = daemonEnv(h, stateDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("daemon stop: %v\n%s", err, out)
	}
}

// killDaemonAt SIGKILLs the daemon recorded in the state root's PID file:
// the crash variant owes the daemon no drain at all.
func killDaemonAt(t *testing.T, h *harness, stateDir string) {
	t.Helper()
	pid, err := daemon.ReadPID(stateDir)
	if err != nil {
		t.Fatalf("read daemon pid: %v", err)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatalf("find daemon process %d: %v", pid, err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatalf("SIGKILL daemon %d: %v", pid, err)
	}
}

// waitDaemonGone waits until the recorded daemon process is no longer
// alive. After a graceful stop the PID file is the last thing the drain
// removes; after SIGKILL no code runs at all, so the file survives the
// crash. The kernel — not the file — is the authority on death in both
// cases, so this polls the kernel through the platform's process API:
// signal 0 on Unix, or a zero-time process-handle wait on Windows.
func waitDaemonGone(t *testing.T, stateDir string) {
	t.Helper()
	pid, err := daemon.ReadPID(stateDir)
	if err != nil {
		if errors.Is(err, daemon.ErrNoState) {
			return // PID file already gone: nothing left to wait for
		}
		t.Fatalf("read daemon pid at %s: %v", stateDir, err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		alive, err := daemonProcessAlive(pid)
		if err != nil {
			t.Fatalf("check daemon pid %d: %v", pid, err)
		}
		if !alive {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("daemon pid %d at %s never exited after the signal", pid, stateDir)
}
