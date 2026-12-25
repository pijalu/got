// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package daemon implements the got control daemon: a long-lived ordinary
// peer that owns seeding and transfer lifecycle for every repository got
// knows. It is not a repository authority, tracker, or central index; the
// public swarm remains read-only outside the separately authorized
// receive-pack extension.
//
// The local server is started automatically (detached re-execution of the
// same binary) and has no idle shutdown; a remote server is always started
// explicitly by its operator with the normal CLI. See docs/archive/plan/daemon.md.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/anacrolix/torrent/iplist"
	"github.com/pijalu/got/internal/fetch"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/transfer"
	"github.com/pijalu/got/internal/version"
)

// maxRecvMsgBytes bounds one control message. Control messages are small by
// design: pack and mirror bytes never cross gRPC.
const maxRecvMsgBytes = 1 << 20

// maxConcurrentStreams bounds simultaneous client streams per server.
const maxConcurrentStreams = 64

// maxStopGraceSeconds bounds the graceful-drain grace period.
const maxStopGraceSeconds = 60

// defaultStopGraceSeconds is the drain period used when the caller does not
// name one (signals, unbounded Stop requests).
const defaultStopGraceSeconds = 10

// Serve runs the foreground daemon until a graceful drain completes: a Stop
// RPC, SIGINT/SIGTERM, or context cancellation. It binds the control
// endpoint, owns the shared transfer engine, recovers state (registry, seed
// sources), writes daemon.json/daemon.pid, and only then answers health.
// Startup failures return an error and leave no endpoint or PID file behind.
func Serve(ctx context.Context, root string, opts ...ServeOption) error {
	l, err := PrepareState(root)
	if err != nil {
		return err
	}
	listener, removeEndpoint, err := localListener(root)
	if err != nil {
		// A live daemon owns the endpoint; say so instead of a raw bind error.
		if _, herr := tryHealth(root); herr == nil {
			return fmt.Errorf("control endpoint %s is in use: a daemon is already running (`got daemon status`)", l.Socket)
		}
		return fmt.Errorf("bind control endpoint %s: %w", l.Socket, err)
	}
	srv, err := newServer(root, opts...)
	if err != nil {
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	closeRemote, err := openRemoteIfConfigured(srv, opts)
	if err != nil {
		_ = srv.engine.Close()
		_ = srv.discovery.Close()
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	defer closeRemote()
	// The webseed origin binds after the remote plane and before the daemon
	// reports ready, so a named origin that cannot bind fails startup instead
	// of leaving a publisher that promises an origin it does not serve.
	if err := openWebseedIfConfigured(srv); err != nil {
		_ = srv.webseed.Close()
		_ = srv.engine.Close()
		_ = srv.discovery.Close()
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	defer func() { _ = srv.webseed.Close() }()
	// The metrics endpoint binds under the same rule: a named scrape target
	// that cannot bind fails startup instead of quietly not existing.
	if err := openMetricsIfConfigured(srv); err != nil {
		_ = srv.metrics.Close()
		_ = srv.webseed.Close()
		_ = srv.engine.Close()
		_ = srv.discovery.Close()
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	defer func() { _ = srv.metrics.Close() }()
	return serveUntilStopped(ctx, root, srv, listener, removeEndpoint)
}

// openRemoteIfConfigured opens the explicit opt-in remote listener (§6). It
// serves the same Daemon implementation but through TLS with the Basic
// interceptors, a bounded connection count, and handshake deadlines. It
// binds before the daemon is ready, so a failed remote setup fails the whole
// startup: a daemon that promised remote access must not silently start
// without it. The returned closer releases the listener.
func openRemoteIfConfigured(srv *server, opts []ServeOption) (func(), error) {
	resolved := serveOptions(opts)
	if resolved.remote == nil {
		return func() {}, nil
	}
	r := *resolved.remote
	if err := r.Validate(); err != nil {
		return nil, fmt.Errorf("remote access: %w", err)
	}
	rgs, rln, actual, closeRemote, rerr := openRemoteListener(r, srv)
	if rerr != nil {
		return nil, fmt.Errorf("remote listener: %w", rerr)
	}
	srv.remoteListen = actual
	srv.remoteGS, srv.remoteLn = rgs, rln
	return closeRemote, nil
}

// serveUntilStopped runs both control planes until a stop request, a signal,
// or a listener failure, then drains and releases the endpoint.
func serveUntilStopped(ctx context.Context, root string, srv *server, listener net.Listener, removeEndpoint func()) error {
	if err := srv.recoverState(); err != nil {
		_ = srv.engine.Close()
		_ = srv.discovery.Close()
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	if err := srv.persist(); err != nil {
		_ = srv.engine.Close()
		_ = srv.discovery.Close()
		_ = listener.Close()
		removeEndpoint()
		return err
	}
	stopWorkers := startWorkers(srv, ctx)
	defer stopWorkers()

	grpcServer := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxRecvMsgBytes),
		grpc.MaxConcurrentStreams(maxConcurrentStreams),
	)
	gotdv1.RegisterDaemonServer(grpcServer, srv)
	// Local receive-pack: the local plane serves the host's own publisher
	// repositories; the trust boundary is the local IPC endpoint, exactly
	// like every other control RPC (§12.1).
	gotdv1.RegisterPublisherServer(grpcServer, srv)
	srv.stopCh = make(chan int, 1)

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcServer.Serve(listener) }()
	if srv.remoteGS != nil {
		go func() { serveErr <- srv.remoteGS.Serve(srv.remoteLn) }()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	stopping := false
	for !stopping {
		select {
		case grace := <-srv.stopCh:
			stopping = true
			drain(grpcServer, grace)
			drain(srv.remoteGS, grace)
		case <-sigCh:
			stopping = true
			drain(grpcServer, defaultStopGraceSeconds)
			drain(srv.remoteGS, defaultStopGraceSeconds)
		case <-ctx.Done():
			stopping = true
			drain(grpcServer, defaultStopGraceSeconds)
			drain(srv.remoteGS, defaultStopGraceSeconds)
		case err := <-serveErr:
			// The listener died beneath us; fall through to cleanup.
			_ = err
			stopping = true
		}
	}

	// Stop and join jobs and watchers before closing webseed, counters, and the
	// engine; the deferred stopWorkers above is an idempotent backstop.
	stopWorkers()

	_ = listener.Close()
	removeEndpoint()
	// The webseed origin stops before the counters flush: an HTTP read in
	// flight is an upload, and it must not outlive the numbers that count it.
	webseedErr := srv.webseed.Close()
	// The scrape endpoint stops first: a scrape reads the same numbers the
	// counters flush is about to write.
	metricsErr := srv.metrics.Close()
	// The counters flush lands before the engine closes: after Close the
	// live deltas are gone. The engine is closed last, after the control
	// plane stopped asking it to do work: a drain stops announcing new work
	// before torrents close (§5).
	flushErr := srv.flushCounters()
	closeErr := srv.engine.Close()
	// Discovery closes last: the engine's announce stop-funcs run during its
	// own Close, and nothing may advertise through a socket that is gone.
	discErr := srv.discovery.Close()
	return errors.Join(closeErr, flushErr, discErr, webseedErr, metricsErr, ClearPID(root))
}

// countersFlushInterval bounds how much a hard crash can lose of the
// cumulative byte counters.
const countersFlushInterval = 30 * time.Second

// startWorkers launches the job dispatcher, source-ref watcher, and counters
// flusher. The returned idempotent stop function cancels and joins the job
// dispatcher, running job bodies, and source watcher so none can write through
// an engine that is already closing.
func startWorkers(srv *server, ctx context.Context) func() {
	jobCtx, stopJobs := context.WithCancel(ctx)
	jobsDone := make(chan struct{})
	go func() {
		defer close(jobsDone)
		srv.jobs.Serve(jobCtx)
	}()
	flushDone := make(chan struct{})
	go flushCountersLoop(srv, ctx, flushDone)
	sourcesDone := make(chan struct{})
	go func() {
		defer close(sourcesDone)
		srv.watchSources(jobCtx)
	}()
	// The name-item refresh runs on the jobs context, so a drain stops it
	// with everything else and a dark DHT never delays shutdown (§8.6).
	if srv.names != nil {
		go srv.names.run(jobCtx)
		// Recovery leaves the durable signed names to be republished here, so a
		// slow DHT put delays the names, never the control plane's readiness.
		go srv.reconcileNamesContext(jobCtx)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			stopJobs()
			<-jobsDone
			srv.jobs.wait()
			<-sourcesDone
			close(flushDone)
		})
	}
}

// flushCountersLoop rewrites counters.json periodically. It reports nothing:
// a failed flush is retried on the next tick and at the drain.
func flushCountersLoop(srv *server, ctx context.Context, done <-chan struct{}) {
	ticker := time.NewTicker(countersFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			_ = srv.flushCounters()
		}
	}
}

// drain stops accepting new calls and waits for active calls to finish
// within the bounded grace period, then forces the rest. M20 has no active
// transfer jobs, so the bound is the safety net for slow clients only.
func drain(gs *grpc.Server, graceSeconds int) {
	if gs == nil {
		return
	}
	if graceSeconds <= 0 || graceSeconds > maxStopGraceSeconds {
		graceSeconds = defaultStopGraceSeconds
	}
	done := make(chan struct{})
	go func() {
		gs.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Duration(graceSeconds) * time.Second):
		gs.Stop()
	}
}

// server implements gotdv1.DaemonServer for one foreground daemon.
type server struct {
	gotdv1.UnimplementedDaemonServer
	gotdv1.UnimplementedPublisherServer

	root     string
	start    time.Time
	stopCh   chan int
	mu       sync.Mutex
	stopping bool

	// engine owns every torrent this daemon serves; reg is the durable
	// registry of the sources those torrents come from.
	engine *transfer.Engine
	reg    *Registry
	// jobs schedules pull/publish work (§9): bounded active and queued work
	// with reconnectable progress streams.
	jobs *jobManager
	// seedMu guards seeds; seeds maps a record ID to the metainfos the
	// engine currently serves for that record.
	seedMu sync.Mutex
	seeds  map[string][][]byte
	// network is the resolved swarm/DHT/announce policy this daemon serves;
	// it is persisted in daemon.json so later starts and handoffs can
	// compare against what is actually in force (§8.2).
	network NetworkPolicy
	// qosMu guards qos, the bandwidth policy in force: the caps the peer's
	// limiters hold and the alt-speed window (qos.go). It is persisted in
	// daemon.json, so a daemon re-limited over the control API comes back
	// re-limited after a restart.
	qosMu sync.Mutex
	qos   torrentx.Limits
	// cacheRoot is the owned local cache root: the engine's own download
	// directory is its chunk directory.
	cacheRoot string
	// trackers are the operator-configured announce tiers (daemon start
	// --tracker): merged into every torrent the engine mounts and recorded in
	// daemon.json so status can show what is in force.
	trackers   [][]string
	noTrackers bool
	// countersPath and the counters base are the restart-persistent byte
	// counters (counters.json); live deltas come from the engine. The base
	// is loaded once at startup and guarded by mu afterwards.
	countersPath string
	countersUp   int64
	countersDown int64
	// remoteListen is the remote endpoint this daemon serves, or empty when
	// remote access is disabled. Status and daemon.json report it (§8).
	remoteListen string
	remoteGS     *grpc.Server
	remoteLn     net.Listener
	// pushSems bounds concurrent receive-pack sessions per repository and
	// globally (§12.2).
	pushSems *pushSessions
	// pushPolicy is the resolved receive-pack write policy (§12.1).
	pushPolicy pushPolicy
	// pushLockWait bounds the wait for the per-repository update lock before
	// a push is refused (§12.3 step 4). Tests shrink it to keep refusals fast.
	pushLockWait time.Duration
	// finalizeHook, when set, fails the finalize phase of one push: recovery
	// tests use it to crash a session exactly past the commit point. Test-only.
	finalizeHook func() error
	// discovery is the daemon-owned DHT node and its announcer; nil when the
	// policy runs discovery-off. It closes after the engine drained.
	discovery *discovery
	// names maintains the publisher records' signed name items against the
	// discovery node; nil when there is no node (offline) or no publishers.
	names *namePublisher
	// webseed is the opt-in publisher webseed origin serving the staging
	// directory; nil when the operator did not name one (§6 P5). It is
	// independent of the swarm: closing it stops HTTP reads only.
	webseed *webseedServer
	// metrics is the opt-in Prometheus text-format scrape endpoint; nil when
	// the operator did not name one. It reads state, never owns it, so closing
	// it stops scrapes only.
	metrics *metricsServer
}

// serveOpts is the resolved Serve configuration; tests override pieces of it.
type serveOpts struct {
	cacheRoot  string
	remote     *RemoteAccess
	push       *pushPolicy
	trackers   [][]string
	noTrackers bool
	// announcer is the DHT peer announcer injected into the transfer engine.
	// A nil announcer keeps the engine out of peer discovery, which is the
	// pre-item-8 behavior the handoff tests red-flagged.
	announcer swarm.Announcer
	// announceInterval overrides the announce refresh cadence; zero keeps the
	// swarm default. Tests inject a short cadence to bound runtime.
	announceInterval time.Duration
	// network is the resolved swarm/DHT/announce policy; nil keeps the
	// loopback default the package's own tests rely on.
	network *NetworkPolicy
	// natMapper replaces the transfer engine's default UPnP router mapping.
	// nil keeps the production mapper for public wildcard peers; tests
	// inject fakes when they must control the advertise ladder.
	natMapper torrentx.NATMapper
	// discoveryOpener builds the daemon-owned DHT node from the resolved
	// policy. The zero value is openDiscovery; tests inject fakes so wiring,
	// ownership, and failure handling are provable without real sockets.
	discoveryOpener func(NetworkPolicy) (*discovery, error)
	// itemRefreshInterval pins the signed name-item cadence. Zero keeps the
	// default, or GOT_DHT_ITEM_REFRESH when the caller resolved one.
	itemRefreshInterval time.Duration
	// qos is the bandwidth policy the daemon seeds under (issue #131). The zero
	// value caps nothing, which is the unlimited engine a daemon with no QoS
	// configuration runs.
	qos torrentx.Limits
}

// ServeOption adjusts one daemon startup.
type ServeOption func(*serveOpts)

// WithRemote enables the remote TLS listener (docs/archive/plan/daemon.md §6). The
// configuration must be complete; Serve refuses to start a partial one.
func WithRemote(cfg RemoteAccess) ServeOption {
	return func(o *serveOpts) { o.remote = &cfg }
}

// WithCacheRoot pins the daemon's cache root instead of resolving the user's
// default. Tests use it for isolation.
func WithCacheRoot(dir string) ServeOption {
	return func(o *serveOpts) { o.cacheRoot = dir }
}

// WithPushPolicy pins the receive-pack write policy (§12.1): namespaces are
// always the published ones, and an operator may only loosen deletes and
// non-fast-forward updates or tighten the pack bound. Tests use it to pin a
// small pack bound.
func WithPushPolicy(policy pushPolicy) ServeOption {
	return func(o *serveOpts) { o.push = &policy }
}

// WithTrackers pins the announce URL tiers (BEP 12) the daemon merges into
// every torrent it mounts. Empty keeps the daemon trackerless; the URLs have
// been validated by the caller (the CLI flag path).
func WithTrackers(trackers [][]string) ServeOption {
	return func(o *serveOpts) { o.trackers = trackers }
}

// WithNoTrackers disables every tracker carrier without disabling DHT.
func WithNoTrackers() ServeOption {
	return func(o *serveOpts) { o.noTrackers = true }
}

// WithAnnouncer injects the DHT peer announcer the transfer engine must use for
// every seed it holds, including the ones recovery re-seeds at startup. The
// daemon owns the discovery lifecycle around it; the engine only borrows the
// announcer interface. A nil announcer (the zero value) keeps the engine out of
// peer discovery entirely.
func WithAnnouncer(announcer swarm.Announcer) ServeOption {
	return func(o *serveOpts) { o.announcer = announcer }
}

// WithNATMapper replaces the router-mapping owner the public wildcard peer
// uses to prove the edge it advertises. Zero value keeps the production UPnP
// mapper; tests inject fakes to pin the advertise ladder without touching a
// router.
func WithNATMapper(mapper torrentx.NATMapper) ServeOption {
	return func(o *serveOpts) { o.natMapper = mapper }
}

// WithAnnounceInterval pins the announce refresh cadence. Zero keeps the swarm
// default. Tests inject a short cadence so discovery-lifecycle coverage does
// not wait half an hour.
func WithAnnounceInterval(interval time.Duration) ServeOption {
	return func(o *serveOpts) { o.announceInterval = interval }
}

// WithNetworkPolicy pins the daemon's swarm/DHT/announce policy. The CLI and
// the automatic handoff resolve the operator's effective policy and pass it
// here; the zero default (no policy) keeps the loopback engine that library
// tests use. Production never starts without a policy: every CLI path that
// calls Serve resolves one first.
func WithNetworkPolicy(policy NetworkPolicy) ServeOption {
	return func(o *serveOpts) { o.network = &policy }
}

// startDiscovery opens the discovery node the network policy asks for and
// returns it with the announcer the engine should use. An announcer the caller
// injected wins over opening one: tests and callers that brought their own node
// keep it.
func startDiscovery(network NetworkPolicy, o serveOpts) (*discovery, swarm.Announcer, error) {
	openDiscoveryNode := o.discoveryOpener
	if openDiscoveryNode == nil {
		openDiscoveryNode = openDiscovery
	}
	announcer := o.announcer
	if announcer != nil || network.DHT != DHTOn {
		return nil, announcer, nil
	}
	disc, err := openDiscoveryNode(network)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", errDiscoveryUnavailable, err)
	}
	if disc != nil {
		announcer = disc.announcer
	}
	return disc, announcer, nil
}

// loadBlocklist reads the daemon's --blocklist file into a ranger. An empty
// path is no blocklist at all; a named path that cannot be read or parsed is a
// start-up error rather than an unlisted daemon.
func loadBlocklist(path string) (iplist.Ranger, error) {
	if path == "" {
		return nil, nil
	}
	list, err := torrentx.LoadBlocklist(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadNetworkPolicy, err)
	}
	return list, nil
}

// engineTransferConfig maps the daemon's resolved network policy and serve
// options onto the shared transfer engine configuration.
func engineTransferConfig(network NetworkPolicy, cacheRoot string, o serveOpts, announcer swarm.Announcer, blocklist iplist.Ranger) transfer.Config {
	return transfer.Config{
		DataDir:          fetch.ChunkDir(cacheRoot),
		ListenAddr:       network.Listen,
		Public:           network.Public(),
		Limits:           o.qos,
		Trackers:         o.trackers,
		NoTrackers:       o.noTrackers,
		NoAnnounce:       network.NoAnnounce,
		Announcer:        announcer,
		AnnounceInterval: o.announceInterval,
		NATMapper:        o.natMapper,
		Advertise:        network.Advertise,
		RelayEndpoint:    network.RelayEndpoint,
		RelayKeyFile:     network.RelayKeyFile,
		RelayCertPin:     network.RelayCertPin,
		RelayAuto:        network.RelayAuto,
		RelayBootstrap:   network.Bootstrap,
		LocalDiscovery:   network.LocalDiscovery,
		SuperSeed:        network.SuperSeed,
		Encryption:       network.EncryptionPolicy(),
		IPBlocklist:      blocklist,
	}
}

// newServer builds the server with its transfer engine. The engine's socket
// is open before recoverState runs, so recovery can seed immediately.
func newServer(root string, opts ...ServeOption) (*server, error) {
	o := serveOpts{}
	for _, opt := range opts {
		opt(&o)
	}
	cacheRoot := o.cacheRoot
	if cacheRoot == "" {
		var err error
		cacheRoot, err = fetch.DefaultCacheRoot()
		if err != nil {
			return nil, fmt.Errorf("resolve cache root: %w", err)
		}
	}
	network := NetworkPolicy{Profile: ProfileLoopback, Listen: "127.0.0.1:0", DHT: DHTOff}
	if o.network != nil {
		network = *o.network
	}
	if err := network.Validate(); err != nil {
		return nil, err
	}
	// The daemon owns discovery around the engine: the node opens first so a
	// seed can announce from birth, and an injected announcer (tests, or a
	// caller that brought its own node) takes precedence over opening one.
	disc, announcer, err := startDiscovery(network, o)
	if err != nil {
		return nil, err
	}
	// The operator's blocklist is read before the engine opens its socket: a
	// refusal list that failed to load must not become a daemon that silently
	// accepts everyone it was told to refuse.
	blocklist, err := loadBlocklist(network.Blocklist)
	if err != nil {
		return nil, err
	}
	engine, err := transfer.New(engineTransferConfig(network, cacheRoot, o, announcer, blocklist))
	if err != nil {
		// A half-built daemon owns nothing it cannot release: the node opened
		// above dies with the engine that failed to start.
		_ = disc.Close()
		return nil, fmt.Errorf("start transfer engine: %w", err)
	}
	// The alt-speed window is armed with the engine, so a daemon started inside
	// the reduced window serves reduced from its first byte instead of at the
	// full cap until the first tick.
	if err := engine.SetAltSpeed(o.qos.AltSpeed); err != nil {
		_ = engine.Close()
		_ = disc.Close()
		return nil, fmt.Errorf("%w: %v", ErrBadQoSPolicy, err)
	}
	countersPath := NewLayout(root).Counters
	baseUp, baseDown, _ := loadCounters(countersPath)
	return &server{
		root:         root,
		start:        time.Now(),
		engine:       engine,
		jobs:         newJobManager(defaultJobLimits),
		seeds:        make(map[string][][]byte),
		cacheRoot:    cacheRoot,
		trackers:     o.trackers,
		noTrackers:   o.noTrackers,
		countersPath: countersPath,
		countersUp:   baseUp,
		countersDown: baseDown,
		network:      network,
		qos:          o.qos,
		discovery:    disc,
		names:        newNamePublisherFor(disc, o.itemRefreshInterval, engine.AdvertiseAddrsFor),
		pushSems:     newPushSessions(),
		pushPolicy:   mergePushPolicy(o.push),
		pushLockWait: pushLockWait,
	}, nil
}

// mergePushPolicy clamps the configured policy onto the defaults: bounds can
// only shrink, and the deny flags carry through untouched.
func mergePushPolicy(cfg *pushPolicy) pushPolicy {
	policy := defaultPushPolicy()
	if cfg == nil {
		return policy
	}
	policy.AllowDeletes = cfg.AllowDeletes
	policy.AllowNonFastForward = cfg.AllowNonFastForward
	if cfg.MaxPackBytes > 0 && cfg.MaxPackBytes < policy.MaxPackBytes {
		policy.MaxPackBytes = cfg.MaxPackBytes
	}
	return policy
}

// persist writes the identity files. PID and config are written only after
// the listener is bound, so their presence is meaningful.
func (s *server) persist() error {
	listen := "local"
	if s.remoteListen != "" {
		listen = s.remoteListen
	}
	// The bandwidth policy is read under its lock before it is written: a cap
	// changed by a SetLimits call must not be persisted half-applied.
	qos := s.QoS()
	cfg := Config{
		Format:       FormatVersion,
		Protocol:     ProtocolVersion,
		Version:      version.String(),
		Listen:       listen,
		StartedAt:    time.Now().Unix(),
		PID:          os.Getpid(),
		DownloadJobs: 4,
		SeedLimit:    16,
		RemoteOn:     s.remoteListen != "",
		Trackers:     pointer.TrackerTiers(s.trackers),
		NoTrackers:   s.noTrackers,
		Network:      &s.network,
		QoS:          &qos,
	}
	if err := SaveConfig(s.root, &cfg); err != nil {
		return fmt.Errorf("write daemon.json: %w", err)
	}
	return WritePID(s.root, os.Getpid())
}

// checkVersion gates mutations on protocol compatibility. Reads (Health,
// Status, Statistics) skip the gate so a mismatched client can always
// diagnose the daemon's version before anything is refused.
func checkVersion(h *gotdv1.RequestHeader) error {
	if h.GetProtocol() != ProtocolVersion {
		return status.Errorf(codes.FailedPrecondition,
			"protocol version mismatch: client %d, daemon %d; upgrade the client",
			h.GetProtocol(), ProtocolVersion)
	}
	return nil
}

// protoCode maps a registry/recovery error to its stable outcome code.
func protoCode(err error) gotdv1.ErrorCode {
	switch {
	case errors.Is(err, ErrNotFound):
		return gotdv1.ErrorCode_ERROR_CODE_NOT_FOUND
	case errors.Is(err, ErrBadSource), errors.Is(err, ErrBadRegistry):
		return gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	default:
		return gotdv1.ErrorCode_ERROR_CODE_INTERNAL
	}
}

func (s *server) isStopping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopping
}

func (s *server) Health(ctx context.Context, req *gotdv1.HealthRequest) (*gotdv1.HealthReply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &gotdv1.HealthReply{
		Protocol:      ProtocolVersion,
		Version:       version.String(),
		Pid:           int32(os.Getpid()),
		UptimeSeconds: int64(time.Since(s.start).Seconds()),
		Ready:         !s.isStopping(),
	}, nil
}

// flatTrackers is the configured announce tiers collapsed into one flat URL
// list, the shape a magnet link's tr hints carry. Order-preserving, deduped.
func (s *server) flatTrackers() []string {
	var out []string
	seen := make(map[string]bool)
	for _, tier := range pointer.TrackerTiers(s.trackers) {
		for _, url := range tier {
			if !seen[url] {
				seen[url] = true
				out = append(out, url)
			}
		}
	}
	return out
}

// engineTotals sums the engine's live byte counters across every torrent.
func (s *server) engineTotals() (uploaded, downloaded int64) {
	for _, hash := range s.engine.Hashes() {
		uploaded += s.engine.Uploaded(hash)
		downloaded += s.engine.Downloaded(hash)
	}
	return uploaded, downloaded
}

// flushCounters rewrites counters.json with the persisted base plus the
// engine's live deltas. It never mutates the base: the base only changes
// when the next process loads the file at startup.
func (s *server) flushCounters() error {
	up, down := s.engineTotals()
	s.mu.Lock()
	up += s.countersUp
	down += s.countersDown
	s.mu.Unlock()
	return saveCountersAtomic(s.countersPath, up, down)
}

func (s *server) Stop(ctx context.Context, req *gotdv1.StopRequest) (*gotdv1.StopReply, error) {
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	already := s.stopping
	s.stopping = true
	s.mu.Unlock()
	if already {
		return &gotdv1.StopReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, Message: "already draining"}, nil
	}
	// Non-blocking: Serve owns the drain; a full channel would mean it is
	// already draining, which the flag above covers.
	select {
	case s.stopCh <- int(req.GetGraceSeconds()):
	default:
	}
	return &gotdv1.StopReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK}, nil
}

func (s *server) ListRepositories(ctx context.Context, req *gotdv1.ListRepositoriesRequest) (*gotdv1.ListRepositoriesReply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reply := &gotdv1.ListRepositoriesReply{}
	if s.reg == nil {
		return reply, nil
	}
	for _, rec := range s.reg.List() {
		reply.Repositories = append(reply.Repositories, protoRepository(rec))
	}
	return reply, nil
}

func (s *server) AddRepository(ctx context.Context, req *gotdv1.AddRepositoryRequest) (*gotdv1.RepositoryReply, error) {
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	if s.isStopping() {
		return nil, status.Error(codes.Unavailable, "daemon is draining")
	}
	path := req.GetPath()
	if path == "" {
		return nil, status.Error(codes.InvalidArgument, "add needs a local source path")
	}
	if s.reg == nil {
		return nil, status.Error(codes.Internal, "registry is not loaded")
	}
	rec, err := s.reg.AddPath(path)
	if err != nil {
		return &gotdv1.RepositoryReply{Code: protoCode(err), Message: err.Error()}, nil
	}
	// Registration schedules verified torrent recovery (§3): seed what this
	// source offers right now, before the reply goes out, so the record never
	// claims seeding it cannot do.
	if err := s.seedRecord(rec); err != nil {
		// The record stands; recovery reported a partial failure. Mark it so
		// status shows the degraded state instead of a healthy lie.
		_ = s.reg.MarkResult(rec.ID, err)
	}
	// A registration also reconciles the signed name: durable publisher state
	// is what gets published, immediately and then on the cadence (§8.5).
	s.reconcileNames()
	fresh, _ := s.reg.Get(rec.ID)
	return &gotdv1.RepositoryReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, Repository: protoRepository(fresh)}, nil
}

func (s *server) RemoveRepository(ctx context.Context, req *gotdv1.RemoveRepositoryRequest) (*gotdv1.RepositoryReply, error) {
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	if s.reg == nil {
		return nil, status.Error(codes.Internal, "registry is not loaded")
	}
	rec, err := s.reg.Remove(req.GetRepositoryId())
	if err != nil {
		return &gotdv1.RepositoryReply{Code: protoCode(err), Message: err.Error()}, nil
	}
	// Unregistering stops serving its torrents; it deletes nothing. The name
	// refresh stops with the record.
	go s.releaseRecord(rec.ID)
	s.reconcileNames()
	return &gotdv1.RepositoryReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, Repository: protoRepository(*rec)}, nil
}

func (s *server) RescanRepository(ctx context.Context, req *gotdv1.RescanRepositoryRequest) (*gotdv1.JobReply, error) {
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	if s.reg == nil {
		return nil, status.Error(codes.Internal, "registry is not loaded")
	}
	id := req.GetRepositoryId()
	targets := s.reg.List()
	if id != "" {
		rec, ok := s.reg.Get(id)
		if !ok {
			return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_NOT_FOUND, Message: "unknown repository " + id}, nil
		}
		targets = []Repository{rec}
	}
	var firstErr error
	for i := range targets {
		if err := s.seedRecord(&targets[i]); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	// A rescan re-verified what is on disk; the signed names reconcile from
	// that same durable state (§8.5).
	s.reconcileNames()
	if firstErr != nil {
		return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: firstErr.Error(), State: gotdv1.JobState_JOB_STATE_FAILED}, nil
	}
	return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, State: gotdv1.JobState_JOB_STATE_DONE}, nil
}

func (s *server) Prune(ctx context.Context, req *gotdv1.PruneRequest) (*gotdv1.PruneReply, error) {
	if req.GetCacheRoot() != "" {
		return &gotdv1.PruneReply{
			Code: gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Message: "cache_root requires the local PruneRoot RPC",
		}, nil
	}
	return s.prune(ctx, req, "")
}

// PruneRoot is the local-IPC prune entry point. Keeping it separate from the
// original Prune RPC makes old daemons fail closed as Unimplemented when a new
// CLI names --cache; they cannot silently ignore the root and prune another.
func (s *server) PruneRoot(ctx context.Context, req *gotdv1.PruneRequest) (*gotdv1.PruneReply, error) {
	// Local-only for every remote caller including administrators: guard inside
	// the handler itself, never relying on an interceptor's placement.
	if callerIsRemote(ctx) {
		return nil, status.Error(codes.PermissionDenied, "PruneRoot is available only over local IPC")
	}
	if req.GetCacheRoot() == "" {
		return &gotdv1.PruneReply{
			Code: gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Message: "PruneRoot requires cache_root",
		}, nil
	}
	return s.prune(ctx, req, req.GetCacheRoot())
}

func (s *server) prune(ctx context.Context, req *gotdv1.PruneRequest, cacheRoot string) (*gotdv1.PruneReply, error) {
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	if s.isStopping() {
		return nil, status.Error(codes.Unavailable, "daemon is draining")
	}
	keep := int(req.GetKeep())
	if keep < 1 {
		return &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Message: "keep must be at least 1"}, nil
	}
	res, err := s.PruneCache(ctx, cacheRoot, keep, req.GetDryRun())
	if err != nil {
		return &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: err.Error()}, nil
	}
	reply := &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, RemovedBytes: res.Bytes}
	for _, removal := range res.Removals {
		reply.RemovedPaths = append(reply.RemovedPaths, removal.Path)
		reply.Removals = append(reply.Removals, &gotdv1.PruneRemoval{
			Path: removal.Path, Bytes: removal.Bytes, Reason: removal.Reason,
		})
	}
	for repository, sequences := range res.Kept {
		reply.Kept = append(reply.Kept, &gotdv1.PruneKept{Repository: repository, Sequences: sequences})
	}
	return reply, nil
}
