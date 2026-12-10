// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/pijalu/got/internal/progress"
)

// watchFetchProgress samples the real torrent while its pieces arrive. The
// returned stop function is idempotent and always sends the last real counters;
// Final is true only when all bytes are present.
func watchFetchProgress(ctx context.Context, t *torrent.Torrent, detail string) func() {
	stop := make(chan struct{})
	stopped := make(chan struct{})
	report := func() {
		completed := t.BytesCompleted()
		total := t.Length()
		progress.Swarm(ctx, detail, completed, total, t.Stats().ActivePeers, completed == total)
	}
	report()
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				report()
			case <-stop:
				report()
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stop) })
		<-stopped
	}
}
