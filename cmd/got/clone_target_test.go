// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/torrentx"
)

type cloneTargetSource struct {
	bytes  []byte
	closed bool
}

func (s *cloneTargetSource) Resolve(context.Context) (pointer.Snapshot, error) {
	return pointer.Snapshot{Bytes: s.bytes}, nil
}

func (s *cloneTargetSource) MetainfoFor(context.Context, torrentx.Identity) ([]byte, error) {
	return nil, errors.New("unexpected artifact request")
}

func (s *cloneTargetSource) Close() error {
	s.closed = true
	return nil
}

func TestPrepareCloneTargetPreservesExplicitDestination(t *testing.T) {
	t.Setenv("GOT_CACHE", t.TempDir())
	target, _, err := prepareCloneTarget(context.Background(), "not-a-locator", "chosen", &dhtFlags{}, false)
	if err != nil || target != "chosen" {
		t.Fatalf("explicit target = %q, %v; want chosen without resolution", target, err)
	}
}

func TestResolveCloneTargetUsesVerifiedName(t *testing.T) {
	src := &cloneTargetSource{bytes: cloneTargetSnapshot(t, "test")}
	target, err := resolveCloneTarget(context.Background(), src, false)
	if err != nil {
		t.Fatalf("resolveCloneTarget: %v", err)
	}
	if target != "test" {
		t.Fatalf("target = %q, want test", target)
	}
	if !src.closed {
		t.Fatal("resolver was not closed")
	}
}

func TestResolveCloneTargetRejectsTamperedName(t *testing.T) {
	snap, err := snapshot.Decode(cloneTargetSnapshot(t, "test"))
	if err != nil {
		t.Fatal(err)
	}
	snap.Name = "other"
	tampered, err := snap.Encode()
	if err != nil {
		t.Fatal(err)
	}
	src := &cloneTargetSource{bytes: tampered}
	if target, err := resolveCloneTarget(context.Background(), src, false); err == nil {
		t.Fatalf("tampered name became destination %q", target)
	}
	if !src.closed {
		t.Fatal("resolver was not closed after verification failure")
	}
}

type cancelledCloneTargetSource struct {
	closed bool
}

func (s *cancelledCloneTargetSource) Resolve(ctx context.Context) (pointer.Snapshot, error) {
	<-ctx.Done()
	return pointer.Snapshot{}, ctx.Err()
}

func (s *cancelledCloneTargetSource) MetainfoFor(context.Context, torrentx.Identity) ([]byte, error) {
	return nil, errors.New("unexpected artifact request")
}

func (s *cancelledCloneTargetSource) Close() error {
	s.closed = true
	return nil
}

func TestResolveCloneTargetCancellationClosesResolver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := &cancelledCloneTargetSource{}
	if _, err := resolveCloneTarget(ctx, src, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("resolveCloneTarget error = %v, want context.Canceled", err)
	}
	if !src.closed {
		t.Fatal("cancelled resolution did not close its resolver")
	}
}

func cloneTargetSnapshot(t *testing.T, name string) []byte {
	t.Helper()
	key, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	const oid = "aad5f85cd467a535aa55453beba2480add668f44"
	s := &snapshot.Snapshot{
		Format:       snapshot.Format,
		Repository:   key.ID(),
		Name:         name,
		Sequence:     1,
		ObjectFormat: snapshot.ObjectFormatSHA1,
		Head:         snapshot.Head{Ref: "refs/heads/main", OID: oid},
		Refs:         map[string]string{"refs/heads/main": oid},
		Artifacts: []snapshot.Artifact{{
			Kind: snapshot.KindGitPack, Role: snapshot.RoleBase,
			InfoHash: "37cda9831fd39558a8048fbb69d0f09fe8639bf4",
			SHA256:   "0566b8c56ea26c43633a6c441169aaf8f47920f6e52e4ecc0a55c1869dc60cce",
			Size:     4096, CreationToken: 1,
		}},
	}
	if err := s.Sign(key); err != nil {
		t.Fatal(err)
	}
	document, err := s.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return document
}
