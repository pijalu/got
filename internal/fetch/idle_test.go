// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/progress"
)

// TestIdleGuardKeepsASlowRunAlive is the property the fixed wall clock could not
// express: a run that keeps making progress outlives its own window many times
// over. The window is 150 ms and the run reports for about a second.
func TestIdleGuardKeepsASlowRunAlive(t *testing.T) {
	const window = 150 * time.Millisecond
	guard := watchIdle(context.Background(), window)
	defer guard.stop()
	ctx := guard.observe(guard.ctx)

	var shipped int64
	until := time.Now().Add(8 * window)
	for time.Now().Before(until) {
		if err := ctx.Err(); err != nil {
			t.Fatalf("a progressing run was cut after a %s window: %v", window, context.Cause(ctx))
		}
		shipped += 1 << 20
		progress.Swarm(ctx, "chunk-a", shipped, 1<<40, 1, false)
		time.Sleep(window / 4)
	}
	if err := ctx.Err(); err != nil {
		t.Fatalf("a progressing run was cut before its window elapsed: %v", context.Cause(ctx))
	}
}

// TestIdleGuardCountsAPhaseAsProgress pins the other half of "progress": the run
// reached a phase it had not reached before. Hashing a cached artifact emits no
// transfer events, and a run doing that work is not stalled.
func TestIdleGuardCountsAPhaseAsProgress(t *testing.T) {
	const window = 150 * time.Millisecond
	guard := watchIdle(context.Background(), window)
	defer guard.stop()
	ctx := guard.observe(guard.ctx)

	phases := []string{"checking cached artifact", "verifying artifact", "verified artifact", "recording verified snapshot"}
	for _, phase := range phases {
		progress.Report(ctx, phase, "chunk-a")
		time.Sleep(window / 2)
		if err := ctx.Err(); err != nil {
			t.Fatalf("phase %q did not count as progress: %v", phase, context.Cause(ctx))
		}
	}
}

// TestIdleGuardFailsAStalledRun is the stall half: a transfer that stopped
// delivering reports the same byte count on every tick, which is not progress,
// so the window closes on it. The error names inactivity and the window, because
// "context canceled" says what the watchdog did and not why.
func TestIdleGuardFailsAStalledRun(t *testing.T) {
	const window = 150 * time.Millisecond
	guard := watchIdle(context.Background(), window)
	defer guard.stop()
	ctx := guard.observe(guard.ctx)

	started := time.Now()
	waitForWindow(t, ctx, window)
	elapsed := time.Since(started)
	if elapsed < window {
		t.Fatalf("a stalled run was cut after %s, before its %s window", elapsed, window)
	}
	if elapsed > 20*window {
		t.Fatalf("a stalled run was cut only after %s, want about %s", elapsed, window)
	}
	if cause := context.Cause(ctx); !errors.Is(cause, ErrStalled) {
		t.Fatalf("stall cause = %v, want ErrStalled", cause)
	}
	explained := guard.explain(errors.New("transfer failed: context canceled"))
	if !errors.Is(explained, ErrStalled) {
		t.Fatalf("explain() = %v, want it to report ErrStalled", explained)
	}
	if !strings.Contains(explained.Error(), window.String()) {
		t.Fatalf("explain() = %q, want the window %s named", explained, window)
	}
}

// waitForWindow reports the same byte count on every tick — what a stopped
// transfer does — until the guard closes the window on it.
func waitForWindow(t *testing.T, ctx context.Context, window time.Duration) {
	t.Helper()
	ticker := time.NewTicker(window / 5)
	defer ticker.Stop()
	deadline := time.After(20 * window)
	for {
		progress.Swarm(ctx, "chunk-a", 1<<20, 1<<30, 0, false)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-deadline:
			t.Fatal("a stalled run was never cut")
		}
	}
}

// TestIdleGuardLeavesAForeignFailureAlone proves explain only rewrites a stall:
// a run that failed for its own reason while the window was still open keeps the
// error it produced.
func TestIdleGuardLeavesAForeignFailureAlone(t *testing.T) {
	guard := watchIdle(context.Background(), time.Minute)
	defer guard.stop()
	real := errors.New("metainfo info-hash does not match the signed artifact")
	if explained := guard.explain(real); explained != real {
		t.Fatalf("explain() = %v, want the original error untouched", explained)
	}
}

// TestIdleGuardStopEndsTheWatchdog pins the no-goroutine-leak side: stop returns
// only after the watchdog left, and it is safe to call twice.
func TestIdleGuardStopEndsTheWatchdog(t *testing.T) {
	guard := watchIdle(context.Background(), time.Minute)
	guard.stop()
	select {
	case <-guard.done:
	default:
		t.Fatal("stop() returned while the watchdog goroutine was still running")
	}
	if guard.ctx.Err() == nil {
		t.Fatal("stop() left the run context alive")
	}
	guard.stop()
}

// TestIdleGuardWithoutAWindow defers to the caller's own context: a zero window
// is not a deadline, and the guard still stops cleanly with nothing to watch.
func TestIdleGuardWithoutAWindow(t *testing.T) {
	guard := watchIdle(context.Background(), 0)
	defer guard.stop()
	ctx := guard.observe(guard.ctx)
	progress.Swarm(ctx, "chunk-a", 1, 2, 1, false)
	if ctx.Err() != nil {
		t.Fatalf("a run with no window was cut: %v", ctx.Err())
	}
}

// TestChunkFailurePrecedence pins the deterministic error rule of the pool. The
// chunk the signed descriptor lists first is the one reported, whatever order the
// scheduler happened to fail in, and a transfer that only records the pool's own
// cancellation is not a failure of its own chunk.
func TestChunkFailurePrecedence(t *testing.T) {
	unchunked := errors.New("chunk 0: metainfo does not match the signed descriptor")
	mismatch := errors.New("chunk 2: downloaded artifact does not match the expected digest")
	cancelled := fmt.Errorf("chunk 0: %w", context.Canceled)

	// The pool stopped on chunk 2 while chunk 0 was still transferring.
	if got := firstChunkFailure([]error{cancelled, nil, mismatch}, 2, mismatch); got != mismatch {
		t.Fatalf("failure = %v, want chunk 2's own error %v", got, mismatch)
	}
	// Two chunks failed on their own: the earlier artifact wins.
	if got := firstChunkFailure([]error{unchunked, nil, mismatch}, 2, mismatch); got != unchunked {
		t.Fatalf("failure = %v, want chunk 0's own error %v", got, unchunked)
	}
	// The chunk that triggered the cancellation is reported even when it is the
	// only genuine failure and later chunks record plain cancellations.
	if got := firstChunkFailure([]error{cancelled, cancelled}, 1, mismatch); got != mismatch {
		t.Fatalf("failure = %v, want the triggering error %v", got, mismatch)
	}
	// No failure at all is a success.
	if got := firstChunkFailure([]error{nil, nil}, 0, nil); got != nil {
		t.Fatalf("failure = %v, want nil", got)
	}
}
