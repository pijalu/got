// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestKeygenCommandDoesNotPrintKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.key")
	var output bytes.Buffer
	if err := run(context.Background(), []string{"-keygen", path}, &output); err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 32 || bytes.Contains(output.Bytes(), key) {
		t.Fatal("keygen printed key material or wrote the wrong size")
	}
	if err := run(context.Background(), []string{"-keygen", path}, &output); err == nil {
		t.Fatal("keygen overwrote an existing file")
	}
}

// TestPublicRelayNeedsNoKeyFile keeps the default honest: no key file, no
// refusal, and the listener still reports the address a publisher dials.
func TestPublicRelayNeedsNoKeyFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	output := &syncBuffer{}
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"-foreground", "-listen", "127.0.0.1:0"}, output) }()
	waitForListenerLine(t, output)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("public relay returned %v", err)
	}
}

// syncBuffer collects a relay run's output from the serving goroutine while the
// test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitForListenerLine blocks until the relay reports its bound address, which
// is the signal that the service is up.
func waitForListenerLine(t *testing.T, output *syncBuffer) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if strings.Contains(output.String(), "listening on ") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay never reported a listen address: %q", output.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHelpDoesNotRequireAKeyOrReturnAnError(t *testing.T) {
	var output bytes.Buffer
	if err := run(context.Background(), []string{"-help"}, &output); err != nil {
		t.Fatalf("help returned an error: %v", err)
	}
	for _, want := range []string{
		"max-active", "foreground", "log-file", "got-relay.log",
		"allow-shared-routes", "max-active-per-ip", "max-publishers",
		"max-publishers-per-ip", "consumer-idle-timeout",
		"announce", "announce-port", "announce-bootstrap",
		"announce-listen", "announce-interval",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("help omitted %q:\n%s", want, output.String())
		}
	}
}

func TestAllowSharedRoutesFlagStartsRelay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	output := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-foreground", "-allow-shared-routes", "-listen", "127.0.0.1:0"}, output)
	}()
	waitForListenerLine(t, output)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("relay with -allow-shared-routes returned %v", err)
	}
}

func packageDeps(t *testing.T, pkg string) map[string]bool {
	t.Helper()
	command := exec.Command("go", "list", "-deps", pkg)
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	deps := make(map[string]bool)
	for _, dependency := range strings.Split(string(output), "\n") {
		if dependency != "" {
			deps[dependency] = true
		}
	}
	return deps
}

func assertDepsContain(t *testing.T, pkg string, deps map[string]bool, required []string) {
	t.Helper()
	for _, want := range required {
		if !deps[want] {
			t.Errorf("%s missing expected dependency %s", pkg, want)
		}
	}
}

// assertNoDeps rejects exact package roots (exactOnly) and whole package
// subtrees (subtrees). Subtrees use root + "/" so a version suffix like /v6
// under a module root is covered too.
func assertNoDeps(t *testing.T, label string, deps map[string]bool, exactOnly, subtrees []string) {
	t.Helper()
	for _, root := range exactOnly {
		if deps[root] {
			t.Errorf("%s links forbidden package %s", label, root)
		}
	}
	for _, root := range subtrees {
		for dep := range deps {
			if dep == root || strings.HasPrefix(dep, root+"/") {
				t.Errorf("%s links forbidden package %s", label, dep)
			}
		}
	}
}

func TestRelayBinaryLinksInProcessDHTAndExcludesTorrentAndGitEngines(t *testing.T) {
	deps := packageDeps(t, "github.com/pijalu/got/cmd/got-relay")
	// In-process announcer: DHT library linked inside got-relay, no sidecar.
	assertDepsContain(t, "cmd/got-relay", deps, []string{
		"github.com/anacrolix/dht/v2",
		"github.com/pijalu/got/internal/relaydir",
		"github.com/pijalu/got/internal/gotrelay",
	})
	// anacrolix/dht/v2 itself imports anacrolix/torrent/bencode, metainfo and
	// types subpackages, so only the torrent client root package is forbidden,
	// alongside tracker clients, Got torrent/discovery engines, and Git.
	assertNoDeps(t, "standalone relay", deps,
		[]string{"github.com/anacrolix/torrent"},
		[]string{
			"github.com/anacrolix/torrent/tracker", "github.com/anacrolix/torrent/storage",
			"github.com/go-git/go-git", "github.com/pijalu/got/internal/git",
			"github.com/pijalu/got/internal/gitx", "github.com/pijalu/got/internal/gitengine",
			"github.com/pijalu/got/internal/gitops", "github.com/pijalu/got/internal/snapshot",
			"github.com/pijalu/got/internal/torrentx", "github.com/pijalu/got/internal/swarm",
			"github.com/pijalu/got/internal/dhtx", "github.com/pijalu/got/internal/transfer",
		},
	)
}

func TestGotrelayWirePackageHasNoDHTTorrentOrGitImports(t *testing.T) {
	deps := packageDeps(t, "github.com/pijalu/got/internal/gotrelay")
	assertDepsContain(t, "internal/gotrelay", deps, []string{"github.com/hashicorp/yamux"})
	assertNoDeps(t, "internal/gotrelay", deps, nil, []string{
		"github.com/anacrolix/dht", "github.com/anacrolix/dht/v2",
		"github.com/anacrolix/torrent", "github.com/go-git/go-git",
		"github.com/pijalu/got/internal/git", "github.com/pijalu/got/internal/snapshot",
		"github.com/pijalu/got/internal/torrentx", "github.com/pijalu/got/internal/swarm",
		"github.com/pijalu/got/internal/relaydir",
	})
}
