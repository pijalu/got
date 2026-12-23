// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent/bencode"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/state"
)

// trySetAllowStale sets the rollback opt-in when the resolver exposes it and
// reports whether it exists, so guard tests compile before and after the flag.
func trySetAllowStale(r *Resolver, allow bool) bool {
	s, ok := any(r).(interface{ SetAllowStale(bool) })
	if !ok {
		return false
	}
	s.SetAllowStale(allow)
	return true
}

func signedTestSnapshot(t *testing.T, key *identity.Key, seq int64) ([]byte, string) {
	t.Helper()
	snap := &snapshot.Snapshot{
		Format:       snapshot.Format,
		Repository:   key.ID(),
		Name:         "fixture",
		Sequence:     seq,
		ObjectFormat: snapshot.ObjectFormatSHA1,
		Head:         snapshot.Head{Ref: "refs/heads/main", OID: strings.Repeat("a", 40)},
		Refs:         map[string]string{"refs/heads/main": strings.Repeat("a", 40)},
		Artifacts: []snapshot.Artifact{{
			Kind:          snapshot.KindGitPack,
			Role:          snapshot.RoleBase,
			InfoHash:      strings.Repeat("b", 40),
			SHA256:        strings.Repeat("c", 64),
			Size:          128,
			CreationToken: 1,
		}},
		PublishedAt: "2026-11-27T00:00:00Z",
	}
	if err := snap.Sign(key); err != nil {
		t.Fatalf("sign snapshot: %v", err)
	}
	data, err := snap.Encode()
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	digest, err := snap.Digest()
	if err != nil {
		t.Fatalf("snapshot digest: %v", err)
	}
	return data, digest
}

// rollbackBeacon holds one repository whose verified local state and cached
// snapshot sit at verifiedSeq while a DHT node serves a lower item sequence.
type rollbackBeacon struct {
	key         *identity.Key
	repoID      string
	cacheRoot   string
	verifiedSeq int64
	itemSeq     int64
	snapBytes   []byte
	resolver    *Resolver
	warned      []string
}

func newRollbackBeacon(t *testing.T, itemSeq, verifiedSeq int64) *rollbackBeacon {
	t.Helper()
	key := newKey(t)
	repoID := key.ID()
	cacheRoot := t.TempDir()
	snapBytes, digest := signedTestSnapshot(t, key, verifiedSeq)

	repoDir := RepoDir(cacheRoot, repoID)
	dataDir := DataDir(cacheRoot, repoID)
	for _, dir := range []string{repoDir, dataDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	rec := &state.Client{
		Repository:     repoID,
		Sequence:       verifiedSeq,
		SnapshotDigest: digest,
		Snapshot:       filepath.Join("snapshots", strconv.FormatInt(verifiedSeq, 10)+".json"),
		Mirror:         "mirror.git",
	}
	if err := rec.Save(repoDir); err != nil {
		t.Fatalf("save client state: %v", err)
	}
	name := fmt.Sprintf("%s.%d%s", repoID, verifiedSeq, magnet.SnapshotSuffix)
	if err := os.WriteFile(filepath.Join(dataDir, name), snapBytes, 0o600); err != nil {
		t.Fatalf("seed cached snapshot: %v", err)
	}

	relay := newNode(t, Config{})
	pub := newNode(t, Config{Bootstrap: []string{relay.Addr()}})
	item := Item{Sequence: itemSeq, InfoHash: strings.Repeat("d", 40)}
	if err := pub.Put(testContext(t), key, item); err != nil {
		t.Fatalf("put beacon item: %v", err)
	}
	consumer := newNode(t, Config{Bootstrap: []string{relay.Addr()}})

	b := &rollbackBeacon{
		key: key, repoID: repoID, cacheRoot: cacheRoot,
		verifiedSeq: verifiedSeq, itemSeq: itemSeq, snapBytes: snapBytes,
	}
	b.resolver = &Resolver{
		RepoID: repoID, RepoDir: repoDir, DataDir: dataDir,
		Node: consumer, Timeout: discoveryTimeout,
		Warn: func(line string) { b.warned = append(b.warned, line) },
	}
	t.Cleanup(b.resolver.closePeer)
	return b
}

func (b *rollbackBeacon) requireRefusal(t *testing.T, err error, gotBytes []byte) {
	t.Helper()
	if err == nil {
		t.Fatalf("Resolve on rolled-back beacon (item %d < verified %d) succeeded from cache; want refusal naming --allow-stale",
			b.itemSeq, b.verifiedSeq)
	}
	if len(gotBytes) != 0 {
		t.Fatalf("refused rollback returned %d snapshot bytes; want none on error", len(gotBytes))
	}
	msg := strings.ToLower(err.Error())
	for _, want := range []string{"rollback", "--allow-stale", strconv.FormatInt(b.itemSeq, 10), strconv.FormatInt(b.verifiedSeq, 10)} {
		if !strings.Contains(msg, strings.ToLower(want)) {
			t.Errorf("refusal error %q lacks %q", err.Error(), want)
		}
	}
	if !errors.Is(err, ErrRollback) {
		t.Errorf("refusal error %v does not match rollback sentinel", err)
	}
}

func TestDHTResolveRefusesBeaconRollbackByDefault(t *testing.T) {
	b := newRollbackBeacon(t, 1, 3)
	got, err := b.resolver.Resolve(testContext(t))
	b.requireRefusal(t, err, got.Bytes)
	if !errors.Is(err, ErrStaleBeacon) {
		t.Fatalf("rollback error %v does not match ErrStaleBeacon sentinel", err)
	}
	var sbe *StaleBeaconError
	if !errors.As(err, &sbe) || sbe.Got != b.itemSeq || sbe.Want != b.verifiedSeq {
		t.Fatalf("StaleBeaconError = %+v (as=%v), want Got=%d Want=%d", sbe, errors.As(err, &sbe), b.itemSeq, b.verifiedSeq)
	}
	if IsIntegrityError(err) {
		t.Fatal("beacon rollback misclassified as integrity error")
	}
}

func TestDHTResolveAllowStaleServesCachedVerifiedSnapshotOnRollback(t *testing.T) {
	b := newRollbackBeacon(t, 1, 3)
	if !trySetAllowStale(b.resolver, true) {
		t.Fatal("Resolver has no SetAllowStale opt-in for --allow-stale")
	}
	got, err := b.resolver.Resolve(testContext(t))
	if err != nil {
		t.Fatalf("Resolve with AllowStale = %v, want cached verified snapshot", err)
	}
	if !got.Cached || !bytes.Equal(got.Bytes, b.snapBytes) {
		t.Fatalf("AllowStale Resolve returned Cached=%t, %d bytes; want cached verified snapshot at %d", got.Cached, len(got.Bytes), b.verifiedSeq)
	}
	if len(b.warned) == 0 {
		t.Fatal("AllowStale rollback fallback emitted no stderr warning")
	}
	warnText := strings.ToLower(strings.Join(b.warned, "\n"))
	for _, want := range []string{"--allow-stale", strconv.FormatInt(b.itemSeq, 10), strconv.FormatInt(b.verifiedSeq, 10), "older"} {
		if !strings.Contains(warnText, strings.ToLower(want)) {
			t.Errorf("AllowStale warning %q lacks %q", warnText, want)
		}
	}
	rec, err := state.LoadClient(b.resolver.RepoDir)
	if err != nil || rec.Sequence != b.verifiedSeq {
		t.Fatalf("state.json after AllowStale = %+v (err %v), want sequence %d unchanged", rec, err, b.verifiedSeq)
	}
}

func TestDHTItemMissingTreatsBadSignedItemAsIntegrity(t *testing.T) {
	b := newRollbackBeacon(t, 1, 3)
	err := fmt.Errorf("%w: %w", ErrNoItem, ErrBadItem)
	got, gotErr := b.resolver.itemMissing(err)
	if gotErr == nil || !errors.Is(gotErr, ErrBadItem) {
		t.Fatalf("itemMissing(ErrBadItem) = (%v, %v), want fatal ErrBadItem, never cache", got.Cached, gotErr)
	}
	if got.Bytes != nil {
		t.Fatal("itemMissing(ErrBadItem) served cached bytes on malformed signed item")
	}
}

func TestDHTResolveAllowStaleNeverBypassesIntegrityErrors(t *testing.T) {
	t.Run("unsigned forged item", func(t *testing.T) {
		b := newRollbackBeacon(t, 3, 3)
		value, err := EncodeItem(Item{Sequence: 3, InfoHash: strings.Repeat("ef", 20)})
		if err != nil {
			t.Fatalf("EncodeItem: %v", err)
		}
		var key32 [32]byte
		copy(key32[:], b.key.Public())
		var sig [64]byte
		copy(sig[:], SignItem(newKey(t), 3, value))
		hostile := hostileNode(t, krpc.Return{Bep44Return: krpc.Bep44Return{
			V: bencode.MustMarshal(value), K: key32, Sig: sig, Seq: ptrInt64(3),
		}})
		resolver := b.resolver
		resolver.Node = newNode(t, Config{Bootstrap: []string{hostile.Addr()}})
		trySetAllowStale(resolver, true)
		got, err := resolver.Resolve(testContext(t))
		if !errors.Is(err, ErrUnsigned) {
			t.Fatalf("AllowStale Resolve on forged unsigned item = %v, want ErrUnsigned (never cache)", err)
		}
		if got.Bytes != nil {
			t.Fatal("AllowStale served cached bytes on unsigned item")
		}
	})

	t.Run("equivocation at one sequence", func(t *testing.T) {
		b := newRollbackBeacon(t, 3, 3)
		first, err := EncodeItem(Item{Sequence: 3, InfoHash: strings.Repeat("11", 20)})
		if err != nil {
			t.Fatal(err)
		}
		second, err := EncodeItem(Item{Sequence: 3, InfoHash: strings.Repeat("22", 20)})
		if err != nil {
			t.Fatal(err)
		}
		var key32 [32]byte
		copy(key32[:], b.key.Public())
		server := func(value []byte) *Node {
			var sig [64]byte
			copy(sig[:], SignItem(b.key, 3, value))
			return hostileNode(t, krpc.Return{Bep44Return: krpc.Bep44Return{
				V: bencode.MustMarshal(value), K: key32, Sig: sig, Seq: ptrInt64(3),
			}})
		}
		one, two := server(first), server(second)
		resolver := b.resolver
		resolver.Node = newNode(t, Config{Bootstrap: []string{one.Addr(), two.Addr()}})
		trySetAllowStale(resolver, true)
		got, err := resolver.Resolve(testContext(t))
		if !errors.Is(err, ErrEquivocation) {
			t.Fatalf("AllowStale Resolve on equivocal items = %v, want ErrEquivocation (never cache)", err)
		}
		if got.Bytes != nil {
			t.Fatal("AllowStale served cached bytes on equivocation")
		}
	})
}

func TestDHTResolveAvailabilityFallbackIsDistinctFromRollback(t *testing.T) {
	for _, allowStale := range []bool{false, true} {
		t.Run(fmt.Sprintf("allow-stale=%t", allowStale), func(t *testing.T) {
			checkAvailabilityCacheWarning(t, allowStale)
		})
	}
}

func checkAvailabilityCacheWarning(t *testing.T, allowStale bool) {
	t.Helper()
	b := newRollbackBeacon(t, 3, 3)
	// Empty node with no bootstrap: item lookup finds nothing (availability miss).
	empty, err := New(Config{Timeout: 500 * time.Millisecond})
	if err != nil {
		t.Fatalf("empty dht node: %v", err)
	}
	t.Cleanup(func() { _ = empty.Close() })
	b.resolver.Node = empty
	b.resolver.Timeout = 500 * time.Millisecond
	trySetAllowStale(b.resolver, allowStale)

	got, err := b.resolver.Resolve(testContext(t))
	if err != nil || !got.Cached || !bytes.Equal(got.Bytes, b.snapBytes) {
		t.Fatalf("availability miss Resolve = (cached=%t, err=%v), want cached verified snapshot", got.Cached, err)
	}
	warnText := strings.ToLower(strings.Join(b.warned, "\n"))
	if !strings.Contains(warnText, "unavailable") || !strings.Contains(warnText, "stale but authentic") {
		t.Fatalf("availability warning %q must name beacon unavailable and stale but authentic", warnText)
	}
	if strings.Contains(warnText, "--allow-stale") || strings.Contains(warnText, "rollback") {
		t.Fatalf("availability warning %q confused eclipse/miss fallback with rollback", warnText)
	}
}
