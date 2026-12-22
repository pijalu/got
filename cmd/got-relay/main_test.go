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

func TestRelayBinaryExcludesRepositoryAndTorrentEngines(t *testing.T) {
	command := exec.Command("go", "list", "-deps", "github.com/pijalu/got/cmd/got-relay")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		"github.com/anacrolix/torrent", "github.com/anacrolix/dht", "github.com/go-git/go-git",
		"github.com/pijalu/got/internal/git", "github.com/pijalu/got/internal/snapshot",
	} {
		for _, dependency := range strings.Split(string(output), "\n") {
			if dependency == forbidden || strings.HasPrefix(dependency, forbidden+"/") {
				t.Fatalf("standalone relay links %s", dependency)
			}
		}
	}
}
