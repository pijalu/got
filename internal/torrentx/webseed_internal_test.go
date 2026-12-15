// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"golang.org/x/time/rate"
)

// TestWebseedLogCapturesOnlyWebseedWarnings pins the capture that lets status say
// why an origin contributed nothing. The library reports webseed failures as slog
// warnings tagged with a "webseed" attribute and exposes no accessor, so the
// filter is the whole contract: a webseed warning is kept with its detail, and any
// other warning is left alone.
func TestWebseedLogCapturesOnlyWebseedWarnings(t *testing.T) {
	var capture webseedLog
	logger := slog.New(capture.wrap(nil))
	logger.Warn("piece completion write failed", slog.String("component", "storage"))
	if got := capture.lastError(); got != "" {
		t.Fatalf("captured %q, want unrelated warnings ignored", got)
	}
	logger.Warn("webseed request error", slog.String("webseed", "http://127.0.0.1:1/"),
		slog.String("err", "connection refused"))
	got := capture.lastError()
	if !strings.Contains(got, "webseed request error") || !strings.Contains(got, "connection refused") {
		t.Fatalf("captured %q, want the library's warning and its detail", got)
	}
}

// TestWebseedLogIgnoresInfoRecords keeps the capture to failures: a webseed that
// works must not report an error, or status would warn about a healthy origin.
func TestWebseedLogIgnoresInfoRecords(t *testing.T) {
	var capture webseedLog
	logger := slog.New(capture.wrap(nil))
	logger.Info("webseed request completed", slog.String("webseed", "http://127.0.0.1:1/"))
	if got := capture.lastError(); got != "" {
		t.Fatalf("captured %q, want informational records ignored", got)
	}
}

// TestWebseedLogKeepsTheNewestWarning is what "last webseed error" means: the most
// recent failure, so a retry that succeeded later still leaves the earlier reason
// visible only until a newer failure replaces it.
func TestWebseedLogKeepsTheNewestWarning(t *testing.T) {
	var capture webseedLog
	logger := slog.New(capture.wrap(nil))
	logger.Warn("webseed request error", slog.String("webseed", "http://a.invalid/"), slog.String("err", "first"))
	logger.Warn("webseed request error", slog.String("webseed", "http://b.invalid/"), slog.String("err", "second"))
	if got := capture.lastError(); !strings.Contains(got, "second") {
		t.Fatalf("captured %q, want the newest warning", got)
	}
}

// TestWebseedLogForwardsToTheInstalledHandler proves the tee: wrapping a handler
// must not swallow records for the ordinary log, and a nil handler must not panic
// (logging can be off).
func TestWebseedLogForwardsToTheInstalledHandler(t *testing.T) {
	var capture webseedLog
	forwarded := &countingHandler{}
	logger := slog.New(capture.wrap(forwarded))
	logger.Warn("webseed request error", slog.String("webseed", "http://127.0.0.1:1/"))
	if forwarded.handled == 0 {
		t.Fatal("wrapped handler received no record")
	}
	silent := slog.New(capture.wrap(nil))
	silent.Warn("webseed request error", slog.String("webseed", "http://127.0.0.1:2/"))
	if !strings.Contains(capture.lastError(), "127.0.0.1:2") {
		t.Fatalf("capture with no handler = %q, want the newest warning", capture.lastError())
	}
}

// countingHandler counts records, so the tee can be observed.
type countingHandler struct {
	handled int
}

func (h *countingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *countingHandler) Handle(context.Context, slog.Record) error {
	h.handled++
	return nil
}

func (h *countingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *countingHandler) WithGroup(string) slog.Handler { return h }

// TestWebseedLimiterSharesTheDownloadCap is the rate-limit contract: a peer hands
// webseed bodies the same limiter object its connections are charged against, so an
// HTTP origin cannot become a second, invisible allowance. That object exists even
// when nothing is capped — it is the unlimited limiter a cap raised at runtime is
// written into, and a webseed origin added while the peer was uncapped would
// otherwise never see the cap an operator sets later.
func TestWebseedLimiterSharesTheDownloadCap(t *testing.T) {
	const cap = 1 << 20
	capped, err := OpenPeer(PeerConfig{
		DataDir:    t.TempDir(),
		ListenAddr: "127.0.0.1:0",
		Webseeds:   true,
		Limits:     Limits{DownloadBytesPerSecond: cap},
	})
	if err != nil {
		t.Fatalf("OpenPeer with a download cap: %v", err)
	}
	defer func() { _ = capped.Close() }()
	if capped.webseedLimiter == nil {
		t.Fatal("a peer with a download cap gave webseeds no rate limiter")
	}
	if got := int64(capped.webseedLimiter.Limit()); got != cap {
		t.Fatalf("webseed limiter = %d bytes/s, want the download cap %d", got, cap)
	}
	if capped.webseedLimiter != capped.qos.down.RateLimiter() {
		t.Fatal("webseeds were given a different limiter than the client's download cap")
	}

	uncapped, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0", Webseeds: true})
	if err != nil {
		t.Fatalf("OpenPeer without limits: %v", err)
	}
	defer func() { _ = uncapped.Close() }()
	if uncapped.webseedLimiter == nil {
		t.Fatal("a peer with no download cap gave webseeds no rate limiter: a cap raised later has to reach them too")
	}
	if got := uncapped.webseedLimiter.Limit(); got != rate.Inf {
		t.Fatalf("webseed limiter = %v, want unlimited while no download cap is configured", got)
	}
	if uncapped.webseedLimiter != uncapped.qos.down.RateLimiter() {
		t.Fatal("webseeds were given a limiter the client is not charged against")
	}
}
