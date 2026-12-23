// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch

import (
	"context"
	"io"

	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/torrentx"
)

// This file is the consumer-side source contract: what a resolver has to provide,
// and how the process that owns one releases it. It is apart from fetch.go because
// owning a source is a lifetime question, not a verification one — a resolver may
// hold a socket, a torrent peer and a cache lock that outlive the fetch if nobody
// closes them.

// Source resolves the pointer and the metainfo hints that accompany it.
type Source interface {
	// Resolve returns raw snapshot bytes and the peers serving the artifacts.
	Resolve(ctx context.Context) (pointer.Snapshot, error)
	// MetainfoFor returns metainfo bytes for a signed artifact info-hash.
	MetainfoFor(ctx context.Context, identity torrentx.Identity) ([]byte, error)
}

// EnableStaleCache opts a source into serving its verified local cache when a
// beacon item's sequence rolls back below the verified sequence. Sources that do
// not implement the policy hook ignore it. It never relaxes integrity checks or
// the state.json CheckSequence backstop.
func EnableStaleCache(source Source, allow bool) {
	setter, ok := source.(interface{ SetAllowStale(bool) })
	if !ok {
		return
	}
	setter.SetAllowStale(allow)
}

// CloseSource releases whatever a resolver opened. Only a discovery-backed source
// holds a socket and a torrent peer; a pointer file keeps nothing open, so it is
// simply not a closer. Leaving that peer to process exit costs the cache lock for
// as long as the process lives, which on Windows means every seeded file inside
// the cache directory stays locked against other got processes.
func CloseSource(source Source) {
	closer, ok := source.(io.Closer)
	if !ok {
		return
	}
	_ = closer.Close()
}
