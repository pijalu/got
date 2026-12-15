// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// A cap an operator can only change by restarting is a cap they stop setting.
// The torrent library reads its rate limiters by pointer for the life of a
// connection, so the way to change one while a transfer runs is to change the
// same *rate.Limiter the client already holds: swapping in a new one would only
// price the connections opened afterwards, and a client config built once at
// startup can never reach the ones already open.

import (
	"sync"

	"golang.org/x/time/rate"
)

// Limiter is one byte-rate cap that can be changed while it is in use. rate.Limiter
// already carries SetLimit and SetBurst; this type owns the object with the burst
// floor the library requires, the "zero means unlimited" translation the flags
// speak, and the lock that makes a concurrent change safe.
type Limiter struct {
	mu      sync.Mutex
	limiter *rate.Limiter
}

// NewLimiter returns a limiter capped at bytesPerSecond. Zero means unlimited, and
// the limiter still exists: "unlimited now" may have to become "500k/s" later, and
// a nil cannot be raised.
func NewLimiter(bytesPerSecond int64) *Limiter {
	return &Limiter{limiter: rate.NewLimiter(limitFor(bytesPerSecond), burstFor(bytesPerSecond))}
}

// wrapLimiter adopts a limiter the client configuration already holds. The library
// consults that exact object, so it is the one a runtime change has to reach.
func wrapLimiter(existing *rate.Limiter) *Limiter {
	if existing == nil {
		return NewLimiter(0)
	}
	return &Limiter{limiter: existing}
}

// Set changes the cap in place; zero lifts it.
//
// The burst only grows here, never shrinks: the library reserves tokens for a whole
// requested block and panics when the reservation is larger than the burst, so a
// burst lowered under a block a peer has already asked for would turn an operator's
// runtime change into a crash. A larger burst costs nothing the bucket has not
// already accumulated — tokens refill at the new rate — while a smaller one is the
// one way this call could take the client down.
func (l *Limiter) Set(bytesPerSecond int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.limiter.SetLimit(limitFor(bytesPerSecond))
	if bytesPerSecond > 0 {
		if want := burstFor(bytesPerSecond); want > l.limiter.Burst() {
			l.limiter.SetBurst(want)
		}
	}
}

// BytesPerSecond reports the cap in force, zero when unlimited, so a caller can
// print what the limiter is doing instead of what it was created with.
func (l *Limiter) BytesPerSecond() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	limit := l.limiter.Limit()
	if limit == rate.Inf {
		return 0
	}
	return int64(limit)
}

// RateLimiter is the object handed to the torrent library, which is the client's
// upload/download limiter or a torrent's own (Torrent.SetRateLimiters).
func (l *Limiter) RateLimiter() *rate.Limiter { return l.limiter }

// limitFor translates "zero means unlimited" into the library's rate.Inf.
func limitFor(bytesPerSecond int64) rate.Limit {
	if bytesPerSecond <= 0 {
		return rate.Inf
	}
	return rate.Limit(bytesPerSecond)
}
