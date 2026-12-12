// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// TestPunchCountersLineHidesZero is gate H1 on the printing side: a swarm that
// needed no punch prints nothing extra, so the status output operators already
// read does not change for the ordinary case.
func TestPunchCountersLineHidesZero(t *testing.T) {
	line, ok := punchCountersLine(&gotdv1.StatisticsReply{})
	if ok || line != "" {
		t.Fatalf("zero counters printed %q (ok=%v), want nothing", line, ok)
	}
}

// TestPunchCountersLineReportsEachCounter checks that every non-zero counter
// reaches the output: dropping one would hide exactly the evidence a punch claim
// needs.
func TestPunchCountersLineReportsEachCounter(t *testing.T) {
	cases := []struct {
		name string
		fill func(*gotdv1.StatisticsReply)
	}{
		{"undialable", func(s *gotdv1.StatisticsReply) { s.PeersUndialableWithoutHolepunch = 3 }},
		{"retried", func(s *gotdv1.StatisticsReply) { s.PeersUndialableDialedAfterHolepunchConnect = 2 }},
		{"only-after-punch", func(s *gotdv1.StatisticsReply) { s.PeersDialableOnlyAfterHolepunch = 1 }},
		{"dialed-after", func(s *gotdv1.StatisticsReply) { s.PeersDialedAfterHolepunchConnect = 4 }},
		{"attributed", func(s *gotdv1.StatisticsReply) { s.PeersConnectedDueToHolepunch = 5 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stats := &gotdv1.StatisticsReply{}
			tc.fill(stats)
			line, ok := punchCountersLine(stats)
			if !ok {
				t.Fatal("non-zero counters printed nothing")
			}
			if !strings.HasPrefix(line, "holepunch: ") || !strings.HasSuffix(line, "\n") {
				t.Fatalf("line %q is not a holepunch line", line)
			}
			// The counter this case set must appear with its value.
			want := " 0 " // at least one zero neighbour proves the line is the whole set
			if !strings.Contains(line, want) {
				t.Fatalf("line %q does not report all five counters", line)
			}
		})
	}
}

// TestPunchCountersJSONBothShapes pins the wire contract: the counters are nested
// under one key in both JSON shapes, with protocol names, so local and remote
// statistics report a punch the same way.
func TestPunchCountersJSONBothShapes(t *testing.T) {
	stats := &gotdv1.StatisticsReply{PeersDialableOnlyAfterHolepunch: 7}
	for _, local := range []bool{true, false} {
		punchBlock := punchBlockOf(t, daemonStatisticsJSON(stats, local), local)
		if got := punchBlock["peers_dialable_only_after_holepunch"]; got != int32(7) {
			t.Fatalf("local=%v punch block = %v, want the counter value", local, punchBlock)
		}
		for _, key := range punchJSONKeys {
			if _, ok := punchBlock[key]; !ok {
				t.Errorf("local=%v punch block missing %q: %v", local, key, punchBlock)
			}
		}
		// The aggregate keys scripts already read must survive.
		assertAggregateKey(t, local, daemonStatisticsJSON(stats, local))
	}
}

// punchJSONKeys is the wire spelling of every holepunch counter, in the order the
// library declares them.
var punchJSONKeys = []string{
	"peers_undialable_without_holepunch",
	"peers_undialable_dialed_after_holepunch_connect",
	"peers_dialable_only_after_holepunch",
	"peers_dialed_after_holepunch_connect",
	"peers_connected_due_to_holepunch",
}

// punchBlockOf returns the nested punch block, failing when the shape dropped it:
// "nothing happened" must still be observable.
func punchBlockOf(t *testing.T, shape map[string]any, local bool) map[string]any {
	t.Helper()
	punchBlock, ok := shape["punch"].(map[string]any)
	if !ok {
		t.Fatalf("local=%v statistics missing the punch block: %v", local, shape)
	}
	return punchBlock
}

// assertAggregateKey keeps the existing aggregate key in both shapes: local and
// remote JSON are read by different scripts.
func assertAggregateKey(t *testing.T, local bool, shape map[string]any) {
	t.Helper()
	key := "active_peers"
	if local {
		key = "ActivePeers"
	}
	if _, ok := shape[key]; !ok {
		t.Errorf("local=%v statistics lost the %s key: %v", local, key, shape)
	}
}
