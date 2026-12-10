// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
)

// TestReofferWhileStarved pins the retry condition. It is the difference between a consumer
// that queues behind a seeder's peer cap and one that waits forever: retrying a complete
// torrent would keep dialling, and retrying a torrent that already has a peer would fight
// the client's own scheduling.
func TestReofferWhileStarved(t *testing.T) {
	cases := []struct {
		name        string
		complete    bool
		activePeers int
		want        bool
	}{
		{"starved and incomplete retries", false, 0, true},
		{"connected does not retry", false, 1, false},
		{"complete does not retry", true, 0, false},
		{"complete with peers does not retry", true, 2, false},
	}
	for _, tc := range cases {
		if got := reofferWhileStarved(tc.complete, tc.activePeers); got != tc.want {
			t.Fatalf("%s: reofferWhileStarved(%v, %d) = %v, want %v",
				tc.name, tc.complete, tc.activePeers, got, tc.want)
		}
	}
}

// TestDiscoveryWithoutHintsOrDiscoveryDoesNothing keeps the loop from existing at all when
// there is nothing it could add: a goroutine and a 700 ms ticker per transfer is a cost that
// has to buy something. The loop's own lifecycle — starting, re-offering, and stopping on
// cancellation — is covered by every end-to-end transfer and by the swarm test, which fails
// if a starved consumer is never retried.
func TestPeerDiagnosticsDistinguishesEveryTransferStage(t *testing.T) {
	diagnostic := peerDiagnostics{
		Announced:     []string{"192.168.0.137:6881"},
		Discovered:    []string{"198.51.100.1:7000"},
		DialRequested: []string{"198.51.100.1:7000", "192.168.0.137:6881"},
		Connected:     nil,
		PrivateOnly:   true,
	}
	got := diagnostic.String()
	for _, want := range []string{"announced [192.168.0.137:6881]", "discovered [198.51.100.1:7000]", "dial requested [192.168.0.137:6881 198.51.100.1:7000]", "connected []", "private-only", "forward"} {
		if !strings.Contains(got, want) {
			t.Errorf("peer diagnostic lacks %q: %s", want, got)
		}
	}
}

func TestPrivateOnlyPeerAddrsDoesNotMisclassifyUnknownOrLoopback(t *testing.T) {
	cases := []struct {
		addrs []string
		want  bool
	}{
		{[]string{"192.168.0.137:6881"}, true},
		{[]string{"100.64.0.1:6881"}, true},
		{[]string{"203.0.113.1:6881"}, false},
		{[]string{"seed.example.com:6881"}, false},
		{[]string{"127.0.0.1:6881"}, false},
		{[]string{"not-an-address"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := privateOnlyPeerAddrs(tc.addrs); got != tc.want {
			t.Errorf("privateOnlyPeerAddrs(%v) = %v, want %v", tc.addrs, got, tc.want)
		}
	}
}

func TestExplainTimeoutIncludesAddressesAndPreservesAvailabilityErrors(t *testing.T) {
	hints, err := peerInfos([]string{"192.168.0.137:6881"})
	if err != nil {
		t.Fatal(err)
	}
	d := &discovery{hints: hints, known: map[string]struct{}{"192.168.0.138:6881": {}}}
	explain := d.explain(ErrDownloadTimeout, nil)
	if !errors.Is(explain, ErrNoPeers) || !errors.Is(explain, ErrDownloadTimeout) {
		t.Fatalf("timeout error lost its sentinels: %v", explain)
	}
	for _, want := range []string{"announced [192.168.0.137:6881]", "discovered [192.168.0.138:6881]", "dial requested", "connected []", "private-only"} {
		if !strings.Contains(explain.Error(), want) {
			t.Errorf("timeout explanation lacks %q: %v", want, explain)
		}
	}
}

func TestExplainNeverTurnsIntegrityFailureIntoAvailabilityFailure(t *testing.T) {
	d := &discovery{known: make(map[string]struct{})}
	if err := d.explain(ErrArtifactMismatch, nil); !errors.Is(err, ErrArtifactMismatch) || errors.Is(err, ErrNoPeers) {
		t.Fatalf("integrity failure was reclassified: %v", err)
	}
}

func TestPeerDiagnosticsObserveARealConnectedAddress(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.bin")
	if err := os.WriteFile(source, []byte(strings.Repeat("reachable-peer", 128)), 0o600); err != nil {
		t.Fatal(err)
	}
	staging, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatal(err)
	}
	desc, err := staging.Ingest(source, "reachable.bin")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	seeder, err := Seed(ctx, staging.Path(), "127.0.0.1:0", desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(seeder.Close)
	consumer := newTestPeerWithNAT(t, "127.0.0.1:0", nil)
	if _, err := consumer.Fetch(ctx, FetchSpec{
		Metainfo: desc.Metainfo, Peers: seeder.Addrs(), WantSHA256: desc.SHA256, Timeout: 20 * time.Second,
	}); err != nil {
		t.Fatalf("fetch from real peer: %v", err)
	}
	consumer.mu.Lock()
	torrent := consumer.byHash[desc.InfoHash]
	consumer.mu.Unlock()
	hints, err := peerInfos(seeder.Addrs())
	if err != nil {
		t.Fatal(err)
	}
	diagnostic := (&discovery{hints: hints, peer: consumer, known: make(map[string]struct{})}).diagnostics(torrent)
	if len(diagnostic.Connected) == 0 {
		t.Fatal("real successful peer connection is absent from diagnostics")
	}
	for _, addr := range diagnostic.Connected {
		if strings.HasPrefix(addr, "127.0.0.1:") {
			return
		}
	}
	t.Fatalf("connected addresses = %v, want the real loopback seeder", diagnostic.Connected)
}

func TestDiscoveryWithoutHintsOrDiscoveryDoesNothing(t *testing.T) {
	d := startDiscovery(context.Background(), nil, FetchSpec{}, nil)
	select {
	case <-d.done:
	default:
		t.Fatal("a discovery loop started with no hints and no discovery function")
	}
	d.stop()
}
