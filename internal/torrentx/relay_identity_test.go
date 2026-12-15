// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
)

func TestPeerHybridRelayRoutesShareOneSession(t *testing.T) {
	root := t.TempDir()
	relayHome := filepath.Join(root, "relay-home")
	keyPath := relayKeyFile(t, relayHome)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerRelay(t, key)
	dataDir := filepath.Join(root, "publisher")
	artifacts, err := artifact.NewDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := stageHybridRelayPayload(t, artifacts, root, "snapshot", 3)
	chunk := stageHybridRelayPayload(t, artifacts, root, "chunk", 7)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: dataDir, RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	for _, desc := range []artifact.Descriptor{snapshot, chunk} {
		if _, err := publisher.Hold(ctx, desc.Metainfo); err != nil {
			t.Fatalf("hold hybrid artifact: %v", err)
		}
	}
	requirePeerRelayRoutes(t, publisher, server.Addr().String(), 4)
	if sessions := server.Stats().PublisherSessions; sessions != 1 {
		t.Fatalf("publisher TCP sessions = %d, want exactly 1", sessions)
	}
	legacy, err := NewIdentity(snapshot.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	extended, err := NewIdentity(chunk.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}
	assertConcurrentRelayFetches(t, ctx, root, server.Addr().String(),
		relayFetchRequest{desc: snapshot, identity: legacy},
		relayFetchRequest{desc: chunk, identity: extended})
	waitForRelayIdleRoutes(t, server, 4)
	if sessions := server.Stats().PublisherSessions; sessions != 1 {
		t.Fatalf("transfers opened additional publisher TCP sessions: %d", sessions)
	}
	assertRelayStoresNoRepositoryData(t, relayHome)
}

func requirePeerRelayRoutes(t *testing.T, peer *Peer, endpoint string, want int) {
	t.Helper()
	gotEndpoint, connected, registered := peer.RelayState()
	if gotEndpoint != endpoint || !connected || registered != want {
		t.Fatalf("relay state = %q connected %t routes %d, want %d routes on %q",
			gotEndpoint, connected, registered, want, endpoint)
	}
}

type relayFetchRequest struct {
	desc     artifact.Descriptor
	identity Identity
}

func assertConcurrentRelayFetches(t *testing.T, ctx context.Context, root, endpoint string, requests ...relayFetchRequest) {
	t.Helper()
	var wg sync.WaitGroup
	errs := make(chan error, len(requests))
	for _, request := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fetchThroughRelay(ctx, root, request.desc, request.identity, endpoint); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestPeerHybridRelayInitialRoutesAreAtomic(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerRelayWithConfig(t, gotrelay.Config{
		ListenAddr: "127.0.0.1:0", Key: key, MaxIdle: 1, MaxIdlePerPublisher: 1,
	})
	artifacts, err := artifact.NewDir(filepath.Join(root, "publisher"))
	if err != nil {
		t.Fatal(err)
	}
	desc := stageHybridRelayPayload(t, artifacts, root, "snapshot", 5)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: artifacts.Path(), RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	if _, err := publisher.Hold(context.Background(), desc.Metainfo); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("hybrid registration beyond capacity = %v, want refusal", err)
	}
	_, connected, registered := publisher.RelayState()
	if connected || registered != 0 {
		t.Fatalf("partial hybrid registration became ready: connected %t routes %d", connected, registered)
	}
	requireRelayAdvertisement(t, publisher, server.Addr().String(), false)
	waitForRelayIdleRoutes(t, server, 0)
	requireRelayRouteClosed(t, server.Addr().String(), desc.InfoHashV2)
}

func TestPeerRejectsAmbiguousRelayRoutes(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerRelay(t, key)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: filepath.Join(root, "publisher"), RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	legacy, err := NewIdentity(strings.Repeat("a", 40))
	if err != nil {
		t.Fatal(err)
	}
	colliding, err := NewIdentity(strings.Repeat("a", 40) + strings.Repeat("b", 24))
	if err != nil {
		t.Fatal(err)
	}
	if err := publisher.registerRelay(context.Background(), legacy); err != nil {
		t.Fatal(err)
	}
	if err := publisher.registerRelay(context.Background(), colliding); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("cross-torrent route collision error = %v, want ambiguity refusal", err)
	}
	_, _, registered := publisher.RelayState()
	if registered != 1 || server.Stats().PublisherSessions != 1 {
		t.Fatalf("ambiguous registration changed routes/sessions: %d/%d", registered, server.Stats().PublisherSessions)
	}
}

func TestPeerHybridRelayDropAndRehold(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerRelay(t, key)
	artifacts, err := artifact.NewDir(filepath.Join(root, "publisher"))
	if err != nil {
		t.Fatal(err)
	}
	desc := stageHybridRelayPayload(t, artifacts, root, "chunk", 9)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: artifacts.Path(), RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := publisher.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	if !publisher.Drop(desc.InfoHashV2) {
		t.Fatal("drop by extended identity did not find the hybrid mount")
	}
	_, _, registered := publisher.RelayState()
	if registered != 0 {
		t.Fatalf("routes after hybrid drop = %d, want 0", registered)
	}
	waitForRelayIdleRoutes(t, server, 0)
	requireRelayRouteClosed(t, server.Addr().String(), desc.InfoHashV2)
	if _, err := publisher.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatalf("re-hold hybrid artifact: %v", err)
	}
	_, _, registered = publisher.RelayState()
	if registered != 2 || server.Stats().PublisherSessions != 1 {
		t.Fatalf("re-hold routes/sessions = %d/%d, want 2/1", registered, server.Stats().PublisherSessions)
	}
}

func TestPeerHybridRelayReconnectAndShutdown(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	firstServer := startPeerRelay(t, key)
	endpoint := firstServer.Addr().String()
	artifacts, err := artifact.NewDir(filepath.Join(root, "publisher"))
	if err != nil {
		t.Fatal(err)
	}
	desc := stageHybridRelayPayload(t, artifacts, root, "chunk", 11)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: artifacts.Path(), RelayEndpoint: endpoint, RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = publisher.Close() })
	if _, err := publisher.Hold(context.Background(), desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	if err := firstServer.Close(); err != nil {
		t.Fatal(err)
	}
	secondServer := startPeerRelayAt(t, endpoint, key)
	waitForRelayIdleRoutes(t, secondServer, 2)
	if got := secondServer.Stats().PublisherSessions; got != 1 {
		t.Fatalf("reconnected publisher sessions = %d, want 1", got)
	}
	identity, err := NewIdentity(desc.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := fetchThroughRelay(ctx, root, desc, identity, endpoint); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Close(); err != nil {
		t.Fatal(err)
	}
	waitForRelayIdleRoutes(t, secondServer, 0)
}

func requireRelayRouteClosed(t *testing.T, endpoint, fullHash string) {
	t.Helper()
	route, err := ParseRouteInfoHash(fullHash)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", endpoint, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	handshake := make([]byte, 68)
	handshake[0] = 19
	copy(handshake[1:20], "BitTorrent protocol")
	copy(handshake[28:48], route[:])
	if _, err := conn.Write(handshake); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatalf("unregistered route %s accepted a consumer", fullHash)
	}
}

func stageHybridRelayPayload(t *testing.T, artifacts *artifact.Dir, root, name string, seed byte) artifact.Descriptor {
	t.Helper()
	data := make([]byte, 2*artifact.PieceLengthFloor+int(seed)*101)
	for i := range data {
		data[i] = byte(i*31 + int(seed))
	}
	source := filepath.Join(root, name+".bundle")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	desc, err := artifacts.IngestHybrid(source, "got-"+name+".bundle")
	if err != nil {
		t.Fatal(err)
	}
	return desc
}

func fetchThroughRelay(ctx context.Context, root string, desc artifact.Descriptor, identity Identity, endpoint string) error {
	consumer, err := OpenPeer(PeerConfig{DataDir: filepath.Join(root, "consumer-"+identity.Primary())})
	if err != nil {
		return fmt.Errorf("open consumer without relay credentials: %w", err)
	}
	defer consumer.Close()
	info, _, path, err := consumer.FetchByInfoHash(ctx, FetchSpec{
		Identity: identity, Peers: []string{endpoint}, WantSHA256: desc.SHA256, Timeout: 90 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("relay-only fetch by %s: %w", identity.Primary(), err)
	}
	if info.InfoHash != desc.InfoHash || info.InfoHashV2 != desc.InfoHashV2 {
		return fmt.Errorf("fetched hashes %s/%s, want %s/%s", info.InfoHash, info.InfoHashV2, desc.InfoHash, desc.InfoHashV2)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	want, err := os.ReadFile(desc.Path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("relay payload differs for %s", identity.Primary())
	}
	return nil
}

func assertRelayStoresNoRepositoryData(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "mirror.git" {
				t.Errorf("relay created a repository mirror at %s", path)
			}
			return nil
		}
		for _, suffix := range []string{".torrent", ".bundle", ".pack"} {
			if strings.HasSuffix(entry.Name(), suffix) {
				t.Errorf("relay stored repository/metainfo file %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func waitForRelayIdleRoutes(t *testing.T, server *gotrelay.Server, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if server.Stats().IdleRegistrations == want {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("idle relay routes = %d, want %d; stats %+v", server.Stats().IdleRegistrations, want, server.Stats())
}
