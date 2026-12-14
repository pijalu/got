// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/pijalu/got/internal/progress"
)

// ErrStalled reports a run that made no progress for the whole inactivity
// window. It is not a deadline on the total work: a transfer that keeps
// delivering bytes finishes however long it takes, and only a run whose bytes
// and phases both stopped moving is cut. A fixed wall clock could not tell the
// two apart, which is why a repository with many chunks on a slow swarm could
// not finish at all.
var ErrStalled = errors.New("fetch stalled: no progress")

// phaseDownloading is the one progress phase that repeats on a timer rather
// than reporting a state change. A transfer that has stopped reports the same
// byte count every tick, so only an *increase* in it counts as progress.
const phaseDownloading = "downloading artifact"

// idleGuard cancels its context when the run it watches reports no progress for
// the whole window. It is the inactivity deadline that replaced the fixed
// wall clock: every real byte that lands and every phase the run reaches resets
// it, so a slow transfer survives and a dead one fails promptly.
type idleGuard struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	idle   time.Duration
	// touch carries "the run moved" to the watchdog, never blocking the reporter.
	touch chan struct{}
	// done closes when the watchdog stopped, so no goroutine outlives the run.
	done chan struct{}
	once sync.Once
}

// watchIdle bounds the run with an inactivity deadline instead of a total one.
// The returned guard owns a context the caller cancels with stop, and the
// caller marks progress through progress on the guard's observer.
func watchIdle(parent context.Context, idle time.Duration) *idleGuard {
	ctx, cancel := context.WithCancelCause(parent)
	guard := &idleGuard{ctx: ctx, cancel: cancel, idle: idle, done: make(chan struct{})}
	if idle <= 0 {
		// No window to enforce: the caller's own context governs.
		close(guard.done)
		return guard
	}
	guard.touch = make(chan struct{}, 1)
	go guard.watch()
	return guard
}

// watch is the inactivity deadline itself: one timer, reset only by real
// progress, firing only when nothing at all moved.
func (g *idleGuard) watch() {
	defer close(g.done)
	timer := time.NewTimer(g.idle)
	defer timer.Stop()
	for {
		select {
		case <-g.touch:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(g.idle)
		case <-timer.C:
			g.cancel(ErrStalled)
			return
		case <-g.ctx.Done():
			return
		}
	}
}

// progress reports that the run moved. It never blocks: a burst of transfer
// events collapsing into one reset is exactly what a deadline needs.
func (g *idleGuard) progress() {
	if g == nil || g.touch == nil {
		return
	}
	select {
	case g.touch <- struct{}{}:
	default:
	}
}

// stop ends the watchdog and waits for it, so a finished run leaves no goroutine
// behind. It is safe to call more than once.
func (g *idleGuard) stop() {
	if g == nil {
		return
	}
	g.once.Do(func() {
		g.cancel(nil)
		<-g.done
	})
}

// observe returns a context whose progress events feed the guard without
// silencing the observer the caller already installed. Two kinds of event count
// as progress: bytes that moved forward on some transfer, and a phase other than
// the periodic transfer tick. A stalled transfer emits neither — it re-reports
// the same byte count until the window closes.
func (g *idleGuard) observe(ctx context.Context) context.Context {
	if g == nil || g.touch == nil {
		return ctx
	}
	var mu sync.Mutex
	seen := make(map[string]int64)
	return progress.AddFunc(ctx, func(event progress.Event) {
		if event.Phase != phaseDownloading {
			// A phase report is a state change, not a heartbeat.
			g.progress()
			return
		}
		mu.Lock()
		moved := event.Completed > seen[event.Detail]
		if moved {
			seen[event.Detail] = event.Completed
		}
		mu.Unlock()
		if moved {
			g.progress()
		}
	})
}

// explain reports a stalled run as a stall. The transfers under the guard saw
// only a cancelled context, which says what the watchdog did and not why.
func (g *idleGuard) explain(err error) error {
	if err == nil || g == nil {
		return err
	}
	if !errors.Is(context.Cause(g.ctx), ErrStalled) {
		return err
	}
	return fmt.Errorf("%w for %s: %w", ErrStalled, g.idle, err)
}
