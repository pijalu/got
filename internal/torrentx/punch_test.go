// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"testing"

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
