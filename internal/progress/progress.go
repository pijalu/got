// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package progress carries operational phase and transfer events through a
// context without coupling libraries to a terminal or logging package.
package progress

import "context"

// Event describes work that is running now. Completed and Total are byte counts
// for transfer events; Total is negative when the size is unknown. Final forces
// the last transfer update to be delivered even when a UI throttles updates.
type Event struct {
	Phase     string
	Detail    string
	Completed int64
	Total     int64
	// Peers is the current active-peer count, or negative when not applicable.
	Peers int
	Final bool
}

// Func receives one progress event.
type Func func(Event)

type contextKey struct{}

// WithFunc returns a context that reports events to fn. A nil function leaves
// the parent context unchanged.
func WithFunc(ctx context.Context, fn Func) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, fn)
}

// AddFunc returns a context whose events reach fn *and* whatever observer the
// parent already carries. A wrapper that watches progress this way never
// silences the caller's own reporter: a UI or a daemon job keeps its events
// while the fetch watches the same stream for real transfer progress.
func AddFunc(ctx context.Context, fn Func) context.Context {
	if fn == nil {
		return ctx
	}
	existing, _ := ctx.Value(contextKey{}).(Func)
	if existing == nil {
		return WithFunc(ctx, fn)
	}
	return WithFunc(ctx, func(event Event) {
		existing(event)
		fn(event)
	})
}

// Report announces the actual phase being entered.
func Report(ctx context.Context, phase, detail string) {
	emit(ctx, Event{Phase: phase, Detail: detail, Total: -1, Peers: -1})
}

// Transfer reports changing byte counts for a real network or disk transfer.
func Transfer(ctx context.Context, phase string, completed, total int64, final bool) {
	emit(ctx, Event{Phase: phase, Completed: completed, Total: total, Peers: -1, Final: final})
}

// Swarm reports real torrent completion bytes and active peers for an artifact.
func Swarm(ctx context.Context, detail string, completed, total int64, peers int, final bool) {
	emit(ctx, Event{Phase: "downloading artifact", Detail: detail, Completed: completed, Total: total, Peers: peers, Final: final})
}

func emit(ctx context.Context, event Event) {
	if event.Phase == "" {
		return
	}
	if fn, ok := ctx.Value(contextKey{}).(Func); ok && fn != nil {
		fn(event)
	}
}
