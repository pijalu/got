// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package seed

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotproxy"
)

func TestServeUsesOneProxySessionAcrossCacheGroups(t *testing.T) {
	root := t.TempDir()
	stageSeedGroup(t, filepath.Join(root, "chunks"), "chunk.pack", 1)
	stageSeedGroup(t, filepath.Join(root, "dht", "repository"), "repository.1.snapshot.json", 2)

	keyPath := filepath.Join(root, "publisher-proxy.key")
	if err := gotproxy.GenerateKeyFile(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := gotproxy.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	proxy := startSeedProxy(t, key)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server, err := Serve(ctx, Options{
		CacheRoot: root, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
		ProxyEndpoint: proxy.Addr().String(), ProxyKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("serve two cache groups: %v", err)
	}
	defer server.Close()
	if got := len(server.Hashes()); got != 2 {
		t.Fatalf("serving %d torrents, want 2", got)
	}
	stats := proxy.Stats()
	if stats.IdleRegistrations != 2 {
		t.Fatalf("proxy has %d idle registrations, want 2", stats.IdleRegistrations)
	}
	if stats.PublisherSessions != 1 {
		t.Fatalf("proxy accepted %d publisher TCP sessions, want 1 for two cache groups", stats.PublisherSessions)
	}
}

func stageSeedGroup(t *testing.T, dir, name string, fill byte) {
	t.Helper()
	source := filepath.Join(t.TempDir(), name)
	data := bytes.Repeat([]byte{fill}, 32*1024+117)
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	staging, err := artifact.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := staging.Ingest(source, name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".torrent"), desc.Metainfo, 0o600); err != nil {
		t.Fatal(err)
	}
}

func startSeedProxy(t *testing.T, key []byte) *gotproxy.Server {
	t.Helper()
	server, err := gotproxy.Listen(gotproxy.Config{ListenAddr: "127.0.0.1:0", Key: key})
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
