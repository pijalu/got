// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
)

func stageRelayArtifact(t *testing.T, root string) (artifact.Descriptor, string) {
	t.Helper()
	data := make([]byte, artifact.PieceLengthFloor*2+901)
	for i := range data {
		data[i] = byte(i * 31)
	}
	source := filepath.Join(root, "source.bundle")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	staging, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatal(err)
	}
	desc, err := staging.Ingest(source, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	return desc, staging.Path()
}

func startPeerRelay(t *testing.T, key []byte) *gotrelay.Server {
	t.Helper()
	return startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0", Key: key})
}

func startPeerRelayWithConfig(t *testing.T, cfg gotrelay.Config) *gotrelay.Server {
	t.Helper()
	server, err := gotrelay.Listen(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-done; err != nil {
			t.Errorf("relay serve: %v", err)
		}
	})
	return server
}

func relayKeyFile(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "relay.key")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := gotrelay.GenerateKeyFile(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPeerTransfersThroughOnlyRegisteredRelayHint(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	requireRelayOnlyTransfer(t, startPeerRelay(t, key), keyPath, root)
}

// TestPeerTransfersThroughPublicRelayWithNoKey is the same route with the
// publisher holding no credential: a public relay authorizes nobody, and the
// transfer still verifies end to end.
func TestPeerTransfersThroughPublicRelayWithNoKey(t *testing.T) {
	requireRelayOnlyTransfer(t, startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: "127.0.0.1:0"}), "", t.TempDir())
}

// requireRelayOnlyTransfer publishes one artifact that is reachable only through
// the relay hint and fetches it back, so the route, not a direct address, is
// what carries every byte. An empty keyPath means the publisher presents no
// credential, which is what a public relay expects.
func requireRelayOnlyTransfer(t *testing.T, server *gotrelay.Server, keyPath, root string) {
	t.Helper()
	desc, dataDir := stageRelayArtifact(t, root)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: dataDir, RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("open publisher: %v", err)
	}
	defer publisher.Close()
	requireRelayAdvertisement(t, publisher, server.Addr().String(), false)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := publisher.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatalf("hold through relay: %v", err)
	}
	requireRelayAdvertisement(t, publisher, server.Addr().String(), true)

	consumer, err := OpenPeer(PeerConfig{DataDir: filepath.Join(root, "consumer")})
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	path, err := consumer.Fetch(ctx, FetchSpec{
		Metainfo: desc.Metainfo, Peers: []string{server.Addr().String()},
		WantSHA256: desc.SHA256, Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("relay-only fetch: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != desc.Size {
		t.Fatalf("fetched size = %d, want %d", len(data), desc.Size)
	}
	if uploaded := publisher.Uploaded(desc.InfoHash); uploaded < desc.Size/2 {
		t.Fatalf("publisher uploaded %d of %d through relay", uploaded, desc.Size)
	}
}

func startPeerRelayAt(t *testing.T, endpoint string, key []byte) *gotrelay.Server {
	t.Helper()
	return startPeerRelayWithConfig(t, gotrelay.Config{ListenAddr: endpoint, Key: key})
}

func requireRelayAdvertisement(t *testing.T, peer *Peer, endpoint string, want bool) {
	t.Helper()
	advertised := peer.AdvertiseAddrs()
	found := false
	for _, addr := range advertised {
		if addr == endpoint {
			found = true
		}
	}
	if found != want {
		t.Fatalf("relay %s advertised = %t, want %t: %v", endpoint, found, want, advertised)
	}
}

func TestPeerRelayConfigurationAndInitialRegistrationAreAtomic(t *testing.T) {
	root := t.TempDir()
	keyPath := relayKeyFile(t, root)
	for _, cfg := range []PeerConfig{
		{DataDir: root, RelayKeyFile: keyPath},
		{DataDir: root, RelayEndpoint: "127.0.0.1:7443", RelayKeyFile: keyPath, Advertise: "203.0.113.1"},
	} {
		if peer, err := OpenPeer(cfg); err == nil {
			peer.Close()
			t.Fatalf("accepted incomplete/conflicting relay config %+v", cfg)
		}
	}

	serverKeyPath := relayKeyFile(t, filepath.Join(t.TempDir(), "server"))
	serverKey, err := gotrelay.LoadKeyFile(serverKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerRelay(t, serverKey)
	desc, dataDir := stageRelayArtifact(t, t.TempDir())
	publisher, err := OpenPeer(PeerConfig{
		DataDir: dataDir, RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	if _, err := publisher.Hold(context.Background(), desc.Metainfo); err == nil || !strings.Contains(err.Error(), "authentication") {
		t.Fatalf("wrong-key hold error = %v", err)
	}
	for _, addr := range publisher.AdvertiseAddrs() {
		if addr == server.Addr().String() {
			t.Fatal("failed initial relay registration was advertised")
		}
	}
}
