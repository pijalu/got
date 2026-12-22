// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/fetch"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/version"
)

// runDaemon dispatches `got daemon ...`.
func runDaemon(args []string) error {
	args = consumeLeadingVerbosity(args)
	if len(args) == 0 {
		_ = printCommandHelp(os.Stderr, "daemon")
		return errors.New("no daemon command given")
	}
	switch args[0] {
	case "start":
		return runDaemonStart(args[1:])
	case "stop":
		return runDaemonStop(args[1:])
	case "status":
		return runDaemonStatus(args[1:])
	case "statistics", "stats":
		return runDaemonStatistics(args[1:])
	case "repo":
		return runDaemonRepo(args[1:])
	case "jobs":
		return runDaemonJobs(args[1:])
	case "limits":
		return runDaemonLimits(args[1:])
	case "remote":
		return runDaemonRemote(args[1:])
	case "help", "-h", "--help":
		return printCommandHelp(os.Stdout, "daemon")
	default:
		return fmt.Errorf("unknown daemon command %q (want start, stop, status, statistics, repo, jobs, limits, remote)", args[0])
	}
}

// runDaemonRepo dispatches `got daemon repo ...` against the daemon the
// settings select: local IPC by default, the remote TLS endpoint when one is
// configured (§2). Remote `repo add` stays an administrator-only operation
// restricted to the configured source roots; the server enforces both.
func runDaemonRepo(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, "usage: got daemon repo add|list|show|remove|rescan ...\n")
		return errors.New("no repo command given")
	}
	fs := newFlagSet("daemon repo")
	remote := registerRemoteClientFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprint(os.Stderr, "usage: got daemon repo add|list|show|remove|rescan ...\n")
		return errors.New("no repo command given")
	}
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	ctx := context.Background()
	c, err := dialDaemon(ctx, settings, remote)
	if err != nil {
		return fmt.Errorf("connect to daemon (is it running? `got daemon start`): %w", err)
	}
	defer func() { _ = c.Close() }()

	sub := rest[0]
	subArgs := rest[1:]
	switch sub {
	case "add":
		return runDaemonRepoAdd(ctx, c, subArgs)
	case "list":
		return runDaemonRepoList(ctx, c, subArgs)
	case "show":
		return runDaemonRepoShow(ctx, c, subArgs)
	case "remove":
		return runDaemonRepoRemove(ctx, c, subArgs)
	case "rescan":
		return runDaemonRepoRescan(ctx, c, subArgs)
	default:
		return fmt.Errorf("unknown repo command %q (want add, list, show, remove, rescan)", sub)
	}
}

func runDaemonRepoAdd(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon repo add")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon repo add PATH")
	}
	reply, err := c.AddRepository(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	if reply.GetCode() != daemon.CodeOK() {
		return fmt.Errorf("repo add: %s", reply.GetMessage())
	}
	rec := reply.GetRepository()
	health := "enabled"
	if rec.GetDegraded() {
		health = "degraded: " + rec.GetLastError()
	}
	fmt.Printf("registered %s (%s, %s): %s\n", rec.GetRepositoryId(), rec.GetKind(), health, rec.GetSource())
	return nil
}

func runDaemonRepoList(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon repo list")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reply, err := c.ListRepositories(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reply.GetRepositories())
	}
	for _, rec := range reply.GetRepositories() {
		fmt.Printf("%s\t%s\t%s%s\n", rec.GetRepositoryId(), rec.GetKind(), rec.GetSource(), repoStateSuffix(rec))
	}
	return nil
}

// repoStateSuffix renders the degraded/disabled marker for one record.
func repoStateSuffix(rec *gotdv1.Repository) string {
	if rec.GetDegraded() {
		return " [degraded: " + rec.GetLastError() + "]"
	}
	if !rec.GetEnabled() {
		return " [disabled]"
	}
	return ""
}

func runDaemonRepoShow(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon repo show")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon repo show BEACON")
	}
	rec, err := c.ShowRepository(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rec)
	}
	fmt.Printf("beacon %s\n  uri:      %s\n  kind:     %s\n  source:   %s\n  enabled:  %t\n  degraded: %t\n",
		rec.GetRepositoryId(), rec.GetUri(), rec.GetKind(), rec.GetSource(), rec.GetEnabled(), rec.GetDegraded())
	if rec.GetLastError() != "" {
		fmt.Printf("  error:    %s\n", rec.GetLastError())
	}
	// A repository's own caps are part of its record, so they are reported with it:
	// an operator asking which repository is limited reads the number here instead
	// of guessing from the daemon's process-wide cap.
	if upload, download := rec.GetMaxUploadBytesPerSecond(), rec.GetMaxDownloadBytesPerSecond(); upload > 0 || download > 0 {
		caps := torrentx.Limits{UploadBytesPerSecond: upload, DownloadBytesPerSecond: download}
		fmt.Printf("  limits:   %s\n", caps)
	}
	return nil
}

func runDaemonRepoRemove(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon repo remove")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon repo remove BEACON")
	}
	reply, err := c.RemoveRepository(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	if reply.GetCode() != daemon.CodeOK() {
		return fmt.Errorf("repo remove: %s", reply.GetMessage())
	}
	fmt.Printf("unregistered %s (content on disk is untouched)\n", fs.Arg(0))
	return nil
}

func runDaemonRepoRescan(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon repo rescan")
	if err := fs.Parse(args); err != nil {
		return err
	}
	id := ""
	if fs.NArg() == 1 {
		id = fs.Arg(0)
	} else if fs.NArg() > 1 {
		return errors.New("usage: got daemon repo rescan [BEACON]")
	}
	reply, err := c.RescanRepository(ctx, id)
	if err != nil {
		return err
	}
	if reply.GetCode() != daemon.CodeOK() {
		return fmt.Errorf("repo rescan: %s", reply.GetMessage())
	}
	fmt.Println("rescan complete")
	return nil
}

// resolveDaemonSettings resolves the local daemon's settings and refuses an endpoint:
// `daemon start`/`stop` administer the host they execute on, so a remote endpoint is a
// usage error rather than a fork target.
func resolveDaemonSettings() (daemon.Settings, error) {
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return daemon.Settings{}, err
	}
	if settings.Endpoint != "" {
		return daemon.Settings{}, fmt.Errorf("GOT_DAEMON_ENDPOINT=%s names a remote daemon: `got daemon start` administers the local host, so unset the endpoint", settings.Endpoint)
	}
	return settings, nil
}

// resolveDaemonQoS resolves the bandwidth policy one `daemon start` serves: the
// flags and environment first, then the policy saved in the state root when the
// operator named no cap. It runs before any fork, so a mistyped cap is a usage error
// instead of a daemon started under the wrong cap.
func resolveDaemonQoS(stateDir string, qos *qosFlags) (torrentx.Limits, error) {
	limits, err := qos.limits.resolve()
	if err != nil {
		return torrentx.Limits{}, err
	}
	return daemon.ResolveQoS(stateDir, qos.explicit(), limits)
}

// runDaemonStart starts or reuses the local daemon. Remote listener flags
// (§2/§6) configure this host's opt-in remote control plane: they are
// forwarded to the detached child on its command line, because the child's
// environment is deliberately sanitized of remote settings. The network
// policy flags (§8.2) travel the same way: the resolved policy is what the
// detached daemon must actually serve.
func runDaemonStart(args []string) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("daemon start: %w", err)
		}
	}()
	fs := newFlagSet("daemon start")
	foreground := fs.Bool("foreground", false, "run in this terminal instead of detaching (service managers use this)")
	remote := registerRemoteServeFlags(fs)
	trackers := &trackerFlags{}
	trackers.register(fs)
	network := registerNetworkFlags(fs)
	qos := registerQoSFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	qos.capture(fs)
	overrides := network.overrides(fs)
	logx.Infof("daemon start requested; foreground=%t", *foreground)
	settings, err := resolveDaemonSettings()
	if err != nil {
		return err
	}
	// The bandwidth policy resolves before any fork: a mistyped cap or an
	// unreadable alt-speed window is a usage error, never a daemon started under
	// the wrong cap. A start that names no cap keeps the policy the last daemon
	// was re-limited to, because a cap an operator set and a restart forgot is
	// the failure this whole feature exists to prevent.
	limits, err := resolveDaemonQoS(settings.StateDir, qos)
	if err != nil {
		return err
	}
	cfg, wantsRemote, err := remote.serveConfig()
	if err != nil {
		return err
	}
	// Resolve before any fork: explicit input is fatal, while the default
	// list refreshes with cached/embedded fallback. The detached child uses
	// the fresh cache and the same forwarded flags.
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return err
	}
	selection, err := trackers.selection(context.Background(), cacheRoot)
	if err != nil {
		return err
	}
	if selection.Warning != nil {
		warnf("%v; using %s", selection.Warning, selection.Source)
	}
	trackerTiers := selection.Tiers
	if *foreground {
		return runDaemonForeground(settings, wantsRemote, cfg, trackerTiers, selection.Disabled, overrides, limits)
	}
	// The detached child re-runs `daemon start --foreground` with these args;
	// the raw values ride the command line the way remote flags do. An
	// env-only configuration needs no forwarding: GOT_TRACKERS is not one of
	// the variables the child environment drops.
	child := append(remote.childArgs(), trackers.childArgs()...)
	child = append(child, overrides.ChildArgs()...)
	// The caps ride the command line when the operator named them, and the
	// environment when they configured them there: GOT_MAX_* and GOT_ALT_SPEED_*
	// are not among the variables the child environment drops.
	child = append(child, qos.childArgs()...)
	result, err := daemon.StartDetached(settings.StateDir, 0, child...)
	if err != nil {
		return err
	}
	if result.AlreadyRunning {
		return reconcileRunningDaemon(settings.StateDir, wantsRemote, trackerTiers, selection.Disabled, overrides, limits, result)
	}
	fmt.Printf("daemon started: pid %d, version %s, protocol %d, state %s\n",
		result.PID, result.Version, result.Protocol, settings.StateDir)
	return nil
}

// runDaemonForeground serves the daemon in this terminal, with whatever
// remote listener, tracker set, and resolved network policy the flags
// configured. The policy is resolved against the state root here, so a
// foreground start obeys the same saved-policy precedence a detached one does.
func runDaemonForeground(settings daemon.Settings, wantsRemote bool, cfg daemon.RemoteAccess,
	trackerTiers [][]string, noTrackers bool, overrides daemon.PolicyOverrides,
	limits torrentx.Limits) error {
	policy, err := daemon.ResolveNetworkPolicy(settings.StateDir, overrides)
	if err != nil {
		return err
	}
	opts := []daemon.ServeOption{daemon.WithNetworkPolicy(policy), daemon.WithQoS(limits)}
	if wantsRemote {
		opts = append(opts, daemon.WithRemote(cfg))
	}
	if len(trackerTiers) > 0 {
		opts = append(opts, daemon.WithTrackers(trackerTiers))
	}
	if noTrackers {
		opts = append(opts, daemon.WithNoTrackers())
	}
	logx.Infof("daemon serving; version=%s state=%s network=%s (Ctrl+C drains and stops)",
		version.String(), settings.StateDir, policy.Describe())
	return daemon.Serve(context.Background(), settings.StateDir, opts...)
}

// reconcileRunningDaemon answers a `daemon start` that found a daemon already
// running: the flags must agree with the process on disk, and the caller is
// told the daemon is up. A daemon already answering may carry different
// remote, tracker, or network configuration: never silently accept flags the
// process ignores.
func reconcileRunningDaemon(stateDir string, wantsRemote bool, trackerTiers [][]string, noTrackers bool,
	overrides daemon.PolicyOverrides, limits torrentx.Limits, result daemon.StartResult) error {
	if err := daemon.CheckRemoteConfigMatches(stateDir, wantsRemote); err != nil {
		return err
	}
	if err := daemon.CheckTrackersMatch(stateDir, trackerTiers, noTrackers); err != nil {
		return err
	}
	if err := daemon.CheckNetworkPolicyMatches(stateDir, overrides); err != nil {
		return err
	}
	if err := daemon.CheckQoSMatch(stateDir, limits); err != nil {
		return err
	}
	fmt.Printf("daemon already running: pid %d, version %s, protocol %d\n",
		result.PID, result.Version, result.Protocol)
	return nil
}

// runDaemonStop performs the graceful drain. It is idempotent: stopping an
// absent daemon succeeds.
func runDaemonStop(args []string) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("daemon stop: %w", err)
		}
	}()
	fs := newFlagSet("daemon stop")
	if err := fs.Parse(args); err != nil {
		return err
	}
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	if settings.Endpoint != "" {
		return fmt.Errorf("GOT_DAEMON_ENDPOINT=%s names a remote daemon: `got daemon stop` administers the local host, so unset the endpoint", settings.Endpoint)
	}
	if err := daemon.StopLocal(settings.StateDir, 10*time.Second); err != nil {
		return err
	}
	fmt.Println("daemon stopped")
	return nil
}

// daemonStatusJSON mirrors the `--json` status document.
type daemonStatusJSON struct {
	Running    bool   `json:"running"`
	PID        int    `json:"pid"`
	Version    string `json:"version"`
	Protocol   int    `json:"protocol"`
	Endpoint   string `json:"endpoint"`
	Listen     string `json:"listen"`
	UptimeSecs int64  `json:"uptimeSeconds"`
	// SwarmAddrs are the advertised swarm addresses — what other machines
	// should be told. SwarmBindAddrs are the raw binds, diagnostics only
	// (bugs.md §8.3).
	SwarmAddrs          []string `json:"swarmAddrs"`
	SwarmBinds          []string `json:"swarmBindAddrs,omitempty"`
	SwarmReachability   string   `json:"swarmReachability,omitempty"`
	SwarmDiagnostic     string   `json:"swarmDiagnostic,omitempty"`
	RelayEndpoint       string   `json:"relayEndpoint,omitempty"`
	RelayConnected      bool     `json:"relayConnected,omitempty"`
	RelayRegistered     int      `json:"relayRegisteredHashes,omitempty"`
	RelayRouteConflicts int      `json:"relayRouteConflicts,omitempty"`
	// LocalDiscovery is reported without omitempty: "off" is the answer to
	// "why did no LAN peer appear", so the document always carries it.
	LocalDiscovery bool `json:"localDiscovery"`
	// SuperSeeding is reported without omitempty for the same reason: "off" is
	// the answer to "why is the publisher uploading every piece to every peer".
	SuperSeeding bool `json:"superSeeding"`
	// WebseedListen is the opt-in publisher webseed origin, reported without
	// omitempty so "off" is visible: it answers "can a consumer read this
	// publication over HTTP" (P5 of the reachability plan).
	WebseedListen string `json:"webseedListen"`
	// MetricsListen is the opt-in Prometheus text-format scrape endpoint,
	// reported without omitempty so "off" is visible: it answers "where do I
	// scrape this daemon".
	MetricsListen string `json:"metricsListen"`
	// Torrents is each mounted torrent's piece progress and live peers, the same
	// detail the status reply carries. Omitted when nothing is mounted, which is
	// the ordinary state of an idle daemon.
	Torrents []*gotdv1.TorrentProgress `json:"torrents,omitempty"`
	// BannedPeerIPs are the peer addresses the torrent client banned for
	// serving bytes that failed a piece hash. Omitted when empty, which is the
	// ordinary state: only a peer that served bad bytes produces one.
	BannedPeerIPs []string `json:"bannedPeerIps,omitempty"`
	// Encryption is the BitTorrent header obfuscation policy in force — prefer,
	// require, or disable. Reported without omitempty: it answers "are this
	// daemon's handshakes obfuscated", and even an operator who never set
	// --encryption is running under the default posture.
	Encryption   string   `json:"encryption"`
	Trackers     []string `json:"trackers,omitempty"`
	NoTrackers   bool     `json:"noTrackers,omitempty"`
	StateDir     string   `json:"stateDir,omitempty"`
	LastKnownPID int      `json:"lastKnownPid,omitempty"`
	LastError    string   `json:"lastError,omitempty"`
}

// webseedPathPrefix is the route the publisher's webseed origin serves, printed
// by status so an operator can hand the URL to a consumer without guessing.
const webseedPathPrefix = "/webseed/"

// runDaemonStatus reports liveness without requiring a decision about it.
// With a remote endpoint it asks that daemon; otherwise it probes the local
// state root and reports its diagnostic PID file when nothing answers.
func runDaemonStatus(args []string) error {
	fs := newFlagSet("daemon status")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	remote := registerRemoteClientFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	if settings.IsRemote() {
		return remoteDaemonStatus(context.Background(), settings, remote, *asJSON)
	}
	st := withSwarmDiagnostics(localDaemonStatus(settings.StateDir))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(st)
	}
	printDaemonStatusText(settings.StateDir, st)
	return nil
}

// localDaemonStatus probes a local state root and reads its daemon.json: the
// tracker set is configuration persisted on disk, not an RPC, so it reports
// even while the daemon is down (§6). A down daemon leaves the diagnostic PID
// file the status text shows.
func localDaemonStatus(stateDir string) daemonStatusJSON {
	st := daemonStatusJSON{StateDir: stateDir}
	if cfg, cfgErr := daemon.LoadConfig(stateDir); cfgErr == nil {
		st.Trackers = flattenTrackerTiers(cfg.Trackers)
		st.NoTrackers = cfg.NoTrackers
	}
	health, err := daemon.Probe(stateDir)
	if err != nil {
		// Not running (or unhealthy): report the diagnostic PID file if any.
		if pid, perr := daemon.ReadPID(stateDir); perr == nil {
			st.LastKnownPID = pid
			st.LastError = "not running"
		} else {
			st.LastError = "not running (no state on disk)"
		}
		return st
	}
	st.Running = true
	st.PID = health.PID
	st.Version = health.Version
	st.Protocol = health.Protocol
	if health.Listen != "" {
		st.Listen = health.Listen
	} else {
		st.Listen = "local"
	}
	st.UptimeSecs = health.UptimeSeconds
	st.SwarmAddrs = health.SwarmAddrs
	st.SwarmBinds = health.SwarmBindAddrs
	st.RelayEndpoint = health.RelayEndpoint
	st.RelayConnected = health.RelayConnected
	st.RelayRegistered = health.RelayRegistered
	st.RelayRouteConflicts = health.RelayRouteConflicts
	st.LocalDiscovery = health.LocalDiscovery
	st.SuperSeeding = health.SuperSeeding
	st.WebseedListen = health.WebseedListen
	st.MetricsListen = health.MetricsListen
	st.Encryption = health.Encryption
	st.Torrents = health.Torrents
	st.BannedPeerIPs = health.BannedPeerIPs
	return st
}

// printDaemonStatusText renders the human form of a local status.
func printDaemonStatusText(stateDir string, st daemonStatusJSON) {
	st = withSwarmDiagnostics(st)
	if !st.Running {
		fmt.Printf("daemon not running (state %s)\n", stateDir)
		return
	}
	fmt.Printf("daemon running: pid %d, version %s, protocol %d, uptime %ds\n",
		st.PID, st.Version, st.Protocol, st.UptimeSecs)
	if st.NoTrackers {
		fmt.Println("trackers: disabled")
	} else if len(st.Trackers) > 0 {
		fmt.Printf("trackers: %s\n", strings.Join(st.Trackers, ", "))
	}
	if st.Listen != "" && st.Listen != "local" {
		fmt.Printf("remote control: listening on %s\n", st.Listen)
	}
	printDaemonSwarmText(st)
}

func printDaemonSwarmText(st daemonStatusJSON) {
	if st.RelayEndpoint != "" {
		fmt.Printf("got-relay: %s; connected %t; registered routes %d\n", st.RelayEndpoint, st.RelayConnected, st.RelayRegistered)
	}
	if st.RelayRouteConflicts > 0 {
		fmt.Printf("got-relay route conflict: %d route(s) held by another publisher session; retrying with backoff (relay operator may pass -allow-shared-routes to allow sharing)\n", st.RelayRouteConflicts)
	}
	if len(st.SwarmAddrs) > 0 {
		fmt.Printf("swarm: announced at %s\n", describeAdvertised(st.SwarmAddrs))
	} else if len(st.SwarmBinds) > 0 {
		fmt.Printf("swarm: bound at %s with no dialable address; discovery-only\n", strings.Join(st.SwarmBinds, ", "))
	}
	if st.LocalDiscovery {
		fmt.Println("lsd: on (BEP 14 multicast; LAN peers only, not private torrents)")
	} else {
		fmt.Println("lsd: off")
	}
	if st.SuperSeeding {
		fmt.Println("super-seed: on (BEP 16 initial seeder; each piece uploaded about once, slower in a small swarm)")
	} else {
		fmt.Println("super-seed: off")
	}
	if st.WebseedListen != "" {
		fmt.Printf("webseed: serving staged artifacts at http://%s%s (range requests; opt-in)\n",
			st.WebseedListen, webseedPathPrefix)
	} else {
		fmt.Println("webseed: off")
	}
	if st.MetricsListen != "" {
		fmt.Printf("metrics: serving Prometheus text format at http://%s/metrics (opt-in)\n",
			st.MetricsListen)
	} else {
		fmt.Println("metrics: off")
	}
	if len(st.BannedPeerIPs) > 0 {
		fmt.Printf("banned peer IPs: %s (served bytes that failed a piece hash; in memory, cleared on restart)\n",
			strings.Join(st.BannedPeerIPs, ", "))
	}
	printEncryptionText(st.Encryption)
	printDaemonTorrentsText(st)
	if st.SwarmDiagnostic != "" {
		fmt.Printf("swarm reachability: %s; %s\n", st.SwarmReachability, st.SwarmDiagnostic)
	}
}

func withSwarmDiagnostics(st daemonStatusJSON) daemonStatusJSON {
	if !st.Running || (len(st.SwarmAddrs) == 0 && len(st.SwarmBinds) == 0) {
		return st
	}
	st.SwarmReachability = ""
	st.SwarmDiagnostic = ""
	loopbackOnly := len(st.SwarmAddrs) > 0
	if len(st.SwarmAddrs) == 0 {
		loopbackOnly = len(st.SwarmBinds) > 0
		for _, bind := range st.SwarmBinds {
			if !loopbackAdvertised(bind) {
				loopbackOnly = false
			}
		}
	}
	for _, addr := range st.SwarmAddrs {
		if addrScope(addr) == "public" {
			st.SwarmReachability = "public"
			st.SwarmDiagnostic = ""
			return st
		}
		if !loopbackAdvertised(addr) {
			loopbackOnly = false
		}
	}
	if loopbackOnly {
		st.SwarmReachability = "loopback-only"
		return st
	}
	st.SwarmReachability = "private-only"
	st.SwarmDiagnostic = "forward the swarm TCP/UDP port to this host; if automatic router mapping is unavailable, configure the forward and pin --advertise or GOT_ADVERTISE=<public-host>:<external-port>"
	return st
}

func loopbackAdvertised(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// describeAdvertised renders the announced addresses with their reach scope:
// a public address has a publicly routed socket (a proven router mapping, an
// explicit public bind, or an operator pin); a private one reaches only a local
// network and says so, because "announced at 192.168.x.x" that reads like Internet
// seeding is exactly the lie item 8 exists to kill.
func describeAdvertised(addrs []string) string {
	parts := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		parts = append(parts, fmt.Sprintf("%s (%s)", addr, addrScope(addr)))
	}
	return strings.Join(parts, ", ")
}

// addrScope classifies one advertised address. Hostnames are trusted as
// public — an operator who pinned a name said so. A private, loopback, or
// link-local IP is labeled private; any other global unicast is public.
func addrScope(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 {
			return "private"
		}
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return "private"
		}
		if ip.IsGlobalUnicast() {
			return "public"
		}
		return "private"
	}
	return "public"
}

// remoteDaemonStatus renders `got daemon status` against the endpoint the
// settings select. Errors name the endpoint, never the credential material.
func remoteDaemonStatus(ctx context.Context, settings daemon.Settings, remote remoteClientFlags, asJSON bool) error {
	c, err := dialDaemon(ctx, settings, remote)
	if err != nil {
		return fmt.Errorf("remote daemon at %s: %w", settings.Endpoint, err)
	}
	defer func() { _ = c.Close() }()
	st, err := c.Status(ctx)
	if err != nil {
		return fmt.Errorf("remote daemon at %s: %w", settings.Endpoint, err)
	}
	doc := daemonStatusJSON{
		Running:             st.GetRunning(),
		PID:                 int(st.GetPid()),
		Version:             st.GetVersion(),
		Protocol:            int(daemon.ProtocolVersion),
		Endpoint:            settings.Endpoint,
		Listen:              st.GetListen(),
		UptimeSecs:          st.GetUptimeSeconds(),
		SwarmAddrs:          st.GetSwarmAddrs(),
		SwarmBinds:          st.GetSwarmBindAddrs(),
		RelayEndpoint:       st.GetRelayEndpoint(),
		RelayConnected:      st.GetRelayConnected(),
		RelayRegistered:     int(st.GetRelayRegisteredHashes()),
		RelayRouteConflicts: int(st.GetRelayRouteConflicts()),
		LocalDiscovery:      st.GetLocalDiscovery(),
		SuperSeeding:        st.GetSuperSeeding(),
		WebseedListen:       st.GetWebseedListen(),
		MetricsListen:       st.GetMetricsListen(),
		Torrents:            st.GetTorrents(),
		BannedPeerIPs:       st.GetBannedPeerIps(),
	}
	doc = withSwarmDiagnostics(doc)
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(doc)
	}
	if !doc.Running {
		fmt.Printf("remote daemon at %s: not running\n", settings.Endpoint)
		return nil
	}
	fmt.Printf("remote daemon at %s: pid %d, version %s, protocol %d, uptime %ds\n",
		settings.Endpoint, doc.PID, doc.Version, doc.Protocol, doc.UptimeSecs)
	if doc.Listen != "" {
		fmt.Printf("listening on %s\n", doc.Listen)
	}
	printDaemonSwarmText(doc)
	return nil
}

// runDaemonStatistics prints the counters and gauges.
func runDaemonStatistics(args []string) error {
	fs := newFlagSet("daemon statistics")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	remote := registerRemoteClientFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	if settings.IsRemote() {
		return remoteDaemonStatistics(context.Background(), settings, remote, *asJSON)
	}
	stats, err := daemon.StatisticsLocal(settings.StateDir)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(daemonStatisticsJSON(stats, true))
	}
	printDaemonStatistics(stats)
	return nil
}

// remoteDaemonStatistics renders the counters of the endpoint the settings
// select.
func remoteDaemonStatistics(ctx context.Context, settings daemon.Settings, remote remoteClientFlags, asJSON bool) error {
	c, err := dialDaemon(ctx, settings, remote)
	if err != nil {
		return fmt.Errorf("remote daemon at %s: %w", settings.Endpoint, err)
	}
	defer func() { _ = c.Close() }()
	raw, err := c.Statistics(ctx)
	if err != nil {
		return fmt.Errorf("remote daemon at %s: %w", settings.Endpoint, err)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(daemonStatisticsJSON(raw, false))
	}
	fmt.Printf("remote daemon at %s:\n", settings.Endpoint)
	printDaemonStatistics(raw)
	return nil
}
