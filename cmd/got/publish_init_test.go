// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/gitlocal"
)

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
