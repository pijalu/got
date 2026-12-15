// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// TestTorrentViewsReportLivePeersAndPieceProgress pins the observability
// contract on a real loopback transfer: while a leecher is pulling from the
// seeder, the seeder's view lists the peer with its address, its discovery
// source, and the fraction of pieces it holds, and the completed-piece counters
// add up over the torrents the peer holds. The upload cap keeps the transfer in
// flight long enough to sample, so the assertions are about a live connection,
// not a remembered one.
func TestTorrentViewsReportLivePeersAndPieceProgress(t *testing.T) {
	const size = 512 << 10
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	bundle, _, dataDir := stageOne(t, root, size)
	seeder := openCappedSeeder(t, ctx, dataDir, bundle.Metainfo)
	done := downloadInBackground(t, ctx, root, bundle, seeder.ListenAddrs())

	view := waitForLivePeer(t, seeder)
	assertSeedComplete(t, view, bundle.InfoHash, size)
	assertPeerView(t, view)
	assertPieceCounters(t, seeder, view)
	waitForDownload(t, done)
}

// openCappedSeeder opens a peer that holds the staged artifact and may upload it
// at a capped rate, so the transfer stays observable while it runs.
func openCappedSeeder(t *testing.T, ctx context.Context, dataDir string,
	metainfo []byte,
) *torrentx.Peer {
	t.Helper()
	seeder, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:    dataDir,
		ListenAddr: "127.0.0.1:0",
		Limits:     torrentx.Limits{UploadBytesPerSecond: 128 << 10},
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { seeder.Close() })
	if _, err := seeder.Hold(ctx, metainfo); err != nil {
		t.Fatalf("Hold: %v", err)
	}
	return seeder
}

// downloadInBackground pulls the artifact from the seeder into a fresh data
// directory, reporting the outcome on a channel so the test can inspect the live
// views first.
func downloadInBackground(t *testing.T, ctx context.Context, root string,
	bundle artifact.Descriptor, addrs []string,
) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, _, _, err := torrentx.DownloadByInfoHash(ctx, torrentx.ByInfoHashSpec{
			DataDir:  filepath.Join(root, "download"),
			Identity: mustTorrentIdentity(t, bundle.InfoHash),
			Peers:    addrs,
			Timeout:  90 * time.Second,
		})
		done <- err
	}()
	return done
}

// assertSeedComplete checks the seeder's own torrent view: identity, full
// completion, and uploaded bytes actually moving.
func assertSeedComplete(t *testing.T, view torrentx.TorrentView, infoHash string, size int64) {
	t.Helper()
	if view.InfoHash != infoHash {
		t.Errorf("view reports info-hash %q, want %q", view.InfoHash, infoHash)
	}
	if !view.Complete || view.BytesCompleted != view.Length || view.Length != size {
		t.Errorf("seeder view: complete %t, %d/%d bytes, want complete %d-byte torrent",
			view.Complete, view.BytesCompleted, view.Length, size)
	}
	if view.PiecesTotal == 0 || view.PiecesComplete != view.PiecesTotal {
		t.Errorf("seeder piece progress %d/%d, want every piece complete",
			view.PiecesComplete, view.PiecesTotal)
	}
	if view.UploadedBytes == 0 {
		t.Error("seeder view reports no uploaded bytes while a transfer runs")
	}
}

// assertPeerView checks the peer entry: it names the peer, says how it was
// found, and reports progress as a fraction of the torrent's pieces.
func assertPeerView(t *testing.T, view torrentx.TorrentView) {
	t.Helper()
	peer := view.Peers[0]
	if peer.Addr == "" {
		t.Error("peer view has no address: a peer list must say who the peer is")
	}
	if peer.Source == "" {
		t.Error("peer view has no discovery source")
	}
	if peer.TotalPieces != view.PiecesTotal {
		t.Errorf("peer view total pieces %d, want the torrent's %d", peer.TotalPieces, view.PiecesTotal)
	}
	if peer.Progress < 0 || peer.Progress > 1 {
		t.Errorf("peer progress %v, want a fraction in [0,1]", peer.Progress)
	}
	wantProgress := float64(peer.Pieces) / float64(peer.TotalPieces)
	if math.Abs(peer.Progress-wantProgress) > 1e-9 {
		t.Errorf("peer progress %v, want pieces/total = %v", peer.Progress, wantProgress)
	}
}

// assertPieceCounters checks that the aggregate counters match the torrent view
// they were summed from.
func assertPieceCounters(t *testing.T, seeder *torrentx.Peer, view torrentx.TorrentView) {
	t.Helper()
	counters := seeder.PieceCounters()
	if counters.Total != view.PiecesTotal || counters.Complete != view.PiecesComplete {
		t.Errorf("piece counters %d/%d, want the torrent view's %d/%d",
			counters.Complete, counters.Total, view.PiecesComplete, view.PiecesTotal)
	}
}

// waitForDownload blocks until the transfer ends, failing on an error or the
// deadline.
func waitForDownload(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("DownloadByInfoHash: %v", err)
		}
	case <-time.After(90 * time.Second):
		t.Fatal("the capped loopback transfer never finished")
	}
}

// waitForLivePeer polls the seeder until a connection is carrying bytes, and
// returns that sample. It fails rather than returning an empty view: an empty
// peer list while a transfer runs is the defect these views exist to expose.
func waitForLivePeer(t *testing.T, seeder *torrentx.Peer) torrentx.TorrentView {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		views := seeder.TorrentViews()
		if len(views) == 1 && len(views[0].Peers) > 0 && views[0].UploadedBytes > 0 {
			return views[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no live peer appeared in the seeder's view within 60s (views: %d)", len(views))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestTorrentViewsAreEmptyWithoutTorrents states the zero case: a peer holding
// nothing reports no torrents and no piece counters, which is what makes an
// empty observability reply mean "nothing mounted" instead of "unknown".
func TestTorrentViewsAreEmptyWithoutTorrents(t *testing.T) {
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:    t.TempDir(),
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { peer.Close() })
	if views := peer.TorrentViews(); len(views) != 0 {
		t.Errorf("a peer holding nothing reports %d torrent views, want 0", len(views))
	}
	if counters := peer.PieceCounters(); counters.Total != 0 || counters.Complete != 0 {
		t.Errorf("piece counters %d/%d, want 0/0", counters.Complete, counters.Total)
	}
}
