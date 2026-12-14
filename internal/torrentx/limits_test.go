// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"testing"

	"github.com/anacrolix/torrent"

	"github.com/pijalu/got/internal/torrentx"
)

// TestParseRateReadsSuffixes proves a cap can be written the way a person writes one.
func TestParseRateReadsSuffixes(t *testing.T) {
	cases := []struct {
		value string
		want  int64
	}{
		{"1024", 1024},
		{"500k", 500 << 10},
		{"2M", 2 << 20},
		{"1G", 1 << 30},
		{" 250K ", 250 << 10},
		{"0", 0},
	}
	for _, tc := range cases {
		got, err := torrentx.ParseRate(tc.value)
		if err != nil {
			t.Fatalf("ParseRate(%q): %v", tc.value, err)
		}
		if got != tc.want {
			t.Fatalf("ParseRate(%q) = %d, want %d", tc.value, got, tc.want)
		}
	}
}

// TestParseRateRejectsNonsense proves a malformed cap fails loudly instead of silently
// meaning "unlimited".
func TestParseRateRejectsNonsense(t *testing.T) {
	for _, value := range []string{"", "fast", "-1", "2x", "k"} {
		if _, err := torrentx.ParseRate(value); err == nil {
			t.Fatalf("ParseRate(%q) was accepted", value)
		}
	}
}

// TestLimitsFromEnvReadsTheServicesVariables proves a unit file can set the caps once:
// the helper and the CLI both inherit the environment.
func TestLimitsFromEnvReadsTheServicesVariables(t *testing.T) {
	t.Setenv(torrentx.EnvMaxUpload, "500k")
	t.Setenv(torrentx.EnvMaxDownload, "1M")
	t.Setenv(torrentx.EnvMaxPeers, "8")
	t.Setenv(torrentx.EnvMaxTotalPeers, "40")
	limits, err := torrentx.LimitsFromEnv()
	if err != nil {
		t.Fatalf("LimitsFromEnv: %v", err)
	}
	if limits.UploadBytesPerSecond != 500<<10 || limits.DownloadBytesPerSecond != 1<<20 ||
		limits.PeersPerTorrent != 8 || limits.TotalPeers != 40 {
		t.Fatalf("limits %+v, want 500k up, 1M down, 8 peers per torrent, 40 peers in total", limits)
	}
	if limits.Unlimited() {
		t.Fatal("Unlimited reports true for a capped configuration")
	}
}

// TestLimitsFromEnvRejectsAMalformedVariable proves a typo in a unit file is reported, not
// ignored: silently unlimited is the opposite of what the operator asked for.
func TestLimitsFromEnvRejectsAMalformedVariable(t *testing.T) {
	t.Setenv(torrentx.EnvMaxUpload, "lots")
	if _, err := torrentx.LimitsFromEnv(); err == nil {
		t.Fatal("a malformed GOT_MAX_UPLOAD was accepted")
	}
}

// TestApplyInstallsTheCaps proves the limits reach the client configuration, which is the
// only place they can have an effect.
func TestApplyInstallsTheCaps(t *testing.T) {
	cfg := torrent.NewDefaultClientConfig()
	limits := torrentx.Limits{UploadBytesPerSecond: 500 << 10, DownloadBytesPerSecond: 1 << 20, PeersPerTorrent: 7}
	limits.Apply(cfg)
	if got := cfg.UploadRateLimiter.Limit(); got != 500<<10 {
		t.Fatalf("upload limit is %v, want 500k", got)
	}
	if got := cfg.DownloadRateLimiter.Limit(); got != 1<<20 {
		t.Fatalf("download limit is %v, want 1M", got)
	}
	if cfg.EstablishedConnsPerTorrent != 7 {
		t.Fatalf("peer cap is %d, want 7", cfg.EstablishedConnsPerTorrent)
	}
}

// TestApplyLeavesUnsetFieldsAlone proves an absent flag does not accidentally cap anything:
// the library default has to survive, or a laptop seeder would throttle itself.
func TestApplyLeavesUnsetFieldsAlone(t *testing.T) {
	base := torrent.NewDefaultClientConfig()
	beforeUpload, beforePeers := base.UploadRateLimiter.Limit(), base.EstablishedConnsPerTorrent
	beforeHalfOpen, beforeHighWater := base.TotalHalfOpenConns, base.TorrentPeersHighWater
	cfg := torrent.NewDefaultClientConfig()
	torrentx.Limits{}.Apply(cfg)
	if cfg.UploadRateLimiter.Limit() != beforeUpload {
		t.Fatal("an unset upload cap changed the default")
	}
	if cfg.EstablishedConnsPerTorrent != beforePeers {
		t.Fatal("an unset peer cap changed the default")
	}
	if cfg.TotalHalfOpenConns != beforeHalfOpen || cfg.TorrentPeersHighWater != beforeHighWater {
		t.Fatal("an unset total peer budget changed the library's half-open or reserve defaults")
	}
}

// TestApplyInstallsTheClientWidePeerBudget proves the global budget reaches the two
// client-wide counters the library actually reads. The per-torrent caps are derived at
// mount time (peer.go), so the configuration can only carry the ceiling: a client told
// to hold 6 connections must not be allowed 100 half-open dials or a 500-address reserve.
func TestApplyInstallsTheClientWidePeerBudget(t *testing.T) {
	cfg := torrent.NewDefaultClientConfig()
	torrentx.Limits{TotalPeers: 6}.Apply(cfg)
	if cfg.TotalHalfOpenConns != 6 {
		t.Fatalf("TotalHalfOpenConns = %d, want the budget of 6", cfg.TotalHalfOpenConns)
	}
	if cfg.TorrentPeersHighWater != 6 {
		t.Fatalf("TorrentPeersHighWater = %d, want the budget of 6", cfg.TorrentPeersHighWater)
	}
	if cfg.EstablishedConnsPerTorrent > 6 {
		t.Fatalf("EstablishedConnsPerTorrent = %d, want at most the budget of 6", cfg.EstablishedConnsPerTorrent)
	}
}

// TestApplyNeverLoosensTheLibraryDefaults proves the budget only tightens: asking for a
// budget larger than what the library already allows must not raise the half-open or
// reserve counters past the defaults a plain client runs with.
func TestApplyNeverLoosensTheLibraryDefaults(t *testing.T) {
	base := torrent.NewDefaultClientConfig()
	cfg := torrent.NewDefaultClientConfig()
	torrentx.Limits{TotalPeers: 100000}.Apply(cfg)
	if cfg.TotalHalfOpenConns > base.TotalHalfOpenConns {
		t.Fatalf("TotalHalfOpenConns = %d, want no more than the default %d",
			cfg.TotalHalfOpenConns, base.TotalHalfOpenConns)
	}
	if cfg.TorrentPeersHighWater > base.TorrentPeersHighWater {
		t.Fatalf("TorrentPeersHighWater = %d, want no more than the default %d",
			cfg.TorrentPeersHighWater, base.TorrentPeersHighWater)
	}
}

// TestPeerCapSplitsTheBudgetAcrossMountedTorrents is the arithmetic the issue asks for:
// 100 chunks under --max-peers 20 must not permit 2000 connections. Each mounted torrent
// gets an equal share, no torrent is starved of a slot, and a per-torrent cap the
// operator also set still wins when it is the tighter one.
func TestPeerCapSplitsTheBudgetAcrossMountedTorrents(t *testing.T) {
	cases := []struct {
		name    string
		limits  torrentx.Limits
		mounted int
		want    int
	}{
		{"one torrent takes the whole budget", torrentx.Limits{TotalPeers: 40}, 1, 40},
		{"three torrents share it", torrentx.Limits{TotalPeers: 40}, 3, 13},
		{"a hundred chunks under twenty", torrentx.Limits{TotalPeers: 20}, 100, 1},
		{"more torrents than peers keeps one slot each", torrentx.Limits{TotalPeers: 2}, 5, 1},
		{"the tighter per-torrent cap wins", torrentx.Limits{TotalPeers: 40, PeersPerTorrent: 4}, 3, 4},
		{"per-torrent alone is unchanged", torrentx.Limits{PeersPerTorrent: 4}, 3, 4},
		{"no cap means the library default", torrentx.Limits{}, 3, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.limits.PeerCap(tc.mounted); got != tc.want {
				t.Fatalf("PeerCap(%d torrents) = %d, want %d", tc.mounted, got, tc.want)
			}
		})
	}
}

// TestStringRendersWhatIsCapped proves the header line an operator reads is truthful.
func TestStringRendersWhatIsCapped(t *testing.T) {
	cases := []struct {
		limits torrentx.Limits
		want   string
	}{
		{torrentx.Limits{}, "unlimited"},
		{torrentx.Limits{UploadBytesPerSecond: 500 << 10}, "upload 500k/s"},
		{torrentx.Limits{DownloadBytesPerSecond: 2 << 20, PeersPerTorrent: 4}, "download 2M/s, peers 4/torrent"},
		{torrentx.Limits{TotalPeers: 40}, "peers 40 total"},
		{torrentx.Limits{PeersPerTorrent: 4, TotalPeers: 40}, "peers 4/torrent, 40 total"},
	}
	for _, tc := range cases {
		if got := tc.limits.String(); got != tc.want {
			t.Fatalf("String() = %q, want %q", got, tc.want)
		}
	}
}
