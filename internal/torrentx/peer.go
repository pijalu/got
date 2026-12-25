// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/iplist"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/types/infohash"
	"golang.org/x/time/rate"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
)

// Peer is one torrent client on one data directory. Unlike a throwaway download
// client it is a hybrid: it uploads every torrent it holds while it downloads
// the ones it still needs, which is what makes a verified cache servable and the
// network self-sustaining (docs/archive/plan.md §9.6, G10 item 4).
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

	// encryption mirrors the posture the client was started with: the library
	// keeps it inside the client config, so it is stored for status to report
	// the effective policy rather than the operator's request.
	encryption EncryptionPolicy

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

	// limits is the operator's resource budget, kept because the per-torrent
	// peer caps are derived from it as torrents are mounted and dropped: the
	// client configuration carries only the client-wide counters (limits.go),
	// never a per-torrent share that changes with the mounted count.
	limits Limits
	// qos is the runtime bandwidth policy: the caps the client's limiters hold
	// right now, the alt-speed window, and the per-repository caps (qos.go).
	qos *qosState
	// qosStop ends the tick that re-reads the alt-speed window.
	qosStop chan struct{}
	// qosInterval is the alt-speed re-read period; zero means the default.
	qosInterval time.Duration
	// budgetMu guards what the last derivation produced, which is the effective
	// number status reports (budget.go).
	budgetMu       sync.Mutex
	budgetTorrents int
	budgetCap      int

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

	// nat owns the router mapping behind a wildcard public bind: the ladder
	// advertises the edge it proves, and Release on Close
	// unpunches the hole. nil means the peer never asks for a mapping.
	nat NATMapper
	// outboundAddrs discovers interface addresses through route selection.
	// Tests replace it to pin public/private ordering hermetically.
	outboundAddrs func() []string

	// advertiseOverride is the operator-pinned announce address, announced
	// verbatim with the advertised port. Empty means the ladder decides.
	advertiseOverride string

	relayMu       sync.Mutex
	relay         *gotrelay.Publisher
	relayEndpoint string
	relayKey      []byte
	relayCertPin  string
	relayRoutes   map[[20]byte]Identity
	liveRelay     atomic.Pointer[gotrelay.Publisher]

	// ipBlocklist is the operator's refusal list, kept so auto-relay can
	// exclude blocklisted relay candidates too.
	ipBlocklist iplist.Ranger
	// auto and autoListener are owned by the single attach helper under autoMu.
	// autoListener is created once and closed only after client.Close.
	autoMu       sync.Mutex
	auto         *autoRelayController
	autoListener *autoRelayListener
	autoClosed   bool
}

// OpenPeer starts a hybrid peer. The socket is opened before anything else so a
// caller can read the port it got and announce it.
func OpenPeer(cfg PeerConfig) (*Peer, error) {
	if err := validatePeerRelayAutoConfig(cfg); err != nil {
		return nil, err
	}
	relayEndpoint, relayKey, err := loadPeerRelayConfig(cfg)
	if err != nil {
		return nil, err
	}
	clientCfg := clientConfigFor(cfg)
	peer := &Peer{
		dataDir:           cfg.DataDir,
		listenHost:        listenHostOf(cfg.ListenAddr),
		trackers:          cfg.Trackers,
		announceEnabled:   !clientCfg.DisableTrackers,
		localDiscovery:    clientCfg.LocalServiceDiscovery != nil,
		superSeed:         cfg.SuperSeed,
		webseeds:          cfg.Webseeds,
		limits:            cfg.Limits,
		qos:               newQoS(cfg.Limits, clientCfg.UploadRateLimiter, clientCfg.DownloadRateLimiter),
		qosStop:           make(chan struct{}),
		qosInterval:       cfg.QoSInterval,
		encryption:        cfg.Encryption,
		webseedLimiter:    clientCfg.DownloadRateLimiter,
		byHash:            make(map[string]*torrent.Torrent),
		connected:         make(map[string]map[string]struct{}),
		relayRoutes:       make(map[[20]byte]Identity),
		nat:               peerNAT(cfg),
		outboundAddrs:     primaryOutboundAddrs,
		advertiseOverride: cfg.Advertise,
		relayEndpoint:     relayEndpoint,
		relayKey:          relayKey,
		relayCertPin:      cfg.RelayCertPin,
		ipBlocklist:       cfg.IPBlocklist,
	}
	previousHandshake := clientCfg.Callbacks.CompletedHandshake
	clientCfg.Callbacks.CompletedHandshake = func(conn *torrent.PeerConn, hash infohash.T) {
		if previousHandshake != nil {
			previousHandshake(conn, hash)
		}
		peer.recordConnected(hash.String(), conn.RemoteAddr)
	}
	if cfg.Webseeds {
		peer.captureWebseedWarnings(clientCfg)
	}
	client, err := startClient(clientCfg)
	if err != nil {
		return nil, fmt.Errorf("start torrent peer: %w", err)
	}
	peer.client = client
	peer.addrs = listenAddrs(client)
	if len(peer.addrs) == 0 {
		partErr := peer.Close()
		return nil, fmt.Errorf("torrent peer is not listening on any address: %v", partErr)
	}
	if cfg.RelayAuto {
		if _, err := peer.attachAutoRelay(newAutoRelayController(peer, cfg.RelayBootstrap, cfg.IPBlocklist)); err != nil {
			_ = peer.Close()
			return nil, err
		}
	}
	peer.startQoSTick()
	return peer, nil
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

// Hold registers a torrent whose bytes this peer has and verifies them against
// the metainfo before serving: a peer that serves bytes it has not checked would
// hand out corruption under a content address.
func (p *Peer) Hold(ctx context.Context, miBytes []byte) (artifact.Info, error) {
	return p.HoldIn(ctx, p.dataDir, miBytes)
}

// HoldIn is Hold for bytes that live outside the peer's own data directory,
// which is how the transfer engine seeds a repository in place from the
// directory that owns it (docs/archive/plan/daemon.md §4).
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
	// A previous run that read every byte of this artifact left a record in the
	// directory's verified index, and unchanged bytes reuse it instead of being
	// read twice over before one byte is served (verified.go).
	store := verifiedFor(dir)
	reused := store.verifiedReuse(info)
	digest := ""
	if !reused {
		computed, _, err := hashFile(filepath.Join(dir, info.Name))
		if err != nil {
			return artifact.Info{}, fmt.Errorf("hold data for %s: %w", info.Name, err)
		}
		digest = computed
	}
	t, err := p.register(miBytes, info, nil)
	if err != nil {
		return artifact.Info{}, err
	}
	if err := verifyHeld(ctx, store, t, info, digest, reused); err != nil {
		return artifact.Info{}, err
	}
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return artifact.Info{}, err
	}
	if err := p.registerRelay(ctx, identity); err != nil {
		return artifact.Info{}, err
	}
	p.notifyAutoRelay()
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
		p.dropRelay(identity)
	}
	p.notifyAutoRelay()
	// Leave no torrent in a mode nobody asked for: a dropped torrent that the
	// client hands back on a later registration must start clean.
	p.clearSuperSeeding(t)
	// The repository assignment and its cap go with the torrent for the same
	// reason: the retirements are the repository's, and the next mount of this
	// info-hash is not yet known to belong to any repository.
	p.qos.mu.Lock()
	for hash := range removed {
		p.qos.unlinkLocked(hash)
	}
	p.qos.mu.Unlock()
	t.SetRateLimiters(nil, nil)
	t.Drop()
	// The retired torrent's share of the client-wide peer budget is now free, so
	// the torrents that remain are re-derived and may hold more (budget.go).
	p.rebalancePeers()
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
	err = p.rememberLocked(info, t)
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	// Mounting a torrent changes every torrent's share of the client-wide peer
	// budget, so the caps are derived again here rather than at start-up.
	p.rebalancePeers()
	return t, nil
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
	// A torrent whose metadata arrived mid-transfer joins the budget here: it is
	// mounted now, so the shares of the torrents already held shrink with it.
	p.rebalancePeers()
	identity, err := IdentityFromInfo(info)
	if err != nil {
		return err
	}
	if err := p.registerRelay(ctx, identity); err != nil {
		return err
	}
	p.notifyAutoRelay()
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

// Close stops serving and releases the client. It is safe to call twice.
func (p *Peer) Close() error {
	var err error
	p.closeOnce.Do(func() {
		p.autoMu.Lock()
		p.autoClosed = true
		auto, autoListener := p.auto, p.autoListener
		p.autoMu.Unlock()
		// Auto controller first: join its loop and every session pump before
		// the client and its listeners go away.
		if auto != nil {
			auto.close()
		}
		p.closeRelay()
		// The alt-speed tick stops with the peer: a goroutine that outlived the
		// client it re-reads for would be a leak every test would notice.
		close(p.qosStop)
		// Clear super-seeding before the client goes: the switch belongs to the
		// torrent object, and Close is the last place the peer can say it holds
		// no torrent in that mode.
		for _, t := range p.heldTorrents() {
			p.clearSuperSeeding(t)
		}
		// The direct client next: no inbound peer should land on a port whose
		// forwarding is about to disappear.
		errs := p.client.Close()
		if autoListener != nil {
			// cl.closed is already set by client.Close: unblocking Accept now
			// exits acceptConnections with zero spin.
			_ = autoListener.Close()
		}
		if p.nat != nil {
			p.nat.Release()
		}
		if len(errs) > 0 {
			err = fmt.Errorf("close torrent peer: %v", errs)
		}
	})
	return err
}
