// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/torrentx"
)

// TestRuntimeCapRaiseReachesARunningTransfer is the behavioural proof of the issue:
// a cap changed while a loopback transfer runs has to reach the connections that are
// already open. The seeder starts capped at 64k/s, which cannot deliver a 1 MiB
// artifact in under sixteen seconds; the cap is lifted 1.5 s in, and the transfer
// must then finish far inside that window. A seeder that only re-read its limits at
// startup would still be capped here and would fail the deadline.
func TestRuntimeCapRaiseReachesARunningTransfer(t *testing.T) {
	const size = 1 << 20
	const slowCap = 64 << 10 // 16 s for the whole artifact
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	bundle, _, dataDir := stageOne(t, root, size)
	seeder, err := torrentx.SeedWithLimits(ctx, dataDir, "127.0.0.1:0",
		torrentx.Limits{UploadBytesPerSecond: slowCap}, nil, false, false, "", bundle.Metainfo)
	if err != nil {
		t.Fatalf("SeedWithLimits: %v", err)
	}
	t.Cleanup(seeder.Close)
	if got := seeder.EffectiveLimits().UploadBytesPerSecond; got != slowCap {
		t.Fatalf("seeder starts at %d B/s, want %d", got, slowCap)
	}

	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, _, _, err := torrentx.DownloadByInfoHash(ctx, torrentx.ByInfoHashSpec{
			DataDir:  filepath.Join(root, "download"),
			Identity: mustTorrentIdentity(t, bundle.InfoHash),
			Peers:    seeder.Addrs(),
			Timeout:  150 * time.Second,
		})
		done <- err
	}()

	time.Sleep(1500 * time.Millisecond)
	seeder.SetLimits(torrentx.Limits{})
	if got := seeder.EffectiveLimits().UploadBytesPerSecond; got != 0 {
		t.Fatalf("after lifting the cap the seeder reports %d B/s, want unlimited", got)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("DownloadByInfoHash: %v", err)
		}
	case <-time.After(90 * time.Second):
		t.Fatal("the transfer never finished after the cap was lifted")
	}
	elapsed := time.Since(start)
	// Half of what the original cap needed: the transfer cannot have finished at
	// the old cap, so finishing before this deadline means the raise took effect.
	if elapsed > 8*time.Second {
		t.Fatalf("a raised cap delivered %d bytes in %s, want well under %s",
			size, elapsed, 16*time.Second)
	}
	t.Logf("runtime cap raise: %d bytes in %s (the old cap needed %s)", size, elapsed, 16*time.Second)
}

// TestRepositoryCapBoundsOneRepositoryOnly is the per-repository half: the cap
// belongs to the repository whose torrents the peer was told about, so an unrelated
// repository on the same client keeps the full link. The capped run must clear the
// cap's floor and the uncapped run must beat it, which is what tells the two apart
// from a client-wide cap.
func TestRepositoryCapBoundsOneRepositoryOnly(t *testing.T) {
	const size = 512 << 10
	const capBytes = 128 << 10
	floor := time.Duration(float64(size) / float64(capBytes) * float64(time.Second) * 0.7)

	t.Run("the capped repository is bounded", func(t *testing.T) {
		elapsed := seedWithRepositoryCap(t, size, "repo-capped", "repo-capped", capBytes)
		if elapsed < floor {
			t.Fatalf("a %d B/s repository cap delivered %d bytes in %s, want at least %s",
				capBytes, size, elapsed, floor)
		}
		t.Logf("repository-capped transfer: %d bytes in %s (floor %s)", size, elapsed, floor)
	})

	t.Run("another repository keeps the link", func(t *testing.T) {
		elapsed := seedWithRepositoryCap(t, size, "repo-capped", "repo-other", capBytes)
		if elapsed > floor {
			t.Fatalf("a cap on another repository slowed this one: %d bytes in %s, want under %s",
				size, elapsed, floor)
		}
		t.Logf("uncapped repository transfer: %d bytes in %s (floor %s)", size, elapsed, floor)
	})
}

// seedWithRepositoryCap serves one artifact with capBytes/s applied to cappedRepo and
// the artifact assigned to assignedRepo, then downloads it and returns how long the
// download took.
func seedWithRepositoryCap(t *testing.T, size int, cappedRepo, assignedRepo string, capBytes int64) time.Duration {
	t.Helper()
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	bundle, _, dataDir := stageOne(t, root, size)
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir: dataDir, ListenAddr: "127.0.0.1:0", Public: true,
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	info, err := peer.Hold(ctx, bundle.Metainfo)
	if err != nil {
		t.Fatalf("Hold: %v", err)
	}
	if err := peer.SetRepositoryCap(cappedRepo, capBytes, 0); err != nil {
		t.Fatalf("SetRepositoryCap: %v", err)
	}
	peer.AssignRepository(info.InfoHash, assignedRepo)
	if upload, download := peer.RepositoryCap(cappedRepo); upload != capBytes || download != 0 {
		t.Fatalf("RepositoryCap(%s) = (%d, %d), want (%d, 0)", cappedRepo, upload, download, capBytes)
	}

	start := time.Now()
	if _, _, _, err := torrentx.DownloadByInfoHash(ctx, torrentx.ByInfoHashSpec{
		DataDir:  filepath.Join(root, "download"),
		Identity: mustTorrentIdentity(t, bundle.InfoHash),
		Peers:    peer.ListenAddrs(),
		Timeout:  150 * time.Second,
	}); err != nil {
		t.Fatalf("DownloadByInfoHash: %v", err)
	}
	return time.Since(start)
}

// TestAltSpeedWindowReducesTheCapsInForce proves the window reaches the limiters a
// peer is actually running with: inside the window the configured cap is replaced by
// the reduced one, and a window that does not cover the current time leaves the
// configured cap alone.
func TestAltSpeedWindowReducesTheCapsInForce(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	bundle, _, dataDir := stageOne(t, root, 64<<10)
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir: dataDir, ListenAddr: "127.0.0.1:0", Public: true,
		Limits:      torrentx.Limits{UploadBytesPerSecond: 1 << 20, DownloadBytesPerSecond: 2 << 20},
		QoSInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("OpenPeer: %v", err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	if _, err := peer.Hold(ctx, bundle.Metainfo); err != nil {
		t.Fatalf("Hold: %v", err)
	}

	open := windowAroundNow(t, 2*time.Hour, 64<<10, 128<<10)
	if err := peer.SetAltSpeed(open); err != nil {
		t.Fatalf("SetAltSpeed: %v", err)
	}
	if !peer.AltSpeedActive() {
		t.Fatal("a window covering the current time reports inactive")
	}
	assertEffectiveCaps(t, peer, 64<<10, 128<<10)

	// A window that opens only later must leave the configured caps in force.
	later := windowAroundNow(t, 2*time.Hour, 64<<10, 128<<10)
	later.Start, later.End = shiftClock(t, later.Start, 90), shiftClock(t, later.End, 90)
	if err := peer.SetAltSpeed(later); err != nil {
		t.Fatalf("SetAltSpeed (closed window): %v", err)
	}
	if peer.AltSpeedActive() {
		t.Fatal("a window that opens later reports active")
	}
	assertEffectiveCaps(t, peer, 1<<20, 2<<20)

	// Clearing the window restores the configured caps as well.
	if err := peer.SetAltSpeed(torrentx.AltSpeedWindow{}); err != nil {
		t.Fatalf("SetAltSpeed (clear): %v", err)
	}
	if peer.AltSpeedWindow().Enabled() {
		t.Fatal("the window was not cleared")
	}
	assertEffectiveCaps(t, peer, 1<<20, 2<<20)
}

// assertEffectiveCaps checks both caps a peer reports as in force.
func assertEffectiveCaps(t *testing.T, peer *torrentx.Peer, upload, download int64) {
	t.Helper()
	effective := peer.EffectiveLimits()
	if effective.UploadBytesPerSecond != upload || effective.DownloadBytesPerSecond != download {
		t.Fatalf("caps in force are %d/%d B/s, want %d/%d",
			effective.UploadBytesPerSecond, effective.DownloadBytesPerSecond, upload, download)
	}
}

// windowAroundNow builds an alt-speed window that opens an hour before now and closes
// after span, so the current instant is inside it.
func windowAroundNow(t *testing.T, span time.Duration, upload, download int64) torrentx.AltSpeedWindow {
	t.Helper()
	now := time.Now()
	return torrentx.AltSpeedWindow{
		Start:                  clockOf(now.Add(-time.Hour)),
		End:                    clockOf(now.Add(span)),
		UploadBytesPerSecond:   upload,
		DownloadBytesPerSecond: download,
	}
}

// clockOf renders an instant as the "HH:MM" a window speaks.
func clockOf(when time.Time) string {
	minute, err := torrentx.ParseClock(when.Format("15:04"))
	if err != nil {
		panic(err)
	}
	return torrentx.FormatClock(minute)
}

// shiftClock moves a "HH:MM" value by a number of minutes.
func shiftClock(t *testing.T, value string, minutes int) string {
	t.Helper()
	minute, err := torrentx.ParseClock(value)
	if err != nil {
		t.Fatalf("ParseClock(%q): %v", value, err)
	}
	return torrentx.FormatClock(minute + minutes)
}
