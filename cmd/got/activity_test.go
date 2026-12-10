// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/packed"
)

func TestPublishReportsCompletedTrackerDownload(t *testing.T) {
	trackerList := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Second)
		_, _ = w.Write([]byte("udp://127.0.0.1:1/announce\n"))
	}))
	defer trackerList.Close()
	isolateActivityTest(t)

	stderr, err := captureStderr(t, "publish", "--repo", t.TempDir(), "--tracker-list", trackerList.URL, "--no-daemon")
	if err == nil {
		t.Fatal("publish unexpectedly succeeded outside a repository")
	}
	for _, want := range []string{"preparing publication", "resolving trackers", "downloading tracker list", "27B/27B"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("publish stderr = %q, want %q", stderr, want)
		}
	}
}

func TestCloneWithoutTargetReportsResolutionPhase(t *testing.T) {
	isolateActivityTest(t)
	t.Setenv("GOT_FETCH_TIMEOUT", "1s")
	key, err := identity.Generate()
	if err != nil {
		t.Fatalf("generate repository ID: %v", err)
	}
	locator, err := packed.Link{
		RepositoryID:     key.ID(),
		Sequence:         1,
		SnapshotInfoHash: "1111111111111111111111111111111111111111",
		Peers:            []string{"127.0.0.1:1"},
	}.String()
	if err != nil {
		t.Fatalf("encode packed locator: %v", err)
	}

	stderr, err := captureStderr(t, "clone", locator, "--no-tracker", "--no-daemon")
	if err == nil {
		t.Fatal("clone unexpectedly succeeded without a DHT responder")
	}
	for _, want := range []string{"preparing clone", "waiting for artifact metadata"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("clone stderr = %q, want actual phase %q (clone error: %v)", stderr, want, err)
		}
	}
}

func isolateActivityTest(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", root)
	t.Setenv("GOT_CACHE", root+"/cache")
	t.Setenv("GOT_NO_DAEMON", "1")
}

func captureStderr(t *testing.T, args ...string) (string, error) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("temp stderr: %v", err)
	}
	defer file.Close()
	original := os.Stderr
	os.Stderr = file
	runErr := run(args)
	os.Stderr = original
	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatalf("read captured stderr: %v", err)
	}
	return string(out), runErr
}
