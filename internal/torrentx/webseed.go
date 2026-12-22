// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// This file makes a webseed visible. A fetch that succeeds over HTTP otherwise
// looks exactly like a fast swarm fetch, and a broken origin looks like a slow
// swarm: both are reasons to say where the bytes came from and why an origin
// contributed nothing (docs/archive/plan/reachability-implementation.md §5 step 3).
//
// The counters are the library's own (Torrent.Stats().WebSeeds) — read, never
// re-derived — so "the webseed served these bytes" is measured, not inferred. The
// failure text is the library's warning, captured from the client's slog handler
// because the webseed client reports HTTP and range failures there and nowhere
// else. Nothing here sits on the verification path: a piece from an origin is
// hashed like a piece from a peer.

import (
	"context"
	"log/slog"
	"sync"

	"github.com/anacrolix/torrent"
)

// WebseedStats is what one torrent's HTTP origins delivered, and the last thing
// one of them complained about.
type WebseedStats struct {
	// Bytes is the verified piece data the origins delivered, from the library's
	// webseed connection counters.
	Bytes int64
	// PeerBytes is the same measure for ordinary peer connections, so a caller can
	// say "webseed" only when the webseed actually carried the artifact.
	PeerBytes int64
	// LastError is the most recent webseed warning the library emitted: an HTTP
	// status, a bad range response, a body that ended early. Empty when the origins
	// behaved or were never asked.
	LastError string
}

// ServedByWebseed reports that this torrent's bytes came from HTTP origins rather
// than peers. It is deliberately strict: a torrent with any peer contribution is
// reported as the swarm's, because that is the path a reader should trust first.
func (s WebseedStats) ServedByWebseed() bool {
	return s.Bytes > 0 && s.Bytes >= s.PeerBytes
}

// Source names where the bytes came from, in the vocabulary status prints.
func (s WebseedStats) Source() string {
	if s.ServedByWebseed() {
		return "webseed"
	}
	return "peer"
}

// webseedLog captures the library's webseed warnings. The torrent client owns one
// slog.Logger and the webseed peer instances attach a "webseed" attribute to it,
// so a wrapper handler is the only place got can read those failures back.
type webseedLog struct {
	mu   sync.Mutex
	last string
}

// captureWebseedWarnings routes the library's client logger through this peer's
// webseed capture. The library reports every webseed failure through that logger
// and exposes no accessor for it, so reading the warnings as they happen is the
// only way status can say why an origin contributed nothing. Everything else
// still goes to the usual handler; a nil logger stays nil.
func (p *Peer) captureWebseedWarnings(clientCfg *torrent.ClientConfig) {
	if clientCfg.Slogger == nil {
		return
	}
	clientCfg.Slogger = slog.New(p.webseedLog.wrap(clientCfg.Slogger.Handler()))
}

// wrap returns a handler that passes records to next and remembers the webseed
// ones. A nil next still records, so the capture works with logging disabled.
func (w *webseedLog) wrap(next slog.Handler) slog.Handler {
	return &webseedHandler{next: next, sink: w}
}

// record stores one failure line, keeping only the newest.
func (w *webseedLog) record(line string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.last = line
	w.mu.Unlock()
}

// lastError returns the newest captured warning, or "".
func (w *webseedLog) lastError() string {
	if w == nil {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// webseedHandler tees the client's log records into the capture.
type webseedHandler struct {
	next slog.Handler
	sink *webseedLog
}

func (h *webseedHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if h.next != nil && h.next.Enabled(ctx, level) {
		return true
	}
	return level >= slog.LevelWarn
}

func (h *webseedHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level >= slog.LevelWarn && recordIsWebseed(record) {
		h.sink.record(describeRecord(record))
	}
	if h.next == nil {
		return nil
	}
	return h.next.Handle(ctx, record)
}

func (h *webseedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if h.next == nil {
		return h
	}
	return &webseedHandler{next: h.next.WithAttrs(attrs), sink: h.sink}
}

func (h *webseedHandler) WithGroup(name string) slog.Handler {
	if h.next == nil {
		return h
	}
	return &webseedHandler{next: h.next.WithGroup(name), sink: h.sink}
}

// recordIsWebseed reports whether this record came from a webseed client: the
// library tags those loggers with a "webseed" attribute naming the origin.
func recordIsWebseed(record slog.Record) bool {
	found := false
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key == "webseed" {
			found = true
			return false
		}
		return true
	})
	return found
}

// describeRecord renders a warning without its handler formatting, so the text
// stays readable in got's own status line. The origin comes first: "which webseed
// failed" is the question the line answers.
func describeRecord(record slog.Record) string {
	origin := ""
	detail := ""
	record.Attrs(func(attr slog.Attr) bool {
		switch attr.Key {
		case "webseed":
			origin = attr.Value.String()
		default:
			detail += "; " + attr.Key + "=" + attr.Value.String()
		}
		return true
	})
	if origin == "" {
		return record.Message + detail
	}
	return origin + ": " + record.Message + detail
}

// WebseedStats reports what one torrent's HTTP origins delivered. An unknown
// info-hash reports zeroes rather than an error: status must keep working for a
// torrent that was dropped mid-report.
func (p *Peer) WebseedStats(infoHash string) WebseedStats {
	stats := WebseedStats{LastError: p.webseedLog.lastError()}
	t := p.torrentFor(infoHash)
	if t == nil {
		return stats
	}
	all := t.Stats()
	stats.Bytes = all.WebSeeds.BytesReadUsefulData.Int64()
	stats.PeerBytes = all.PeerConns.BytesReadUsefulData.Int64()
	return stats
}
