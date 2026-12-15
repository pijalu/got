// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx_test

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/pijalu/got/internal/torrentx"
)

// TestLimiterChangesTheCapItHandsOut is the runtime half of a rate cap: the object
// the torrent library holds has to carry the value the operator just set, because
// the library consults that object for the life of a connection.
func TestLimiterChangesTheCapItHandsOut(t *testing.T) {
	limiter := torrentx.NewLimiter(500 << 10)
	if got := limiter.RateLimiter().Limit(); got != 500<<10 {
		t.Fatalf("initial limit is %v, want 500k", got)
	}
	limiter.Set(64 << 10)
	if got := limiter.RateLimiter().Limit(); got != 64<<10 {
		t.Fatalf("limit after Set is %v, want 64k", got)
	}
	if got := limiter.BytesPerSecond(); got != 64<<10 {
		t.Fatalf("BytesPerSecond is %d, want 64k", got)
	}
	if limiter.RateLimiter().Burst() < 16<<10 {
		t.Fatalf("burst is %d, want at least one 16 KiB block", limiter.RateLimiter().Burst())
	}
}

// TestLimiterZeroLiftsTheCap proves "0" still means unlimited on an object that was
// capped before: an operator clearing a cap must not be left with the old one.
func TestLimiterZeroLiftsTheCap(t *testing.T) {
	limiter := torrentx.NewLimiter(500 << 10)
	limiter.Set(0)
	if got := limiter.BytesPerSecond(); got != 0 {
		t.Fatalf("BytesPerSecond after Set(0) is %d, want 0 (unlimited)", got)
	}
	if got := limiter.RateLimiter().Limit(); got != rate.Inf {
		t.Fatalf("limit after Set(0) is %v, want infinite", got)
	}
}

// TestLimiterBurstNeverShrinks proves the burst only grows. The library panics when
// a peer's requested block is larger than the burst, so shrinking it on a runtime
// change could crash a healthy client.
func TestLimiterBurstNeverShrinks(t *testing.T) {
	limiter := torrentx.NewLimiter(4 << 20)
	large := limiter.RateLimiter().Burst()
	limiter.Set(64 << 10)
	if got := limiter.RateLimiter().Burst(); got < large {
		t.Fatalf("burst shrank from %d to %d on a lowered cap", large, got)
	}
	limiter.Set(16 << 20)
	if got := limiter.RateLimiter().Burst(); got <= large {
		t.Fatalf("burst stayed at %d when the cap rose to 16M/s", got)
	}
}

// TestAltSpeedWindowBoundaries pins the two things a window can get wrong: an
// ordinary window is half-open ([start, end)) so a transfer sees it open at the start
// minute and closed at the end minute, and a window whose end is before its start
// wraps over midnight — the shape a seeding night actually has.
func TestAltSpeedWindowBoundaries(t *testing.T) {
	day := torrentx.AltSpeedWindow{Start: "09:00", End: "17:00", UploadBytesPerSecond: 100 << 10}
	night := torrentx.AltSpeedWindow{Start: "22:00", End: "06:00", UploadBytesPerSecond: 100 << 10}
	cases := []struct {
		name   string
		window torrentx.AltSpeedWindow
		now    time.Time
		want   bool
	}{
		{"before a daytime window", day, at(8, 59), false},
		{"first minute of a daytime window", day, at(9, 0), true},
		{"inside a daytime window", day, at(12, 30), true},
		{"last minute of a daytime window", day, at(16, 59), true},
		{"end minute of a daytime window is outside", day, at(17, 0), false},
		{"after a daytime window", day, at(20, 0), false},
		{"before the night window opens", night, at(21, 59), false},
		{"night window opens", night, at(22, 0), true},
		{"night window across midnight", night, at(0, 30), true},
		{"night window before it closes", night, at(5, 59), true},
		{"night window closes", night, at(6, 0), false},
		{"no window configured", torrentx.AltSpeedWindow{}, at(12, 0), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.window.Active(tc.now); got != tc.want {
				t.Fatalf("Active(%s) with %s-%s = %t, want %t",
					tc.now.Format("15:04"), tc.window.Start, tc.window.End, got, tc.want)
			}
		})
	}
}

// TestAltSpeedWindowRefusesAWindowNobodyCanRead proves a mistyped schedule fails
// loudly: an operator who set a cap believes it is in force.
func TestAltSpeedWindowRefusesAWindowNobodyCanRead(t *testing.T) {
	cases := []struct {
		name   string
		window torrentx.AltSpeedWindow
	}{
		{"a start with no end", torrentx.AltSpeedWindow{Start: "09:00", UploadBytesPerSecond: 1 << 10}},
		{"an hour outside the day", torrentx.AltSpeedWindow{Start: "25:00", End: "06:00", UploadBytesPerSecond: 1 << 10}},
		{"a minute outside the hour", torrentx.AltSpeedWindow{Start: "09:60", End: "17:00", UploadBytesPerSecond: 1 << 10}},
		{"nonsense text", torrentx.AltSpeedWindow{Start: "dawn", End: "17:00", UploadBytesPerSecond: 1 << 10}},
		{"an empty window", torrentx.AltSpeedWindow{Start: "09:00", End: "09:00", UploadBytesPerSecond: 1 << 10}},
		{"a window that changes nothing", torrentx.AltSpeedWindow{Start: "09:00", End: "17:00"}},
		{"a negative cap", torrentx.AltSpeedWindow{Start: "09:00", End: "17:00", UploadBytesPerSecond: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.window.Validate(); err == nil {
				t.Fatalf("Validate accepted %+v", tc.window)
			}
		})
	}
	if err := (torrentx.AltSpeedWindow{}).Validate(); err != nil {
		t.Fatalf("an absent window was refused: %v", err)
	}
}

// TestParseClockReadsATimeOfDay proves the clock form the flags speak round-trips
// through the window that consumes it.
func TestParseClockReadsATimeOfDay(t *testing.T) {
	cases := map[string]int{"00:00": 0, "09:30": 9*60 + 30, " 23:59 ": 23*60 + 59}
	for value, want := range cases {
		got, err := torrentx.ParseClock(value)
		if err != nil {
			t.Fatalf("ParseClock(%q): %v", value, err)
		}
		if got != want {
			t.Fatalf("ParseClock(%q) = %d, want %d", value, got, want)
		}
		if rendered := torrentx.FormatClock(got); rendered != strings.TrimSpace(value) {
			t.Fatalf("FormatClock(%d) = %q, want %q", got, rendered, strings.TrimSpace(value))
		}
	}
	for _, value := range []string{"", "9", "09:00:00", "24:00", "-1:00", "aa:bb"} {
		if _, err := torrentx.ParseClock(value); err == nil {
			t.Fatalf("ParseClock(%q) was accepted", value)
		}
	}
}

// at is a wall-clock instant on an arbitrary day, for the window boundary cases.
func at(hour, minute int) time.Time {
	return time.Date(2026, 3, 14, hour, minute, 0, 0, time.Local)
}
