// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package swarm

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// AnnounceInterval is how often a node re-announces the torrents it holds.
// BEP-5 peer entries expire, so a live node refreshes well inside that window;
// docs/archive/plan.md §9.3 fixes the cadence at 30 minutes and every command shares it here
// so a doc and a constant cannot drift apart.
const AnnounceInterval = 30 * time.Minute

// retryPulse bounds how often Run re-attempts an announce that is desired but
// not yet live. The publish cadence must not be the retry cadence, or a node
// whose first announce failed stays invisible until the next tick; retrying at
// the cadence of a short test would hammer a dark network. One attempt a
// second is a pulse, not a hot loop: a dead network costs a wakeup, never a
// publication (§9.7).
const retryPulse = time.Second

// Announcer advertises one info-hash at the address serving it, returning a
// function that stops advertising it. `internal/dhtx.Node` satisfies it.
//
// A node may hold torrents on more than one port (chunks and snapshot documents
// live in different data directories), which is why the port travels with every
// call instead of being configured once.
type Announcer interface {
	// Announce returns a function that stops the announcement.
	Announce(infoHash string, port int) (func(), error)
}

// Announces keeps every torrent a node holds advertised for as long as it runs.
// It tracks two states per torrent: the desired set (what the node wants
// advertised) and the live set (what is advertised right now). A failed
// announce is reported as a warning and retried — first on the retry pulse,
// then on the shared cadence — so one bad second on the network costs
// reachability, never the publication itself.
//
// Deregistration stops the announce traversals and lets the published peer
// entries expire. BEP-5 has no "unannounce_peer", so this is the honest form of
// a graceful departure: stop refreshing, and stop answering.
type Announces struct {
	announcer Announcer
	interval  time.Duration
	warn      func(string)

	mu      sync.Mutex
	desired map[string]int
	held    map[string]int
	stops   map[string]func()
	portFor func(hash string, last int) int
	gone    bool
}

// NewAnnounces keeps torrents advertised through announcer. A nil warn discards
// reports; a nil interval means AnnounceInterval.
func NewAnnounces(announcer Announcer, interval time.Duration, warn func(string)) *Announces {
	if interval <= 0 {
		interval = AnnounceInterval
	}
	if warn == nil {
		warn = func(string) {}
	}
	return &Announces{
		announcer: announcer,
		interval:  interval,
		warn:      warn,
		desired:   make(map[string]int),
		held:      make(map[string]int),
		stops:     make(map[string]func()),
	}
}

// PortHook wires the hook that re-queries the advertised port at every
// announce attempt: a remapping router moves the public edge without any new
// Hold, and an announce that kept naming the old edge port would advertise a
// dead peer (item 8). The hook may block on the router — the mapper re-proves
// a stale mapping at its own verify cadence and replays the cached answer in
// between — so the announce loop runs it outside its lock. A nil hook pins the
// port each Hold and Add recorded.
func (a *Announces) PortHook(portFor func(hash string, last int) int) {
	a.mu.Lock()
	a.portFor = portFor
	a.mu.Unlock()
}

// Hold advertises every hash on port and stops wanting any torrent the node no
// longer holds. It is safe to call repeatedly: an unchanged announce is left
// alone, so the caller can drive it from a scan without churning the DHT. A
// hash whose announce is pending keeps its pending retry — holding a set never
// restarts work the retry loop already owns.
//
// It describes one node's complete set, which is why a node with more than one
// data directory (and therefore more than one port) uses Add per directory
// instead: replacing a set would drop the announcements of the other directory.
func (a *Announces) Hold(hashes []string, port int) {
	if a.announcer == nil || port <= 0 {
		return
	}
	want := hashPorts(hashes, port)
	a.mu.Lock()
	if a.gone {
		a.mu.Unlock()
		return
	}
	drop := desiredNotWanted(a.desired, want)
	start := wantedNotDesired(a.desired, want)
	for hash, wanted := range want {
		a.desired[hash] = wanted
	}
	a.mu.Unlock()
	a.dropAll(drop)
	for _, hash := range start {
		a.announceOne(hash, port)
	}
}

// Add advertises the hashes that are not wanted yet, on the given port, and
// leaves every other announce alone. A node that serves several data directories
// uses this once per directory.
func (a *Announces) Add(hashes []string, port int) {
	if a.announcer == nil || port <= 0 {
		return
	}
	want := hashPorts(hashes, port)
	a.mu.Lock()
	if a.gone {
		a.mu.Unlock()
		return
	}
	start := wantedNotDesired(a.desired, want)
	for hash, wanted := range want {
		a.desired[hash] = wanted
	}
	a.mu.Unlock()
	for _, hash := range start {
		a.announceOne(hash, port)
	}
}

// hashPorts maps a hash list onto one port, skipping empty entries.
func hashPorts(hashes []string, port int) map[string]int {
	out := make(map[string]int, len(hashes))
	for _, hash := range hashes {
		if hash != "" {
			out[hash] = port
		}
	}
	return out
}

// announceOne attempts to advertise one info-hash at port. Failure keeps the
// desired entry and any announce that is still live: the retry pulse will try
// again, and callers must not have to.
func (a *Announces) announceOne(hash string, port int) {
	stop, err := a.announcer.Announce(hash, port)
	if err != nil {
		a.warn(fmt.Sprintf("announce %s: %v", hash, err))
		return
	}
	a.mu.Lock()
	if a.gone || !a.stillWanted(hash, port) {
		a.mu.Unlock()
		stop()
		return
	}
	if old, ok := a.stops[hash]; ok {
		delete(a.stops, hash)
		go old()
	}
	a.stops[hash] = stop
	a.held[hash] = port
	a.mu.Unlock()
}

// stillWanted reports whether hash is still wanted at port. It must be called
// with a.mu held, and closes the race where a concurrent Hold dropped the hash
// while the announce was in flight: the fresh announce is stopped before it is
// registered, so a dropped torrent cannot come back as a zombie.
func (a *Announces) stillWanted(hash string, port int) bool {
	wanted, ok := a.desired[hash]
	return ok && wanted == port
}

// dropAll stops the announces for the given hashes and forgets wanting them.
func (a *Announces) dropAll(hashes []string) {
	for _, hash := range hashes {
		a.mu.Lock()
		stop, ok := a.stops[hash]
		delete(a.stops, hash)
		delete(a.held, hash)
		delete(a.desired, hash)
		a.mu.Unlock()
		if ok {
			stop()
		}
	}
}

// Run re-announces everything on the cadence until ctx ends, then deregisters.
// Announces that never went live are retried on the retry pulse instead of the
// cadence, so a node recovers discovery seconds after the network comes back
// rather than at the next publish tick. A failed refresh is logged and retried:
// discovery is an addition, never a prerequisite (§9.3).
func (a *Announces) Run(ctx context.Context) {
	cadence := time.NewTicker(a.interval)
	defer cadence.Stop()
	pulse := time.NewTicker(a.retryInterval())
	defer pulse.Stop()
	for {
		select {
		case <-ctx.Done():
			a.Stop()
			return
		case <-cadence.C:
			a.refresh()
		case <-pulse.C:
			a.retryPending()
		}
	}
}

// retryInterval is how often Run re-attempts announces that never went live:
// the cadence when it is already short, otherwise the retry pulse.
func (a *Announces) retryInterval() time.Duration {
	if a.interval < retryPulse {
		return a.interval
	}
	return retryPulse
}

// refresh re-announces the live announces on the cadence so their BEP-5 entries
// do not rot, re-asking the port hook first so a remapped edge moves with the
// router. A desired announce that is not live is skipped here: the retry pulse
// owns it, and one loop owning a failing announce keeps the attempt rate
// bounded.
func (a *Announces) refresh() {
	for hash, last := range a.snapshotLive() {
		port := a.portAt(hash, last)
		if !a.rewant(hash, port) {
			continue
		}
		a.refreshOne(hash, port)
	}
}

// snapshotLive lists the desired announces that are live, at their desired
// ports.
func (a *Announces) snapshotLive() map[string]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	live := make(map[string]int, len(a.desired))
	for hash, port := range a.desired {
		if held, ok := a.held[hash]; ok && held == port {
			live[hash] = port
		}
	}
	return live
}

// refreshOne replaces one live announce with a fresh one. The old announce is
// stopped before the new attempt so the two never overlap, but the desired
// entry outlives the attempt: a failed refresh hands the torrent to the retry
// pulse instead of dropping it from discovery (item 8).
func (a *Announces) refreshOne(hash string, port int) {
	a.mu.Lock()
	stop, ok := a.stops[hash]
	if ok {
		delete(a.stops, hash)
		delete(a.held, hash)
	}
	a.mu.Unlock()
	if ok {
		stop()
	}
	a.announceOne(hash, port)
}

// retryPending re-attempts the announces that are desired but not live yet,
// again through the port hook: the cadence keeps live entries fresh, this
// keeps dead ones from staying dead on a stale port.
func (a *Announces) retryPending() {
	for hash, last := range a.snapshotPending() {
		port := a.portAt(hash, last)
		if !a.rewant(hash, port) {
			continue
		}
		a.announceOne(hash, port)
	}
}

// snapshotPending lists the desired announces that are not live, at their
// desired ports.
func (a *Announces) snapshotPending() map[string]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	pending := make(map[string]int, len(a.desired))
	for hash, port := range a.desired {
		if held, ok := a.held[hash]; !ok || held != port {
			pending[hash] = port
		}
	}
	return pending
}

// portAt resolves the port an announce attempt should use now: the hook's
// answer when one is wired (a NAT remap moves the edge without a new Hold),
// otherwise the port the caller recorded. The hook runs outside the announce
// lock — it may wait on the router, and an RPC reading Len must never queue
// behind UPnP.
func (a *Announces) portAt(hash string, last int) int {
	a.mu.Lock()
	hook := a.portFor
	a.mu.Unlock()
	if hook == nil {
		return last
	}
	if port := hook(hash, last); port > 0 {
		return port
	}
	return last
}

// rewant records the hook's port as what the node wants, keeping the entry
// only if it is still wanted: a Hold that dropped the hash mid-cycle must not
// have it re-added by the announce loop.
func (a *Announces) rewant(hash string, port int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.desired[hash]; !ok {
		return false
	}
	a.desired[hash] = port
	return true
}

// Stop deregisters every announce and refuses further ones.
func (a *Announces) Stop() {
	a.mu.Lock()
	a.gone = true
	stops := make([]func(), 0, len(a.stops))
	for hash, stop := range a.stops {
		stops = append(stops, stop)
		delete(a.stops, hash)
		delete(a.held, hash)
		delete(a.desired, hash)
	}
	a.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
}

// Len reports how many torrents the node wants advertised — the desired set,
// not merely the announces that succeeded, so a gauge built from it never
// reports a publication as gone because the network had a bad second.
func (a *Announces) Len() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.desired)
}

// Live reports how many of the desired announces currently hold a live
// announcement. The gap Len()-Live() is the retry backlog: entries the node
// still wants but whose first (or refreshed) announce has not succeeded yet.
func (a *Announces) Live() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.held)
}

// desiredNotWanted lists the desired hashes that the caller no longer holds.
func desiredNotWanted(desired map[string]int, want map[string]int) []string {
	var drop []string
	for hash := range desired {
		if _, ok := want[hash]; !ok {
			drop = append(drop, hash)
		}
	}
	return drop
}

// wantedNotDesired lists the hashes that still need an announce attempt,
// including the ones whose port changed.
func wantedNotDesired(desired map[string]int, want map[string]int) []string {
	var start []string
	for hash, port := range want {
		if current, ok := desired[hash]; !ok || current != port {
			start = append(start, hash)
		}
	}
	return start
}
