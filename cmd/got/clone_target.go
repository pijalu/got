// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/pijalu/got/internal/fetch"
)

// prepareCloneTarget keeps explicit destinations free of network resolution and
// retains the cache-root validation that precedes either clone engine.
func prepareCloneTarget(location, target string, flags *dhtFlags) (string, string, error) {
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return "", "", err
	}
	if target != "" {
		return target, cacheRoot, nil
	}
	target, err = resolveCloneLocationTarget(location, flags)
	return target, cacheRoot, err
}

// resolveCloneLocationTarget resolves only the signed snapshot before choosing
// a destination. No temporary checkout is created; cancellation still closes
// the resolver.
func resolveCloneLocationTarget(location string, flags *dhtFlags) (string, error) {
	if err := applyDiscoveryFlags(flags); err != nil {
		return "", err
	}
	src, err := resolverForLocation(location, flags, fetch.TimeoutFromEnv(0))
	if err != nil {
		return "", err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return resolveCloneTarget(ctx, src)
}

// resolveCloneTarget learns an omitted checkout directory from the verified
// publication. The locator is only an address: its text never becomes a path.
// No temporary checkout is needed, and closing the resolver releases any
// network/cache workspace it opened when resolution returns or is cancelled.
func resolveCloneTarget(ctx context.Context, src fetch.Source) (string, error) {
	defer fetch.CloseSource(src)
	resolved, err := fetch.Resolve(ctx, src, "")
	if err != nil {
		return "", fmt.Errorf("resolve clone destination: %w", err)
	}
	// fetch.Resolve validates the required, signed name before returning it.
	return resolved.Snapshot.Name, nil
}
