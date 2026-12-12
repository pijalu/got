// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"github.com/anacrolix/torrent/types/infohash"
	"golang.org/x/time/rate"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gotproxy"
	"github.com/pijalu/got/internal/progress"
)

// ErrNoPeers reports a torrent nobody offered to serve: discovery was given its
// time and returned nobody, or the caller supplied no addresses at all. It is an
// availability failure, never an integrity one (plan.md §9.5, §9.7).
var ErrNoPeers = errors.New("no peers available for torrent")

// peerRefresh is how often a running transfer asks discovery for more peers. It
// is short enough that a seeder appearing mid-transfer is used, and long enough
// that a swarm does not turn discovery into a busy loop.
const peerRefresh = 700 * time.Millisecond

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
	// bytes (plan/daemon.md §4). Zero value keeps the plain per-directory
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
	// ProxyEndpoint and ProxyKeyFile opt into an authenticated outbound
	// got-proxy session on the first held hash. They must be set together and
	// cannot be combined with an Advertise override.
	ProxyEndpoint string
	ProxyKeyFile  string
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
	// operator passed in (plan/reachability-implementation.md §5).
	Webseeds bool
}

// Peer is one torrent client on one data directory. Unlike a throwaway download
// client it is a hybrid: it uploads every torrent it holds while it downloads
// the ones it still needs, which is what makes a verified cache servable and the
// network self-sustaining (plan.md §9.6, G10 item 4).
type Peer struct {
	client   *torrent.Client
	dataDir  string
	addrs    []string
	trackers [][]string

	// announceEnabled mirrors the client config after the Trackers/NoAnnounce
	// flips in OpenPeer. The flip has no other externally visible effect, so
	// it is stored for TrackersEnabled to report, the way the peer cap is
	// observed through ActivePeers.
	announceEnabled bool

	// localDiscovery mirrors whether BEP 14 multicast announcing is live. It
	// is stored because the library keeps it inside the client config, which
	// the peer cannot read back, and status has to say why LAN peers appeared.
	localDiscovery bool

	// superSeed is the requested BEP 16 initial-seeder policy. It is applied
	// to every torrent as it enters the seeding path, and the live answer for
	// status is read back from those torrents (SuperSeeding), because the
	// library holds the switch per torrent.
	superSeed bool

	// webseeds mirrors whether this peer may dial BEP 19 origins. It is what
	// makes register drop a document's url-list: only FetchSpec.Webseeds, which
	// an operator chose, are ever added.
	webseeds bool
	// webseedLimiter is the client's download limiter, shared with the swarm
	// path, so a webseed body is bounded by the same GOT_MAX_DOWNLOAD budget
	// instead of an invisible second allowance.
	webseedLimiter *rate.Limiter
	// webseedLog captures the library's webseed warnings, which it reports
	// through slog and nowhere else (webseed.go).
	webseedLog webseedLog

	mu             sync.Mutex
	hashes         []string
	announceHashes []string
	byHash         map[string]*torrent.Torrent
	connMu         sync.RWMutex
	connected      map[string]map[string]struct{}

	closeOnce sync.Once

	// listenHost is the host the caller explicitly bound, or "" for a
	// wildcard bind. Only an explicit host is announced verbatim; a wildcard
	// bind must never reach a pointer or a magnet link.
	listenHost string

	// nat owns the router mapping behind a wildcard public bind (bugs.md
	// §8.3): the ladder advertises the edge it proves, and Release on Close
	// unpunches the hole. nil means the peer never asks for a mapping.
	nat NATMapper
	// outboundAddrs discovers interface addresses through route selection.
	// Tests replace it to pin public/private ordering hermetically.
	outboundAddrs func() []string

	// advertiseOverride is the operator-pinned announce address, announced
	// verbatim with the advertised port. Empty means the ladder decides.
	advertiseOverride string

	proxyMu       sync.Mutex
	proxy         *gotproxy.Publisher
	proxyEndpoint string
	proxyKey      []byte
	proxyRoutes   map[[20]byte]Identity
	liveProxy     atomic.Pointer[gotproxy.Publisher]
}

// OpenPeer starts a hybrid peer. The socket is opened before anything else so a
// caller can read the port it got and announce it.
func OpenPeer(cfg PeerConfig) (*Peer, error) {
	proxyEndpoint, proxyKey, err := loadPeerProxyConfig(cfg)
	if err != nil {
		return nil, err
	}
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
	peer := &Peer{
		dataDir:           cfg.DataDir,
		listenHost:        listenHostOf(cfg.ListenAddr),
		trackers:          cfg.Trackers,
		announceEnabled:   !clientCfg.DisableTrackers,
		localDiscovery:    clientCfg.LocalServiceDiscovery != nil,
		superSeed:         cfg.SuperSeed,
		webseeds:          cfg.Webseeds,
		webseedLimiter:    clientCfg.DownloadRateLimiter,
		byHash:            make(map[string]*torrent.Torrent),
		connected:         make(map[string]map[string]struct{}),
		proxyRoutes:       make(map[[20]byte]Identity),
		nat:               peerNAT(cfg),
		outboundAddrs:     primaryOutboundAddrs,
		advertiseOverride: cfg.Advertise,
		proxyEndpoint:     proxyEndpoint,
		proxyKey:          proxyKey,
	}
	previousHandshake := clientCfg.Callbacks.CompletedHandshake
	clientCfg.Callbacks.CompletedHandshake = func(conn *torrent.PeerConn, hash infohash.T) {
		if previousHandshake != nil {
			previousHandshake(conn, hash)
		}
		peer.recordConnected(hash.String(), conn.RemoteAddr)
	}
	if cfg.Webseeds {
		// The library reports every webseed failure through its client logger and
		// exposes no accessor for it, so the only way status can say why an origin
		// contributed nothing is to read those warnings as they happen
		// (webseed.go). Everything else still goes to the usual handler.
		if clientCfg.Slogger != nil {
			clientCfg.Slogger = slog.New(peer.webseedLog.wrap(clientCfg.Slogger.Handler()))
		}
	}
	client, err := torrent.NewClient(clientCfg)
	if err != nil {
		return nil, fmt.Errorf("start torrent peer: %w", err)
	}
	peer.client = client
	peer.addrs = listenAddrs(client)
	if len(peer.addrs) == 0 {
		partErr := peer.Close()
		return nil, fmt.Errorf("torrent peer is not listening on any address: %v", partErr)
	}
	return peer, nil
}

// ListenAddrs returns the raw addresses the peer's sockets are bound to. With
// a wildcard bind these carry unspecified hosts ("0.0.0.0:port"): useful
// diagnostics, never peer hints. AdvertiseAddrs is what other machines get told.
func (p *Peer) ListenAddrs() []string { return append([]string(nil), p.addrs...) }

const maxConnectedPeerDiagnostics = 64

// recordConnected keeps completed handshakes after a connection closes. Current
// PeerConns alone cannot explain a failed transfer because finished or refused
// connections may already have disappeared by the time the error is rendered.
func (p *Peer) recordConnected(infoHash string, addr fmt.Stringer) {
	if addr == nil {
		return
	}
	p.connMu.Lock()
	defer p.connMu.Unlock()
	peers := p.connected[infoHash]
	if peers == nil {
		peers = make(map[string]struct{})
		p.connected[infoHash] = peers
	}
	if len(peers) >= maxConnectedPeerDiagnostics {
		return
	}
	peers[addr.String()] = struct{}{}
}

func (p *Peer) connectedPeers(infoHash string) []string {
	p.connMu.RLock()
	defer p.connMu.RUnlock()
	peers := p.connected[infoHash]
	out := make([]string, 0, len(peers))
	for addr := range peers {
		out = append(out, addr)
	}
	return out
}

// AdvertiseAddrs returns the addresses other machines should be told, best
// first: the explicitly bound host, the primary outbound address, or the
// router-reported external address — always with the actual bound port, and
// never an unspecified host. An empty result means "no dialable hint is
// known": the caller omits x.pe and reports discovery-only operation instead
// of inventing an address (bugs.md §8.3).
func (p *Peer) AdvertiseAddrs() []string {
	return p.announceAddrs(p.listenHost, p.natProver(true))
}

// AdvertiseAddrsCached is AdvertiseAddrs without the router: it answers from
// what a previous Map proved and never knocks on the gateway. Status views
// use it — a control RPC must not block on UPnP discovery inside its dial
// timeout — which means the edge appears there once some announce, pointer,
// or fetch path proved it, and honestly absent before that.
func (p *Peer) AdvertiseAddrsCached() []string {
	return p.announceAddrs(p.listenHost, p.natProver(false))
}

// AdvertisedPort returns the port publications must announce: the mapped
// external port when the router proves one, else the bound port. It is the
// same split transmission's session keeps between local_peer_port and
// advertised_peer_port — a remapping router hands out an edge port that
// differs from the socket's, and the announce payload names the edge.
func (p *Peer) AdvertisedPort() int {
	return p.advertisedPortOf(p.natProver(true))
}

// AdvertisedPortCached is AdvertisedPort without the router: the mapped
// external port only if one is already proven, else the bound port.
func (p *Peer) AdvertisedPortCached() int {
	return p.advertisedPortOf(p.natProver(false))
}

// advertisedPortOf resolves the announce port through one mapper face. A nil
// prover keeps the bound port, which is exactly what the socket got.
func (p *Peer) advertisedPortOf(prove func(int) (string, int, bool)) int {
	if port, err := p.Port(); err == nil && prove != nil {
		if _, extPort, ok := prove(port); ok {
			return extPort
		}
		return port
	}
	port, _ := p.Port()
	return port
}

// natProver picks which mapper face the ladder uses: the blocking Map where
// a wait is honest (pointer, magnet, announce payload), the cached TryMap
// where an RPC must answer immediately. A nil mapper contributes nothing
// either way.
func (p *Peer) natProver(blocking bool) func(int) (string, int, bool) {
	if p.nat == nil {
		return nil
	}
	if blocking {
		return p.nat.Map
	}
	return p.nat.TryMap
}

// DataDir returns the directory this peer holds its files in.
func (p *Peer) DataDir() string { return p.dataDir }

// Port returns the dialable port announcements must carry.
func (p *Peer) Port() (int, error) {
	if len(p.addrs) == 0 {
		return 0, errors.New("torrent peer is not listening")
	}
	_, port, err := net.SplitHostPort(p.addrs[0])
	if err != nil {
		return 0, fmt.Errorf("parse peer address %q: %w", p.addrs[0], err)
	}
	value, err := strconv.Atoi(port)
	if err != nil {
		return 0, fmt.Errorf("parse peer port %q: %w", port, err)
	}
	return value, nil
}

// Hashes returns every info-hash this peer holds, in registration order.
func (p *Peer) Hashes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.hashes...)
}

// AnnounceHashes returns every full identity held by the peer. Wire routing
// truncates only at the discovery boundary; Hashes retains legacy enumeration.
func (p *Peer) AnnounceHashes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.announceHashes...)
}

func remainingHashes(hashes []string, removed map[string]bool) []string {
	kept := hashes[:0]
	for _, hash := range hashes {
		if !removed[hash] {
			kept = append(kept, hash)
		}
	}
	return kept
}

// TrackerAnnouncing reports how many mounted torrents this peer announces to
// trackers, so a statistics consumer can see tracker announcing is live. It
// is a gauge of torrents with trackers, not an announce success count: the
// announce schedule belongs to the client library. A NoAnnounce peer reports
// zero even when its torrents carry announce URLs — the gauge measures
// announcing, and the carriers live in the pointer and metainfo on disk.
func (p *Peer) TrackerAnnouncing() int64 {
	if !p.announceEnabled {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var n int64
	for _, t := range p.byHash {
		mi := t.Metainfo()
		if mi.Announce != "" || len(mi.AnnounceList) > 0 {
			n++
		}
	}
	return n
}

// TrackersEnabled reports whether this peer announces to trackers at all:
// configured trackers turn announcing on (a loopback test pins a tracker on
// 127.0.0.1), and NoAnnounce outranks every carrier. Like the peer cap, the
// switch has no other externally visible effect, so it is observed directly.
func (p *Peer) TrackersEnabled() bool { return p.announceEnabled }

// LocalDiscovery reports whether BEP 14 multicast announcing is live: a
// requested switch is only honoured on a public listener, so this answers what
// the client actually got rather than what the caller asked for.
func (p *Peer) LocalDiscovery() bool { return p.localDiscovery }

// SuperSeeding lives in superseed.go, beside the policy it reports.

// Uploaded reports the payload bytes this peer has sent for one info-hash. It is
// the only honest way to say a peer contributed to a transfer.
func (p *Peer) Uploaded(infoHash string) int64 {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	stats := t.Stats()
	return stats.BytesWrittenData.Int64()
}

// Downloaded reports the payload bytes this peer has received for one info-hash.
func (p *Peer) Downloaded(infoHash string) int64 {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	stats := t.Stats()
	return stats.BytesReadData.Int64()
}

// ActivePeers reports how many peer connections this torrent holds right now. It exists
// so a test can observe that a configured peer cap is actually enforced: the cap has no
// other externally visible effect.
func (p *Peer) ActivePeers(infoHash string) int {
	t := p.torrentFor(infoHash)
	if t == nil {
		return 0
	}
	return t.Stats().ActivePeers
}

// torrentFor looks up a registered torrent by info-hash.
func (p *Peer) torrentFor(infoHash string) *torrent.Torrent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byHash[infoHash]
}

// Hold registers a torrent whose bytes this peer has and verifies them against
// the metainfo before serving: a peer that serves bytes it has not checked would
// hand out corruption under a content address.
func (p *Peer) Hold(ctx context.Context, miBytes []byte) (artifact.Info, error) {
	return p.HoldIn(ctx, p.dataDir, miBytes)
}

// HoldIn is Hold for bytes that live outside the peer's own data directory,
// which is how the transfer engine seeds a repository in place from the
// directory that owns it (plan/daemon.md §4).
func (p *Peer) HoldIn(ctx context.Context, dir string, miBytes []byte) (artifact.Info, error) {
	// Holding is a serving decision, not a fetching one: the bytes are validated
	// here and dialled by nobody. A url-list is therefore tolerated so a
	// publisher's own authored artifact can be seeded at all, and the returned
	// origins are deliberately ignored — the seeding client runs with webseeds
	// disabled (torrentx.publicConfig).
	info, err := artifact.ParseAuthored(miBytes)
	if err != nil {
		return artifact.Info{}, err
	}
	if _, _, err := fsx.HashFile(filepath.Join(dir, info.Name)); err != nil {
		return artifact.Info{}, fmt.Errorf("hold data for %s: %w", info.Name, err)
	}
	t, err := p.register(miBytes, info, nil)
	if err != nil {
		return artifact.Info{}, err
	}
	if err := t.VerifyDataContext(ctx); err != nil {
		return artifact.Info{}, fmt.Errorf("verify held data for %s: %w", info.Name, err)
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return artifact.Info{}, err
	}
	if err := p.registerProxy(ctx, identity); err != nil {
		return artifact.Info{}, err
	}
	// The bytes are verified and complete: this is the seeding path super-seeding
	// applies to, next to the Hold that put them there.
	p.applySuperSeeding(t)
	return info, nil
}

// Drop forgets one torrent: the peer stops serving it and stops tracking it,
// without touching the files on disk. It is how the transfer engine retires a
// seed whose last registration went away. It reports whether the peer held it.
func (p *Peer) Drop(infoHash string) bool {
	p.mu.Lock()
	t := p.byHash[infoHash]
	if t == nil {
		p.mu.Unlock()
		return false
	}
	removed := make(map[string]bool)
	for hash, candidate := range p.byHash {
		if candidate == t {
			delete(p.byHash, hash)
			removed[hash] = true
		}
	}
	p.hashes = remainingHashes(p.hashes, removed)
	p.announceHashes = remainingHashes(p.announceHashes, removed)
	aliases := make([]string, 0, len(removed))
	for hash := range removed {
		aliases = append(aliases, hash)
	}
	identity, identityErr := NewIdentity(aliases...)
	p.mu.Unlock()
	p.connMu.Lock()
	for hash := range removed {
		delete(p.connected, hash)
	}
	p.connMu.Unlock()
	if identityErr == nil {
		p.dropProxy(identity)
	}
	// Leave no torrent in a mode nobody asked for: a dropped torrent that the
	// client hands back on a later registration must start clean.
	p.clearSuperSeeding(t)
	t.Drop()
	return true
}

// register adds metainfo to the client and remembers the torrent. extraTiers
// are announce tiers this particular mount adds on top of the peer's own
// configured trackers (the magnet tr= case); both merge with whatever announce
// list the metainfo already carries.
func (p *Peer) register(miBytes []byte, info artifact.Info, extraTiers [][]string) (*torrent.Torrent, error) {
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return nil, err
	}
	var existing *torrent.Torrent
	for _, hash := range identity.Aliases() {
		if existing = p.torrentFor(hash); existing != nil {
			break
		}
	}
	if existing != nil {
		if err := p.mergeTrackers(existing, extraTiers); err != nil {
			return nil, err
		}
		return existing, nil
	}
	mi, err := metainfo.Load(bytes.NewReader(miBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: decode metainfo: %v", artifact.ErrUnsafeMetainfo, err)
	}
	if p.webseeds {
		// A fetch-capable peer dials HTTP origins, so it must not inherit them from
		// the document: whoever served the metainfo would choose where this process
		// connects. The url-list lives outside the info dict, so dropping it here
		// changes no info-hash and no piece hash. FetchSpec.Webseeds is added after
		// this, and only those URLs are ever dialled.
		mi.UrlList = nil
	}
	t, err := p.client.AddTorrent(mi)
	if err != nil {
		return nil, fmt.Errorf("add torrent %s: %w", info.Name, err)
	}
	if err := p.mergeTrackers(t, extraTiers); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.rememberLocked(info, t); err != nil {
		return nil, err
	}
	return t, nil
}

// FetchSpec describes one transfer on a peer.
type FetchSpec struct {
	// Identity is the opaque content identity requested by the caller. Its zero
	// value means exact Metainfo supplies the identity.
	Identity Identity
	// Metainfo registers the torrent exactly; empty means the info dict must be
	// exchanged with a peer first (BEP-9), which is the magnet/DHT case.
	Metainfo []byte
	// Peers are explicit addresses. They are dialled immediately and stay in the
	// set; a pointer or magnet that carries peers therefore works with no
	// discovery at all (§9.6).
	Peers []string
	// Discover is polled while the transfer runs, so "no peers yet" waits for
	// discovery instead of failing. Its errors are reported and retried: a
	// lookup that finds nobody is a reason to ask again, not a fatal one.
	Discover func(ctx context.Context) ([]string, error)
	// WantSHA256 is the digest the downloaded file must match.
	WantSHA256 string
	// Trackers are announce tiers this one transfer adds to the peer's own
	// (the magnet tr= case). The library announces per torrent, so a second
	// magnet on the same peer never inherits another link's trackers.
	Trackers [][]string
	// OnDone observes a torrent that is complete and verified, which is when a
	// node may honestly announce it.
	OnDone func(info artifact.Info)
	// Warn receives discovery complaints; nil discards them.
	Warn func(string)
	// Timeout bounds the transfer when ctx has no deadline.
	Timeout time.Duration
	// Webseeds are operator-chosen BEP 19 origins to fetch this transfer from.
	// They are the only webseeds this peer ever dials: a url-list carried by
	// Metainfo is dropped, so these URLs must already be validated by the
	// caller (artifact.ValidateWebseedURL) and they are re-checked here. A URL
	// ending in "/" is a base directory the library appends the file name to;
	// any other URL names the file itself.
	Webseeds []string
	// DataDir is where this torrent's bytes live when that is not the peer's
	// own data directory. The daemon transfer engine routes storage per
	// info-hash and sets it so verification hashes the bytes the peer actually
	// serves; direct-mode callers leave it empty.
	DataDir string
	peer    *Peer
}

// Fetch downloads one torrent on this peer, keeping it seeded afterwards. The
// peer stays open, so the next transfer reuses the same connections, the same
// socket and the same port that was announced.
func (p *Peer) Fetch(ctx context.Context, spec FetchSpec) (string, error) {
	spec.peer = p
	spec, err := p.exactFetchSpec(ctx, spec)
	if err != nil {
		return "", err
	}
	target, peers, err := p.prepareFetch(spec)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, timeoutOr(spec.Timeout))
	defer cancel()
	t, err := p.attach(ctx, spec, target)
	if err != nil {
		return "", err
	}
	p.addWebseeds(t, spec, labelFor(spec, target.info))
	t.AddPeers(p.dropSelf(peers))
	watch := startDiscovery(ctx, t, spec, p.dropSelf(peers))
	defer watch.stop()
	label := labelFor(spec, target.info)
	progress.Report(ctx, "waiting for artifact metadata", label)
	if err := waitForCompleteMetainfo(ctx, t, label); err != nil {
		return "", watch.explain(err, t)
	}
	complete, err := infoFromTorrent(t)
	if err != nil {
		return "", err
	}
	verifyDir := p.dataDir
	if spec.DataDir != "" {
		verifyDir = spec.DataDir
	}
	progress.Report(ctx, "checking cached artifact", label)
	if path, cacheErr := verifyArtifact(verifyDir, complete, spec.WantSHA256); cacheErr == nil {
		progress.Report(ctx, "using cached artifact", label)
		progress.Report(ctx, "verified artifact", label)
		if err := p.track(ctx, complete, t); err != nil {
			return "", err
		}
		return path, nil
	}
	t.DownloadAll()
	stopProgress := watchFetchProgress(ctx, t, label)
	defer stopProgress()
	if err := waitForComplete(ctx, t, label); err != nil {
		return "", watch.explain(err, t)
	}
	stopProgress()
	progress.Report(ctx, "verifying artifact", label)
	return p.finishFetch(ctx, spec, verifyDir, complete, t, label)
}

func (p *Peer) finishFetch(ctx context.Context, spec FetchSpec, verifyDir string,
	complete artifact.Info, t *torrent.Torrent, label string,
) (string, error) {
	path, err := verifyArtifact(verifyDir, complete, spec.WantSHA256)
	if err != nil {
		return "", err
	}
	progress.Report(ctx, "verified artifact", label)
	if err := p.track(ctx, complete, t); err != nil {
		return "", err
	}
	if spec.OnDone != nil {
		spec.OnDone(complete)
	}
	return path, nil
}

func (p *Peer) exactFetchSpec(ctx context.Context, spec FetchSpec) (FetchSpec, error) {
	if len(spec.Metainfo) != 0 {
		return spec, nil
	}
	info, miBytes, err := p.Metadata(ctx, spec)
	if err != nil {
		return FetchSpec{}, err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return FetchSpec{}, err
	}
	spec.Identity = identity
	spec.Metainfo = miBytes
	return spec, nil
}

// attach registers the torrent to fetch, either from exact metainfo or by
// info-hash alone when the info dict still has to be exchanged.
type fetchTarget struct {
	identity Identity
	info     artifact.Info
}

func (p *Peer) attach(ctx context.Context, spec FetchSpec, target fetchTarget) (*torrent.Torrent, error) {
	if len(spec.Metainfo) > 0 {
		return p.register(spec.Metainfo, target.info, spec.Trackers)
	}
	opts, err := target.identity.AttachOptions()
	if err != nil {
		return nil, err
	}
	// AddTorrentSpec, not AddTorrentOpt: the spec's tracker tiers are merged
	// into the bare info-hash torrent, which is how a magnet with only tr=
	// hints finds a swarm before any info dict exists (BEP-9 needs peers).
	t, _, err := p.client.AddTorrentSpec(&torrent.TorrentSpec{
		AddTorrentOpts: opts,
		Trackers:       p.trackerTiers(spec.Trackers),
	})
	label := labelFor(spec, target.info)
	if err != nil {
		return nil, fmt.Errorf("add torrent %s to peer: %w", label, err)
	}
	if t == nil {
		return nil, fmt.Errorf("add torrent %s to peer", label)
	}
	_ = ctx
	return t, nil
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

// track records a torrent the peer now holds, so it can be served, announced and
// counted like any other. A torrent whose metadata arrived mid-transfer is
// registered here rather than in register().
func (p *Peer) track(ctx context.Context, info artifact.Info, t *torrent.Torrent) error {
	p.mu.Lock()
	err := p.rememberLocked(info, t)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return err
	}
	if err := p.registerProxy(ctx, identity); err != nil {
		return err
	}
	// track() is the other seeding path: the torrent's metadata arrived
	// mid-transfer and its bytes are verified, so it is served from here.
	p.applySuperSeeding(t)
	return nil
}

// rememberLocked keeps the existing legacy enumeration stable while adding
// every full alias for the same engine torrent. Callers hold p.mu.
func (p *Peer) rememberLocked(info artifact.Info, t *torrent.Torrent) error {
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return err
	}
	if _, ok := p.byHash[info.InfoHash]; !ok {
		p.hashes = append(p.hashes, info.InfoHash)
	}
	for _, hash := range identity.Aliases() {
		p.byHash[hash] = t
		if !slices.Contains(p.announceHashes, hash) {
			p.announceHashes = append(p.announceHashes, hash)
		}
	}
	return nil
}

// FetchByInfoHash fetches a torrent the caller knows only by info-hash: BEP-9
// metadata first, then the bytes, both on this peer.
func (p *Peer) FetchByInfoHash(ctx context.Context, spec FetchSpec) (artifact.Info, []byte, string, error) {
	info, miBytes, err := p.Metadata(ctx, spec)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	spec.Metainfo = miBytes
	spec.Identity = identity
	path, err := p.Fetch(ctx, spec)
	if err != nil {
		return artifact.Info{}, nil, "", err
	}
	return info, miBytes, path, nil
}

// Close stops serving and releases the client. It is safe to call twice.
func (p *Peer) Close() error {
	var err error
	p.closeOnce.Do(func() {
		p.closeProxy()
		// Clear super-seeding before the client goes: the switch belongs to the
		// torrent object, and Close is the last place the peer can say it holds
		// no torrent in that mode.
		for _, t := range p.heldTorrents() {
			p.clearSuperSeeding(t)
		}
		// The direct client next: no inbound peer should land on a port whose
		// forwarding is about to disappear.
		errs := p.client.Close()
		if p.nat != nil {
			p.nat.Release()
		}
		if len(errs) > 0 {
			err = fmt.Errorf("close torrent peer: %v", errs)
		}
	})
	return err
}

// addWebseeds mounts the operator's BEP 19 origins on a transfer. Webseeds are an
// addition to the swarm, never a substitute for verification: every piece these
// origins deliver is hashed against the metainfo like a peer's, so a bad origin
// costs a wasted request, not a bad artifact.
//
// A URL this build cannot dial is reported and skipped rather than failing the
// transfer: the swarm path is still there, and one typo in a list of origins must
// not make a clone impossible.
func (p *Peer) addWebseeds(t *torrent.Torrent, spec FetchSpec, label string) {
	if len(spec.Webseeds) == 0 {
		return
	}
	if !p.webseeds {
		warnFetch(spec, "ignoring %d webseed(s) for %s: this client does not fetch over HTTP", len(spec.Webseeds), label)
		return
	}
	urls := make([]string, 0, len(spec.Webseeds))
	for _, raw := range spec.Webseeds {
		checked, err := artifact.ValidateWebseedURL(raw)
		if err != nil {
			warnFetch(spec, "%v", err)
			continue
		}
		urls = append(urls, checked)
	}
	if len(urls) == 0 {
		return
	}
	// The body rate limiter is the client's own download limiter, so an HTTP
	// origin is bounded by the same GOT_MAX_DOWNLOAD budget as the swarm instead
	// of adding an invisible second allowance. A nil limiter means unlimited,
	// which is the library's default and got's when --max-download is unset.
	t.AddWebSeeds(urls, torrent.WebSeedResponseBodyRateLimiter(p.webseedLimiter))
}

// warnFetch reports a degraded webseed setup when the caller asked to hear it.
func warnFetch(spec FetchSpec, format string, args ...any) {
	if spec.Warn == nil {
		return
	}
	spec.Warn(fmt.Sprintf(format, args...))
}

// prepareFetch validates a spec before any network work.
func (p *Peer) prepareFetch(spec FetchSpec) (fetchTarget, []torrent.PeerInfo, error) {
	target, err := parseSpecMetainfo(spec)
	if err != nil {
		return fetchTarget{}, nil, err
	}
	peers, err := p.validatePeers(spec)
	if err != nil {
		return fetchTarget{}, nil, err
	}
	return target, peers, nil
}

// parseSpecMetainfo validates the identity part of a spec: exact metainfo when
// the caller has it, an opaque identity otherwise.
func parseSpecMetainfo(spec FetchSpec) (fetchTarget, error) {
	if len(spec.Metainfo) == 0 {
		if !spec.Identity.Known() {
			return fetchTarget{}, fmt.Errorf("no torrent identity supplied")
		}
		return fetchTarget{identity: spec.Identity}, nil
	}
	info, err := artifact.ParsePeerMetainfo(spec.Metainfo)
	if err != nil {
		return fetchTarget{}, err
	}
	identity := spec.Identity
	if !identity.Known() {
		identity, err = IdentityFromInfo(info)
	} else {
		err = identity.Matches(info)
	}
	if err != nil {
		return fetchTarget{}, err
	}
	return fetchTarget{identity: identity, info: info}, nil
}

// validatePeers turns a spec into a dialable peer list. An empty list is only
// acceptable when a peer source exists, because that is the "nobody yet, keep
// asking" mode (G10 item 2); without one it is a caller error and says so with
// the remedy instead of waiting for a peer that cannot arrive. A tracker is
// such a source: announcing on and announce URLs on this torrent mean the
// library's announce schedule can introduce peers on its own (plan/tracker.md
// gate 3). Under --no-announce the refusal stands, because the process has
// silenced every announce and no peer can arrive.
func (p *Peer) validatePeers(spec FetchSpec) ([]torrent.PeerInfo, error) {
	// Drop addresses that are this node: a hint, a DHT answer or a PEX message can all carry
	// our own address back, and dialling it only produces sockets that never connect.
	peers, err := peerInfos(spec.Peers)
	if err != nil {
		return nil, err
	}
	if len(peers) == 0 && spec.Discover == nil && !p.trackerDiscovery(spec) && len(spec.Webseeds) == 0 {
		return nil, fmt.Errorf("%w: no peers supplied for %s and no discovery source; "+
			"pass an explicit peer address, a magnet with x.pe, or enable discovery",
			ErrNoPeers, labelFor(spec, artifact.Info{}))
	}
	return peers, nil
}

// trackerDiscovery reports whether this transfer can find peers through
// trackers: announcing on, and announce URLs on this torrent after the merge
// of the peer's configured tiers and the spec's own (the magnet tr= case).
func (p *Peer) trackerDiscovery(spec FetchSpec) bool {
	if !p.TrackersEnabled() {
		return false
	}
	if len(p.trackerTiers(spec.Trackers)) > 0 {
		return true
	}
	if len(spec.Metainfo) == 0 {
		return false
	}
	// Exact metainfo is itself a tracker carrier. Looking only at configured
	// and locator tiers made a tracker-only .torrent fetch fail before mount.
	mi, err := metainfo.Load(bytes.NewReader(spec.Metainfo))
	return err == nil && len(mi.UpvertedAnnounceList()) > 0
}

// dropSelf removes candidates that name this node. A peer hint, a DHT answer or a PEX
// message can all carry our own address back, and dialling it only produces sockets that
// never connect: a home router rarely routes a host to its own external address.
func (p *Peer) dropSelf(peers []torrent.PeerInfo) []torrent.PeerInfo {
	if len(peers) == 0 || len(p.addrs) == 0 {
		return peers
	}
	own := make(map[string]struct{}, len(p.addrs))
	for _, addr := range p.addrs {
		if normalized, err := PeerAddr(addr); err == nil {
			own[normalized] = struct{}{}
		}
	}
	if len(own) == 0 {
		return peers
	}
	kept := make([]torrent.PeerInfo, 0, len(peers))
	for _, info := range peers {
		if _, isSelf := own[info.Addr.String()]; isSelf {
			continue
		}
		kept = append(kept, info)
	}
	return kept
}

// labelFor names a transfer in errors before its metadata is known.
func labelFor(spec FetchSpec, info artifact.Info) string {
	if info.Name != "" {
		return info.Name
	}
	if spec.Identity.Known() {
		return spec.Identity.Primary()
	}
	return "torrent"
}

// verifyArtifact checks downloaded bytes against the metainfo and the digest the
// caller holds. The digest is what a signed snapshot names, so it is checked
// before anything downstream trusts the file.
func verifyArtifact(dataDir string, info artifact.Info, wantSHA256 string) (string, error) {
	path := filepath.Join(dataDir, info.Name)
	digest, size, err := fsx.HashFile(path)
	if err != nil {
		return "", fmt.Errorf("hash downloaded artifact %s: %w", info.Name, err)
	}
	if size != info.Length {
		return "", fmt.Errorf("%w: %s is %d bytes, metainfo says %d", ErrArtifactMismatch, info.Name, size, info.Length)
	}
	if wantSHA256 != "" && digest != wantSHA256 {
		return "", fmt.Errorf("%w: %s has sha256 %s, signed snapshot says %s",
			ErrArtifactMismatch, info.Name, digest, wantSHA256)
	}
	return path, nil
}

// infoFromTorrent reads the validated view of a completed torrent.
func infoFromTorrent(t *torrent.Torrent) (artifact.Info, error) {
	miBytes, err := encodeMetainfo(t)
	if err != nil {
		return artifact.Info{}, err
	}
	return artifact.ParsePeerMetainfo(miBytes)
}
