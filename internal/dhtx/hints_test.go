// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

func TestPeerHintItemRoundTrip(t *testing.T) {
	item := PeerHintItem{
		Sequence: 3,
		InfoHash: snapshotHash,
		Peers:    []string{"192.168.0.137:57742", "[2001:db8::1]:6881"},
	}
	value, err := EncodePeerHints(item)
	if err != nil {
		t.Fatalf("EncodePeerHints: %v", err)
	}
	decoded, err := DecodePeerHints(value)
	if err != nil {
		t.Fatalf("DecodePeerHints: %v", err)
	}
	if !reflect.DeepEqual(decoded.Peers, item.Peers) {
		t.Fatalf("decoded peers = %v, want %v", decoded.Peers, item.Peers)
	}
}

// A beacon-only clone must not depend on dialing the publisher's public NAT
// address from inside the same LAN. The auxiliary signed record carries the
// same dialable hints as the packed locator; no BEP-5 announcement exists here.
func TestResolveUsesSignedPeerHints(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "source")
	gittest.InitWorktree(t, repoDir, "main")
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	result := runPublish(t, repoDir, filepath.Join(root, "pointer.json"))
	relay := newNode(t, Config{})
	publisher := newNode(t, Config{Bootstrap: []string{relay.Addr()}})
	key, err := publish.LoadKey(gitDir)
	if err != nil {
		t.Fatalf("load repository key: %v", err)
	}
	item := Item{Sequence: result.Sequence, InfoHash: result.SnapshotArtifact.InfoHash}
	hints := PeerHintItem{
		Sequence: result.Sequence,
		InfoHash: result.SnapshotArtifact.InfoHash,
		Peers:    result.Seeder.Addrs(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := publisher.PutPeerHints(ctx, key, hints); err != nil {
		t.Fatalf("put peer hints: %v", err)
	}
	if err := publisher.Put(ctx, key, item); err != nil {
		t.Fatalf("put dht item: %v", err)
	}

	consumer := newNode(t, Config{Bootstrap: []string{relay.Addr()}})
	resolver := &Resolver{
		RepoID:  result.Repository,
		RepoDir: RepoDir(filepath.Join(root, "cache"), result.Repository),
		DataDir: DataDir(filepath.Join(root, "cache"), result.Repository),
		Node:    consumer,
		Timeout: 5 * time.Second,
	}
	t.Cleanup(func() { _ = resolver.Close() })
	got, err := resolver.Resolve(ctx)
	if err != nil {
		t.Fatalf("resolve with signed peer hints: %v", err)
	}
	if string(got.Bytes) != string(result.SnapshotBytes) {
		t.Fatal("resolved bytes differ from the publisher's signed snapshot")
	}
	if !reflect.DeepEqual(got.Peers, hints.Peers) {
		t.Fatalf("resolved peers = %v, want signed hints %v", got.Peers, hints.Peers)
	}
}
