// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/publish"
)

func TestPublishInitializesExistingRepositoryWithoutPrompt(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	var out bytes.Buffer
	result, err := runPublishWithInit(context.Background(), publish.Options{
		RepoPath: repoDir, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
	}, publish.Publish, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("automatic publish initialization: %v", err)
	}
	defer result.Seeder.Close()
	if _, err := os.Stat(publish.KeyFilePath(filepath.Join(repoDir, ".git"))); err != nil {
		t.Fatalf("publisher key was not created: %v", err)
	}
	if strings.Contains(out.String(), "?") || !strings.Contains(out.String(), "initializing automatically") {
		t.Fatalf("initialization output = %q, want a warning and no prompt", out.String())
	}
}

func TestServeUsesTheSameAutomaticInitialization(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	var out bytes.Buffer
	result, err := runServeWithInit(context.Background(), publish.Options{
		RepoPath: repoDir, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
	}, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("automatic serve initialization and first publication: %v", err)
	}
	defer result.Seeder.Close()
	if result.Sequence != 1 {
		t.Fatalf("serve sequence = %d, want a first publication after initialization", result.Sequence)
	}
	if _, err := os.Stat(publish.KeyFilePath(filepath.Join(repoDir, ".git"))); err != nil {
		t.Fatalf("publisher key was not created: %v", err)
	}
	if !strings.Contains(out.String(), "initializing automatically") {
		t.Fatalf("serve initialization output = %q", out.String())
	}
}

func TestAutomaticInitializationDoesNotHideKeyErrors(t *testing.T) {
	want := errors.New("key permission denied")
	attempts := 0
	run := func(context.Context, publish.Options) (*publish.Result, error) {
		attempts++
		return nil, want
	}
	var out bytes.Buffer
	_, err := runPublishWithInit(context.Background(), publish.Options{RepoPath: t.TempDir()}, run, strings.NewReader(""), &out)
	if !errors.Is(err, want) || attempts != 1 || out.Len() != 0 {
		t.Fatalf("result = %v, attempts = %d, output = %q; unrelated errors must pass through", err, attempts, out.String())
	}
}

func TestPublishPipelineReportsActualStages(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var phases []string
	ctx := progress.WithFunc(context.Background(), func(event progress.Event) {
		mu.Lock()
		phases = append(phases, event.Phase)
		mu.Unlock()
		if event.Phase == "packing repository" {
			once.Do(func() { close(entered) })
			<-release
		}
	})
	done := make(chan error, 1)
	go func() {
		result, err := runPublishWithInit(ctx, publish.Options{
			RepoPath: repoDir, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
		}, publish.Publish, strings.NewReader(""), io.Discard)
		if result != nil && result.Seeder != nil {
			result.Seeder.Close()
		}
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("packing phase was not reported")
	}
	select {
	case err := <-done:
		t.Fatalf("publication completed while packing was delayed: %v", err)
	default:
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("delayed publication: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"packing repository", "verifying staged chunks", "signing snapshot", "staging snapshot", "starting seeder", "writing signed pointer"} {
		found := false
		for _, phase := range phases {
			found = found || phase == want
		}
		if !found {
			t.Errorf("phases = %v, missing %q", phases, want)
		}
	}
}

func TestDaemonBackedPublishReturnsAfterHandoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- servePublished(ctx, publish.Options{}, &publish.Result{}, nil, "", &dhtFlags{offline: true}, daemon.Settings{UseDaemon: true}, true, true)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("daemon-backed publish return: %v", err)
		}
	case <-time.After(250 * time.Millisecond):
		cancel()
		<-done
		t.Fatal("publish remained in the foreground after a successful daemon handoff")
	}
}

func TestPublishWithoutVerifiedDaemonHandoffStaysForeground(t *testing.T) {
	for _, test := range []struct {
		name       string
		settings   daemon.Settings
		registered bool
		serve      bool
	}{
		{name: "no daemon", settings: daemon.Settings{UseDaemon: false}},
		{name: "failed handoff", settings: daemon.Settings{UseDaemon: true}, registered: false},
		{name: "explicit serve", settings: daemon.Settings{UseDaemon: true}, registered: true, serve: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				done <- servePublished(ctx, publish.Options{}, &publish.Result{}, nil, "", &dhtFlags{offline: true}, test.settings, test.registered, !test.serve)
			}()
			select {
			case err := <-done:
				t.Fatalf("foreground publication returned before interruption: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("foreground publication shutdown: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("foreground publication did not stop after interruption")
			}
		})
	}
}

func TestPublishReportsTrackerDownloadAtPhaseEntry(t *testing.T) {
	isolateActivityTest(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = w.Write([]byte("udp://127.0.0.1:1/announce\n"))
	}))
	defer server.Close()
	defer closeRelease()
	repoDir := t.TempDir()

	stderr, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = stderr
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"publish", "--repo", repoDir, "--tracker-list", server.URL, "--no-daemon"})
	}()
	defer func() {
		os.Stderr = original
		_ = stderr.Close()
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("tracker request did not start")
	}
	deadline := time.Now().Add(time.Second)
	for {
		data, _ := os.ReadFile(stderr.Name())
		text := string(data)
		if strings.Contains(text, "preparing publication") && strings.Contains(text, "resolving trackers") && strings.Contains(text, "downloading tracker list") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("publication did not report its actual download phase promptly: %q", text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	closeRelease()
	<-done
}
