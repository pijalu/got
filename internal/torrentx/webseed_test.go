// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"strings"
	"testing"

	"github.com/pijalu/got/internal/torrentx"
)

// TestWebseedStatsSourceVocabulary pins the words status prints: an artifact the
// swarm delivered is a peer source even when origins were configured, and only a
// torrent whose bytes came from HTTP is reported as a webseed.
func TestWebseedStatsSourceVocabulary(t *testing.T) {
	cases := map[string]struct {
		stats torrentx.WebseedStats
		want  string
	}{
		"nothing transferred": {stats: torrentx.WebseedStats{}, want: "peer"},
		"webseed only":        {stats: torrentx.WebseedStats{Bytes: 4096}, want: "webseed"},
		"swarm only":          {stats: torrentx.WebseedStats{PeerBytes: 4096}, want: "peer"},
		"both paths":          {stats: torrentx.WebseedStats{Bytes: 4096, PeerBytes: 8192}, want: "peer"},
		"webseed majority":    {stats: torrentx.WebseedStats{Bytes: 8192, PeerBytes: 4096}, want: "webseed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.stats.Source(); got != tc.want {
				t.Fatalf("Source() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWebseedStatsOnAnUnknownTorrent keeps status working for an info-hash the peer
// no longer holds: zeroes, never a panic.
func TestWebseedStatsOnAnUnknownTorrent(t *testing.T) {
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:    t.TempDir(),
		ListenAddr: "127.0.0.1:0",
		Webseeds:   true,
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	defer func() { _ = peer.Close() }()
	stats := peer.WebseedStats(strings.Repeat("0", 40))
	if stats.Bytes != 0 || stats.ServedByWebseed() {
		t.Fatalf("stats for an unknown torrent = %+v, want zeroes", stats)
	}
}

// TestWebseedClientConfigIsOptIn is the rollback contract: only a peer that asked
// for webseeds may dial one, and the config constructors got publishes with keep
// them off.
func TestWebseedClientConfigIsOptIn(t *testing.T) {
	dir := t.TempDir()
	if !torrentx.LoopbackConfig(dir, "127.0.0.1:0").DisableWebseeds {
		t.Fatal("LoopbackConfig enabled webseeds: hermetic configs must not dial HTTP origins")
	}
	if !torrentx.PublicConfig(dir, "127.0.0.1:0").DisableWebseeds {
		t.Fatal("PublicConfig enabled webseeds: the publisher path must not dial HTTP origins")
	}
}
