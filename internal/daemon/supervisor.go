// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/progress"
)

// defaultStartTimeout bounds one detached start, including state recovery of
// the child. Readiness means a usable control listener and recovered
// configuration/registry — not that every historical torrent finished
// loading.
const defaultStartTimeout = 15 * time.Second

// ErrStarterBusy reports another starter holding the single-starter lock.
var ErrStarterBusy = errors.New("another daemon start is already in progress")

// StartResult reports what `got daemon start` did.
type StartResult struct {
	Started        bool
	AlreadyRunning bool
	PID            int
	Version        string
	Protocol       int
}

// StartDetached ensures one ready local daemon for the state root: reuse a
// compatible healthy daemon, or re-execute this binary as a detached
// `got daemon start --foreground` child and wait for readiness.
//
// Concurrent starters serialize on the single-starter lock; losers wait for
// the winner's daemon instead of spawning a competing one. The daemon has no
// idle timeout: once ready it stays up until an explicit stop, a
// service-manager termination, or a crash.
func StartDetached(stateDir string, timeout time.Duration, extraArgs ...string) (StartResult, error) {
	return StartDetachedContext(context.Background(), stateDir, timeout, extraArgs...)
}

// StartDetachedContext is StartDetached with cancellation and phase reporting.
func StartDetachedContext(ctx context.Context, stateDir string, timeout time.Duration, extraArgs ...string) (StartResult, error) {
	logx.Debugf("daemon start probe; state=%s", stateDir)
	if timeout <= 0 {
		timeout = defaultStartTimeout
	}
	if result, handled, err := runningDaemonStart(stateDir); handled {
		return result, err
	}

	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return StartResult{}, err
		}
		release, busy, err := tryStarterLock(stateDir)
		if err != nil {
			return StartResult{}, err
		}
		if !busy {
			// We are the starter. The lock is ours until the child is ready.
			progress.Report(ctx, "waiting for daemon readiness", "")
			result, err := spawnAndAwait(ctx, stateDir, deadline, extraArgs)
			release()
			return result, err
		}
		// Another starter is spawning the daemon; await its readiness.
		if h, err := tryHealth(stateDir); err == nil {
			return StartResult{
				AlreadyRunning: true,
				PID:            int(h.Pid),
				Version:        h.Version,
				Protocol:       int(h.Protocol),
			}, nil
		}
		if time.Now().After(deadline) {
			return StartResult{}, errors.New("another daemon start did not become ready in time")
		}
		if err := waitForStartRetry(ctx); err != nil {
			return StartResult{}, err
		}
	}
}

// runningDaemonStart handles a healthy or protocol-incompatible live daemon.
// handled is false only when starting a replacement is safe.
func runningDaemonStart(stateDir string) (result StartResult, handled bool, err error) {
	health, healthErr := tryHealth(stateDir)
	if healthErr == nil {
		logx.Infof("reusing running daemon; pid=%d state=%s", health.Pid, stateDir)
		if err := checkLiveConfig(stateDir); err != nil {
			return StartResult{}, true, err
		}
		return StartResult{
			AlreadyRunning: true,
			PID:            int(health.Pid),
			Version:        health.Version,
			Protocol:       int(health.Protocol),
		}, true, nil
	}
	if errors.Is(healthErr, ErrProtocolMismatch) {
		// Never replace a live daemon from another protocol generation behind
		// the user's back; its error carries the stop-and-restart remedy.
		return StartResult{}, true, healthErr
	}
	return StartResult{}, false, nil
}

// checkLiveConfig fails a start whose settings cannot apply to the live
// daemon. A second start must never silently accept flags the running
// process does not honor; M20 has one listen mode, and the comparison
// extends with remote/TLS settings in later milestones.
func checkLiveConfig(stateDir string) error {
	cfg, err := LoadConfig(stateDir)
	if err != nil {
		// A live daemon without a readable config is a broken state; the
		// health probe already passed, so surface the discrepancy.
		return errors.New("running daemon has unreadable daemon.json; stop it before restarting")
	}
	_ = cfg
	return nil
}

// spawnCommand builds the detached child command. It is a package-level
// seam so the supervisor tests can substitute a process that never becomes
// ready and exercise the startup timeout honestly. ExtraArgs forward
// operator flags (the remote listener configuration) to the child: the
// sanitized environment deliberately drops the GOT_REMOTE_* variables, so
// the command line is the only channel that reaches the new process.
var spawnCommand = func(exe string, stateDir string, logFile *os.File, extraArgs []string) (*exec.Cmd, error) {
	argv := append([]string{"daemon", "start", "--foreground"}, logx.FlagArgs()...)
	argv = append(argv, extraArgs...)
	cmd := exec.Command(exe, argv...)
	cmd.Env = append(sanitizeEnv(), envDaemonState+"="+stateDir)
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = detachedSysProcAttr()
	return cmd, nil
}

// waitForStartRetry paces contention with another starter without ignoring cancellation.
func waitForStartRetry(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(100 * time.Millisecond):
		return nil
	}
}

// spawnAndAwait re-executes this binary detached and waits for readiness,
// then releases the starter lock (its release belongs to the caller). On
// failure it reports the child PID and a bounded excerpt of the startup log.
func spawnAndAwait(ctx context.Context, stateDir string, deadline time.Time, extraArgs []string) (StartResult, error) {
	logx.Infof("starting detached daemon; state=%s", stateDir)
	exe, err := os.Executable()
	if err != nil {
		return StartResult{}, err
	}
	l := NewLayout(stateDir)
	logFile, err := os.OpenFile(l.StartupLog, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return StartResult{}, err
	}
	defer logFile.Close()

	cmd, err := spawnCommand(exe, stateDir, logFile, extraArgs)
	if err != nil {
		return StartResult{}, err
	}
	parentDeathSignal()
	progress.Report(ctx, "starting daemon", "")
	if err := cmd.Start(); err != nil {
		return StartResult{}, err
	}
	child := cmd.Process
	logx.Debugf("daemon child started; pid=%d startup-log=%s", child.Pid, l.StartupLog)

	remaining := time.Until(deadline)
	if h, err := waitForReadyContext(ctx, stateDir, remaining); err == nil {
		return StartResult{
			Started:  true,
			PID:      int(h.Pid),
			Version:  h.Version,
			Protocol: int(h.Protocol),
		}, nil
	}
	if err := ctx.Err(); err != nil {
		return StartResult{}, fmt.Errorf("wait for daemon readiness: %w", err)
	}

	// Startup failed: report the child's fate with a bounded log excerpt.
	// The child may still be alive (stuck, not exited); wait runs only when
	// readiness timed out, so a short grace wait distinguishes the two.
	exited := false
	waitCh := make(chan error, 1)
	go func() {
		_, _ = child.Wait()
		waitCh <- nil
	}()
	select {
	case <-waitCh:
		exited = true
	case <-time.After(500 * time.Millisecond):
		// Still alive: the startup log says why it never became ready.
	}
	excerpt := tailFile(l.StartupLog, 2048)
	state := "did not become ready"
	if exited {
		state = "exited during startup"
	}
	return StartResult{}, fmt.Errorf("daemon %s (child pid %d): %s",
		state, child.Pid, excerpt)
}

// tailFile returns the last n bytes of a file, "" when absent.
func tailFile(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	if info.Size() > n {
		if _, err := f.Seek(-n, io.SeekEnd); err != nil {
			return ""
		}
	}
	data := make([]byte, min64(n, info.Size()))
	if _, err := f.Read(data); err != nil && len(data) == 0 {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// min64 is math.Min for int64 without an import.
func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// tryStarterLock takes the single-starter lock without blocking. It reports
// busy when another starter holds it; the returned release function is
// always non-nil and safe to call in either case.
func tryStarterLock(stateDir string) (release func(), busy bool, err error) {
	l := NewLayout(stateDir)
	if err := os.MkdirAll(filepath.Dir(l.StarterLock), 0o700); err != nil {
		return func() {}, false, err
	}
	f, err := os.OpenFile(l.StarterLock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, false, err
	}
	if lockErr := lockStarterExclusive(f); lockErr != nil {
		f.Close()
		return func() {}, true, nil
	}
	return func() {
		_ = unlockStarter(f)
		_ = f.Close()
	}, false, nil
}

// Probe reports the daemon's health snapshot; an absent daemon is an error.
func Probe(stateDir string) (*HealthSnapshot, error) {
	st, err := tryStatus(stateDir)
	if err != nil {
		return nil, err
	}
	return &HealthSnapshot{
		PID:                 int(st.Pid),
		Version:             st.Version,
		Protocol:            int(ProtocolVersion),
		UptimeSeconds:       st.UptimeSeconds,
		Ready:               st.Running,
		SwarmAddrs:          st.SwarmAddrs,
		SwarmBindAddrs:      st.SwarmBindAddrs,
		RelayEndpoint:       st.RelayEndpoint,
		RelayConnected:      st.RelayConnected,
		RelayRegistered:     int(st.RelayRegisteredHashes),
		RelayRouteConflicts: int(st.RelayRouteConflicts),
		LocalDiscovery:      st.LocalDiscovery,
		SuperSeeding:        st.SuperSeeding,
		WebseedListen:       st.WebseedListen,
		MetricsListen:       st.MetricsListen,
		Encryption:          st.Encryption,
		Torrents:            st.Torrents,
		BannedPeerIPs:       st.BannedPeerIps,
		Listen:              st.Listen,
	}, nil
}

// HealthSnapshot is the CLI-facing health reply.
type HealthSnapshot struct {
	PID             int
	Version         string
	Protocol        int
	Listen          string // control endpoint: "local" or the remote host:port
	UptimeSeconds   int64
	Ready           bool
	SwarmAddrs      []string
	SwarmBindAddrs  []string // raw bind addresses; may differ from advertised SwarmAddrs
	RelayEndpoint   string
	RelayConnected  bool
	RelayRegistered int
	// RelayRouteConflicts counts infohash routes currently refused because
	// another publisher session holds them under exclusive route ownership.
	RelayRouteConflicts int
	// LocalDiscovery is the daemon's BEP 14 multicast state, so a status can
	// say why LAN peers appeared without a tracker or a hint (P2 of the
	// reachability plan).
	LocalDiscovery bool
	// SuperSeeding is whether the daemon's seeded torrents are metering their
	// uploads as BEP 16 initial seeders, so a status can say why the publisher
	// is uploading each piece once (P3 of the reachability plan).
	SuperSeeding bool
	// WebseedListen is the host:port the publisher's opt-in webseed origin is
	// bound to, or empty when it is off. It is the address actually bound, so
	// a status reader can reach the origin without guessing (P5).
	WebseedListen string
	// Torrents is each mounted torrent's piece progress and live peers, bounded
	// by the daemon before it is sent: the same detail the statistics reply and
	// the metrics endpoint report.
	Torrents []*gotdv1.TorrentProgress
	// MetricsListen is the host:port the daemon's opt-in Prometheus
	// text-format scrape endpoint is bound to, or empty when it is off. It is
	// the address actually bound, so a status reader can scrape it without
	// guessing.
	MetricsListen string
	// BannedPeerIPs are the peer addresses the daemon's torrent client banned
	// for serving bytes that failed a piece hash. Sorted, normalised, and in
	// memory only: a restart forgets them.
	BannedPeerIPs []string
	// Encryption is the BitTorrent header obfuscation policy in force: prefer,
	// require, or disable. It is always set, because even an operator who never
	// named the switch is running under one.
	Encryption string
}

// EnsureLocal returns a healthy local daemon, starting one when none is
// answering (docs/archive/plan/daemon.md §5). Reuse is the fast path: a compatible daemon
// is left exactly as it is, so start is idempotent and concurrent starters
// share one process through the single-starter lock inside StartDetached.
// An unreachable or failed auto-start is the caller's error to surface; it
// never silently switches to another trust or storage mode.
func EnsureLocal(stateDir string, timeout time.Duration) (*HealthSnapshot, error) {
	result, err := StartDetached(stateDir, timeout)
	if err != nil {
		return nil, err
	}
	if result.AlreadyRunning {
		return &HealthSnapshot{
			PID:      result.PID,
			Version:  result.Version,
			Protocol: result.Protocol,
			Ready:    true,
		}, nil
	}
	// A freshly spawned daemon has answered health once inside
	// spawnAndAwait; surface that identity.
	return &HealthSnapshot{
		PID:      result.PID,
		Version:  result.Version,
		Protocol: result.Protocol,
		Ready:    true,
	}, nil
}

// StopLocal performs the graceful drain through the control protocol and
// waits for the daemon process to exit. Stopping an absent daemon succeeds:
// stop is idempotent.
func StopLocal(stateDir string, wait time.Duration) error {
	if _, err := tryHealth(stateDir); err != nil {
		// No live daemon: nothing to drain, and stop must be idempotent.
		return nil
	}
	// The PID is recorded before the request lands: the drain clears the PID
	// file while the process is still flushing, so afterwards the file no
	// longer names the child that still has to exit.
	pid, pidErr := ReadPID(stateDir)
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	c, err := DialLocal(ctx, stateDir)
	if err != nil {
		// The daemon vanished between the probe and the dial: done.
		return nil
	}
	if _, err := c.Stop(ctx, int32(wait.Seconds())); err != nil {
		c.Close()
		return fmt.Errorf("daemon stop: %w", err)
	}
	c.Close()
	// The daemon replies before it finishes draining, and the endpoint stops
	// answering first: the counters flush, the engine closes, and only then
	// does the process exit. Waiting for the endpoint alone lets a caller that
	// removes the state directory — or starts a fresh daemon — race a live
	// child, so the exit is the receipt stop owes its caller.
	deadline := time.Now().Add(wait + 5*time.Second)
	if !pollUntil(deadline, func() bool { _, err := tryHealth(stateDir); return err != nil }) {
		return errors.New("daemon did not stop within its drain period")
	}
	if pidErr == nil && !pollUntil(deadline, func() bool { return !processAlive(pid) }) {
		return errors.New("daemon did not stop within its drain period")
	}
	return nil
}

// pollUntil polls cond until it holds or the deadline passes, and reports
// whether cond held in time.
func pollUntil(deadline time.Time, cond func() bool) bool {
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// StatisticsLocal reports the daemon's counters and gauges.
func StatisticsLocal(stateDir string) (*gotdv1.StatisticsReply, error) {
	if _, err := tryHealth(stateDir); err != nil {
		return nil, fmt.Errorf("no ready daemon at %s: %w", stateDir, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	c, err := DialLocal(ctx, stateDir)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	raw, err := c.Statistics(ctx)
	if err != nil {
		return nil, err
	}
	return raw, nil
}
