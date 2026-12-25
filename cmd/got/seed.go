// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/seed"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/torrentx"
)

// uploadReport is how often a serving command reports what it has actually sent.
// The numbers are per info-hash payload bytes, which is the only honest evidence
// that a node contributed rather than merely existed.
const uploadReport = 2 * time.Second

// uploads is the per-torrent counter a serving node reports. Both a publisher's
// seeder and a cache server satisfy it.
type uploads interface {
	Hashes() []string
	Uploaded(infoHash string) int64
}

// runSeedCache serves everything a client cache holds: the chunks it downloaded
// and the snapshot documents it resolved, announced to the DHT (docs/archive/plan.md §9.6).
// It is what turns "I cloned it" into "I can serve it".
func runSeedCache(args []string) error {
	in, err := parseSeedArgs(args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	node, err := announceNode(ctx, &in.flags)
	if err != nil {
		return err
	}
	if node != nil {
		defer func() { _ = node.Close() }()
	}
	trackerTiers, noTrackers, err := in.trackers.announceTiers(ctx, in.cacheRoot, in.flags.announcing())
	if err != nil {
		return err
	}
	relayEndpoint, relayKeyFile := relayFromDHTFlags(&in.flags)
	encryption, err := in.encryption.resolve()
	if err != nil {
		return err
	}
	server, err := seed.Serve(ctx, seed.Options{
		CacheRoot:      in.cacheRoot,
		ListenAddr:     in.listen,
		Announce:       announceTarget(node, in.flags.announcing()),
		Trackers:       trackerTiers,
		NoTrackers:     noTrackers,
		NoAnnounce:     !in.flags.announcing(),
		Advertise:      advertiseFromDHTFlags(&in.flags),
		RelayEndpoint:  relayEndpoint,
		RelayKeyFile:   relayKeyFile,
		RelayCertPin:   relayCertPinFromDHTFlags(&in.flags),
		RelayAuto:      relayAutoFromDHTFlags(&in.flags),
		RelayBootstrap: relayBootstrapFromDHTFlags(&in.flags),
		Limits:         in.limits,
		Encryption:     encryption,
		Warn:           warn,
	})
	if err != nil {
		return err
	}
	defer server.Close()
	if err := seed.Check(server); err != nil {
		return fmt.Errorf("%w in %s: clone or resolve something first, or point --cache at a warm cache",
			err, in.cacheRoot)
	}
	// The cache is verified warm: the daemon registers it as a cache source
	// and keeps seeding it after this process exits. Registration failure
	// never fails the serving command — it warns, and the foreground seeder
	// below is real regardless. Under --no-daemon or a remote endpoint the
	// hook is a no-op, matching clone and pull.
	network := mergeOverrides(daemon.OverridesFromEnv(), networkOverridesFromDHTFlags(&in.flags))
	encryptionOverride(&network, in.encryption)
	registerWithDaemon(in.daemon, in.cacheRoot, "seed", network)
	printSeedHeader(in.cacheRoot, server, in.limits)
	watchUploads(ctx, []uploads{server})
	<-ctx.Done()
	return nil
}

// seedArgs is everything the seed flags resolve to before serving starts.
type seedArgs struct {
	cacheRoot  string
	listen     string
	limits     torrentx.Limits
	flags      dhtFlags
	trackers   trackerFlags
	daemon     daemon.Settings
	encryption encryptionFlags
}

// parseSeedArgs parses the seed command line and resolves everything that
// must be valid before anything serves: the daemon policy (a forbidden
// combination is a usage error rather than a half-served cache), the rate
// caps, and the cache root. Explicit consumer tracker flags also reach the
// daemon handoff through the same environment channel publish uses, so the
// cache's daemon inherits the choice instead of silently returning to the
// public default (docs/archive/plan/daemon.md §8, item 8e).
func parseSeedArgs(args []string) (seedArgs, error) {
	fs := newFlagSet("seed")
	in := seedArgs{}
	cache := fs.String("cache", "", "cache root to serve (default GOT_CACHE or the XDG cache)")
	// StringVar, not a dereferenced String(): the value fs.String returns is
	// written by Parse through the pointer, so copying it at registration time
	// would pin the default forever and silently drop --listen (the wildcard
	// bind the recorded walkthrough once showed).
	fs.StringVar(&in.listen, "listen", ":0", "torrent listen address (empty host accepts every interface)")
	var limits limitFlags
	limits.register(fs)
	in.flags.register(fs, true)
	in.trackers.register(fs)
	in.encryption.register(fs)
	var daemonPolicy daemonFlags
	daemonPolicy.register(fs)
	if err := fs.Parse(args); err != nil {
		return in, err
	}
	if err := validateForegroundRelayAuto(&in.flags); err != nil {
		return in, err
	}
	var err error
	if in.daemon, err = daemonPolicy.settings(); err != nil {
		return in, err
	}
	if in.limits, err = limits.resolve(); err != nil {
		return in, err
	}
	if in.cacheRoot, err = cacheOr(*cache); err != nil {
		return in, err
	}
	if err := in.trackers.applyEnv(); err != nil {
		return in, fmt.Errorf("apply tracker flags: %w", err)
	}
	return in, nil
}

// printSeedHeader prints the serving header: what is served, where, and the
// info-hashes a peer can ask for.
func printSeedHeader(cacheRoot string, server *seed.Server, caps torrentx.Limits) {
	fmt.Printf("cache %s\ntorrents %d\n", cacheRoot, len(server.Hashes()))
	fmt.Printf("seeders %v\n", server.Addrs())
	if !caps.Unlimited() {
		fmt.Printf("limits %s\n", caps)
	}
	for _, hash := range sortedHashes(server.Hashes()) {
		fmt.Printf("torrent %s\n", hash)
	}
	fmt.Println("serving; press ctrl-c to stop")
}

// announceNode starts the DHT node a serving command advertises through, or
// returns nil when discovery is off: serving without announcing is legal, so it
// is a mode, not an error.
func announceNode(ctx context.Context, flags *dhtFlags) (*dhtx.Node, error) {
	if flags.offline || dhtx.Off() {
		warn("serving without announcing: discovery is off")
		return nil, nil
	}
	cfg, err := flags.options().Config()
	if err != nil {
		return nil, err
	}
	node, err := dhtx.New(cfg)
	if err != nil {
		return nil, err
	}
	_ = ctx
	return node, nil
}

// announceTarget adapts a node to the announce interface, and returns nil when
// the user asked not to advertise: serving without announcing is legal, the node
// is simply not findable (§9.3).
func announceTarget(node *dhtx.Node, announce bool) swarm.Announcer {
	if node == nil || !announce {
		return nil
	}
	return node
}

// watchUploads prints a line per torrent whose upload counter grew, and returns
// when ctx ends. A serving command that reports nothing looks identical to one
// that is broken, so this is how a peer shows its work.
func watchUploads(ctx context.Context, nodes []uploads) {
	ticker := time.NewTicker(uploadReport)
	defer ticker.Stop()
	seen := make(map[string]int64)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, node := range nodes {
				reportUploads(node, seen)
			}
		}
	}
}

// reportUploads prints the counters that changed since the last report.
func reportUploads(node uploads, seen map[string]int64) {
	for _, hash := range node.Hashes() {
		total := node.Uploaded(hash)
		if total <= seen[hash] {
			continue
		}
		seen[hash] = total
		fmt.Printf("upload %s %d\n", hash, total)
	}
}

// sortedHashes lists info-hashes deterministically.
func sortedHashes(hashes []string) []string {
	out := append([]string(nil), hashes...)
	sort.Strings(out)
	return out
}

// cacheOr resolves the cache root a command should use.
func cacheOr(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return "", err
	}
	if cacheRoot == "" {
		return "", errors.New("no cache directory: set GOT_CACHE")
	}
	return cacheRoot, nil
}
