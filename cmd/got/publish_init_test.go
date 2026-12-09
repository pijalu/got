// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

func TestPublishOffersToInitializeAndRetries(t *testing.T) {
	for _, answer := range []string{"y\n", "Y\n", "yes\n", "YES\n"} {
		t.Run(strings.TrimSpace(answer), func(t *testing.T) {
			testPublishOfferAccepted(t, answer)
		})
	}
}

func testPublishOfferAccepted(t *testing.T, answer string) {
	t.Helper()
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	gitDir := filepath.Join(repoDir, ".git")
	attempts := 0
	run := func(ctx context.Context, opts publish.Options) (*publish.Result, error) {
		attempts++
		return publish.Publish(ctx, opts)
	}
	var out bytes.Buffer

	got, err := runPublishWithInit(context.Background(), publish.Options{
		RepoPath: repoDir, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
	}, run, strings.NewReader(answer), &out)
	if got != nil && got.Seeder != nil {
		defer got.Seeder.Close()
	}
	if err != nil {
		t.Fatalf("runPublishWithInit: %v", err)
	}
	if got == nil || got.Seeder == nil || got.Sequence != 1 || !strings.HasPrefix(got.Repository, "got1") {
		t.Fatalf("successful retry returned an incomplete publication: %+v", got)
	}
	if _, err := os.Stat(got.PointerPath); err != nil {
		t.Fatalf("successful retry did not write its pointer: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("publish attempts = %d, want the initial attempt and one retry", attempts)
	}
	if out.String() != "Repository is not initialised for publishing. Run got init now? (y/N) " {
		t.Fatalf("prompt = %q", out.String())
	}
	if _, err := os.Stat(publish.KeyFilePath(gitDir)); err != nil {
		t.Fatalf("accepted initialization did not create the publisher key: %v", err)
	}
}

func TestPublishInitializationRefusalIsSafe(t *testing.T) {
	tests := []struct {
		name   string
		answer string
	}{
		{name: "no", answer: "n\n"},
		{name: "no word", answer: "no\n"},
		{name: "empty default", answer: "\n"},
		{name: "EOF", answer: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testPublishInitializationRefusal(t, test.answer)
		})
	}
}

func testPublishInitializationRefusal(t *testing.T, answer string) {
	t.Helper()
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	gitDir := filepath.Join(repoDir, ".git")
	attempts := 0
	run := func(context.Context, publish.Options) (*publish.Result, error) {
		attempts++
		return nil, fmt.Errorf("publish: %w", publish.ErrNotInitialised)
	}
	var out bytes.Buffer

	result, err := runPublishWithInit(context.Background(), publish.Options{RepoPath: repoDir}, run, strings.NewReader(answer), &out)
	if result != nil {
		t.Fatalf("declined initialization returned a publication: %+v", result)
	}
	if !errors.Is(err, errPublishInitDeclined) {
		t.Fatalf("error = %v, want errPublishInitDeclined", err)
	}
	if attempts != 1 {
		t.Fatalf("publish attempts = %d, want no retry after refusal", attempts)
	}
	if !strings.Contains(out.String(), "Run got init now? (y/N) ") {
		t.Fatalf("prompt = %q, want the default-no initialization offer", out.String())
	}
	if _, statErr := os.Stat(filepath.Join(gitDir, "got")); !os.IsNotExist(statErr) {
		t.Fatalf("refusal created publisher state: %v", statErr)
	}
}

func TestPublishInitializationPromptIgnoresOtherErrors(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	wantErr := errors.New("cannot read public refs")
	attempts := 0
	run := func(context.Context, publish.Options) (*publish.Result, error) {
		attempts++
		return nil, wantErr
	}
	var out bytes.Buffer

	result, err := runPublishWithInit(context.Background(), publish.Options{RepoPath: repoDir}, run, strings.NewReader("yes\n"), &out)
	if result != nil || !errors.Is(err, wantErr) {
		t.Fatalf("result, error = %+v, %v; want nil, original error", result, err)
	}
	if attempts != 1 || out.Len() != 0 {
		t.Fatalf("attempts = %d and output = %q; unrelated errors must not prompt or retry", attempts, out.String())
	}
	if _, statErr := os.Stat(filepath.Join(repoDir, ".git", "got")); !os.IsNotExist(statErr) {
		t.Fatalf("unrelated error created publisher state: %v", statErr)
	}
}

func TestPublishOutsideRepositoryHasInitRemedy(t *testing.T) {
	repoDir := t.TempDir()

	err := run([]string{"publish", "--repo", repoDir, "--offline", "--no-tracker", "--no-daemon"})
	if !errors.Is(err, gitlocal.ErrNotARepository) {
		t.Fatalf("publish error = %v, want ErrNotARepository", err)
	}
	for _, want := range []string{"not a git repository", "got init"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("publish error = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "rev-parse") {
		t.Errorf("publish error exposes engine detail: %v", err)
	}
}

func TestServeDoesNotOfferInitialization(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")

	err := dispatchTable()["serve"]([]string{"--repo", repoDir, "--offline", "--no-tracker", "--no-daemon"})
	if !errors.Is(err, publish.ErrNotInitialised) {
		t.Fatalf("serve error = %v, want the unchanged ErrNotInitialised", err)
	}
	if _, statErr := os.Stat(filepath.Join(repoDir, ".git", "got")); !os.IsNotExist(statErr) {
		t.Fatalf("serve created publisher state: %v", statErr)
	}
}
