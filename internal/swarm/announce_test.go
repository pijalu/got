// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package swarm_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/swarm"
)

// fakeAnnouncer records announcements so a test can assert what a node claims to
// hold, and can be told to fail.
type fakeAnnouncer struct {
	mu       sync.Mutex
	live     map[string]int
	starts   int
	attempts int
	stops    int
	fail     error
}

func newFakeAnnouncer() *fakeAnnouncer {
	return &fakeAnnouncer{live: make(map[string]int)}
}

func (f *fakeAnnouncer) Announce(infoHash string, port int) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.fail != nil {
		return nil, f.fail
	}
	f.live[infoHash] = port
	f.starts++
	var once sync.Once
	return func() {
		once.Do(func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			delete(f.live, infoHash)
			f.stops++
		})
	}, nil
}

func (f *fakeAnnouncer) held() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]int, len(f.live))
	for hash, port := range f.live {
		out[hash] = port
	}
	return out
}

// TestAnnouncesHoldsEveryTorrent proves a seeder advertises everything it holds,
// including torrents added later, which is what makes a node that downloaded
// something announce it too (G10 item 1).
func TestAnnouncesHoldsEveryTorrent(t *testing.T) {
	announcer := newFakeAnnouncer()
	announces := swarm.NewAnnounces(announcer, time.Hour, nil)
	announces.Hold([]string{"aaa", "bbb"}, 7001)
	if held := announcer.held(); len(held) != 2 || held["aaa"] != 7001 || held["bbb"] != 7001 {
		t.Fatalf("held = %v, want aaa and bbb on port 7001", held)
	}
	// Holding the same set again must not churn the DHT.
	announces.Hold([]string{"aaa", "bbb"}, 7001)
	if announcer.starts != 2 {
		t.Fatalf("re-holding an unchanged set announced %d times, want 2", announcer.starts)
	}
	// A torrent the node no longer holds is deregistered, a new one is announced.
	announces.Hold([]string{"bbb", "ccc"}, 7001)
	held := announcer.held()
	if len(held) != 2 || held["bbb"] != 7001 || held["ccc"] != 7001 {
		t.Fatalf("held = %v, want bbb and ccc on port 7001", held)
	}
	if announces.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", announces.Len())
	}
	// The gauge pair: everything wanted is live after successful announces.
	if announces.Live() != 2 {
		t.Fatalf("Live() = %d, want 2 after successful announces", announces.Live())
	}
}

// TestAnnouncesReannouncesOnTheCadence proves a long-lived node refreshes what it
// advertises instead of letting the announce rot.
func TestAnnouncesReannouncesOnTheCadence(t *testing.T) {
	announcer := newFakeAnnouncer()
	announces := swarm.NewAnnounces(announcer, 20*time.Millisecond, nil)
	defer announces.Stop()
	announces.Hold([]string{"aaa"}, 7001)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go announces.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for announcer.counts() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("announce ran %d times in 2s, want repeated refreshes", announcer.counts())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if held := announcer.held(); len(held) != 1 || held["aaa"] != 7001 {
		t.Fatalf("held after refresh = %v, want aaa on 7001", held)
	}
}

// TestAnnouncesStopsCleanly proves graceful deregistration: when the node stops,
// nothing is left advertised and later holds are refused.
func TestAnnouncesStopsCleanly(t *testing.T) {
	announcer := newFakeAnnouncer()
	announces := swarm.NewAnnounces(announcer, time.Hour, nil)
	announces.Hold([]string{"aaa", "bbb"}, 7001)
	announces.Stop()
	if held := announcer.held(); len(held) != 0 {
		t.Fatalf("held after Stop = %v, want nothing", held)
	}
	announces.Hold([]string{"ccc"}, 7001)
	if held := announcer.held(); len(held) != 0 {
		t.Fatalf("a stopped announce set advertised %v", held)
	}
}

// TestAnnounceFailureIsReportedNotFatal proves §9.7: an unreachable DHT costs
// reachability, never a publication or a download. The failure is reported as
// a warning, and the torrent stays in the desired set: a node that meant to
// advertise "aaa" still means to, so the retry loop keeps working on it
// instead of forgetting it because the network had a bad second.
func TestAnnounceFailureIsReportedNotFatal(t *testing.T) {
	announcer := newFakeAnnouncer()
	announcer.fail = errors.New("no dht node answered")
	var warnings []string
	announces := swarm.NewAnnounces(announcer, time.Hour, func(line string) {
		warnings = append(warnings, line)
	})
	defer announces.Stop()
	announces.Hold([]string{"aaa"}, 7001)
	if len(warnings) != 1 {
		t.Fatalf("announce failure produced %d warnings (%v), want 1", len(warnings), warnings)
	}
	if announces.Len() != 1 {
		t.Fatalf("a failed announce was forgotten; Len() = %d, want the desired entry retained", announces.Len())
	}
	// Wanted but not yet live: the retry backlog is exactly what the
	// live-subset gauge exists to expose (item 8).
	if announces.Live() != 0 {
		t.Fatalf("a failed announce held a live entry; Live() = %d, want 0", announces.Live())
	}
	// The node keeps trying on its own: a retry that works is advertised
	// normally, with no fresh Hold from the caller.
	announcer.mu.Lock()
	announcer.fail = nil
	announcer.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go announces.Run(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for announcer.counts() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("failed announce was never retried; starts = %d", announcer.counts())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if held := announcer.held(); len(held) != 1 || held["aaa"] != 7001 {
		t.Fatalf("held after retry = %v, want aaa on 7001", held)
	}
}

// TestAnnounceFailureRetriesWithBoundedBackoff proves the retry loop never
// turns an unreachable DHT into a busy loop: retries are bounded, not
// free-running, so a dark network costs a slow pulse instead of a hot core.
func TestAnnounceFailureRetriesWithBoundedBackoff(t *testing.T) {
	announcer := newFakeAnnouncer()
	announcer.fail = errors.New("no dht node answered")
	announces := swarm.NewAnnounces(announcer, 30*time.Millisecond, nil)
	defer announces.Stop()
	announces.Hold([]string{"aaa"}, 7001)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go announces.Run(ctx)
	time.Sleep(1 * time.Second)
	// A tight retry loop would re-attempt hundreds of times per second. The
	// bound is deliberately loose (the cadence, not the millisecond), but it
	// must exist: unbounded retries are a resource bug, not a policy.
	if got := announcer.counts(); got > 50 {
		t.Fatalf("retry loop attempted %d announces in 1s, want a bounded backoff", got)
	}
	if got := announcer.counts(); got < 2 {
		t.Fatalf("retry loop attempted %d announces in 1s, want it to keep trying", got)
	}
}

// TestAnnounceRefreshFailureRetainsDesiredState proves a failed refresh never
// erases what the node holds: the entry stays in the desired set and a later
// successful refresh re-advertises it. Before item 8, rotate deleted the held
// entry before attempting the replacement, so one bad refresh dropped the
// torrent from discovery until a caller happened to re-hold it.
func TestAnnounceRefreshFailureRetainsDesiredState(t *testing.T) {
	announcer := newFakeAnnouncer()
	announces := swarm.NewAnnounces(announcer, 20*time.Millisecond, nil)
	defer announces.Stop()
	announces.Hold([]string{"aaa"}, 7001)
	if held := announcer.held(); len(held) != 1 {
		t.Fatalf("initial announce failed: held = %v", held)
	}
	// The DHT goes dark exactly across one refresh tick.
	announcer.mu.Lock()
	announcer.fail = errors.New("dht went dark")
	announcer.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go announces.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for announcer.counts() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("dark refresh never retried; starts = %d", announcer.counts())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if announces.Len() != 1 {
		t.Fatalf("a failed refresh dropped the desired entry; Len() = %d", announces.Len())
	}
	// The DHT comes back: the next refresh re-advertises without a fresh Hold.
	announcer.mu.Lock()
	announcer.fail = nil
	announcer.mu.Unlock()
	deadline = time.Now().Add(3 * time.Second)
	for {
		if held := announcer.held(); len(held) == 1 && held["aaa"] == 7001 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("entry never re-advertised after the dht recovered; held = %v", announcer.held())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestAnnouncesFollowsAPortRemap proves the announce set re-queries the port
// at every cycle: a remapping router moves the public edge without any new
// Hold, and an announce that kept naming the old edge port advertises a peer
// nobody can dial (item 8). The hook answers the new port, the cadence picks
// it up, and the old announce is replaced rather than stacked.
func TestAnnouncesFollowsAPortRemap(t *testing.T) {
	announcer := newFakeAnnouncer()
	announces := swarm.NewAnnounces(announcer, 20*time.Millisecond, nil)
	defer announces.Stop()
	port := 7001
	announces.PortHook(func(_ string, _ int) int { return port })
	announces.Hold([]string{"aaa"}, 7001)
	if held := announcer.held(); held["aaa"] != 7001 {
		t.Fatalf("initial announce used port %d, want 7001", held["aaa"])
	}
	// The gateway hands out a new edge port; the next refresh cycle must move
	// the announce to it with no fresh Hold from the caller.
	port = 7002
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go announces.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for announcer.held()["aaa"] != 7002 {
		if time.Now().After(deadline) {
			t.Fatalf("remapped edge never re-announced; held = %v", announcer.held())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if announces.Len() != 1 {
		t.Fatalf("Len() = %d after the remap, want 1", announces.Len())
	}
}

// counts reports how many announce attempts were made, including the failed
// ones: a retry loop is invisible to a success-only counter.
func (f *fakeAnnouncer) counts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts
}
