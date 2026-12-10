// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/gotproxy"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/publish"
)

func TestE2ECloneThroughOnlyGotProxyHint(t *testing.T) {
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "proxied.txt", "proxied payload\n", "proxy publication")
	proxy, keyPath := startE2EProxy(t, h)
	result, err := publish.Publish(context.Background(), publish.Options{
		RepoPath: h.repoDir, PointerPath: h.pointer, ListenAddr: "127.0.0.1:0",
		ProxyEndpoint: proxy.Addr().String(), ProxyKeyFile: keyPath,
	})
	if err != nil {
		t.Fatalf("publish through got-proxy: %v", err)
	}
	t.Cleanup(result.Seeder.Close)
	cloneThroughProxyOnly(t, h, proxy, result)
	if got := proxy.Stats().PublisherSessions; got != 1 {
		t.Fatalf("publisher sessions = %d, want 1", got)
	}
}

func TestE2EDaemonSeedsTwoTorrentsThroughOneProxySession(t *testing.T) {
	if testing.Short() {
		t.Skip("daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "proxied.txt", "proxied payload\n", "daemon proxy publication")
	published := h.publish()
	proxy, keyPath := startE2EProxy(t, h)
	daemonRoot := filepath.Join(h.root, "proxy-daemon")
	d := startDaemon(t, filepath.Join(binaries, "got"), filepath.Join(daemonRoot, "state"),
		"GOT_CACHE="+filepath.Join(daemonRoot, "cache"),
		"GOT_PROXY="+proxy.Addr().String(), "GOT_PROXY_KEY_FILE="+keyPath)
	gitDir := strings.TrimSpace(gittest.Git(t, h.repoDir, "rev-parse", "--absolute-git-dir"))
	if out, err := d.runGot("daemon", "repo", "add", gitDir); err != nil {
		t.Fatalf("register proxy publisher: %v\n%s", err, out)
	}
	waitForDaemonProxy(t, d, proxy.Addr().String(), 2)
	published.Seeder.Close()
	cloneThroughProxyOnly(t, h, proxy, published)
	stats := proxy.Stats()
	if stats.PublisherSessions != 1 || stats.IdleRegistrations != 2 {
		t.Fatalf("daemon proxy stats = %+v, want one session and two routes", stats)
	}
}

func startE2EProxy(t *testing.T, h *harness) (*gotproxy.Server, string) {
	t.Helper()
	keyPath := filepath.Join(h.root, "proxy.key")
	if err := gotproxy.GenerateKeyFile(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := gotproxy.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := gotproxy.Listen(gotproxy.Config{ListenAddr: "127.0.0.1:0", Key: key})
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- proxy.Serve(context.Background()) }()
	t.Cleanup(func() {
		_ = proxy.Close()
		if err := <-serveDone; err != nil {
			t.Error(err)
		}
	})
	return proxy, keyPath
}

func cloneThroughProxyOnly(t *testing.T, h *harness, proxy *gotproxy.Server, result *publish.Result) {
	t.Helper()
	proxyOnly, err := magnet.New(result.SnapshotArtifact.InfoHash, result.SnapshotArtifact.Name,
		result.SnapshotArtifact.Size, []string{proxy.Addr().String()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := magnet.Parse(proxyOnly.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Peers) != 1 || parsed.Peers[0] != proxy.Addr().String() {
		t.Fatalf("test locator is not proxy-only: %v", parsed.Peers)
	}
	cloneDir := filepath.Join(h.root, "proxy-clone")
	consumerEnv := envWith(h.gitEnv(), "GOT_CACHE="+filepath.Join(h.root, "fresh-proxy-consumer-cache"))
	clone := startProcess(t, consumerEnv, filepath.Join(binaries, "got"),
		"clone", "--magnet", proxyOnly.String(), cloneDir)
	if err := clone.wait(); err != nil {
		t.Fatalf("proxy-only clone: %v\n%s", err, clone.output())
	}
	if head := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); head != result.Snapshot.Head.OID {
		t.Fatalf("clone HEAD = %s, want %s", head, result.Snapshot.Head.OID)
	}
	content, err := os.ReadFile(filepath.Join(cloneDir, "proxied.txt"))
	if err != nil || string(content) != "proxied payload\n" {
		t.Fatalf("proxied content = %q, %v", content, err)
	}
	h.mustGit(cloneDir, "fsck", "--strict", "--no-dangling", "--no-progress")
}

func waitForDaemonProxy(t *testing.T, d *daemonProc, endpoint string, routes int32) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		status, err := d.status()
		if err == nil && status.ProxyConnected && status.ProxyRegisteredHashes == routes {
			if status.ProxyEndpoint != endpoint {
				t.Fatalf("proxy endpoint = %q, want %q", status.ProxyEndpoint, endpoint)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	status, err := d.status()
	t.Fatalf("daemon proxy never became ready: %+v, %v", status, err)
}
