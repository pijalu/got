// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/torrentx"
)

// countingSource is an in-memory fetch.Source with per-method call counters.
type countingSource struct {
	mu           sync.Mutex
	snap         pointer.Snapshot
	resolveErr   error
	metainfo     []byte
	metainfoErr  error
	resolveCalls int
	metaCalls    int
}

func (s *countingSource) Resolve(context.Context) (pointer.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolveCalls++
	return s.snap, s.resolveErr
}

func (s *countingSource) MetainfoFor(context.Context, torrentx.Identity) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.metaCalls++
	return s.metainfo, s.metainfoErr
}

func (s *countingSource) calls() (resolves, metas int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resolveCalls, s.metaCalls
}

func TestFollowingResolveNeverFallsBackToPinOnIntegrityErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{name: "equivocation", err: dhtx.ErrEquivocation},
		{name: "unsigned dht item", err: dhtx.ErrUnsigned},
		{name: "bad signed dht item", err: dhtx.ErrBadItem},
		{name: "ml-dsa bad signature", err: snapshot.ErrBadSignature},
		{name: "key commitment or snapshot invalid", err: snapshot.ErrInvalidSnapshot},
		{name: "locator snapshot digest mismatch", err: fetch.ErrSnapshotDigest},
		{name: "repository mismatch", err: fetch.ErrRepositoryMismatch},
		{name: "wrapped equivocation inside no-item report", err: fmt.Errorf("%w: %w", dhtx.ErrNoItem, dhtx.ErrEquivocation)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newest := &countingSource{resolveErr: fmt.Errorf("beacon lookup: %w", tc.err)}
			pinned := &countingSource{snap: pointer.Snapshot{Bytes: []byte("pin-bytes")}, metainfo: []byte("pin-mi")}
			f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(string) {}}

			got, err := f.Resolve(context.Background())
			if err == nil || !errors.Is(err, tc.err) {
				t.Fatalf("following.Resolve error = %v, want wrapped %v (never pin fallback on integrity)", err, tc.err)
			}
			if string(got.Bytes) != "" {
				t.Fatalf("integrity failure returned snapshot bytes %q", got.Bytes)
			}
			if n, p := resolveCalls(newest, pinned); n != 1 || p != 0 {
				t.Fatalf("Resolve calls newest=%d pinned=%d, want newest=1 pinned=0", n, p)
			}
		})
	}
}

func resolveCalls(a, b *countingSource) (int, int) {
	ra, _ := a.calls()
	rb, _ := b.calls()
	return ra, rb
}

func TestFollowingResolveDoesNotFallBackOnCallerCancellation(t *testing.T) {
	newest := &countingSource{resolveErr: context.Canceled}
	pinned := &countingSource{snap: pointer.Snapshot{Bytes: []byte("pin-bytes")}}
	f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(string) {}}

	_, err := f.Resolve(context.Background())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Resolve on cancelled context = %v, want context.Canceled", err)
	}
	if _, pinResolves := pinned.calls(); pinResolves != 0 {
		t.Fatalf("cancelled Resolve fell back to pin (%d calls)", pinResolves)
	}
}

func TestFollowingResolveAvailabilityFallbackUsesPinnedBranchForMetainfo(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{name: "lookup deadline exceeded", err: context.DeadlineExceeded},
		{name: "network unreachable", err: errors.New("network unreachable")},
		{name: "no dht item", err: fmt.Errorf("%w: withheld", dhtx.ErrNoItem)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { checkAvailabilityPinFallback(t, tc.err) })
	}
}

func checkAvailabilityPinFallback(t *testing.T, newestErr error) {
	t.Helper()
	pinSnap := pointer.Snapshot{Bytes: []byte("pin-snapshot-bytes")}
	newest := &countingSource{resolveErr: newestErr, metainfo: []byte("newest-mi")}
	pinned := &countingSource{snap: pinSnap, metainfo: []byte("pin-mi")}
	var warnings []string
	f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(s string) { warnings = append(warnings, s) }}

	got, err := f.Resolve(context.Background())
	if err != nil || string(got.Bytes) != string(pinSnap.Bytes) {
		t.Fatalf("availability fallback Resolve = (%q, %v), want pinned snapshot", got.Bytes, err)
	}
	if len(warnings) != 1 {
		t.Fatalf("availability fallback warnings = %v, want one warning line", warnings)
	}
	for i := 0; i < 3; i++ {
		mi, miErr := f.MetainfoFor(context.Background(), torrentx.Identity{})
		if miErr != nil || string(mi) != "pin-mi" {
			t.Fatalf("MetainfoFor #%d after pin fallback = (%q, %v), want pin-mi from pinned", i, mi, miErr)
		}
	}
	_, newestMeta := newest.calls()
	pinResolves, pinMeta := pinned.calls()
	if pinResolves != 1 || pinMeta != 3 {
		t.Fatalf("pinned calls resolve=%d metainfo=%d, want resolve=1 metainfo=3", pinResolves, pinMeta)
	}
	if newestMeta != 0 {
		t.Fatalf("newest.MetainfoFor called %d times after Resolve fell back to pinned; want 0", newestMeta)
	}
}

func TestFollowingMetainfoUsesNewestBranchWhenNewestResolved(t *testing.T) {
	newest := &countingSource{snap: pointer.Snapshot{Bytes: []byte("newest")}, metainfo: []byte("newest-mi")}
	pinned := &countingSource{snap: pointer.Snapshot{Bytes: []byte("pin")}, metainfo: []byte("pin-mi")}
	f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(string) {}}

	if _, err := f.Resolve(context.Background()); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	mi, err := f.MetainfoFor(context.Background(), torrentx.Identity{})
	if err != nil || string(mi) != "newest-mi" {
		t.Fatalf("MetainfoFor = (%q, %v), want newest-mi", mi, err)
	}
	if _, newestMeta := newest.calls(); newestMeta != 1 {
		t.Fatalf("newest metainfo calls = %d, want 1", newestMeta)
	}
	if _, pinMeta := pinned.calls(); pinMeta != 0 {
		t.Fatalf("pinned metainfo calls = %d, want 0 when newest resolved", pinMeta)
	}
}

func TestFollowingMetainfoBeforeResolveTriesNewestThenPin(t *testing.T) {
	newest := &countingSource{metainfoErr: errors.New("newest metainfo missing")}
	pinned := &countingSource{metainfo: []byte("pin-mi")}
	f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(string) {}}

	mi, err := f.MetainfoFor(context.Background(), torrentx.Identity{})
	if err != nil || string(mi) != "pin-mi" {
		t.Fatalf("MetainfoFor before Resolve = (%q, %v), want newest-then-pin fallback to pin-mi", mi, err)
	}
	if _, nm := newest.calls(); nm != 1 {
		t.Fatalf("newest metainfo calls before Resolve = %d, want 1", nm)
	}
}

func TestFollowingResolvePreservesBothErrorsWhenPinAlsoFails(t *testing.T) {
	newestErr := errors.New("dht lookup timed out")
	pinErr := errors.New("pinned publication unreachable")
	newest := &countingSource{resolveErr: newestErr}
	pinned := &countingSource{resolveErr: pinErr}
	f := &following{repoID: "got1fixture", newest: newest, pinned: pinned, warn: func(string) {}}

	_, err := f.Resolve(context.Background())
	if err == nil || !errors.Is(err, newestErr) || !errors.Is(err, pinErr) {
		t.Fatalf("Resolve with both branches failing = %v, want error wrapping both newest (%v) and pin (%v) causes",
			err, newestErr, pinErr)
	}
}
