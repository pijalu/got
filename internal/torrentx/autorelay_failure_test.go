// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/torrent/iplist"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/torrentx"
)

func portNumberString(port int) string { return strconv.Itoa(port) }

func autoBlocklistRanger(t *testing.T, content string) iplist.Ranger {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	ranger, err := torrentx.LoadBlocklist(path)
	if err != nil {
		t.Fatal(err)
	}
	return ranger
}

// stageAndHoldIn stages an artifact in its own directory and mounts it with
// HoldIn (seeding in place outside p.DataDir), returning the descriptor.
func stageAndHoldIn(t *testing.T, p *torrentx.Peer, name string, seed byte) artifact.Descriptor {
	t.Helper()
	desc, stagingDir := stageAutoArtifact(t, t.TempDir(), name, artifact.PieceLengthFloor+256, seed)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := p.HoldIn(ctx, stagingDir, desc.Metainfo); err != nil {
		t.Fatalf("HoldIn %s: %v", name, err)
	}
	return desc
}

func TestAutoRelayLookupErrorsNonFatalAndBackoffPaced(t *testing.T) {
	root := t.TempDir()
	d1, dir1 := stageAutoArtifact(t, root, "fail1", artifact.PieceLengthFloor+128, 13)
	d2, dir2 := stageAutoArtifact(t, root, "fail2", artifact.PieceLengthFloor+128, 17)
	var lookups atomic.Int32
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: dir1, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		Lookup: func(ctx context.Context) ([]string, error) {
			lookups.Add(1)
			return nil, errors.New("simulated DHT directory failure")
		},
		BackoffBase:     80 * time.Millisecond,
		BackoffMax:      160 * time.Millisecond,
		RecheckInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	holdInAutoArtifact(t, p, dir1, d1.Metainfo)
	holdInAutoArtifact(t, p, dir2, d2.Metainfo)
	time.Sleep(600 * time.Millisecond)
	n := lookups.Load()
	if n < 2 || n > 30 {
		t.Fatalf("lookup attempts over 600ms = %d, want paced retries (2..30, not spin)", n)
	}
	if !p.Drop(d2.InfoHash) || !p.Drop(d1.InfoHash) {
		t.Fatal("Drop failed while relay lookup failing")
	}
}

func requireHoldDropDuringStuckLookup(t *testing.T, p *torrentx.Peer, ctx context.Context, dir2 string, d2, d1 artifact.Descriptor) {
	t.Helper()
	opDone := make(chan error, 1)
	go func() {
		if _, err := p.HoldIn(ctx, dir2, d2.Metainfo); err != nil {
			opDone <- err
			return
		}
		if !p.Drop(d2.InfoHash) || !p.Drop(d1.InfoHash) {
			opDone <- errors.New("Drop returned false while lookup stuck")
			return
		}
		opDone <- nil
	}()
	select {
	case err := <-opDone:
		if err != nil {
			_ = p.Close()
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		_ = p.Close()
		t.Fatal("Hold/Drop blocked on stuck relay lookup")
	}
}

func requireCloseUnblocksStuckLookup(t *testing.T, p *torrentx.Peer) {
	t.Helper()
	closeDone := make(chan error, 1)
	go func() { closeDone <- p.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Peer.Close did not cancel in-flight lookup and join controller")
	}
}

func TestAutoRelayStuckLookupNeverBlocksHoldDropOrClose(t *testing.T) {
	root := t.TempDir()
	d1, dir1 := stageAutoArtifact(t, root, "stuck1", artifact.PieceLengthFloor+128, 19)
	d2, dir2 := stageAutoArtifact(t, root, "stuck2", artifact.PieceLengthFloor+128, 23)
	started := make(chan struct{}, 1)
	var calls atomic.Int32
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: dir1, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		Lookup: func(ctx context.Context) ([]string, error) {
			calls.Add(1)
			select {
			case started <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return nil, ctx.Err()
		},
		LookupTimeout:   30 * time.Second,
		RecheckInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	holdInAutoArtifact(t, p, dir1, d1.Metainfo)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		_ = p.Close()
		t.Fatal("controller never started lookup")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	requireHoldDropDuringStuckLookup(t, p, ctx, dir2, d2, d1)
	if got := calls.Load(); got != 1 {
		t.Fatalf("controller started %d concurrent lookups while one was stuck, want 1", got)
	}
	requireCloseUnblocksStuckLookup(t, p)
}

func TestAutoRelayCapacityRefusalNonFatalAndBackoffPaced(t *testing.T) {
	capSrv := startAutoRelayServer(t, gotrelay.Config{MaxIdle: 1, MaxIdlePerPublisher: 1})
	root := t.TempDir()
	d1, dir1 := stageAutoArtifact(t, root, "cap1", artifact.PieceLengthFloor+128, 29)
	d2, dir2 := stageAutoArtifact(t, root, "cap2", artifact.PieceLengthFloor+128, 31)
	lookupStarted := make(chan struct{}, 1)
	lookupGate := make(chan struct{})
	var dials atomic.Int32
	p, err := torrentx.OpenPeerAutoRelayForTest(torrentx.PeerConfig{
		DataDir: dir1, ListenAddr: "127.0.0.1:0", Public: true, NATMapper: &fakeAutoNAT{},
	}, torrentx.AutoRelayTestHooks{
		Lookup: func(ctx context.Context) ([]string, error) {
			select {
			case lookupStarted <- struct{}{}:
			default:
			}
			select {
			case <-lookupGate:
				return []string{capSrv.Addr().String()}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
		Filter: autoLoopbackFilter,
		Dial: func(ctx context.Context, ep string) (*gotrelay.Publisher, error) {
			dials.Add(1)
			return gotrelay.DialPublisher(ctx, ep, nil)
		},
		BackoffBase:     100 * time.Millisecond,
		BackoffMax:      300 * time.Millisecond,
		RecheckInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	holdInAutoArtifact(t, p, dir1, d1.Metainfo)
	select {
	case <-lookupStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("controller never entered lookup")
	}
	// Second HoldIn completes while controller is inside lookup: initial
	// RegisterRoutes then carries both identities to the 1-slot relay.
	holdInAutoArtifact(t, p, dir2, d2.Metainfo)
	close(lookupGate)

	requireAutoEventually(t, 8*time.Second, "repeated capacity-refused dial attempts with backoff retry", func() bool {
		return dials.Load() >= 3
	})
	firstWindow := dials.Load()
	time.Sleep(500 * time.Millisecond)
	windowCount := dials.Load() - firstWindow
	if windowCount > 10 {
		t.Fatalf("capacity refusal spun dial loop: %d dials in 500ms", windowCount)
	}
	if hasPeerAddr(p.AdvertiseAddrs(), capSrv.Addr().String()) {
		t.Fatalf("advertised relay hint despite capacity-refused registration: %v", p.AdvertiseAddrs())
	}
	if p.RelayRouteConflicts() != 0 {
		t.Fatalf("capacity refusal reported as route conflict: %d", p.RelayRouteConflicts())
	}
}
