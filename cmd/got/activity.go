// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"io"

	"github.com/pijalu/got/internal/progresscli"
)

func withPhaseActivity(ctx context.Context, w io.Writer) context.Context {
	return progresscli.WithWriter(ctx, w)
}
