// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/relaydir"
)

func (c *autoRelayController) start() {
	c.startOnce.Do(func() {
		c.wg.Add(1)
		go c.run()
	})
}

// close cancels all controller work, waits for the controller and all pump
// goroutines to exit, and closes the lazy lookup client. It is idempotent.
func (c *autoRelayController) close() {
	c.closeOnce.Do(func() {
		c.cancel()
		// If start never ran, mark started and close done so wait never blocks.
		c.startOnce.Do(func() { close(c.done) })
		<-c.done
		c.wg.Wait()
		c.dirMu.Lock()
		lc := c.dirClient
		c.dirClient = nil
		c.dirMu.Unlock()
		if lc != nil {
			_ = lc.Close()
		}
	})
}

func (c *autoRelayController) notify() {
	if c.ctx.Err() != nil {
		return
	}
	select {
	case c.notifyCh <- struct{}{}:
	default:
	}
}

func (c *autoRelayController) setBootstrap(bootstrap []string) {
	c.bootstrapMu.Lock()
	c.bootstrap = append([]string(nil), bootstrap...)
	c.bootstrapMu.Unlock()
}

func (c *autoRelayController) getBootstrap() []string {
	c.bootstrapMu.Lock()
	defer c.bootstrapMu.Unlock()
	return append([]string(nil), c.bootstrap...)
}

func (c *autoRelayController) defaultLookup(ctx context.Context) ([]string, error) {
	lc, err := c.getDirClient()
	if err != nil {
		return nil, err
	}
	return lc.Lookup(ctx)
}

// getDirClient lazily creates the passive lookup client on first lookup.
// Bootstrap and lookupTimeout are read once at creation.
func (c *autoRelayController) getDirClient() (*relaydir.LookupClient, error) {
	c.dirMu.Lock()
	defer c.dirMu.Unlock()
	if c.dirClient != nil {
		return c.dirClient, nil
	}
	if c.dirErr != nil {
		return nil, c.dirErr
	}
	lc, err := relaydir.NewLookupClient(relaydir.LookupConfig{
		Bootstrap:       c.getBootstrap(),
		GlobalBootstrap: true,
		Timeout:         c.lookupTimeout,
	})
	if err != nil {
		c.dirErr = err
		return nil, err
	}
	c.dirClient = lc
	return lc, nil
}

func (c *autoRelayController) startSession(pub *gotrelay.Publisher, endpoint string, routes map[[20]byte]struct{}) {
	pumpStop := make(chan struct{})
	pumpDone := make(chan struct{})
	c.pumpStop = pumpStop
	c.pumpDone = pumpDone
	c.wg.Add(1)
	go runAutoPump(pub, c.listener, pumpStop, pumpDone, &c.wg)
	c.pub = pub
	c.endpoint = endpoint
	c.routes = routes
	c.disconnectedSince = time.Time{}
	c.routeRetryAfter = time.Time{}
	c.routeBackoff = 0
	c.snap.Store(&autoRelaySnapshot{pub: pub, endpoint: endpoint})
}

// stopSession tears down the active session on the controller goroutine and
// joins its pump before clearing the published snapshot. Idempotent.
func (c *autoRelayController) stopSession() {
	pub := c.pub
	if pub == nil {
		c.snap.Store(nil)
		return
	}
	if c.pumpStop != nil {
		close(c.pumpStop)
		c.pumpStop = nil
	}
	_ = pub.Close()
	if c.pumpDone != nil {
		<-c.pumpDone
		c.pumpDone = nil
	}
	c.pub = nil
	c.endpoint = ""
	c.routes = nil
	c.disconnectedSince = time.Time{}
	c.routeRetryAfter = time.Time{}
	c.routeBackoff = 0
	c.snap.Store(nil)
}

func (c *autoRelayController) sleep(d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-c.ctx.Done():
	case <-timer.C:
	}
}

func (c *autoRelayController) sleepOrNotify(d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-c.ctx.Done():
	case <-c.notifyCh:
	case <-timer.C:
	}
}

func nextAutoBackoff(current, maxBackoff time.Duration) time.Duration {
	next := current * 2
	if next > maxBackoff || next <= 0 {
		return maxBackoff
	}
	return next
}

func orderAutoCandidates(cands []string, last string) []string {
	out := append([]string(nil), cands...)
	if last == "" || len(out) < 2 {
		return out
	}
	for i, candidate := range out {
		if candidate == last {
			copy(out[i:], out[i+1:])
			out[len(out)-1] = last
			break
		}
	}
	return out
}

func channelClosed(ch <-chan struct{}) bool {
	if ch == nil {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func hashesFromRouteSet(want map[[20]byte]struct{}) [][20]byte {
	out := make([][20]byte, 0, len(want))
	for hash := range want {
		out = append(out, hash)
	}
	slices.SortFunc(out, func(a, b [20]byte) int { return bytes.Compare(a[:], b[:]) })
	return out
}

func missingRoutes(want, current map[[20]byte]struct{}) [][20]byte {
	missing := make(map[[20]byte]struct{})
	for hash := range want {
		if _, ok := current[hash]; !ok {
			missing[hash] = struct{}{}
		}
	}
	return hashesFromRouteSet(missing)
}
