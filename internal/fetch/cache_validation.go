// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/pijalu/got/internal/chunk"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/mirror"
	"github.com/pijalu/got/internal/snapshot"
)

// validateCachedPublication checks both halves of a cached checkout before the
// up-to-date fast path can skip the network: signed artifact content and the
// mirror's refs and object connectivity. A directory alone proves neither.
func validateCachedPublication(ctx context.Context, cacheRoot string, snap *snapshot.Snapshot, mirrorDir string) error {
	for _, want := range snap.Artifacts {
		path := filepath.Join(ChunkDir(cacheRoot), chunk.Name(want.SHA256))
		digest, size, err := fsx.HashFile(path)
		if err != nil {
			return fmt.Errorf("cached artifact %s: %w", want.SHA256, err)
		}
		if digest != want.SHA256 || size != want.Size {
			return fmt.Errorf("cached artifact %s does not match its signed digest or size", want.SHA256)
		}
	}
	runner, err := gitengine.Open(ctx)
	if err != nil {
		return fmt.Errorf("open cached mirror engine: %w", err)
	}
	refs, err := runner.CurrentRefs(ctx, mirrorDir)
	if err != nil {
		return fmt.Errorf("read cached mirror refs: %w", err)
	}
	if err := mirror.EqualRefs(refs, snap.Refs); err != nil {
		return fmt.Errorf("cached mirror refs do not match the verified snapshot: %w", err)
	}
	if err := runner.Fsck(ctx, mirrorDir); err != nil {
		return fmt.Errorf("cached mirror object check: %w", err)
	}
	return nil
}
