// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/relaydir"
)

func TestForegroundAnnounceLoopbackDHTRoundTripAndCleanShutdown(t *testing.T) {
	t.Run("bound listen port used when announce-port is zero", func(t *testing.T) {
		runForegroundAnnounceRoundTrip(t, false)
	})
	t.Run("explicit announce-port overrides bound listen port", func(t *testing.T) {
		runForegroundAnnounceRoundTrip(t, true)
	})
}

func runForegroundAnnounceRoundTrip(t *testing.T, explicitPort bool) {
	t.Helper()
	root := startAnnounceTestDHT(t, nil)
	rootAddr := root.loopbackAddr() // 127.0.0.1:<dhtport>

	announcePort := 0
	if explicitPort {
		announcePort = reserveDistinctTCPPort(t)
	}
	cancel, done, boundPort := startForegroundAnnounce(t, rootAddr, announcePort)
	defer cancel()

	wantPort := expectedWantPort(boundPort, announcePort)
	assertTCPAccepting(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(boundPort)))
	assertDirectoryAnnouncesPort(t, root, rootAddr, wantPort)
	if explicitPort && root.storeHasPeer(relaydir.DirectoryInfoHash, boundPort) {
		t.Fatalf("directory store also contains unannounced bound TCP port %d", boundPort)
	}

	udpSource := assertSingleAnnounceSource(t, root)
	cancel()
	awaitRunNil(t, done, 10*time.Second, "foreground -announce run")

	// run joined the announcer, so its UDP socket is closed before run returned.
	rebound, err := net.ListenUDP("udp4", mustUDPAddr(t, udpSource))
	if err != nil {
		t.Fatalf("announcer UDP socket %s still bound after run returned: %v", udpSource, err)
	}
	_ = rebound.Close()
}

func expectedWantPort(boundPort, announcePort int) int {
	if announcePort != 0 {
		return announcePort
	}
	return boundPort
}

func startForegroundAnnounce(t *testing.T, rootAddr string, announcePort int) (context.CancelFunc, <-chan error, int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	args := []string{
		"-foreground", "-listen", "0.0.0.0:0", "-announce",
		"-announce-bootstrap", rootAddr,
		"-announce-listen", "127.0.0.1:0",
		"-announce-interval", "100ms",
	}
	if announcePort != 0 {
		args = append(args, "-announce-port", strconv.Itoa(announcePort))
	}
	output := &syncBuffer{}
	done := make(chan error, 1)
	go func() { done <- run(ctx, args, output) }()
	waitForListenerLine(t, output)
	boundPort := portOfListenAddress(t, relayListenAddress(output.String()))
	return cancel, done, boundPort
}

func portOfListenAddress(t *testing.T, listenAddr string) int {
	t.Helper()
	_, portStr, err := net.SplitHostPort(listenAddr)
	if err != nil {
		t.Fatalf("bad listening on address %q: %v", listenAddr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("bad bound port %q: %v", portStr, err)
	}
	return port
}

func assertDirectoryAnnouncesPort(t *testing.T, root *announceTestDHT, rootAddr string, wantPort int) {
	t.Helper()
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0", Bootstrap: []string{rootAddr}, Timeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer lc.Close()

	wantPeer := net.JoinHostPort("127.0.0.1", strconv.Itoa(wantPort))
	eventuallyAnnounce(t, 10*time.Second, func() bool {
		peers, lerr := lc.Lookup(context.Background())
		return lerr == nil && slices.Contains(peers, wantPeer)
	}, "Lookup finds announced TCP endpoint "+wantPeer)
	if !root.storeHasPeer(relaydir.DirectoryInfoHash, wantPort) {
		t.Fatalf("directory infohash store missing announced TCP port %d", wantPort)
	}
}

func assertSingleAnnounceSource(t *testing.T, root *announceTestDHT) string {
	t.Helper()
	nonRO, ro, implied, sources := root.snapshotStats()
	if nonRO == 0 || ro != 0 || implied != 0 {
		t.Fatalf("announce_peer flags: nonRO=%d ro=%d impliedPort=%d, want nonRO>0 ro=0 implied=0", nonRO, ro, implied)
	}
	if len(sources) != 1 {
		t.Fatalf("announcer used %d UDP source addresses %v, want 1", len(sources), sources)
	}
	return sources[0]
}

func awaitRunNil(t *testing.T, done <-chan error, timeout time.Duration, label string) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s returned %v, want nil", label, err)
		}
	case <-time.After(timeout):
		t.Fatalf("%s did not return within %s", label, timeout)
	}
}

func TestForegroundAnnounceFailuresAreNonFatalToTCPServing(t *testing.T) {
	occupied, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("loopback UDP unavailable: %v", err)
	}
	defer occupied.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	output := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{
			"-foreground", "-listen", "0.0.0.0:0", "-announce",
			"-announce-bootstrap", "127.0.0.1:1",
			"-announce-listen", occupied.LocalAddr().String(),
			"-announce-interval", "50ms",
		}, output)
	}()
	waitForListenerLine(t, output)
	listenAddr := relayListenAddress(output.String())
	_, portStr, err := net.SplitHostPort(listenAddr)
	if err != nil {
		t.Fatalf("bad listen address %q: %v", listenAddr, err)
	}
	// Give RunAnnounce time to attempt ListenUDP and fail on EADDRINUSE.
	time.Sleep(200 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("RunAnnounce bind failure stopped TCP serving: %v", err)
	default:
	}
	assertTCPAccepting(t, net.JoinHostPort("127.0.0.1", portStr))
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned %v on cancel after announce bind failure, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after cancel")
	}
}

func TestDetachedChildPropagatesAnnounceFlagsAndShutsDownCleanly(t *testing.T) {
	root := startAnnounceTestDHT(t, nil)
	rootAddr := root.loopbackAddr()
	announcePort := reserveDistinctTCPPort(t)

	binary := buildRelayBinary(t)
	work := t.TempDir()
	logName := "detached-announce.log"
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary,
		"-listen", "0.0.0.0:0",
		"-announce",
		"-announce-port", strconv.Itoa(announcePort),
		"-announce-bootstrap", rootAddr,
		"-announce-listen", "127.0.0.1:0",
		"-announce-interval", "100ms",
		"-log-file", logName,
	)
	command.Dir = work
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("detached announce start failed: %v\n%s", err, output)
	}
	pid := relayPID(output)
	if pid == 0 {
		t.Fatalf("detached start omitted pid:\n%s", output)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Kill() })

	wantPeer := net.JoinHostPort("127.0.0.1", strconv.Itoa(announcePort))
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		ListenAddr: "127.0.0.1:0", Bootstrap: []string{rootAddr}, Timeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLookupClient: %v", err)
	}
	defer lc.Close()
	eventuallyAnnounce(t, 15*time.Second, func() bool {
		peers, lerr := lc.Lookup(context.Background())
		return lerr == nil && slices.Contains(peers, wantPeer)
	}, "detached child announces "+wantPeer+" at directory infohash")

	logPath := filepath.Join(work, logName)
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read detached log: %v", err)
	}
	if count := strings.Count(string(data), "listening on "); count != 1 {
		t.Fatalf("detached log has %d 'listening on ' lines, want 1 (announce logs must not match):\n%s", count, data)
	}

	// Shutdown detached child cleanly: SIGTERM on Unix, Kill fallback on Windows.
	stopProcess(process)
	_, _, _, sources := root.snapshotStats()
	if len(sources) != 1 {
		t.Fatalf("detached announcer used %d UDP sources %v, want 1", len(sources), sources)
	}
	udpAddr := mustUDPAddr(t, sources[0])
	eventuallyAnnounce(t, 10*time.Second, func() bool {
		rebound, rerr := net.ListenUDP("udp4", udpAddr)
		if rerr != nil {
			return false
		}
		_ = rebound.Close()
		return true
	}, "detached child UDP socket released after shutdown")
}

func reserveDistinctTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve tcp port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func assertTCPAccepting(t *testing.T, addr string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("TCP relay not accepting at %s: %v", addr, err)
	}
	_ = conn.Close()
}

func mustUDPAddr(t *testing.T, s string) *net.UDPAddr {
	t.Helper()
	ua, err := net.ResolveUDPAddr("udp4", s)
	if err != nil {
		t.Fatalf("ResolveUDPAddr(%q): %v", s, err)
	}
	return ua
}
