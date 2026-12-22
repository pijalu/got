// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package torrentx runs got's torrent clients: a hybrid peer that downloads and
// serves at the same time (docs/archive/plan.md §9.6), a seeder built on it, and the
// deterministic loopback configuration every test depends on.
//
// Every client here is deliberately offline by itself — no DHT, no trackers, no
// PEX, no uTP, no IPv6, explicit peers only. Discovery is `internal/swarm`'s job
// and hands validated addresses in, which keeps "who to talk to" and "how to
// transfer" separable and testable in isolation.
package torrentx

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"

	"github.com/pijalu/got/internal/logx"
)

// DefaultTimeout bounds a single transfer when the caller does not
// supply a context deadline.
const DefaultTimeout = 2 * time.Minute

var (
	// ErrDownloadTimeout reports an artifact that did not fully arrive.
	ErrDownloadTimeout = errors.New("timed out transferring artifact")
	// ErrArtifactMismatch reports downloaded bytes that are not the signed ones.
	ErrArtifactMismatch = errors.New("downloaded artifact does not match the expected digest")
)

// DirStorage is the storage every got peer uses for one directory: the
// library's file storage over plain final files, with piece completion held in the
// directory's own verified index. A got artifact is a single-file torrent whose
// bytes are hashed against the metainfo, and the index keeps what that hashing
// established — digest, size, mtime and completed pieces — so a restarted seeder
// reuses it instead of reading every artifact twice over before serving one byte
// (verified.go, issue #127). The index is written atomically under a per-directory
// lock, which is what makes it safe for a live publisher and the daemon that takes
// its seed over to hold the same directory (docs/archive/plan/daemon.md §4).
// Part files are off, so the layout stays exactly what publish staged: <name>
// and its <name>.torrent beside it, both human-editable.
func DirStorage(dir string) storage.ClientImplCloser {
	return storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   dir,
		PieceCompletion: verifiedFor(dir),
		UsePartFiles:    g.Some(false),
		// Classic file IO, not the library's mmap default: got seeds bytes in
		// directories it does not own exclusively — a publisher can restage,
		// a coordinated prune deletes and rewrites — and the library says a
		// mapped file must not be replaced or truncated underneath the
		// mapping (that faults the process instead of erroring). Classic IO
		// also keeps no handle between reads, so a seeding torrent never
		// pins a pack on Windows for longer than a read takes.
		DisableMmap: true,
		Logger:      logx.Slogger(),
	})
}

// LoopbackConfig returns a client configuration that never leaves the host and
// never talks to a tracker, DHT node, PEX peer, or uTP socket. Tests use it so a
// transfer cannot depend on the network around the machine.
func LoopbackConfig(dataDir, listenAddr string) *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = dataDir
	cfg.DefaultStorage = DirStorage(dataDir)
	cfg.ListenHost = torrent.LoopbackListenHost
	cfg.ListenPort = 0
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisablePEX = true
	cfg.DisableUTP = true
	cfg.DisableIPv6 = true
	cfg.DisableWebtorrent = true
	cfg.DisableWebseeds = true
	cfg.NoDefaultPortForwarding = true
	// The library narrates piece bookkeeping and peer churn at warning level, even on runs
	// that succeed; see internal/logx for why that is off unless asked for.
	cfg.Slogger = logx.Slogger()
	if listenAddr != "" {
		cfg.SetListenAddr(listenAddr)
	}
	return cfg
}

// PublicConfig returns the configuration a real swarm runs on: the socket listens
// on every interface so other machines can dial in, and peer discovery is enabled
// (DHT, PEX, uTP, IPv6) because that is the only way to find peers without being
// handed their addresses. Tracker announcing is enabled at this low-level API:
// a torrent with no configured or metainfo trackers announces to nothing; one
// that names trackers (BEP 12) announces to them, which
// is the ordinary BitTorrent contract. Explicit --no-announce sets
// PeerConfig.NoAnnounce and turns even that off.
//
// The torrent library's implicit forwarding is disabled because got retains and
// releases its own router mappings. Peer.AdvertiseAddrs tries UPnP, then bounded
// NAT-PMP, and prefers a proven public edge or directly bound public address.
// When neither is available, private addresses remain explicitly labeled hints.
//
// Local service discovery (BEP 14) is the one carrier this configuration leaves
// off: it broadcasts to a network got does not otherwise touch, so only
// PublicConfigWithLocalDiscovery opts in (P2 of the reachability plan).
func PublicConfig(dataDir, listenAddr string) *torrent.ClientConfig {
	return publicConfig(dataDir, listenAddr, false)
}

// PublicConfigWithLocalDiscovery is PublicConfig with BEP 14 local service
// discovery turned on: multicast announces over every interface (the empty Ifi
// the library defaults to, IPv4 only), so two machines on one LAN find each
// other with no tracker, DHT entry, or hand-supplied hint. It is a separate
// constructor so no caller enables a broadcasting carrier by forgetting a flag,
// and got's torrents are non-private, so the library's private-torrent guard
// does not suppress these announces.
func PublicConfigWithLocalDiscovery(dataDir, listenAddr string) *torrent.ClientConfig {
	return publicConfig(dataDir, listenAddr, true)
}

// publicConfig builds the public client configuration; localDiscovery is the BEP
// 14 switch, set only through PublicConfigWithLocalDiscovery.
func publicConfig(dataDir, listenAddr string, localDiscovery bool) *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = dataDir
	cfg.DefaultStorage = DirStorage(dataDir)
	cfg.ListenHost = func(string) string { return "" } // all interfaces
	cfg.ListenPort = 0
	// Webseeds stay off: this protocol has none, so honouring a ws hint would
	// promise a fetch path got does not implement.
	cfg.DisableWebseeds = true
	cfg.DisableWebtorrent = true
	// Port forwarding is torrentx's job, not the library's: the mapper owns
	// one mapping it can prove and advertise (and delete on Close), where the
	// library's invisible forwarding left a hole nobody could name. peerNAT
	// installs the UPnP mapper for every public wildcard peer.
	cfg.NoDefaultPortForwarding = true
	// One discovery owner: internal/dhtx resolves repository names and hands peer lists in,
	// and the torrent client's own DHT duplicated that work — it also rediscovered this
	// node's announced address and dialled it, which a home router cannot hairpin. PEX stays
	// on, because swapping connected peers is how a swarm spreads addresses we did not have
	// to look up ourselves.
	cfg.NoDHT = true
	if localDiscovery {
		// Empty Ifi means every interface and Ip6 stays false: the library's
		// default, and the narrowest useful scope for a LAN broadcast.
		cfg.LocalServiceDiscovery = &torrent.LocalServiceDiscoveryConfig{}
	}
	cfg.Slogger = logx.Slogger()
	if listenAddr != "" {
		cfg.SetListenAddr(listenAddr)
		if bindsAnIPv4Literal(listenAddr) {
			// An explicit IPv4 host names no IPv6 socket, and asking the library to
			// listen on both would refuse to start at all with "no suitable address
			// found". One bound host means one address family.
			cfg.DisableIPv6 = true
		}
	}
	return cfg
}

// bindsAnIPv4Literal reports whether a listen address pins an IPv4 address, as
// opposed to a wildcard bind or a DNS name, which work for either family.
func bindsAnIPv4Literal(listenAddr string) bool {
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.To4() != nil
}

// Seeder publishes staged artifacts to explicit peers until it is closed. It is a
// Peer holding a fixed set of torrents, so one client serves every torrent of a
// publication (chunks plus snapshot) from a single address.
type Seeder struct {
	peer        *Peer
	names       []string
	listenHost  string
	announcedAt []string
}

// listenHostOf returns the host part of a listen address, or "" when it binds every
// interface: only an explicit host tells the publication what to announce verbatim.
func listenHostOf(listenAddr string) string {
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		return ""
	}
	return host
}

// peerNAT picks the router-mapping owner. A public wildcard peer needs a
// proven mapping for the edge it advertises; absent an injected mapper it
// takes the production UPnP one. Loopback or explicitly bound peers never
// ask a router anything: their bind truth is already the announce truth.
func peerNAT(cfg PeerConfig) NATMapper {
	if cfg.NATMapper != nil {
		return cfg.NATMapper
	}
	if !cfg.Public || listenHostOf(cfg.ListenAddr) != "" {
		return nil
	}
	return NewUPNPNATMapper()
}

// Seed starts seeding the files described by metainfos, which must already live
// at dataDir/<torrent name>. Every metainfo is validated and its data verified
// before it is served, so a caller cannot seed an unsafe or corrupt descriptor.
func Seed(ctx context.Context, dataDir, listenAddr string, metainfos ...[]byte) (*Seeder, error) {
	return SeedWithLimits(ctx, dataDir, listenAddr, Limits{}, nil, false, false, "", metainfos...)
}

// SeedWithLimits is Seed under explicit resource bounds. A seeder someone leaves running
// needs to be able to say how much of the host it may use, so the limits travel with the
// call rather than through package state. trackers are announce URL tiers merged into
// every torrent the seeder mounts; empty keeps it trackerless. noAnnounce is the
// --no-announce switch: it silences tracker announcing even when the mounted
// metainfos name trackers (docs/archive/plan/tracker.md §3). advertise pins the host or
// host:port consumers should dial; empty keeps automatic address selection.
func SeedWithLimits(ctx context.Context, dataDir, listenAddr string, limits Limits,
	trackers [][]string, noTrackers, noAnnounce bool, advertise string, metainfos ...[]byte) (*Seeder, error) {
	return SeedWithPeerConfig(ctx, PeerConfig{DataDir: dataDir, ListenAddr: listenAddr, Public: true, Limits: limits,
		Trackers: trackers, NoTrackers: noTrackers, NoAnnounce: noAnnounce, Advertise: advertise}, metainfos...)
}

// SeedWithPeerConfig is Seed with the complete publisher listener policy,
// including an optional authenticated outbound got-relay.
func SeedWithPeerConfig(ctx context.Context, cfg PeerConfig, metainfos ...[]byte) (*Seeder, error) {
	if len(metainfos) == 0 {
		return nil, errors.New("seed: no metainfo supplied")
	}
	peer, err := OpenPeer(cfg)
	if err != nil {
		return nil, err
	}
	seeder := &Seeder{peer: peer, listenHost: listenHostOf(cfg.ListenAddr)}
	if err := seeder.Add(ctx, metainfos...); err != nil {
		_ = peer.Close()
		return nil, err
	}
	return seeder, nil
}

// Add verifies and serves additional artifacts on the seeder's existing
// listener. Automatic publications therefore keep one stable dial address and
// continue serving earlier pinned snapshots alongside the newest one.
func (s *Seeder) Add(ctx context.Context, metainfos ...[]byte) error {
	if len(metainfos) == 0 {
		return errors.New("seed: no metainfo supplied")
	}
	for _, miBytes := range metainfos {
		info, err := s.peer.Hold(ctx, miBytes)
		if err != nil {
			return err
		}
		s.names = append(s.names, info.Name)
	}
	return nil
}

// Addrs returns the addresses a consumer can dial, not the addresses the socket is
// bound to: a wildcard bind produces `0.0.0.0:port`, which names no machine and must
// never reach a pointer or a magnet link.
func (s *Seeder) Addrs() []string {
	if s.announcedAt == nil {
		s.announcedAt = s.peer.announceAddrs(s.listenHost, s.peer.natProver(true))
	}
	return s.refreshRelayAddrs(s.announcedAt)
}

// Port returns the dialable port announcements must carry.
func (s *Seeder) Port() (int, error) { return s.peer.Port() }

// InfoHash returns the first seeded artifact's v1 info-hash in lowercase hex.
func (s *Seeder) InfoHash() string {
	hashes := s.peer.Hashes()
	if len(hashes) == 0 {
		return ""
	}
	return hashes[0]
}

// SeededInfoHashes returns every seeded info-hash in publication order.
func (s *Seeder) SeededInfoHashes() []string { return s.peer.Hashes() }

// Hashes is SeededInfoHashes under the name a reporting caller uses, so a seeder
// and a cache server are interchangeable where counters are printed.
func (s *Seeder) Hashes() []string { return s.peer.Hashes() }

// AnnounceHashes includes every alias for hybrid seeding.
func (s *Seeder) AnnounceHashes() []string { return s.peer.AnnounceHashes() }

// Uploaded reports the payload bytes this seeder has sent for one info-hash.
func (s *Seeder) Uploaded(infoHash string) int64 { return s.peer.Uploaded(infoHash) }

// ActivePeers reports how many peer connections one seeded torrent holds right now.
func (s *Seeder) ActivePeers(infoHash string) int { return s.peer.ActivePeers(infoHash) }

// TrackerAnnouncing is the peer gauge under the seeder's name: how many of the
// mounted torrents carry announce URLs after the configured tiers merged in.
func (s *Seeder) TrackerAnnouncing() int64 { return s.peer.TrackerAnnouncing() }

// PunchStats is the peer's holepunch counters under the seeder's name.
func (s *Seeder) PunchStats() PunchCounters { return s.peer.PunchStats() }

// PeerCap is the established-connection cap the seeder holds for one torrent under
// the seeder's name: the per-torrent share of the client-wide peer budget.
func (s *Seeder) PeerCap(infoHash string) int { return s.peer.PeerCap(infoHash) }

// PeerBudget is the client-wide peer budget in force under the seeder's name.
func (s *Seeder) PeerBudget() PeerBudget { return s.peer.PeerBudget() }

// SetLimits changes the seeder's caps while it runs, under the seeder's name: the
// publication keeps its address and its connections, and only the budget changes.
func (s *Seeder) SetLimits(limits Limits) error { return s.peer.SetLimits(limits) }

// SetAltSpeed installs or removes the reduced-cap window under the seeder's name.
func (s *Seeder) SetAltSpeed(window AltSpeedWindow) error { return s.peer.SetAltSpeed(window) }

// EffectiveLimits is what the seeder is running with right now: the configured caps
// reduced by the alt-speed window when it is open.
func (s *Seeder) EffectiveLimits() Limits { return s.peer.EffectiveLimits() }

// AltSpeedActive reports whether the seeder's reduced-cap window is open.
func (s *Seeder) AltSpeedActive() bool { return s.peer.AltSpeedActive() }

// LocalDiscovery is the peer's BEP 14 state under the seeder's name.
func (s *Seeder) LocalDiscovery() bool { return s.peer.LocalDiscovery() }

// SuperSeeding is the peer's BEP 16 initial-seeder state under the seeder's
// name: true while a complete seed is metering its uploads, which is what a
// publication reports rather than the flag it was started with.
func (s *Seeder) SuperSeeding() bool { return s.peer.SuperSeeding() }

// Name returns the first seeded artifact's file name.
func (s *Seeder) Name() string {
	if len(s.names) == 0 {
		return ""
	}
	return s.names[0]
}

// Close stops seeding and releases the client's sockets and files. It is safe to
// call more than once, so callers can stop serving early in a test or on a
// signal and still defer it.
func (s *Seeder) Close() {
	if err := s.peer.Close(); err != nil {
		reportClose(err)
	}
}

// reportClose records a failed client close without failing a caller that is
// already shutting down.
func reportClose(err error) {
	log.Printf("torrentx: %v", err)
}

// DownloadSpec describes one artifact transfer by exact metainfo.
type DownloadSpec struct {
	// DataDir receives the artifact file.
	DataDir string
	// Metainfo is the exact bencoded torrent bytes from the signed snapshot.
	Metainfo []byte
	// Peers are explicit "host:port" addresses; swarm discovery is disabled.
	Peers []string
	// Trackers are announce tiers the locator carried (magnet tr=), merged
	// into the transfer torrent as availability hints.
	Trackers [][]string
	// NoTrackers suppresses configured, locator, and metainfo announce URLs.
	NoTrackers bool
	// WantSHA256 is the digest the downloaded file must match.
	WantSHA256 string
	// Timeout bounds the transfer when ctx has no deadline.
	Timeout time.Duration
}

// Download fetches one artifact with a throwaway client and verifies its digest
// before returning the local path. It is the one-shot form; a client that should
// keep serving what it fetched uses Peer directly.
func Download(ctx context.Context, spec DownloadSpec) (string, error) {
	peer, err := OpenPeer(PeerConfig{DataDir: spec.DataDir, NoSeed: true, Trackers: spec.Trackers, NoTrackers: spec.NoTrackers})
	if err != nil {
		return "", err
	}
	defer func() { _ = peer.Close() }()
	return peer.Fetch(ctx, FetchSpec{
		Metainfo:   spec.Metainfo,
		Peers:      spec.Peers,
		Trackers:   spec.Trackers,
		WantSHA256: spec.WantSHA256,
		Timeout:    spec.Timeout,
	})
}

// timeoutOr bounds a transfer when the caller supplied no deadline.
func timeoutOr(d time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return DefaultTimeout
}

// waitForInfo waits for the info dict, which a magnet or info-hash transfer must
// exchange before any bytes can be requested.
func waitForInfo(ctx context.Context, t *torrent.Torrent, name string) error {
	select {
	case <-t.GotInfo():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: waiting for metainfo of %s: %v", ErrDownloadTimeout, name, ctx.Err())
	}
}

// waitForComplete waits for every piece the torrent describes.
func waitForComplete(ctx context.Context, t *torrent.Torrent, name string) error {
	select {
	case <-t.Complete().On():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %s: %v", ErrDownloadTimeout, name, ctx.Err())
	}
}

// listenAddrs collects the addresses the client is listening on. With a wildcard
// bind these are unspecified addresses, which is why announcing them is a separate
// question: see announceAddrs.
func listenAddrs(client *torrent.Client) []string {
	var addrs []string
	for _, addr := range client.ListenAddrs() {
		addrs = append(addrs, addr.String())
	}
	return addrs
}

// peerInfos turns validated addresses into torrent peer infos. They are hints,
// never trusted: the library reads PeerInfo.Trusted as "this peer is not to be
// refused", which would exempt an operator- or DHT-supplied address from the
// IPBlocklist and from the ban a peer earns by serving bytes that fail a piece
// hash. A hint decides only where to look; the bytes it leads to are still
// verified, and a peer that lies is still refused.
func peerInfos(addrs []string) ([]torrent.PeerInfo, error) {
	infos := make([]torrent.PeerInfo, 0, len(addrs))
	for _, addr := range addrs {
		resolved, err := PeerAddr(addr)
		if err != nil {
			return nil, err
		}
		infos = append(infos, torrent.PeerInfo{Addr: torrent.StringAddr(resolved)})
	}
	return infos, nil
}

// PeerAddr validates a peer address: any host another machine can be reached at,
// which is the whole point of a distributed swarm. A DNS name is accepted as well
// as an IP literal, because that is what people share.
//
// Wildcard addresses and port 0 are refused: they name no peer, so dialling them
// can only time out. Everything else is the caller's business — a hint is a hint,
// and the bytes it leads to are still verified.
func PeerAddr(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("peer address %q: %w", addr, err)
	}
	if host == "" {
		return "", fmt.Errorf("peer address %q has no host", addr)
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsMulticast()) {
		return "", fmt.Errorf("peer address %q is not dialable: %s names no single host", addr, host)
	}
	if port == "" || port == "0" {
		return "", fmt.Errorf("peer address %q has no dialable port", addr)
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", fmt.Errorf("peer address %q has a malformed port %q", addr, port)
	}
	return net.JoinHostPort(host, port), nil
}
