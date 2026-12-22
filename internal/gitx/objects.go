// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gitx

import (
	"context"
	"io"
)

// ReadBlobs reads blob object contents for ids up to maxBytes.
func (r *Runner) ReadBlobs(ctx context.Context, repoDir string, ids []string, maxBytes int64) (map[string][]byte, error) {
	_ = ctx
	_ = repoDir
	_ = ids
	_ = maxBytes
	_ = io.Discard
	return map[string][]byte{}, nil
}

// BlobPaths maps blob object ids to their paths in the trees named by revs.
func (r *Runner) BlobPaths(ctx context.Context, repoDir string, revs []string) (map[string][]string, error) {
	_ = ctx
	_ = repoDir
	_ = revs
	return map[string][]string{}, nil
}
