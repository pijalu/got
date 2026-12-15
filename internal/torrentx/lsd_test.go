// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// noRouterNAT is the NATMapper every LSD test injects: local discovery is a LAN
// question, and a test must never knock on the host's router to answer it.
type noRouterNAT struct{}

func (noRouterNAT) Map(int) (string, int, bool)    { return "", 0, false }
func (noRouterNAT) TryMap(int) (string, int, bool) { return "", 0, false }
func (noRouterNAT) Release()                       {}

// lsdPeer starts one public peer with BEP 14 in the requested state. The port is
// a wildcard bind so the address multicast advertises is actually dialable.
func lsdPeer(t *testing.T, root, name string, local bool) *torrentx.Peer {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create peer directory: %v", err)
	}
	peer, err := torrentx.OpenPeer(torrentx.PeerConfig{
		DataDir:        dir,
		ListenAddr:     "0.0.0.0:0",
		Public:         true,
		LocalDiscovery: local,
		NATMapper:      noRouterNAT{},
	})
	if err != nil {
		t.Fatalf("OpenPeer(%s): %v", name, err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	return peer
}

// TestLSDIsOptInOnly is the config half of the P2 gate: BEP 14 is off unless the
// caller asks, and a hermetic (non-public) peer never multicasts even when asked,
// because LoopbackConfig must stay a promise that nothing leaves the host.
func TestLSDIsOptInOnly(t *testing.T) {
	if cfg := torrentx.PublicConfig(t.TempDir(), "0.0.0.0:0"); cfg.LocalServiceDiscovery != nil {
		t.Fatal("PublicConfig enabled local discovery without being asked")
	}
	if cfg := torrentx.PublicConfigWithLocalDiscovery(t.TempDir(), "0.0.0.0:0"); cfg.LocalServiceDiscovery == nil {
		t.Fatal("PublicConfigWithLocalDiscovery did not enable local discovery")
	} else if cfg.LocalServiceDiscovery.Ip6 {
		t.Fatal("local discovery announces IPv6 by default")
	}
	if cfg := torrentx.LoopbackConfig(t.TempDir(), "127.0.0.1:0"); cfg.LocalServiceDiscovery != nil {
		t.Fatal("LoopbackConfig carries local discovery")
	}

	root := t.TempDir()
	if off := lsdPeer(t, root, "off", false); off.LocalDiscovery() {
		t.Fatal("local discovery is on without being requested")
	}
	if on := lsdPeer(t, root, "on", true); !on.LocalDiscovery() {
		t.Fatal("local discovery is off after being requested")
	}
	// A peer that is not a public listener keeps the loopback configuration, so
	// the request is refused rather than honoured quietly.
	dir := filepath.Join(root, "hermetic")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create hermetic directory: %v", err)
	}
	hermetic, err := torrentx.OpenPeer(torrentx.PeerConfig{DataDir: dir, LocalDiscovery: true})
	if err != nil {
		t.Fatalf("OpenPeer(hermetic): %v", err)
	}
	t.Cleanup(func() { _ = hermetic.Close() })
	if hermetic.LocalDiscovery() {
		t.Fatal("a hermetic peer multicasts: local discovery reached the loopback config")
	}
}

// requireMulticast skips the discovery test where the host cannot actually deliver
// a multicast datagram, and prints why: a silent skip would read as a passing gate
// on a machine that never proved anything. An interface flag is not proof — a CI
// runner can report an up, multicast-capable interface and still drop the packet,
// which is what made this test hang for its whole timeout instead of skipping.
func requireMulticast(t *testing.T) {
	t.Helper()
	if ifaces, err := net.Interfaces(); err != nil {
		t.Skipf("local discovery not verified: cannot enumerate interfaces: %v", err)
	} else if !hasMulticastInterface(ifaces) {
		t.Skip("local discovery not verified: no up multicast-capable interface on this host")
	}
	// The BEP 14 group and port, which is the carrier this test measures: if a
	// packet cannot reach a listener on it, discovery cannot work here either.
	if err := probeMulticast("239.192.152.143:6771"); err != nil {
		t.Skipf("local discovery not verified: %v", err)
	}
}

// hasMulticastInterface reports whether any interface is up and multicast-capable.
func hasMulticastInterface(ifaces []net.Interface) bool {
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagMulticast != 0 {
			return true
		}
	}
	return false
}

// probeMulticast joins the group, sends one datagram to it, and reports whether a
// listener on the same host received it. Loopback delivery is what BEP 14 needs to
// introduce two peers on one machine, so this is the capability the test measures
// rather than a proxy for it.
func probeMulticast(address string) error {
	group, err := net.ResolveUDPAddr("udp4", address)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", address, err)
	}
	listener, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return fmt.Errorf("join %s: %w", address, err)
	}
	defer listener.Close()
	if err := listener.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return fmt.Errorf("set multicast read deadline: %w", err)
	}
	sender, err := net.DialUDP("udp4", nil, group)
	if err != nil {
		return fmt.Errorf("open multicast sender: %w", err)
	}
	defer sender.Close()
	if _, err := sender.Write([]byte("got-multicast-probe")); err != nil {
		return fmt.Errorf("send multicast probe: %w", err)
	}
	buffer := make([]byte, 64)
	if _, _, err := listener.ReadFromUDP(buffer); err != nil {
		return fmt.Errorf("no multicast datagram delivered to this host: %w", err)
	}
	return nil
}

// noDiscovery is the poll every LSD test hands a fetch: it finds nobody, so the
// only carrier left is BEP 14 and a transfer that completes proves discovery.
func noDiscovery(context.Context) ([]string, error) { return nil, nil }

// lsdFetch asks this peer for the artifact with no peer hint, no tracker and no
// DHT node: only local discovery can introduce a peer.
func lsdFetch(ctx context.Context, peer *torrentx.Peer, desc artifact.Descriptor, timeout time.Duration) error {
	_, err := peer.Fetch(ctx, torrentx.FetchSpec{
		Metainfo:   desc.Metainfo,
		Discover:   noDiscovery,
		WantSHA256: desc.SHA256,
		Timeout:    timeout,
	})
	return err
}

// TestLSDDiscoversPeersWithoutTrackerDHTOrHint is gate H2a: two clients on one
// host, no tracker, no DHT node, no peer hint, and nothing but BEP 14 in common
// must find each other — and the bytes must arrive, so a connected socket pair
// cannot stand in for a working transfer.
func TestLSDDiscoversPeersWithoutTrackerDHTOrHint(t *testing.T) {
	requireMulticast(t)
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()

	desc := stageArtifact(t, root, artifact.PieceLengthFloor+4096)
	seeder := lsdPeer(t, root, "seeder", true)
	copyStaged(t, desc, seeder.DataDir())
	if _, err := seeder.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatalf("Hold on the seeder: %v", err)
	}
	consumer := lsdPeer(t, root, "consumer", true)
	if err := lsdFetch(ctx, consumer, desc, 120*time.Second); err != nil {
		t.Fatalf("fetch through local discovery: %v", err)
	}
	if got := consumer.Downloaded(desc.InfoHash); got < desc.Size {
		t.Fatalf("consumer downloaded %d of %d bytes", got, desc.Size)
	}
	if got := seeder.Uploaded(desc.InfoHash); got <= 0 {
		t.Fatalf("seeder uploaded %d bytes: the transfer did not come from the discovered peer", got)
	}
}

// TestLSDOffKeepsPeersApart is the other half of gate H2a: the same two clients
// with the switch off never connect, so "it works" cannot be an artifact of
// another carrier on the test machine.
func TestLSDOffKeepsPeersApart(t *testing.T) {
	requireMulticast(t)
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	desc := stageArtifact(t, root, artifact.PieceLengthFloor+4096)
	seeder := lsdPeer(t, root, "seeder", false)
	copyStaged(t, desc, seeder.DataDir())
	if _, err := seeder.Hold(ctx, desc.Metainfo); err != nil {
		t.Fatalf("Hold on the seeder: %v", err)
	}
	consumer := lsdPeer(t, root, "consumer", false)
	// A short bound: with discovery off the fetch has no peer source at all, so
	// it must time out rather than complete.
	if err := lsdFetch(ctx, consumer, desc, 20*time.Second); err == nil {
		t.Fatal("fetch completed with local discovery off: another carrier found the peer")
	}
	for _, peer := range []*torrentx.Peer{seeder, consumer} {
		if got := peer.ActivePeers(desc.InfoHash); got > 0 {
			t.Fatalf("peers connected with local discovery off: %d connected", got)
		}
	}
}

// stageArtifact ingests one file into a staging directory and returns its
// descriptor, which is what a peer mounts with Hold.
func stageArtifact(t *testing.T, root string, size int) artifact.Descriptor {
	t.Helper()
	srcPath := filepath.Join(root, "repo.bundle")
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i * 31) % 251)
	}
	if err := os.WriteFile(srcPath, data, 0o600); err != nil {
		t.Fatalf("write source bundle: %v", err)
	}
	staging, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatalf("NewDir: %v", err)
	}
	desc, err := staging.Ingest(srcPath, "got-lsd.bundle")
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	return desc
}

// copyStaged places the artifact's bytes in a peer's data directory under the
// torrent name, which is where the client expects them.
func copyStaged(t *testing.T, desc artifact.Descriptor, dataDir string) {
	t.Helper()
	data, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatalf("read staged artifact: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, desc.Name), data, 0o600); err != nil {
		t.Fatalf("place staged artifact in %s: %v", dataDir, err)
	}
}
