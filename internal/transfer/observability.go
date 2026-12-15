// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// The engine's observability surface: per-torrent progress and live peer detail
// for the daemon's status, statistics, and metrics replies. It is a pass-through
// to the torrent peer on purpose — the measurements belong to the engine that
// owns the connections, and the daemon bounds and renders them.

package transfer

import "github.com/pijalu/got/internal/torrentx"

// TorrentViews reports every mounted torrent with its piece progress and its
// connected peers.
func (e *Engine) TorrentViews() []torrentx.TorrentView { return e.peer.TorrentViews() }

// PieceCounters reports process-wide piece progress over every mounted torrent.
func (e *Engine) PieceCounters() torrentx.PieceCounters { return e.peer.PieceCounters() }
