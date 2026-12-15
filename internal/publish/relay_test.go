// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/publish"
)

func TestPublishRegistersDirectSeederThroughRelay(t *testing.T) {
	fixture := newFixture(t)
	root := t.TempDir()
	keyPath := filepath.Join(root, "relay.key")
	if err := gotrelay.GenerateKeyFile(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := gotrelay.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	server, err := gotrelay.Listen(gotrelay.Config{ListenAddr: "127.0.0.1:0", Key: key})
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-serveDone; err != nil {
			t.Error(err)
		}
	})
	result, err := publish.Publish(context.Background(), publish.Options{
		RepoPath: fixture.repoDir, ListenAddr: "127.0.0.1:0",
		RelayEndpoint: server.Addr().String(), RelayKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("relay publish: %v", err)
	}
	t.Cleanup(result.Seeder.Close)
	found := false
	for _, addr := range result.Seeder.Addrs() {
		if addr == server.Addr().String() {
			found = true
		}
	}
	if !found {
		t.Fatalf("direct publication omitted relay hint: %v", result.Seeder.Addrs())
	}
}
