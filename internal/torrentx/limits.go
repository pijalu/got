// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// This file answers one question: how much of the host may a seeder consume? A publisher
// that cannot say "serve this, but do not saturate my link" cannot be left running on a
// shared or metered connection, so the limits are part of the client configuration rather
// than something the library decides by default (unlimited).

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/anacrolix/torrent"
	"golang.org/x/time/rate"
)

// Environment variables that bound what a seeder consumes. They exist as well as flags
// because a service unit sets them once, and because the remote helper inherits them.
const (
	EnvMaxUpload     = "GOT_MAX_UPLOAD"
	EnvMaxDownload   = "GOT_MAX_DOWNLOAD"
	EnvMaxPeers      = "GOT_MAX_PEERS"
	EnvMaxTotalPeers = "GOT_MAX_TOTAL_PEERS"
	// The alt-speed window: the two reduced caps and the local times they apply
	// between (qos.go).
	EnvAltSpeedUpload   = "GOT_ALT_SPEED_UPLOAD"
	EnvAltSpeedDownload = "GOT_ALT_SPEED_DOWNLOAD"
	EnvAltSpeedStart    = "GOT_ALT_SPEED_START"
	EnvAltSpeedEnd      = "GOT_ALT_SPEED_END"
)

// Limits are the resource bounds one client runs under. A zero field means "unlimited",
// which is the library default and the right answer for a laptop seeding a small
// repository.
type Limits struct {
	// UploadBytesPerSecond caps what this node sends. Zero means no cap.
	UploadBytesPerSecond int64 `json:"uploadBytesPerSecond,omitempty"`
	// DownloadBytesPerSecond caps what this node receives. Zero means no cap.
	DownloadBytesPerSecond int64 `json:"downloadBytesPerSecond,omitempty"`
	// PeersPerTorrent caps established connections for one torrent. Zero means the
	// library default.
	PeersPerTorrent int `json:"peersPerTorrent,omitempty"`
	// TotalPeers caps established connections for the whole client: every torrent
	// the process holds shares this one budget, so a publication with one torrent
	// per chunk cannot multiply its allowance by its chunk count. Zero means no
	// client-wide cap. Each mounted torrent gets an equal share (PeerCap), and the
	// share is re-derived whenever a torrent is mounted or dropped.
	TotalPeers int `json:"totalPeers,omitempty"`
	// AltSpeed is the reduced-cap window: between two local times of day the two
	// rate caps above drop to the reduced ones (qos.go). Empty means the caps stay
	// as configured all day. It travels with the caps rather than beside them
	// because it is part of the same policy: what this node may send right now is
	// one question, and an alt-speed window is one of the two answers to it.
	AltSpeed AltSpeedWindow `json:"altSpeed,omitempty"`
}

// Validate refuses a budget that cannot be served: a negative cap, or an alt-speed
// window nobody can read. An operator who set a cap believes it is in force, so a
// mistyped one is reported rather than ignored.
func (l Limits) Validate() error {
	if l.UploadBytesPerSecond < 0 || l.DownloadBytesPerSecond < 0 {
		return fmt.Errorf("a rate cap cannot be negative")
	}
	if l.PeersPerTorrent < 0 || l.TotalPeers < 0 {
		return fmt.Errorf("a peer cap cannot be negative")
	}
	return l.AltSpeed.Validate()
}

// Unlimited reports whether nothing is capped, so a caller can say so instead of printing
// a wall of zeroes.
func (l Limits) Unlimited() bool {
	return l.UploadBytesPerSecond == 0 && l.DownloadBytesPerSecond == 0 &&
		l.PeersPerTorrent == 0 && l.TotalPeers == 0 && !l.AltSpeed.Enabled()
}

// String renders the limits the way the headers print them.
func (l Limits) String() string {
	if l.Unlimited() {
		return "unlimited"
	}
	parts := make([]string, 0, 3)
	if l.UploadBytesPerSecond > 0 {
		parts = append(parts, "upload "+FormatRate(l.UploadBytesPerSecond))
	}
	if l.DownloadBytesPerSecond > 0 {
		parts = append(parts, "download "+FormatRate(l.DownloadBytesPerSecond))
	}
	if l.PeersPerTorrent > 0 {
		parts = append(parts, "peers "+strconv.Itoa(l.PeersPerTorrent)+"/torrent")
	}
	if l.TotalPeers > 0 {
		// The client-wide budget sits next to the per-torrent cap it is split
		// into, so the header says both the number the operator set and the
		// number it is per torrent.
		if l.PeersPerTorrent > 0 {
			parts = append(parts, strconv.Itoa(l.TotalPeers)+" total")
		} else {
			parts = append(parts, "peers "+strconv.Itoa(l.TotalPeers)+" total")
		}
	}
	if l.AltSpeed.Enabled() {
		parts = append(parts, l.AltSpeed.String())
	}
	return strings.Join(parts, ", ")
}

// LimitsFromEnv reads the limits a process was started with. Flags win over the
// environment, so the caller applies its own values on top.
func LimitsFromEnv() (Limits, error) {
	var limits Limits
	var err error
	if limits.UploadBytesPerSecond, err = envRate(EnvMaxUpload); err != nil {
		return Limits{}, err
	}
	if limits.DownloadBytesPerSecond, err = envRate(EnvMaxDownload); err != nil {
		return Limits{}, err
	}
	if limits.PeersPerTorrent, err = envCount(EnvMaxPeers); err != nil {
		return Limits{}, err
	}
	if limits.TotalPeers, err = envCount(EnvMaxTotalPeers); err != nil {
		return Limits{}, err
	}
	if limits.AltSpeed.UploadBytesPerSecond, err = envRate(EnvAltSpeedUpload); err != nil {
		return Limits{}, err
	}
	if limits.AltSpeed.DownloadBytesPerSecond, err = envRate(EnvAltSpeedDownload); err != nil {
		return Limits{}, err
	}
	limits.AltSpeed.Start = strings.TrimSpace(os.Getenv(EnvAltSpeedStart))
	limits.AltSpeed.End = strings.TrimSpace(os.Getenv(EnvAltSpeedEnd))
	if err := limits.Validate(); err != nil {
		return Limits{}, err
	}
	return limits, nil
}

// envRate reads one rate variable.
func envRate(name string) (int64, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return 0, nil
	}
	return ParseRate(value)
}

// envCount reads one count variable.
func envCount(name string) (int, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return 0, nil
	}
	return ParseCount(value)
}

// ParseRate reads a byte rate as a plain number or with a binary suffix: 500k, 2M, 1G.
// Suffixes are powers of 1024, because that is what "kilobyte per second" means to a user
// reading a router's counters.
func ParseRate(value string) (int64, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return 0, fmt.Errorf("rate is empty: give bytes per second, optionally with a k/M/G suffix")
	}
	multiplier := int64(1)
	switch text[len(text)-1] {
	case 'k', 'K':
		multiplier, text = 1<<10, text[:len(text)-1]
	case 'm', 'M':
		multiplier, text = 1<<20, text[:len(text)-1]
	case 'g', 'G':
		multiplier, text = 1<<30, text[:len(text)-1]
	}
	number, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("rate %q: give bytes per second, optionally with a k/M/G suffix", value)
	}
	if number < 0 {
		return 0, fmt.Errorf("rate %q is negative", value)
	}
	return number * multiplier, nil
}

// ParseCount reads a positive peer count.
func ParseCount(value string) (int, error) {
	number, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("peer count %q: give a whole number", value)
	}
	if number < 0 {
		return 0, fmt.Errorf("peer count %q is negative", value)
	}
	return number, nil
}

// FormatRate renders bytes per second for a header line.
func FormatRate(bytesPerSecond int64) string {
	switch {
	case bytesPerSecond >= 1<<30:
		return fmt.Sprintf("%gG/s", float64(bytesPerSecond)/float64(int64(1)<<30))
	case bytesPerSecond >= 1<<20:
		return fmt.Sprintf("%gM/s", float64(bytesPerSecond)/float64(int64(1)<<20))
	case bytesPerSecond >= 1<<10:
		return fmt.Sprintf("%gk/s", float64(bytesPerSecond)/float64(int64(1)<<10))
	default:
		return fmt.Sprintf("%dB/s", bytesPerSecond)
	}
}

// Apply installs the caps on a client configuration. An unset field leaves the library
// default in place, so "no flag" really means "no cap".
//
// The rate limiters are always installed, even when nothing is capped, and they are
// always this package's own objects: the library's default upload limiter is one
// shared value for every client in the process, and a peer that later changed a cap
// at runtime would be changing it for every other client too. An uncapped limiter of
// our own is rate.Inf, which the library treats as no cap at all.
func (l Limits) Apply(cfg *torrent.ClientConfig) {
	cfg.UploadRateLimiter = NewLimiter(l.UploadBytesPerSecond).RateLimiter()
	cfg.DownloadRateLimiter = NewLimiter(l.DownloadBytesPerSecond).RateLimiter()
	if l.PeersPerTorrent > 0 {
		cfg.EstablishedConnsPerTorrent = l.PeersPerTorrent
	}
	if l.TotalPeers > 0 {
		// The per-torrent caps are derived per mount (PeerCap), so the
		// configuration carries only the two client-wide counters the library
		// reads directly. Both only tighten: a budget larger than the library's
		// own defaults must not raise what a plain client runs with.
		cfg.TotalHalfOpenConns = tighter(cfg.TotalHalfOpenConns, l.TotalPeers)
		cfg.TorrentPeersHighWater = tighter(cfg.TorrentPeersHighWater, l.TotalPeers)
		cfg.EstablishedConnsPerTorrent = tighter(cfg.EstablishedConnsPerTorrent, l.TotalPeers)
	}
}

// tighter returns the smaller of a library default and an operator budget, treating a
// zero default as "no bound". It keeps a cap from ever loosening what the library allows.
func tighter(ceiling, budget int) int {
	if ceiling <= 0 || budget < ceiling {
		return budget
	}
	return ceiling
}

// PeerCap derives the established-connection cap for one torrent out of mounted torrents
// sharing the client-wide budget. The share is an even split rounded down, so the caps
// always sum to no more than the budget, with a floor of one slot per torrent: a client
// serving more chunks than its budget holds peers serves them one connection at a time
// instead of refusing the mount. A per-torrent cap the operator also set is honoured when
// it is the tighter one, and zero means the library default applies.
func (l Limits) PeerCap(mounted int) int {
	cap := l.PeersPerTorrent
	if l.TotalPeers > 0 {
		if mounted < 1 {
			mounted = 1
		}
		share := l.TotalPeers / mounted
		if share < 1 {
			share = 1
		}
		if cap == 0 || share < cap {
			cap = share
		}
	}
	return cap
}

// UploadLimiter is the upload budget under the same rate and burst the swarm
// peer uses, or nil when nothing is capped. It exists so another upload path —
// the publisher's webseed origin — spends the one GOT_MAX_UPLOAD budget instead
// of inventing a second, larger one.
func (l Limits) UploadLimiter() *rate.Limiter {
	if l.UploadBytesPerSecond <= 0 {
		return nil
	}
	return rate.NewLimiter(rate.Limit(l.UploadBytesPerSecond), burstFor(l.UploadBytesPerSecond))
}

// burstFor allows one 100 ms burst at the configured rate, with a floor of one chunk so a
// very small cap still makes progress.
func burstFor(bytesPerSecond int64) int {
	burst := int(bytesPerSecond / 10)
	if burst < 16<<10 {
		burst = 16 << 10
	}
	return burst
}
