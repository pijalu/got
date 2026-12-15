// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/transfer"
)

// liveTransferTimeout bounds one loopback transfer of a capped, three-piece
// artifact. It is generous because the cap is what keeps the transfer observable
// at all: an uncapped loopback copy finishes before the first poll.
const liveTransferTimeout = 120 * time.Second

// TestDaemonReplyCarriesLivePeersAndPieceProgress is the observability proof
// over a real loopback transfer: while the daemon's engine is downloading an
// artifact, a status call lists the mounted torrent with the peer it is
// connected to (address, discovery source, and how much of the torrent that
// peer claims) and with its verified piece progress, a statistics call reports
// the same piece counters process-wide, and a scrape of the metrics endpoint
// renders both. None of it is assembled from memory: the upload cap keeps the
// transfer in flight, so the peer these replies report is a live connection at
// the moment of the call.
func TestDaemonReplyCarriesLivePeersAndPieceProgress(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 3*liveTransferTimeout)
	defer cancel()

	desc := ingestArtifact(t, filepath.Join(root, "seed"), "got-1.bundle", artifact.PieceLengthFloor*3)
	seeder := seedCapped(t, ctx, filepath.Join(root, "seed"), desc)
	srv := observabilityServer(t, root)
	header := &gotdv1.RequestHeader{Protocol: ProtocolVersion}

	if before := mustStatus(t, ctx, srv, header); len(before.GetTorrents()) != 0 {
		t.Fatalf("a fresh daemon already lists %d torrents", len(before.GetTorrents()))
	}

	lease, err := srv.engine.Fetch(ctx, transfer.FetchSpec{
		Metainfo:   desc.Metainfo,
		Peers:      seeder.Addrs(),
		WantSHA256: desc.SHA256,
		Timeout:    liveTransferTimeout,
	})
	if err != nil {
		t.Fatalf("engine.Fetch: %v", err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	done := waitInBackground(lease)

	torrent, peer := waitForLiveTransfer(t, ctx, srv, header)
	assertLiveTorrent(t, torrent, peer, desc)
	assertStatisticsProgress(t, mustStatistics(t, ctx, srv, header), torrent)
	assertScrapeMidTransfer(t, srv, desc, torrent)
	waitForFetch(t, done)
	assertFinalProgress(t, ctx, srv, header)
}

// seedCapped starts the only peer a transfer can come from, with its upload
// capped so the transfer stays observable: the seeder holds all three pieces of
// a 768 KiB artifact and may send 128 KiB/s.
func seedCapped(t *testing.T, ctx context.Context, dir string, desc artifact.Descriptor) *torrentx.Seeder {
	t.Helper()
	seeder, err := torrentx.SeedWithPeerConfig(ctx, torrentx.PeerConfig{
		DataDir: dir,
		Limits:  torrentx.Limits{UploadBytesPerSecond: 128 << 10},
	}, desc.Metainfo)
	if err != nil {
		t.Fatalf("seed artifact: %v", err)
	}
	t.Cleanup(seeder.Close)
	return seeder
}

// observabilityServer starts the daemon's server over a fresh state root with no
// listener of its own: these tests drive the RPC methods and the scrape endpoint
// directly, which is what makes them about the replies rather than the transport.
func observabilityServer(t *testing.T, root string) *server {
	t.Helper()
	srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")), WithNetworkPolicy(LoopbackPolicy()))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.engine.Close() })
	return srv
}

// waitInBackground runs a lease to completion and reports its outcome on a
// channel, so the test can assert on the live state while it is still live.
func waitInBackground(lease *transfer.Lease) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := lease.Wait()
		done <- err
	}()
	return done
}

// waitForFetch blocks until the transfer ends, failing on either a transfer error
// or the deadline.
func waitForFetch(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("lease.Wait: %v", err)
		}
	case <-time.After(liveTransferTimeout):
		t.Fatalf("the capped loopback transfer never finished within %s", liveTransferTimeout)
	}
}

// assertLiveTorrent checks the mid-transfer torrent view: identity and length
// match the artifact, piece progress is reported and inside its bounds, and the
// connected peer says who it is and how much it holds.
func assertLiveTorrent(t *testing.T, torrent *gotdv1.TorrentProgress, peer *gotdv1.TorrentPeer,
	desc artifact.Descriptor,
) {
	t.Helper()
	if torrent.GetInfoHash() != desc.InfoHash {
		t.Errorf("status torrent info-hash %q, want %q", torrent.GetInfoHash(), desc.InfoHash)
	}
	if torrent.GetPiecesTotal() == 0 {
		t.Error("status torrent reports no pieces: piece progress must be measurable")
	}
	if torrent.GetPiecesComplete() == 0 {
		t.Error("status torrent reports no verified pieces while downloading, want progress")
	}
	if torrent.GetPiecesComplete() > torrent.GetPiecesTotal() {
		t.Errorf("status torrent reports %d of %d pieces complete",
			torrent.GetPiecesComplete(), torrent.GetPiecesTotal())
	}
	if torrent.GetBytesCompleted() == 0 {
		t.Error("status torrent reports no completed bytes while downloading")
	}
	if peer.GetAddr() == "" {
		t.Error("status peer has no address")
	}
	if peer.GetSource() == "" {
		t.Error("status peer has no discovery source")
	}
	if peer.GetTotalPieces() != torrent.GetPiecesTotal() {
		t.Errorf("peer total pieces %d, want the torrent's %d", peer.GetTotalPieces(), torrent.GetPiecesTotal())
	}
	if peer.GetProgress() < 0 || peer.GetProgress() > 1 {
		t.Errorf("peer progress %v, want a fraction in [0,1]", peer.GetProgress())
	}
}

// assertStatisticsProgress checks that the statistics reply reports the same
// piece counters the torrent view does.
func assertStatisticsProgress(t *testing.T, stats *gotdv1.StatisticsReply, torrent *gotdv1.TorrentProgress) {
	t.Helper()
	if stats.GetPiecesTotal() != torrent.GetPiecesTotal() {
		t.Errorf("statistics pieces_total %d, want the mounted torrent's %d",
			stats.GetPiecesTotal(), torrent.GetPiecesTotal())
	}
	if stats.GetPiecesComplete() < torrent.GetPiecesComplete() {
		t.Errorf("statistics pieces_complete %d, want at least the torrent's %d",
			stats.GetPiecesComplete(), torrent.GetPiecesComplete())
	}
}

// assertScrapeMidTransfer checks that a scrape of the metrics endpoint renders
// the same transfer: the torrent series, its piece total, and the downloaded
// byte counter moving.
func assertScrapeMidTransfer(t *testing.T, srv *server, desc artifact.Descriptor,
	torrent *gotdv1.TorrentProgress,
) {
	t.Helper()
	scrape := scrapeMetrics(t, srv)
	if !strings.Contains(scrape, "got_daemon_torrents 1") {
		t.Errorf("mid-transfer scrape reports no mounted torrent:\n%s", scrape)
	}
	piecesTotal := fmt.Sprintf(`got_daemon_torrent_pieces_total{info_hash=%q} %d`,
		desc.InfoHash, torrent.GetPiecesTotal())
	if !strings.Contains(scrape, piecesTotal) {
		t.Errorf("mid-transfer scrape lacks %q:\n%s", piecesTotal, scrape)
	}
	if !strings.Contains(scrape, fmt.Sprintf(`got_daemon_torrent_complete{info_hash=%q} 0`, desc.InfoHash)) {
		t.Errorf("mid-transfer scrape claims the torrent is complete:\n%s", scrape)
	}
	if !regexp.MustCompile(`(?m)^got_daemon_verified_bytes_downloaded [1-9]`).MatchString(scrape) {
		t.Errorf("mid-transfer scrape reports no downloaded bytes:\n%s", scrape)
	}
}

// assertFinalProgress checks the state after the transfer finished: the torrent
// it reports is complete in both the status and the statistics reply.
func assertFinalProgress(t *testing.T, ctx context.Context, srv *server, header *gotdv1.RequestHeader) {
	t.Helper()
	final := mustStatus(t, ctx, srv, header)
	views := final.GetTorrents()
	if len(views) != 1 {
		t.Fatalf("status lists %d torrents after the transfer, want 1", len(views))
	}
	view := views[0]
	if !view.GetComplete() || view.GetPiecesComplete() != view.GetPiecesTotal() {
		t.Errorf("after the transfer: complete %t, %d/%d pieces, want every piece verified",
			view.GetComplete(), view.GetPiecesComplete(), view.GetPiecesTotal())
	}
	finalStats := mustStatistics(t, ctx, srv, header)
	if finalStats.GetPiecesTotal() == 0 || finalStats.GetPiecesComplete() != finalStats.GetPiecesTotal() {
		t.Errorf("statistics after the transfer: %d/%d pieces, want every piece verified",
			finalStats.GetPiecesComplete(), finalStats.GetPiecesTotal())
	}
}

// mustStatus calls Status and fails the test on an RPC error.
func mustStatus(t *testing.T, ctx context.Context, srv *server,
	header *gotdv1.RequestHeader,
) *gotdv1.StatusReply {
	t.Helper()
	status, err := srv.Status(ctx, &gotdv1.StatusRequest{Header: header})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	return status
}

// mustStatistics calls Statistics and fails the test on an RPC error.
func mustStatistics(t *testing.T, ctx context.Context, srv *server,
	header *gotdv1.RequestHeader,
) *gotdv1.StatisticsReply {
	t.Helper()
	stats, err := srv.Statistics(ctx, &gotdv1.StatisticsRequest{Header: header})
	if err != nil {
		t.Fatalf("Statistics: %v", err)
	}
	return stats
}

// scrapeMetrics binds a metrics endpoint over the daemon's own snapshot source
// and returns one scrape, exactly as a Prometheus server would read it. Binding a
// real listener rather than calling the renderer keeps the HTTP path (content
// type, route, body framing) inside what these tests cover.
func scrapeMetrics(t *testing.T, srv *server) string {
	t.Helper()
	endpoint, err := openMetricsListener("127.0.0.1:0", srv.metricsSnapshot)
	if err != nil {
		t.Fatalf("openMetricsListener: %v", err)
	}
	t.Cleanup(func() { _ = endpoint.Close() })
	scrape := request(t, "GET", "http://"+endpoint.Addr()+metricsPath, "", "")
	if scrape.status != 200 {
		t.Fatalf("scrape %s = %d, want 200", metricsPath, scrape.status)
	}
	return scrape.body
}

// waitForLiveTransfer polls status until a mounted torrent reports both a
// connected peer and one verified piece, and returns that snapshot. Returning an
// empty view would let the assertions pass vacuously, so it fails on the
// deadline instead. Piece completion is the predicate, not downloaded bytes: a
// piece in flight counts its chunks before the hash verifies it, and piece
// progress is the counter this reply is meant to make visible.
func waitForLiveTransfer(t *testing.T, ctx context.Context, srv *server,
	header *gotdv1.RequestHeader,
) (*gotdv1.TorrentProgress, *gotdv1.TorrentPeer) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		status := mustStatus(t, ctx, srv, header)
		for _, torrent := range status.GetTorrents() {
			if len(torrent.GetPeers()) > 0 && torrent.GetPiecesComplete() > 0 {
				return torrent, torrent.GetPeers()[0]
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no live peer and progress appeared in status within 60s (torrents: %d)",
				len(status.GetTorrents()))
		}
		time.Sleep(25 * time.Millisecond)
	}
}
