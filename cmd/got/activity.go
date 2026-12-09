// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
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
