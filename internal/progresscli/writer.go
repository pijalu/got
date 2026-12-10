// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Package progresscli renders shared operational events for both got and
// git-remote-got without ever writing on Git's stdout protocol stream.
package progresscli

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/pijalu/got/internal/progress"
)

// WithWriter reports phase transitions immediately and throttles only repeated
// transfer updates. All output is line-oriented so captured stderr is useful.
func WithWriter(ctx context.Context, w io.Writer) context.Context {
	reporter := &writer{w: w}
	return progress.WithFunc(ctx, reporter.report)
}

type writer struct {
	mu        sync.Mutex
	w         io.Writer
	last      progress.Event
	lastWrite time.Time
}

func (r *writer) shouldWrite(event progress.Event, now time.Time) bool {
	if event == r.last && !event.Final {
		return false
	}
	return event.Final || event.Phase != r.last.Phase || event.Detail != r.last.Detail ||
		event.Completed < 0 || now.Sub(r.lastWrite) >= 200*time.Millisecond
}

func (r *writer) report(event progress.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if !r.shouldWrite(event, now) {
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
	if event.Peers >= 0 {
		line += fmt.Sprintf(" peers=%d", event.Peers)
	}
	fmt.Fprintln(r.w, line)
	r.last = event
	r.lastWrite = now
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
