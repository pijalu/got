// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

// This file owns the two answers the limits in limits.go cannot give on their own:
// a cap that changes while the seeder runs, and a cap that belongs to one
// repository instead of the whole process.
//
// The alt-speed window is the second: transmission's "turtle mode" — between two
// local times the client-wide caps drop to reduced ones, so a machine that seeds
// all night can leave the daytime bandwidth to its owner. The window is a property
// of the clock, not of a start, so the peer re-reads it on a ticker instead of
// waiting for the next flag.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ErrBadAltSpeed reports an alt-speed window that cannot be interpreted. A window
// nobody can read is refused at configuration time, never silently ignored: an
// operator who set a cap believes it is in force.
var ErrBadAltSpeed = errors.New("invalid alt-speed window")

// DefaultQoSInterval is how often the peer re-reads the alt-speed window. The
// window only moves at two boundaries a day, so a coarse tick costs nothing and
// keeps a seeder's clock from showing up as a busy loop.
const DefaultQoSInterval = 30 * time.Second

// AltSpeedWindow is a reduced-cap window: between two local times of day the
// client-wide caps become the alt-speed ones. Both times are "HH:MM" on the local
// clock, and an end at or before the start wraps over midnight, which is the shape
// a seeding night actually has (22:00 → 06:00).
type AltSpeedWindow struct {
	// Start is the local time the window opens, "HH:MM".
	Start string `json:"start,omitempty"`
	// End is the local time it closes, "HH:MM".
	End string `json:"end,omitempty"`
	// UploadBytesPerSecond and DownloadBytesPerSecond are the caps inside the
	// window. Zero means "leave this direction as it is configured".
	UploadBytesPerSecond   int64 `json:"uploadBytesPerSecond,omitempty"`
	DownloadBytesPerSecond int64 `json:"downloadBytesPerSecond,omitempty"`
}

// Enabled reports whether any part of a window was configured.
func (w AltSpeedWindow) Enabled() bool {
	return w.Start != "" || w.End != "" || w.UploadBytesPerSecond > 0 || w.DownloadBytesPerSecond > 0
}

// Validate reports whether the window can be interpreted: both times must be
// named and differ, and at least one reduced cap must be set, because a window
// that changes nothing is a configuration mistake rather than a preference.
func (w AltSpeedWindow) Validate() error {
	if !w.Enabled() {
		return nil
	}
	if w.Start == "" || w.End == "" {
		return fmt.Errorf("%w: give both a start and an end time (HH:MM)", ErrBadAltSpeed)
	}
	start, err := ParseClock(w.Start)
	if err != nil {
		return fmt.Errorf("%w: start %q: %v", ErrBadAltSpeed, w.Start, err)
	}
	end, err := ParseClock(w.End)
	if err != nil {
		return fmt.Errorf("%w: end %q: %v", ErrBadAltSpeed, w.End, err)
	}
	if start == end {
		return fmt.Errorf("%w: start and end are the same time (%s), which is an empty window", ErrBadAltSpeed, w.Start)
	}
	if w.UploadBytesPerSecond < 0 || w.DownloadBytesPerSecond < 0 {
		return fmt.Errorf("%w: a reduced cap cannot be negative", ErrBadAltSpeed)
	}
	if w.UploadBytesPerSecond == 0 && w.DownloadBytesPerSecond == 0 {
		return fmt.Errorf("%w: name a reduced upload or download cap, otherwise the window does nothing", ErrBadAltSpeed)
	}
	return nil
}

// String renders the window the way a header or a status line prints it, naming an
// unset direction as unchanged rather than as a zero an operator would read as "nothing
// allowed".
func (w AltSpeedWindow) String() string {
	return fmt.Sprintf("alt-speed %s-%s up %s down %s", w.Start, w.End,
		rateOrUnchanged(w.UploadBytesPerSecond), rateOrUnchanged(w.DownloadBytesPerSecond))
}

// rateOrUnchanged renders a reduced cap for a status line.
func rateOrUnchanged(bytesPerSecond int64) string {
	if bytesPerSecond <= 0 {
		return "unchanged"
	}
	return FormatRate(bytesPerSecond)
}

// Active reports whether the window covers the given local time. A window that
// cannot be read covers nothing: Validate refuses those, and a peer that somehow
// holds one keeps its ordinary caps rather than guessing at a schedule.
func (w AltSpeedWindow) Active(now time.Time) bool {
	if !w.Enabled() {
		return false
	}
	start, err := ParseClock(w.Start)
	if err != nil {
		return false
	}
	end, err := ParseClock(w.End)
	if err != nil || start == end {
		return false
	}
	minute := now.Hour()*60 + now.Minute()
	if start < end {
		return minute >= start && minute < end
	}
	// The window crosses midnight: 22:00 to 06:00 covers both ends of the day.
	return minute >= start || minute < end
}

// ParseClock reads "HH:MM" into minutes since local midnight. It is strict: a
// schedule an operator mistyped must fail rather than move the cap to a time they
// did not ask for.
func ParseClock(value string) (int, error) {
	text := strings.TrimSpace(value)
	parts := strings.Split(text, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("give a local time as HH:MM")
	}
	hour, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, fmt.Errorf("hour is not a whole number")
	}
	minute, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, fmt.Errorf("minute is not a whole number")
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("time is outside 00:00-23:59")
	}
	return hour*60 + minute, nil
}

// FormatClock renders minutes since midnight as "HH:MM", the form the flags and
// status output use.
func FormatClock(minute int) string {
	if minute < 0 {
		minute = 0
	}
	minute %= 24 * 60
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

// repoCap is one repository's own caps and the torrents that belong to it. The
// limiters are shared by every torrent of that repository on purpose: the library
// charges each connection against its torrent's limiter, so one limiter handed to
// several torrents caps what the repository sends as a whole rather than per
// torrent — a 100-chunk publication capped at 500k/s must not be allowed 50M/s.
type repoCap struct {
	upload   *Limiter
	download *Limiter
	hashes   map[string]struct{}
}

// qosState is the peer's runtime bandwidth policy: the configured caps, the
// alt-speed window, and the per-repository caps.
type qosState struct {
	mu       sync.Mutex
	upload   int64
	download int64
	alt      AltSpeedWindow
	up       *Limiter
	down     *Limiter
	repos    map[string]*repoCap
	assigned map[string]string
}

// newQoS adopts the limiters the client configuration was built with, so a change
// reaches the connections the client already holds.
func newQoS(limits Limits, up, down *rate.Limiter) *qosState {
	state := &qosState{
		upload:   limits.UploadBytesPerSecond,
		download: limits.DownloadBytesPerSecond,
		up:       wrapLimiter(up),
		down:     wrapLimiter(down),
		repos:    make(map[string]*repoCap),
		assigned: make(map[string]string),
	}
	if limits.AltSpeed.Enabled() {
		state.alt = limits.AltSpeed
	}
	return state
}

// SetLimits replaces the process-wide budget while the client runs: the rate caps
// reach the limiters the library is reading right now, the alt-speed window is
// re-armed, and the peer caps are re-derived for every mounted torrent.
func (p *Peer) SetLimits(limits Limits) error {
	if err := limits.Validate(); err != nil {
		return err
	}
	p.budgetMu.Lock()
	p.limits = limits
	p.budgetMu.Unlock()
	p.qos.setLimits(limits)
	p.rebalancePeers()
	return nil
}

// SetAltSpeed installs (or, with an empty window, removes) the reduced-cap window,
// leaving the configured caps alone. The caps in force are recomputed at once, so a
// window opened around "now" takes effect without waiting for the next tick.
func (p *Peer) SetAltSpeed(window AltSpeedWindow) error {
	if err := window.Validate(); err != nil {
		return err
	}
	p.budgetMu.Lock()
	limits := p.limits
	limits.AltSpeed = window
	p.limits = limits
	p.budgetMu.Unlock()
	p.qos.setAltSpeed(window)
	return nil
}

// AltSpeedWindow reports the window the peer is configured with.
func (p *Peer) AltSpeedWindow() AltSpeedWindow {
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	return p.qos.alt
}

// AltSpeedActive reports whether the reduced caps are in force at this instant: an
// operator looking at a seeder has to be able to tell "slow because the window is
// open" from "slow because nobody is asking".
func (p *Peer) AltSpeedActive() bool {
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	return p.qos.alt.Active(time.Now())
}

// EffectiveLimits reports the process-wide budget in force right now — the
// configured one, reduced by the alt-speed window when it is open. The window itself
// is reported as configured, so a caller can tell what the caps would be once the
// window closes.
func (p *Peer) EffectiveLimits() Limits {
	p.budgetMu.Lock()
	limits := p.limits
	p.budgetMu.Unlock()
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	limits.UploadBytesPerSecond, limits.DownloadBytesPerSecond = p.qos.ratesLocked(time.Now())
	return limits
}

// AssignRepository binds one mounted torrent to a repository, so that
// repository's cap applies to it. A repository's cap reaches the torrents it owns
// whether it is set before or after they are mounted, because recovery registers
// the caps and the torrents in whatever order the registry holds them.
func (p *Peer) AssignRepository(infoHash, repositoryID string) {
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	p.qos.assignLocked(p, infoHash, repositoryID)
}

// SetRepositoryCap gives one repository caps of its own. Zero in a direction means
// that direction keeps the client-wide cap, and zero in both clears the repository
// cap entirely.
func (p *Peer) SetRepositoryCap(repositoryID string, upload, download int64) error {
	if upload < 0 || download < 0 {
		return fmt.Errorf("repository cap for %s: give a positive byte rate", repositoryID)
	}
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	p.qos.setRepoCapLocked(p, repositoryID, upload, download)
	return nil
}

// RepositoryCap reports the cap configured for one repository, zero when it has
// none of its own.
func (p *Peer) RepositoryCap(repositoryID string) (upload, download int64) {
	p.qos.mu.Lock()
	defer p.qos.mu.Unlock()
	cap, ok := p.qos.repos[repositoryID]
	if !ok {
		return 0, 0
	}
	return cap.upload.BytesPerSecond(), cap.download.BytesPerSecond()
}

// startQoSTick begins the coarse tick that re-reads the alt-speed window. The window
// only opens and closes twice a day, so the tick is cheap; a peer that never
// configures one re-reads nothing. It is started with the peer, not with a window,
// because the window can arrive later — a daemon re-limited over its control API arms
// one on a client that started without it.
func (p *Peer) startQoSTick() {
	interval := p.qosInterval
	if interval <= 0 {
		interval = DefaultQoSInterval
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.refreshQoS()
			case <-p.qosStop:
				return
			}
		}
	}()
}

// refreshQoS re-reads the alt-speed window against the clock. It is what the
// ticker calls; a peer with no window configured does nothing here, which is what
// makes the tick affordable.
func (p *Peer) refreshQoS() {
	p.qos.mu.Lock()
	if p.qos.alt.Enabled() {
		p.qos.applyLocked(time.Now())
	}
	p.qos.mu.Unlock()
}

// setLimits installs a new budget and applies the caps it implies.
func (q *qosState) setLimits(limits Limits) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.upload, q.download = limits.UploadBytesPerSecond, limits.DownloadBytesPerSecond
	q.alt = limits.AltSpeed
	if !q.alt.Enabled() {
		q.alt = AltSpeedWindow{}
	}
	q.applyLocked(time.Now())
}

// setAltSpeed replaces just the window, keeping the configured caps.
func (q *qosState) setAltSpeed(window AltSpeedWindow) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.alt = window
	if !window.Enabled() {
		q.alt = AltSpeedWindow{}
	}
	q.applyLocked(time.Now())
}

// applyLocked pushes the caps in force onto the client's limiters.
func (q *qosState) applyLocked(now time.Time) {
	upload, download := q.ratesLocked(now)
	q.up.Set(upload)
	q.down.Set(download)
}

// ratesLocked is the configured cap reduced by the alt-speed window when it covers
// now. The window only ever tightens: a reduced cap above the ordinary one is not a
// reduction, so the ordinary cap stays.
func (q *qosState) ratesLocked(now time.Time) (upload, download int64) {
	upload, download = q.upload, q.download
	if !q.alt.Active(now) {
		return upload, download
	}
	return tightenRate(upload, q.alt.UploadBytesPerSecond), tightenRate(download, q.alt.DownloadBytesPerSecond)
}

// tightenRate returns the cap that applies when a window asks for a reduction: the
// smaller of the two, treating zero as "no cap in this direction".
func tightenRate(configured, reduced int64) int64 {
	switch {
	case reduced <= 0:
		return configured
	case configured <= 0 || reduced < configured:
		return reduced
	default:
		return configured
	}
}

// assignLocked records which repository a torrent belongs to and applies that
// repository's cap to it.
func (q *qosState) assignLocked(p *Peer, infoHash, repositoryID string) {
	if infoHash == "" {
		return
	}
	if repositoryID == "" {
		// An unassigned torrent is back to the client-wide caps alone.
		q.unlinkLocked(infoHash)
		return
	}
	if previous, ok := q.assigned[infoHash]; ok && previous != repositoryID {
		if old, ok := q.repos[previous]; ok {
			delete(old.hashes, infoHash)
		}
	}
	q.assigned[infoHash] = repositoryID
	cap, ok := q.repos[repositoryID]
	if !ok {
		cap = newRepoCap()
		q.repos[repositoryID] = cap
	}
	cap.hashes[infoHash] = struct{}{}
	p.applyRepoCap(cap, infoHash)
}

// unlinkLocked forgets one torrent's repository, leaving that repository's cap in
// place for the torrents that remain.
func (q *qosState) unlinkLocked(infoHash string) {
	repositoryID, ok := q.assigned[infoHash]
	if !ok {
		return
	}
	delete(q.assigned, infoHash)
	if cap, ok := q.repos[repositoryID]; ok {
		delete(cap.hashes, infoHash)
	}
}

// setRepoCapLocked installs one repository's caps on the torrents it owns. Every
// torrent of the repository is handed the same limiters, so the cap bounds the
// repository as a whole rather than each torrent separately.
func (q *qosState) setRepoCapLocked(p *Peer, repositoryID string, upload, download int64) {
	cap, ok := q.repos[repositoryID]
	if !ok {
		if upload <= 0 && download <= 0 {
			return
		}
		cap = newRepoCap()
		q.repos[repositoryID] = cap
	}
	cap.upload.Set(upload)
	cap.download.Set(download)
	for hash := range cap.hashes {
		p.applyRepoCap(cap, hash)
	}
}

// newRepoCap is one repository's limiter pair, unlimited until a cap is set.
func newRepoCap() *repoCap {
	return &repoCap{upload: NewLimiter(0), download: NewLimiter(0), hashes: make(map[string]struct{})}
}

// applyRepoCap hands one torrent its repository's shared limiters. Every torrent of
// the repository gets the same pair, so the cap bounds the repository as a whole
// instead of each torrent separately; an uncapped repository hands the torrent nil,
// which leaves it under the client-wide caps alone.
func (p *Peer) applyRepoCap(cap *repoCap, infoHash string) {
	t := p.torrentFor(infoHash)
	if t == nil {
		return
	}
	if cap.upload.BytesPerSecond() == 0 && cap.download.BytesPerSecond() == 0 {
		// The library keeps the limiters on the torrent, so a cleared cap has to
		// be cleared there: leaving the old pair would keep charging a cap the
		// operator removed.
		t.SetRateLimiters(nil, nil)
		return
	}
	t.SetRateLimiters(cap.download.RateLimiter(), cap.upload.RateLimiter())
}
