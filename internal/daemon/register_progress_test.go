// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/pijalu/got/internal/progress"
)

func TestRegistrationReportsConnectionAndCompletionPhases(t *testing.T) {
	root := serveForTest(t)
	gitDir := publisherFixture(t, root, "repo", "demo")
	var mu sync.Mutex
	var phases []string
	ctx := progress.WithFunc(context.Background(), func(event progress.Event) {
		mu.Lock()
		phases = append(phases, event.Phase)
		mu.Unlock()
	})
	if err := ensureRegisteredContext(ctx, root, gitDir, PolicyOverrides{}); err != nil {
		t.Fatalf("register with progress: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"contacting daemon", "connecting to daemon", "registering repository", "daemon registration complete"} {
		if !containsString(phases, want) {
			t.Errorf("phases = %v, missing %q", phases, want)
		}
	}
}

func TestStartDetachedReportsReadinessAndHonorsCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("substitute process is unix-only (sleep)")
	}
	original := spawnCommand
	t.Cleanup(func() { spawnCommand = original })
	var child *exec.Cmd
	spawnCommand = func(_ string, _ string, logFile *os.File, _ []string) (*exec.Cmd, error) {
		child = exec.Command("sleep", "30")
		child.Stdout = logFile
		child.Stderr = logFile
		child.Env = []string{}
		return child, nil
	}
	t.Cleanup(func() {
		if child != nil && child.Process != nil {
			_ = child.Process.Kill()
			_, _ = child.Process.Wait()
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	phases := make(chan string, 16)
	ctx = progress.WithFunc(ctx, func(event progress.Event) { phases <- event.Phase })
	done := make(chan error, 1)
	stateDir := t.TempDir()
	go func() {
		_, err := StartDetachedContext(ctx, stateDir, 10*time.Second)
		done <- err
	}()
	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for !seen["starting daemon"] || !seen["waiting for daemon readiness"] {
		select {
		case phase := <-phases:
			seen[phase] = true
		case <-deadline:
			t.Fatalf("startup phases = %v, want start and readiness", seen)
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("interrupted start error = %v, want context cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("interrupted daemon start did not return promptly")
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
