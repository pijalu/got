// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package logx_test

import (
	"testing"

	"github.com/anacrolix/log"

	"github.com/pijalu/got/internal/logx"
)

// TestLevelIsErrorWhenQuiet proves the policy value itself: WARNING is the level the
// torrent client uses for piece bookkeeping on a transfer that succeeded, so the floor has
// to sit at Error. What a user actually sees is asserted end to end, in
// internal/e2e.TestE2ECloneIsQuietOnSuccess, because the libraries bind os.Stderr when the
// logger is built.
func TestLevelIsErrorWhenQuiet(t *testing.T) {
	t.Setenv(logx.EnvDebug, "")
	if logx.Enabled() {
		t.Fatal("library logging is on without GOT_DEBUG")
	}
	if got := logx.Level(); got != log.Error {
		t.Fatalf("quiet level is %v, want %v so warnings are dropped", got, log.Error)
	}
}

// TestDebugSwitchRestoresLibraryLogging proves the escape hatch works: a bug report needs
// what the library thought, and one variable brings it back.
func TestDebugSwitchRestoresLibraryLogging(t *testing.T) {
	for _, value := range []string{"1", "on", "TRUE", "yes", "debug"} {
		t.Setenv(logx.EnvDebug, value)
		if !logx.Enabled() {
			t.Fatalf("GOT_DEBUG=%q did not enable library logging", value)
		}
		if got := logx.Level(); got != log.Debug {
			t.Fatalf("GOT_DEBUG=%q level is %v, want debug detail", value, got)
		}
	}
	for _, value := range []string{"", "0", "off", "no"} {
		t.Setenv(logx.EnvDebug, value)
		if logx.Enabled() {
			t.Fatalf("GOT_DEBUG=%q enabled library logging", value)
		}
	}
}

// recordCapture records the level of every message that survives the logger filter.
// SetHandlers on a Logger value mutates only that copy's loggerCore, so tests never
// touch os.Stderr or the process-wide default logger.
type recordCapture struct {
	levels []log.Level
}

func (c *recordCapture) Handle(r log.Record) {
	c.levels = append(c.levels, r.Level)
}

func resetLoggerEnv(t *testing.T) {
	t.Helper()
	t.Setenv(logx.EnvDebug, "")
	t.Setenv(logx.EnvVerbose, "")
	logx.ResetVerbosity()
	t.Cleanup(logx.ResetVerbosity)
}

// TestLoggerQuietDropsUnleveledCalls proves that DHT/UPnP library calls using
// Logger.Printf/Print/Println/Log (which pass NotSet as their level) are dropped in
// quiet mode instead of bypassing the Error filter and writing NIL-level records to
// stderr.
func TestLoggerQuietDropsUnleveledCalls(t *testing.T) {
	resetLoggerEnv(t)
	capture := &recordCapture{}
	base := logx.Logger()
	base.SetHandlers(capture)
	named := base.WithNames("dht")
	named.SetHandlers(capture)

	base.Printf("received query %q from %v", "get_peers", "127.0.0.1:1")
	base.Print("received response")
	base.Println("error replying")
	base.Log(log.Str("unleveled record"))
	base.LazyLogDefaultLevel(func() log.Msg { return log.Str("default-level record") })
	named.Printf("sending error to %q", "127.0.0.1:2")
	base.Levelf(log.Debug, "debug detail")
	base.Levelf(log.Info, "info detail")
	base.Levelf(log.Warning, "warning detail")

	if len(capture.levels) != 0 {
		t.Fatalf("quiet logger emitted %d records at levels %v, want none before explicit Error", len(capture.levels), capture.levels)
	}

	base.Levelf(log.Error, "lookup failed")
	named.Levelf(log.Critical, "server failed")
	if len(capture.levels) != 2 || capture.levels[0] != log.Error || capture.levels[1] != log.Critical {
		t.Fatalf("quiet logger error levels = %v, want [ERR CRT]", capture.levels)
	}
}

// TestLoggerDebugRestoresDefaultLevel proves the escape hatch still lets library
// detail through, with unleveled helpers defaulting to Warning rather than NotSet.
func TestLoggerDebugRestoresDefaultLevel(t *testing.T) {
	resetLoggerEnv(t)
	t.Setenv(logx.EnvDebug, "1")
	capture := &recordCapture{}
	l := logx.Logger()
	l.SetHandlers(capture)

	l.Printf("inbound query detail")
	l.Levelf(log.Warning, "warning detail")
	l.Levelf(log.Debug, "debug detail")
	l.Levelf(log.Error, "error detail")

	want := []log.Level{log.Warning, log.Warning, log.Debug, log.Error}
	if len(capture.levels) != len(want) {
		t.Fatalf("debug logger levels = %v, want %v", capture.levels, want)
	}
	for i := range want {
		if capture.levels[i] != want[i] {
			t.Fatalf("debug logger levels = %v, want %v", capture.levels, want)
		}
	}
}
