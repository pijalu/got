// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
)

func stageDistinctV1Artifact(t *testing.T, artifacts *artifact.Dir, sourceRoot, name string, seed byte) artifact.Descriptor {
	t.Helper()
	if err := os.MkdirAll(sourceRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, artifact.PieceLengthFloor+int(seed)*137)
	for i := range data {
		data[i] = byte(i*17 + int(seed))
	}
	source := filepath.Join(sourceRoot, name+".src")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	desc, err := artifacts.Ingest(source, name+".bundle")
	if err != nil {
		t.Fatal(err)
	}
	return desc
}

func requireRelayHintForHash(t *testing.T, peer *Peer, infoHash, endpoint string, want bool) {
	t.Helper()
	addrs := peer.AdvertiseAddrsFor(infoHash)
	found := false
	for _, addr := range addrs {
		if addr == endpoint {
			found = true
		}
	}
	if found != want {
		t.Fatalf("relay hint for infohash %s in %v = %t, want %t", infoHash, addrs, found, want)
	}
}

func requireRelayRouteAddr(t *testing.T, peer *Peer, route [20]byte, endpoint string, want bool) {
	t.Helper()
	host, port := peer.relayAddrFor(route)
	got := host != "" && port > 0 && net.JoinHostPort(host, strconv.Itoa(port)) == endpoint
	if got != want {
		t.Fatalf("relayAddrFor(%x) = %q,%d, want present=%t for endpoint %s", route, host, port, want, endpoint)
	}
}

type relayHintFixture struct {
	peer         *Peer
	endpoint     string
	descA, descB artifact.Descriptor
	hashA, hashB [20]byte
}

func newRelayHintFixture(t *testing.T, serverCfg gotrelay.Config, holdA, holdB bool) *relayHintFixture {
	t.Helper()
	if serverCfg.ListenAddr == "" {
		serverCfg.ListenAddr = "127.0.0.1:0"
	}
	server := startPeerRelayWithConfig(t, serverCfg)
	endpoint := server.Addr().String()
	root := t.TempDir()
	artifacts, err := artifact.NewDir(filepath.Join(root, "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	descA := stageDistinctV1Artifact(t, artifacts, root, "artifact-a", 3)
	descB := stageDistinctV1Artifact(t, artifacts, root, "artifact-b", 9)
	routeA, err := ParseRouteInfoHash(descA.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	routeB, err := ParseRouteInfoHash(descB.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	publisher, err := OpenPeer(PeerConfig{DataDir: artifacts.Path(), RelayEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	f := &relayHintFixture{
		peer: publisher, endpoint: endpoint, descA: descA, descB: descB,
		hashA: [20]byte(routeA), hashB: [20]byte(routeB),
	}
	if holdA {
		if _, err := publisher.Hold(context.Background(), descA.Metainfo); err != nil {
			t.Fatalf("hold A: %v", err)
		}
	}
	if holdB {
		if _, err := publisher.Hold(context.Background(), descB.Metainfo); err != nil {
			t.Fatalf("hold B: %v", err)
		}
	}
	return f
}

func TestRelayHintTracksPerInfohashRouteReadiness(t *testing.T) {
	f := newRelayHintFixture(t, gotrelay.Config{}, true, true)
	requireRelayRouteAddr(t, f.peer, f.hashA, f.endpoint, true)
	requireRelayRouteAddr(t, f.peer, f.hashB, f.endpoint, true)
	_, connected, registered := f.peer.RelayState()
	if !connected || registered != 2 {
		t.Fatalf("RelayState after two holds = connected %t registered %d, want true, 2", connected, registered)
	}
	checkDropBWithdrawsOnlyBHint(t, f)
	checkDropALeavesConnectedSessionUnhinted(t, f)
}

func checkDropBWithdrawsOnlyBHint(t *testing.T, f *relayHintFixture) {
	t.Helper()
	if !f.peer.Drop(f.descB.InfoHash) {
		t.Fatal("Drop(B) did not find B")
	}
	if f.peer.liveRelay.Load().RouteReady(f.hashB) {
		t.Fatal("RouteReady(B) still true after Drop(B)")
	}
	requireRelayRouteAddr(t, f.peer, f.hashB, f.endpoint, false)
	requireRelayHintForHash(t, f.peer, f.descB.InfoHash, f.endpoint, false)
	requireRelayRouteAddr(t, f.peer, f.hashA, f.endpoint, true)
	requireRelayHintForHash(t, f.peer, f.descA.InfoHash, f.endpoint, true)
	_, _, registered := f.peer.RelayState()
	if registered != 1 {
		t.Fatalf("RelayState registered after Drop(B) = %d, want 1", registered)
	}
}

func checkDropALeavesConnectedSessionUnhinted(t *testing.T, f *relayHintFixture) {
	t.Helper()
	if !f.peer.Drop(f.descA.InfoHash) {
		t.Fatal("Drop(A) did not find A")
	}
	live := f.peer.liveRelay.Load()
	if live == nil || !live.Connected() {
		t.Fatal("expected yamux session to remain Connected after dropping routes")
	}
	if live.ReadyRoutes() != 0 || live.Registered() != 0 {
		t.Fatalf("ready/registered after dropping all routes = %d/%d, want 0/0", live.ReadyRoutes(), live.Registered())
	}
	host, port := f.peer.relayAddr()
	if host != "" || port != 0 {
		t.Fatalf("session relayAddr with zero ready routes = %q,%d, want empty", host, port)
	}
	requireRelayAdvertisement(t, f.peer, f.endpoint, false)
	requireRelayHintForHash(t, f.peer, f.descA.InfoHash, f.endpoint, false)
	_, connected, registered := f.peer.RelayState()
	if !connected || registered != 0 {
		t.Fatalf("RelayState on live session with 0 ready routes = connected %t registered %d", connected, registered)
	}
}

func TestRelayHintForUnreadyRouteOnLiveSession(t *testing.T) {
	f := newRelayHintFixture(t, gotrelay.Config{MaxIdle: 1, MaxIdlePerPublisher: 1}, true, false)
	live := f.peer.liveRelay.Load()
	if err := live.Register(context.Background(), f.hashB); err == nil {
		t.Fatal("expected capacity refusal registering B on MaxIdle=1 relay")
	}
	if !live.Connected() || !live.RouteReady(f.hashA) || live.RouteReady(f.hashB) {
		t.Fatalf("route liveness wrong on live session: connected=%t A=%t B=%t",
			live.Connected(), live.RouteReady(f.hashA), live.RouteReady(f.hashB))
	}
	requireRelayRouteAddr(t, f.peer, f.hashA, f.endpoint, true)
	requireRelayHintForHash(t, f.peer, f.descA.InfoHash, f.endpoint, true)
	requireRelayRouteAddr(t, f.peer, f.hashB, f.endpoint, false)
	requireRelayHintForHash(t, f.peer, f.descB.InfoHash, f.endpoint, false)
	_, connected, registered := f.peer.RelayState()
	if !connected || registered != 1 {
		t.Fatalf("RelayState = connected %t registered %d, want true, 1", connected, registered)
	}
}

func TestRelayCertPinPeerConfigValidation(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	for _, bad := range []PeerConfig{
		{RelayCertPin: pin}, // pin without relay endpoint
		{RelayEndpoint: "127.0.0.1:7443", RelayCertPin: "not-hex"},
		{RelayEndpoint: "127.0.0.1:7443", RelayCertPin: pin[:62]},
		{RelayEndpoint: "127.0.0.1:7443", RelayCertPin: strings.Repeat("z", 64)},
		{RelayEndpoint: "127.0.0.1:7443", RelayCertPin: pin + ","},
	} {
		if _, _, err := loadPeerRelayConfig(bad); err == nil {
			t.Fatalf("loadPeerRelayConfig accepted invalid pin config %+v", bad)
		}
		peer, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), RelayEndpoint: bad.RelayEndpoint, RelayCertPin: bad.RelayCertPin})
		if peer != nil {
			peer.Close()
		}
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "pin") {
			t.Fatalf("OpenPeer invalid pin error = %v, want certificate pin validation error", err)
		}
	}
	if _, _, err := loadPeerRelayConfig(PeerConfig{
		RelayEndpoint: "127.0.0.1:7443", RelayCertPin: "sha256:" + strings.ToUpper(pin),
	}); err != nil {
		t.Fatalf("valid pin refused by loadPeerRelayConfig: %v", err)
	}
}
