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
	"github.com/pijalu/got/internal/gotproxy"
)

func stageProxyArtifact(t *testing.T, root string) (artifact.Descriptor, string) {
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

func startPeerProxy(t *testing.T, key []byte) *gotproxy.Server {
	t.Helper()
	return startPeerProxyWithConfig(t, gotproxy.Config{ListenAddr: "127.0.0.1:0", Key: key})
}

func startPeerProxyWithConfig(t *testing.T, cfg gotproxy.Config) *gotproxy.Server {
	t.Helper()
	server, err := gotproxy.Listen(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-done; err != nil {
			t.Errorf("proxy serve: %v", err)
		}
	})
	return server
}

func proxyKeyFile(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "proxy.key")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := gotproxy.GenerateKeyFile(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPeerTransfersThroughOnlyRegisteredProxyHint(t *testing.T) {
	root := t.TempDir()
	keyPath := proxyKeyFile(t, root)
	key, err := gotproxy.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerProxy(t, key)
	desc, dataDir := stageProxyArtifact(t, root)
	publisher, err := OpenPeer(PeerConfig{
		DataDir: dataDir, ProxyEndpoint: server.Addr().String(), ProxyKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("open publisher: %v", err)
	}
	defer publisher.Close()
	requireProxyAdvertisement(t, publisher, server.Addr().String(), false)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := publisher.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatalf("hold through proxy: %v", err)
	}
	requireProxyAdvertisement(t, publisher, server.Addr().String(), true)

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
		t.Fatalf("proxy-only fetch: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != desc.Size {
		t.Fatalf("fetched size = %d, want %d", len(data), desc.Size)
	}
	if uploaded := publisher.Uploaded(desc.InfoHash); uploaded < desc.Size/2 {
		t.Fatalf("publisher uploaded %d of %d through proxy", uploaded, desc.Size)
	}
}

func startPeerProxyAt(t *testing.T, endpoint string, key []byte) *gotproxy.Server {
	t.Helper()
	return startPeerProxyWithConfig(t, gotproxy.Config{ListenAddr: endpoint, Key: key})
}

func requireProxyAdvertisement(t *testing.T, peer *Peer, endpoint string, want bool) {
	t.Helper()
	advertised := peer.AdvertiseAddrs()
	found := false
	for _, addr := range advertised {
		if addr == endpoint {
			found = true
		}
	}
	if found != want {
		t.Fatalf("proxy %s advertised = %t, want %t: %v", endpoint, found, want, advertised)
	}
}

func TestPeerProxyConfigurationAndInitialRegistrationAreAtomic(t *testing.T) {
	root := t.TempDir()
	keyPath := proxyKeyFile(t, root)
	for _, cfg := range []PeerConfig{
		{DataDir: root, ProxyEndpoint: "127.0.0.1:7443"},
		{DataDir: root, ProxyKeyFile: keyPath},
		{DataDir: root, ProxyEndpoint: "127.0.0.1:7443", ProxyKeyFile: keyPath, Advertise: "203.0.113.1"},
	} {
		if peer, err := OpenPeer(cfg); err == nil {
			peer.Close()
			t.Fatalf("accepted incomplete/conflicting proxy config %+v", cfg)
		}
	}

	serverKeyPath := proxyKeyFile(t, filepath.Join(t.TempDir(), "server"))
	serverKey, err := gotproxy.LoadKeyFile(serverKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	server := startPeerProxy(t, serverKey)
	desc, dataDir := stageProxyArtifact(t, t.TempDir())
	publisher, err := OpenPeer(PeerConfig{
		DataDir: dataDir, ProxyEndpoint: server.Addr().String(), ProxyKeyFile: keyPath,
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
			t.Fatal("failed initial proxy registration was advertised")
		}
	}
}
