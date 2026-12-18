// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/anacrolix/torrent"
	"github.com/pijalu/got/internal/torrentx"
)

// TestPunchStatsZeroWithoutClient pins the shape of the holepunch gauges: a peer
// with no client reports zero counters instead of panicking. The counters are
// the library's, not ours, so the only thing worth asserting on a peer that
// never dialled is that reading them is safe and honest.
func TestPunchStatsZeroWithoutClient(t *testing.T) {
	var peer torrentx.Peer
	got := peer.PunchStats()
	if !got.IsZero() {
		t.Fatalf("counters on a peer with no client = %+v, want zeroes", got)
	}
}

// TestPunchStatsLoopbackStaysZero is the loopback half of gate H1: peers that
// dial each other directly need no punch, so the counters must read zero rather
// than being absent or invented. A non-zero value here would mean the daemon
// reports punching on a network where nothing had to be punched.
func TestPunchStatsLoopbackStaysZero(t *testing.T) {
	peer := openPeer(t, t.TempDir(), "punch")
	got := peer.PunchStats()
	if !got.IsZero() {
		t.Fatalf("loopback peer counters = %+v, want zeroes", got)
	}
	if got.UndialableWithoutHolepunch < 0 || got.DialableOnlyAfterHolepunch < 0 ||
		got.DialedAfterHolepunchConnect < 0 || got.ConnectedDueToHolepunch < 0 ||
		got.UndialableDialedAfterHolepunchConnect < 0 {
		t.Fatalf("negative holepunch counter in %+v", got)
	}
}

// TestPunchCountersIsZero pins the predicate the status printer uses to keep
// ordinary output unchanged: any single non-zero counter must make IsZero false,
// so no punch evidence is ever silently dropped.
func TestPunchCountersIsZero(t *testing.T) {
	if !(torrentx.PunchCounters{}).IsZero() {
		t.Fatal("zero-value counters not reported as zero")
	}
	for _, counters := range []torrentx.PunchCounters{
		{UndialableWithoutHolepunch: 1},
		{UndialableDialedAfterHolepunchConnect: 1},
		{DialableOnlyAfterHolepunch: 1},
		{DialedAfterHolepunchConnect: 1},
		{ConnectedDueToHolepunch: 1},
	} {
		if counters.IsZero() {
			t.Errorf("counters %+v reported as zero", counters)
		}
	}
}

// holepunchGauge is one int field the library exposes on ClientStats, spelled as
// the library spells it.
type holepunchGauge string

// mappedPunchGauges is the set PunchStats reports through the pinned field names
// in punch.go. It is the other half of the reflection below: keeping both lists
// lets the test fail in either direction.
var mappedPunchGauges = []holepunchGauge{
	"NumPeersUndialableWithoutHolepunch",
	"NumPeersUndialableWithoutHolepunchDialedAfterHolepunchConnect",
	"NumPeersDialableOnlyAfterHolepunch",
	"NumPeersDialedSuccessfullyAfterHolepunchConnect",
	"NumPeersProbablyOnlyConnectedDueToHolepunch",
}

// TestPunchGaugesCoverLibraryOnly is the drift guard behind P6's precondition
// (docs/archive/plan/reachability-implementation.md §7): the counters P1 surfaces are all
// — and only — the holepunch gauges the pinned library has. If the library grows
// a gauge, this fails and the P6 question (do misses of the no-eligible-relay
// class ever get counted) has to be asked again against that gauge, rather than
// answered from counters that cannot see the class at all.
func TestPunchGaugesCoverLibraryOnly(t *testing.T) {
	want := map[holepunchGauge]bool{}
	for _, name := range mappedPunchGauges {
		want[name] = true
	}
	seen := map[holepunchGauge]bool{}
	typ := reflect.TypeOf(torrent.ClientStats{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Type.Kind() != reflect.Int {
			continue
		}
		name := holepunchGauge(field.Name)
		if !strings.Contains(strings.ToLower(field.Name), "holepunch") {
			continue
		}
		seen[name] = true
		if !want[name] {
			t.Errorf("library gauge %s is not reported by PunchStats; re-check the P6 precondition in docs/archive/plan/reachability-implementation.md §7", field.Name)
		}
	}
	for _, name := range mappedPunchGauges {
		if !seen[name] {
			t.Errorf("PunchStats reads %s, which the pinned library no longer exposes", name)
		}
	}
}

// TestPunchNoRendezvousEligibilityGauge records why P6 is closed as not needed
// rather than deferred. A rendezvous refused for having no eligible relay is an
// error value in the library, not a gauge: trySendHolepunchRendezvous returns
// "no eligible relays" and its only caller discards the result, so no status
// field P1 added can show that class of miss. If a gauge for it ever appears,
// this fails and P6's precondition becomes measurable.
func TestPunchNoRendezvousEligibilityGauge(t *testing.T) {
	typ := reflect.TypeOf(torrent.ClientStats{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Type.Kind() != reflect.Int {
			continue
		}
		name := strings.ToLower(field.Name)
		for _, forbidden := range []string{"rendezvous", "relay"} {
			if strings.Contains(name, forbidden) {
				t.Fatalf("ClientStats now has %s: the no-eligible-relay class may be countable, so re-run P6's precondition (docs/archive/plan/reachability-implementation.md §7) against it", field.Name)
			}
		}
	}
}
