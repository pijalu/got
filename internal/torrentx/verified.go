// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"

	"github.com/anacrolix/torrent"

	"github.com/pijalu/got/internal/fsx"
)

// The two whole-file reads a Hold performs are the artifact digest and the
// library's per-piece hash check. Both go through these variables so a test can
// count what a Hold reads: that count is how "the second Hold of unchanged bytes
// reads nothing" is proven rather than asserted.
var (
	hashFile         = fsx.HashFile
	verifyHeldPieces = func(ctx context.Context, t *torrent.Torrent) error {
		return t.VerifyDataContext(ctx)
	}
)
