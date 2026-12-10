// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/pijalu/got/internal/progress"
)

// activityDelay keeps fast command output unchanged while making a network or
// staging stall visible promptly.
const activityDelay = 250 * time.Millisecond

// reportSlowActivity writes one activity line only if the operation is still
// running when the delay expires. The stop function is idempotent and waits for
// the reporter, so command completion cannot race a late write.
func reportSlowActivity(message string) func() {
	return reportSlowActivityTo(os.Stderr, activityDelay, message)
}

// phaseActivity prints actual phase transitions immediately and throttles only
// repeated byte-count updates. Terminal output stays line-oriented so helper
// stderr and non-interactive captures receive the same information.
type phaseActivity struct {
	mu        sync.Mutex
	w         io.Writer
	last      progress.Event
	lastWrite time.Time
}

func withPhaseActivity(ctx context.Context, w io.Writer) context.Context {
	reporter := &phaseActivity{w: w}
	return progress.WithFunc(ctx, reporter.report)
}

func (r *phaseActivity) report(event progress.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if event == r.last && !event.Final {
		return
	}
	if event.Phase == r.last.Phase && event.Detail == r.last.Detail && event.Completed >= 0 && !event.Final && now.Sub(r.lastWrite) < 200*time.Millisecond {
		return
	}
	line := event.Phase
	if event.Detail != "" {
		line += " " + event.Detail
	}
	if event.Completed > 0 || event.Final {
		line += " (" + humanBytes(event.Completed)
		if event.Total >= 0 {
			line += "/" + humanBytes(event.Total)
		}
		line += ")"
	}
	fmt.Fprintln(r.w, line)
	r.last = event
	r.lastWrite = now
}

func reportSlowActivityTo(w io.Writer, delay time.Duration, message string) func() {
	stop := make(chan struct{})
	finished := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(finished)
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			fmt.Fprintln(w, message)
		case <-stop:
		}
	}()
	return func() {
		once.Do(func() { close(stop) })
		<-finished
	}
}
