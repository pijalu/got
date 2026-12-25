// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"fmt"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/iplist"
	"github.com/anacrolix/torrent/storage"
)

// PeerConfig describes one hybrid peer: a data directory, a listen address, and
// whether it uploads what it holds.
type PeerConfig struct {
	// DataDir holds every file the peer serves or downloads.
	DataDir string
	// ListenAddr is the TCP listen address; empty means every interface on a random
	// port, so a peer started by a publisher accepts inbound connections.
	ListenAddr string
	// NoSeed keeps the peer from uploading. A swarm peer seeds, because a node
	// that verified bytes is exactly what the network needs (§9.6).
	NoSeed bool
	// Public listens on every interface and enables discovery (DHT, PEX, uTP,
	// IPv6) plus router port mapping, which is what a real swarm needs. Without
	// it the peer stays on loopback with discovery off, which is what tests and
	// offline runs need: a transfer must never depend on the network around the
	// machine.
	Public bool
	// Limits bounds what this peer may consume. Zero fields mean the library's
	// defaults, which are unlimited: a laptop seeding a small repository should not
	// have to think about it, and a service sets them once.
	Limits Limits
	// Storage replaces the peer's default data-directory storage when set: the
	// daemon transfer engine routes each torrent to the directory that owns its
	// bytes (docs/archive/plan/daemon.md §4). Zero value keeps the plain per-directory
	// storage every direct-mode caller uses.
	Storage storage.ClientImpl
	// Trackers are announce URL tiers (BEP 12) merged into every torrent this
	// peer mounts, on top of whatever announce lists the mounted metainfos
	// carry. They are availability hints only: announce failures are logged,
	// never returned. Empty keeps the peer trackerless, which is the default.
	Trackers [][]string
	// NoTrackers disables tracker announcing without disabling DHT announces.
	// It is --no-tracker: configured, locator, and metainfo carriers are all
	// suppressed, while the rest of discovery keeps its normal behavior.
	NoTrackers bool
	// NoAnnounce forces tracker announcing off for this peer, even when a
	// mounted metainfo names trackers. It is the --no-announce switch: seed
	// silently overrides every announce carrier.
	NoAnnounce bool
	// NATMapper replaces the default UPnP mapping a public wildcard peer
	// establishes so its advertised public edge is dialable. Zero value keeps
	// the production UPnP mapper; tests inject fakes to pin the advertise
	// ladder without touching a router.
	NATMapper NATMapper
	// Advertise pins the address publications announce — the operator's
	// statement "this is the address peers reach me on" (transmission calls
	// it announce-ip): a static public IP behind a router with a manually
	// configured forward, where UPnP can prove nothing. It outranks every
	// rung of the ladder; an empty value keeps the automatic ladder.
	Advertise string
	// RelayEndpoint, RelayKeyFile and RelayCertPin configure an outbound relay (never with Advertise).
	RelayEndpoint, RelayKeyFile, RelayCertPin string
	// RelayAuto opts in to discovering public got-relay endpoints on the DHT
	// relay directory and attaching one best-effort when this public peer
	// holds torrents and has no public-routable direct address. Refused with
	// explicit relay settings, Advertise, non-public listeners, or NoAnnounce.
	RelayAuto bool
	// RelayBootstrap lists explicit DHT bootstrap nodes (host:port) for relay
	// directory lookups. Empty uses the public DHT bootstrap routers; a
	// non-empty list never falls back to public routers.
	RelayBootstrap []string
	// LocalDiscovery enables BEP 14 local service discovery: multicast
	// announces on the LAN, so two machines on one network find each other
	// with no tracker, DHT entry, or hand-supplied hint. Off by default
	// because it is the one discovery carrier that broadcasts to a network got
	// does not otherwise touch, and it only applies to a public listener — the
	// loopback config never gets it, since a hermetic peer must not multicast.
	// got's torrents are non-private, so the library's private-torrent guard
	// does not suppress announces here.
	LocalDiscovery bool
	// SuperSeed serves as a BEP 16 initial seeder: each peer is offered one
	// piece at a time and gets the next only after another peer is seen with
	// the offered one, so a single publisher uploads each piece about once
	// instead of once per consumer. Off by default, and it is a one-seeder-swarm
	// optimization: with few peers it costs throughput, because every consumer
	// waits its turn for a single offered piece. It applies to complete
	// (seeding) torrents and is cleared on Drop and Close, so a torrent object
	// reused by the client is never left in a mode nobody asked for.
	SuperSeed bool
	// Webseeds lets this peer fetch pieces over HTTP (BEP 19) from origins a
	// caller names per transfer (FetchSpec.Webseeds). Off by default: a peer
	// that dials HTTP origins is a consumer-side capability, so only the fetch
	// client turns it on, and it never turns itself on from a metainfo alone —
	// the url-list of a document that arrives with a torrent is dropped in
	// register, so the only origins this peer ever dials are the ones an
	// operator passed in (docs/archive/plan/reachability-implementation.md §5).
	Webseeds bool
	// IPBlocklist is the operator's refusal list (torrentx.LoadBlocklist): an
	// address inside a listed range is never dialled or accepted. Nil keeps the
	// client unlisted, which is the default — a blocklist is a policy the
	// operator names, never one got invents.
	IPBlocklist iplist.Ranger
	// Encryption is the BitTorrent header obfuscation posture: prefer (the zero
	// value and library default), require, or disable; see encryption.go.
	Encryption EncryptionPolicy
	// QoSInterval is how often the peer re-reads the alt-speed window; zero
	// means DefaultQoSInterval. It exists so a test can pin a window boundary
	// without waiting half a minute.
	QoSInterval time.Duration
}

// clientConfigFor assembles the library config this peer runs on: the hermetic
// loopback base unless a public listener was asked for, then the operator's
// switches in precedence order. It is separate from OpenPeer because deciding
// what the client may do and then starting it are two different questions, and
// the switch ladder alone is deep enough to obscure the lifecycle.
func clientConfigFor(cfg PeerConfig) *torrent.ClientConfig {
	clientCfg := LoopbackConfig(cfg.DataDir, cfg.ListenAddr)
	if cfg.Public {
		// BEP 14 is opt-in and only for a public listener: the loopback config
		// is the hermetic one, and a peer that must not leave the host must not
		// multicast either.
		if cfg.LocalDiscovery {
			clientCfg = PublicConfigWithLocalDiscovery(cfg.DataDir, cfg.ListenAddr)
		} else {
			clientCfg = PublicConfig(cfg.DataDir, cfg.ListenAddr)
		}
	}
	clientCfg.Seed = !cfg.NoSeed
	cfg.Limits.Apply(clientCfg)
	if cfg.Webseeds {
		// The only place webseeds are enabled: the library defaults them off, and
		// got's publisher and loopback configs keep them off.
		clientCfg.DisableWebseeds = false
	}
	if cfg.Storage != nil {
		clientCfg.DefaultStorage = cfg.Storage
	}
	if cfg.IPBlocklist != nil {
		clientCfg.IPBlocklist = cfg.IPBlocklist
	}
	// Set unconditionally: the zero policy is the library's own default, so
	// every mode is stated rather than left to whatever the base config held.
	clientCfg.HeaderObfuscationPolicy = cfg.Encryption.HeaderObfuscationPolicy()
	applyTrackerSwitches(clientCfg, cfg)
	return clientCfg
}

// applyTrackerSwitches sets the announce policy in precedence order: configure
// trackers, then --no-trackers, then --no-announce, which outranks every
// carrier.
func applyTrackerSwitches(clientCfg *torrent.ClientConfig, cfg PeerConfig) {
	if len(cfg.Trackers) > 0 {
		// A configured tracker turns announcing on even for a loopback peer,
		// where a test pins a tracker on 127.0.0.1.
		clientCfg.DisableTrackers = false
	}
	if cfg.NoTrackers {
		clientCfg.DisableTrackers = true
		cfg.Trackers = nil
	}
	if cfg.NoAnnounce {
		// The --no-announce switch outranks every carrier: seed silently means
		// no tracker announce either, whatever the metainfo names.
		clientCfg.DisableTrackers = true
	}
}

// trackerTiers is the announce tier set for one torrent: the peer's configured
// trackers first, then the transfer's own.
func (p *Peer) trackerTiers(extra [][]string) [][]string {
	if len(p.trackers) == 0 {
		return extra
	}
	if len(extra) == 0 {
		return p.trackers
	}
	return append(append([][]string(nil), p.trackers...), extra...)
}

// mergeTrackers adds tiers to an already mounted torrent. Announcing is a hint
// upgrade, so a failure is reported but never undoes the mount itself.
func (p *Peer) mergeTrackers(t *torrent.Torrent, extra [][]string) error {
	tiers := p.trackerTiers(extra)
	if len(tiers) == 0 {
		return nil
	}
	if err := t.MergeSpec(&torrent.TorrentSpec{Trackers: tiers}); err != nil {
		return fmt.Errorf("merge trackers into torrent: %w", err)
	}
	return nil
}
