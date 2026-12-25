// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2/krpc"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/relaydir"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/torrentx"
)

// startDirPrivateDHT opens a real loopback dhtx.Node with the default literal
// peer store (PeerStore nil selects dhtx's literal memoryPeerStore).
func startDirPrivateDHT(t *testing.T, bootstrap []string, onQuery func(*krpc.Msg)) *dhtx.Node {
	t.Helper()
	cfg := dhtx.Config{ListenAddr: "127.0.0.1:0", Bootstrap: bootstrap}
	if onQuery != nil {
		cfg.OnQuery = func(m *krpc.Msg, _ net.Addr) bool {
			onQuery(m)
			return true // run dhtx's real default query handler
		}
	}
	node, err := dhtx.New(cfg)
	if err != nil {
		t.Fatalf("start private dht node: %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })
	return node
}

func runDirRelayAnnounce(t *testing.T, port int, bootstrap []string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- relaydir.RunAnnounce(ctx, relaydir.AnnounceConfig{
			Port:            port,
			ListenAddr:      "127.0.0.1:0",
			Bootstrap:       bootstrap,
			GlobalBootstrap: true, // explicit Bootstrap must suppress public routers
			Interval:        3 * time.Second,
			RoundTimeout:    8 * time.Second,
			Logf:            func(msg string) { t.Logf("relay announce: %s", msg) },
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("RunAnnounce returned %v, want nil on context cancel", err)
		}
	})
}

// dirUnusedPrivateIP returns an RFC1918 IPv4 address not assigned to any local
// interface, so an outboundAddrs hint using it is non-public and undialable.
func dirUnusedPrivateIP(t *testing.T) string {
	t.Helper()
	local := make(map[string]bool)
	ifaces, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatalf("list interface addrs: %v", err)
	}
	for _, a := range ifaces {
		if ipnet, ok := a.(*net.IPNet); ok {
			local[ipnet.IP.String()] = true
		}
	}
	for i := 1; i < 200; i++ {
		for _, candidate := range []string{
			fmt.Sprintf("192.168.251.%d", i),
			fmt.Sprintf("10.252.253.%d", i),
		} {
			if !local[candidate] {
				return candidate
			}
		}
	}
	t.Fatal("could not find an unassigned RFC1918 candidate")
	return ""
}

type dirPubFixture struct {
	repoID, dataDir, wantHead, wantFile, wantContent string
	key                                              *identity.Key
	pub                                              *publish.Result
}

func stageDirGitPublication(t *testing.T, root string) dirPubFixture {
	t.Helper()
	repoDir := root + "/work"
	gittest.InitWorktree(t, repoDir, "main")
	var sb strings.Builder
	for i := 0; i < 8192; i++ {
		fmt.Fprintf(&sb, "line %05d: relay directory proof payload %x\n", i, i*i+17)
	}
	content := sb.String()
	gittest.Commit(t, repoDir, "payload.txt", content, "add relay payload")
	wantHead := gittest.Head(t, repoDir)
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res, err := publish.Publish(ctx, publish.Options{
		RepoPath:    repoDir,
		PointerPath: root + "/publisher-only-pointer.json",
		ListenAddr:  "127.0.0.1:0",
		NoTrackers:  true,
		Now:         func() time.Time { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("stage publication: %v", err)
	}
	// Only our auto-relay Peer may serve the staged torrents: close the
	// temporary loopback seeder publish created so no direct server survives.
	res.Seeder.Close()
	key, err := publish.LoadKey(gitDir)
	if err != nil {
		t.Fatalf("load publisher key: %v", err)
	}
	if len(res.Chunks) == 0 || res.SnapshotArtifact.InfoHash == "" {
		t.Fatalf("publication staged %d chunks, snapshot hash %q", len(res.Chunks), res.SnapshotArtifact.InfoHash)
	}
	return dirPubFixture{
		repoID: key.ID(), key: key, pub: res, dataDir: publish.DataDir(state.PublisherDir(gitDir)),
		wantHead: wantHead, wantFile: "payload.txt", wantContent: content,
	}
}

func holdDirPublication(t *testing.T, p *torrentx.Peer, fx dirPubFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := p.Hold(ctx, fx.pub.SnapshotArtifact.Metainfo); err != nil {
		t.Fatalf("hold snapshot torrent: %v", err)
	}
	for i, c := range fx.pub.Chunks {
		if _, err := p.Hold(ctx, c.Metainfo); err != nil {
			t.Fatalf("hold chunk %d torrent: %v", i, err)
		}
	}
}

func allDirTorrentsHaveRelayHint(p *torrentx.Peer, fx dirPubFixture, relayEp string) bool {
	if !hasPeerAddr(p.AdvertiseAddrsFor(fx.pub.SnapshotArtifact.InfoHash), relayEp) {
		return false
	}
	for _, c := range fx.pub.Chunks {
		if !hasPeerAddr(p.AdvertiseAddrsFor(c.InfoHash), relayEp) {
			return false
		}
	}
	return true
}

func isLoopbackHostPort(a string) bool {
	host, _, err := net.SplitHostPort(a)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func pickNonPublicDirectHint(t *testing.T, addrs []string, relayEp string) string {
	t.Helper()
	for _, a := range addrs {
		if torrentx.PublicRoutableAddr(a) {
			t.Fatalf("NAT-blocked publisher advertised public direct address %q", a)
		}
		if isLoopbackHostPort(a) {
			t.Fatalf("wildcard-bound publisher leaked loopback direct hint %q in %v", a, addrs)
		}
		if a != relayEp {
			return a
		}
	}
	return ""
}

func requireDirectListenerLocalAndHintUnreachable(t *testing.T, p *torrentx.Peer, snapHash, relayEp string) string {
	t.Helper()
	directPort, err := p.Port()
	if err != nil {
		t.Fatalf("publisher Port: %v", err)
	}
	// Sanity: publisher really has a listening BitTorrent socket on loopback.
	lnProbe, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(directPort)), 2*time.Second)
	if err != nil {
		t.Fatalf("publisher direct listener not listening locally: %v", err)
	}
	_ = lnProbe.Close()

	directHint := pickNonPublicDirectHint(t, p.AdvertiseAddrsFor(snapHash), relayEp)
	if directHint == "" {
		t.Fatalf("expected non-public direct hint alongside relay %s", relayEp)
	}
	// Consumer cannot reach publisher at the only direct hint any carrier carries.
	if conn, dialErr := net.DialTimeout("tcp", directHint, 1200*time.Millisecond); dialErr == nil {
		_ = conn.Close()
		t.Fatalf("advertised direct hint %s is unexpectedly dialable", directHint)
	}
	return directHint
}

func publishDirNameAndHints(t *testing.T, node *dhtx.Node, key *identity.Key, seq int64, infoHash string, peers []string) dhtx.Item {
	t.Helper()
	if dhtx.PeerHintSalt != "got/v1/peers" {
		t.Fatalf("PeerHintSalt = %q, want got/v1/peers", dhtx.PeerHintSalt)
	}
	item := dhtx.Item{Sequence: seq, InfoHash: infoHash}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := node.PutPeerHints(ctx, key, dhtx.PeerHintItem{
		Sequence: item.Sequence,
		InfoHash: item.InfoHash,
		Peers:    peers,
	}); err != nil {
		t.Fatalf("PutPeerHints: %v", err)
	}
	if err := node.Put(ctx, key, item); err != nil {
		t.Fatalf("Put name item: %v", err)
	}
	return item
}

func gitDirCmd(t *testing.T, gitDir string, args ...string) string {
	t.Helper()
	// Run inside the repository with a relative --git-dir: full --git-dir paths
	// under t.TempDir() exceed Git for Windows' hard $GIT_DIR length limit.
	full := append([]string{"--git-dir=."}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = gitDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git in %s %s: %v\n%s", gitDir, strings.Join(full, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func startDirNetwork(t *testing.T) (bootstrap []string, relaySrv *gotrelay.Server, roGetPeers *atomic.Int32) {
	t.Helper()
	var roCount atomic.Int32
	countDirRO := func(m *krpc.Msg) {
		if m.Q == "get_peers" && m.ReadOnly && m.A != nil &&
			[20]byte(m.A.InfoHash) == relaydir.DirectoryInfoHash {
			roCount.Add(1)
		}
	}
	rootDHT := startDirPrivateDHT(t, nil, countDirRO)
	secondDHT := startDirPrivateDHT(t, []string{rootDHT.Addr()}, countDirRO)
	bootstrap = []string{rootDHT.Addr(), secondDHT.Addr()}

	relaySrv = startAutoRelayServer(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"})
	relayPort, err := strconv.Atoi(mustPortPart(t, relaySrv.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	runDirRelayAnnounce(t, relayPort, bootstrap)
	return bootstrap, relaySrv, &roCount
}

func openDirAutoPublisher(t *testing.T, fx dirPubFixture, bootstrap []string) *torrentx.Peer {
	t.Helper()
	// Test hook overrides ONLY the controller's loopback filter and outboundAddrs:
	// Lookup is nil (real lazy relaydir.LookupClient on RelayBootstrap) and Dial
	// is nil (real keyless gotrelay.DialPublisher).
	peer, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir:        fx.dataDir,
		ListenAddr:     "0.0.0.0:0",
		Public:         true,
		RelayAuto:      true,
		RelayBootstrap: bootstrap,
		NoTrackers:     true,
		NATMapper:      &fakeAutoNAT{}, // failing NATMapper: Map returns ok=false
	}, torrentx.AutoRelayTestHooks{
		Filter:          autoLoopbackFilter,
		OutboundAddrs:   func() []string { return []string{dirUnusedPrivateIP(t)} },
		LookupTimeout:   4 * time.Second,
		LookupRetry:     250 * time.Millisecond,
		RecheckInterval: 120 * time.Millisecond,
		BackoffBase:     150 * time.Millisecond,
		BackoffMax:      1 * time.Second,
		DialTimeout:     3 * time.Second,
		RegisterTimeout: 5 * time.Second,
		DisconnectGrace: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("open auto-relay publisher peer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	holdDirPublication(t, peer, fx)
	return peer
}

func newDirConsumerResolver(t *testing.T, fx dirPubFixture, item dhtx.Item, bootstrap []string, consumerCache, relayEp string) *dhtx.Resolver {
	t.Helper()
	resolver, err := dhtx.NewResolverWith(dhtx.Config{
		ListenAddr: "127.0.0.1:0",
		Bootstrap:  bootstrap,
	}, consumerCache, fx.repoID, 15*time.Second)
	if err != nil {
		t.Fatalf("NewResolverWith: %v", err)
	}
	t.Cleanup(func() { _ = resolver.Close() })
	if len(resolver.Peers) != 0 {
		t.Fatalf("consumer resolver started with explicit peers: %v", resolver.Peers)
	}
	hintCtx, hintCancel := context.WithTimeout(context.Background(), 15*time.Second)
	gotHints, hintErr := resolver.Node.PeerHints(hintCtx, fx.repoID, item)
	hintCancel()
	if hintErr != nil || !hasPeerAddr(gotHints, relayEp) {
		t.Fatalf("consumer BEP-44 PeerHints = %v, err = %v; want relay %s", gotHints, hintErr, relayEp)
	}
	// Every non-relay candidate address the consumer can discover (BEP-44 hints
	// and BEP-5 get_peers) must fail direct TCP dial, leaving relayEp as the only
	// reachable peer route.
	dhtPeersCtx, dhtPeersCancel := context.WithTimeout(context.Background(), 4*time.Second)
	bep5Peers, _ := resolver.Node.Peers(dhtPeersCtx, item.InfoHash)
	dhtPeersCancel()
	for _, a := range append(append([]string{}, gotHints...), bep5Peers...) {
		if a == relayEp {
			continue
		}
		if conn, dialErr := net.DialTimeout("tcp", a, 1200*time.Millisecond); dialErr == nil {
			_ = conn.Close()
			t.Fatalf("consumer learned reachable direct candidate %s (BEP-5 %v, hints %v); relay path not isolated", a, bep5Peers, gotHints)
		}
	}
	return resolver
}

func assertDirFetchVerified(t *testing.T, fetchRes *fetch.Result, peer *torrentx.Peer, fx dirPubFixture) {
	t.Helper()
	if fetchRes.Cached || fetchRes.UpToDate {
		t.Fatalf("expected fresh network fetch, got Cached=%t UpToDate=%t", fetchRes.Cached, fetchRes.UpToDate)
	}
	if fetchRes.Sequence != fx.pub.Sequence || fetchRes.Snapshot.Repository != fx.repoID || fetchRes.Snapshot.Head.OID != fx.wantHead {
		t.Fatalf("resolved snapshot seq/repo/head mismatch: %+v", fetchRes.Snapshot)
	}
	if err := fetchRes.Snapshot.ValidateForRepository(); err != nil {
		t.Fatalf("ML-DSA-87 snapshot signature verification failed: %v", err)
	}
	// Only relayEp was dialable among all candidate peer addresses, and no other
	// seeder exists: the auto-relay Peer uploaded every served byte via relay.
	if got := peer.Uploaded(fx.pub.SnapshotArtifact.InfoHash); got < fx.pub.SnapshotArtifact.Size {
		t.Fatalf("publisher uploaded %d snapshot bytes, want >= %d through relay", got, fx.pub.SnapshotArtifact.Size)
	}
	var chunkUploaded, chunkWant int64
	for _, c := range fx.pub.Chunks {
		chunkUploaded += peer.Uploaded(c.InfoHash)
		chunkWant += c.Size
	}
	if chunkUploaded < chunkWant {
		t.Fatalf("publisher uploaded %d chunk bytes, want >= %d through relay", chunkUploaded, chunkWant)
	}
	assertDirMirrorContent(t, fetchRes, fx)
}

func assertDirMirrorContent(t *testing.T, fetchRes *fetch.Result, fx dirPubFixture) {
	t.Helper()
	if headRef := gitDirCmd(t, fetchRes.MirrorDir, "rev-parse", fetchRes.Snapshot.Head.Ref); headRef != fx.wantHead {
		t.Fatalf("mirror %s = %s, want %s", fetchRes.Snapshot.Head.Ref, headRef, fx.wantHead)
	}
	if got := gitDirCmd(t, fetchRes.MirrorDir, "show", fx.wantHead+":"+fx.wantFile); got != strings.TrimRight(fx.wantContent, "\n") {
		t.Fatalf("mirror file %s content mismatch (len %d vs %d)", fx.wantFile, len(got), len(fx.wantContent))
	}
	gitDirCmd(t, fetchRes.MirrorDir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func fetchDirViaRelay(t *testing.T, resolver *dhtx.Resolver, peer *torrentx.Peer, fx dirPubFixture, consumerCache string) {
	t.Helper()
	fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 90*time.Second)
	fetchRes, fetchErr := fetch.Fetch(fetchCtx, fetch.Options{
		CacheDir: consumerCache, Repository: fx.repoID, Source: resolver,
		Timeout: 45 * time.Second, NoAnnounce: true,
	})
	fetchCancel()
	if fetchErr != nil {
		t.Fatalf("fetch via dhtx.Resolver: %v", fetchErr)
	}
	t.Cleanup(fetchRes.Close)
	assertDirFetchVerified(t, fetchRes, peer, fx)
}

func assertDirDropWithdraws(t *testing.T, peer *torrentx.Peer, fx dirPubFixture, relaySrv *gotrelay.Server, relayEp string) string {
	t.Helper()
	snapHash := fx.pub.SnapshotArtifact.InfoHash
	idleBefore := relaySrv.Stats().IdleRegistrations
	if idleBefore < 2 {
		t.Fatalf("expected >=2 idle relay routes before Drop, got %d", idleBefore)
	}
	if !peer.Drop(snapHash) {
		t.Fatal("Drop(snapshot) returned false")
	}
	otherHash := fx.pub.Chunks[0].InfoHash
	requireAutoEventually(t, 10*time.Second, "Drop withdraws snapshot relay hint/route and keeps other routes", func() bool {
		return !hasPeerAddr(peer.AdvertiseAddrsFor(snapHash), relayEp) &&
			!torrentx.AutoRelayRouteReadyForTest(peer, snapHash) &&
			hasPeerAddr(peer.AdvertiseAddrsFor(otherHash), relayEp) &&
			hasPeerAddr(peer.AdvertiseAddrs(), relayEp) &&
			relaySrv.Stats().IdleRegistrations < idleBefore
	})
	return otherHash
}

func assertDirHintsWithdrawn(t *testing.T, peer *torrentx.Peer, fx dirPubFixture, relaySrv *gotrelay.Server, relayEp string) {
	t.Helper()
	otherHash := assertDirDropWithdraws(t, peer, fx, relaySrv, relayEp)
	// Session close withdraws every remaining auto relay hint and route.
	if err := peer.Close(); err != nil {
		t.Fatalf("close publisher peer: %v", err)
	}
	requireAutoEventually(t, 10*time.Second, "session close withdraws relay routes", func() bool {
		st := relaySrv.Stats()
		return st.PublisherSessions == 0 && st.IdleRegistrations == 0
	})
	if ep, connected, registered := peer.RelayState(); ep != "" || connected || registered != 0 {
		t.Fatalf("closed peer RelayState = (%q, %t, %d), want zero", ep, connected, registered)
	}
	if hasPeerAddr(peer.AdvertiseAddrs(), relayEp) || hasPeerAddr(peer.AdvertiseAddrsFor(otherHash), relayEp) {
		t.Fatalf("closed peer still advertises auto relay hint: %v", peer.AdvertiseAddrs())
	}
}

func requireDirPublisherReady(t *testing.T, peer *torrentx.Peer, fx dirPubFixture, relaySrv *gotrelay.Server, roGetPeers *atomic.Int32) {
	t.Helper()
	relayEp := relaySrv.Addr().String()
	snapHash := fx.pub.SnapshotArtifact.InfoHash
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		ep, connected, _ := peer.RelayState()
		if ep == relayEp && connected &&
			torrentx.AutoRelayRouteReadyForTest(peer, snapHash) &&
			allDirTorrentsHaveRelayHint(peer, fx, relayEp) &&
			hasPeerAddr(peer.AdvertiseAddrs(), relayEp) {
			if roGetPeers.Load() == 0 {
				t.Fatal("route ready without read-only BEP-5 get_peers directory lookup on RelayBootstrap")
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	ep, connected, registered := peer.RelayState()
	t.Fatalf("auto relay not ready after 30s: state=(%q,%t,%d) forHints=%v all=%v roGetPeers=%d relayStats=%+v",
		ep, connected, registered, peer.AdvertiseAddrsFor(snapHash), peer.AdvertiseAddrs(), roGetPeers.Load(), relaySrv.Stats())
}

func TestAutoRelayDirectoryPeerHintsResolverEndToEnd(t *testing.T) {
	t.Setenv("GOT_PEERS", "")
	t.Setenv("GOT_WEBSEED", "")
	root := t.TempDir()
	fx := stageDirGitPublication(t, root)
	snapHash := fx.pub.SnapshotArtifact.InfoHash
	bootstrap, relaySrv, roGetPeers := startDirNetwork(t)
	relayEp := relaySrv.Addr().String()
	peer := openDirAutoPublisher(t, fx, bootstrap)
	requireDirPublisherReady(t, peer, fx, relaySrv, roGetPeers)

	directHint := requireDirectListenerLocalAndHintUnreachable(t, peer, snapHash, relayEp)
	pubDHT := startDirPrivateDHT(t, bootstrap, nil)
	peerHints := peer.AdvertiseAddrsFor(snapHash)
	if !hasPeerAddr(peerHints, directHint) || !hasPeerAddr(peerHints, relayEp) {
		t.Fatalf("AddrsFor hints %v missing direct %s or relay %s", peerHints, directHint, relayEp)
	}
	item := publishDirNameAndHints(t, pubDHT, fx.key, fx.pub.Sequence, snapHash, peerHints)

	consumerCache := root + "/consumer-cache"
	resolver := newDirConsumerResolver(t, fx, item, bootstrap, consumerCache, relayEp)
	fetchDirViaRelay(t, resolver, peer, fx, consumerCache)
	assertDirHintsWithdrawn(t, peer, fx, relaySrv, relayEp)
}
