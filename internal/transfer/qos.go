// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package transfer

import "github.com/pijalu/got/internal/torrentx"

// This file exposes the engine's bandwidth policy: the daemon owns the policy (it
// persists it, reports it, and changes it over the control API), and the peer owns
// the limiters. The engine is where the two meet, because the daemon holds an engine
// and never a peer (§4).

// SetLimits re-limits the engine's peer while it runs: the caps reach the
// connections the client already holds, so a daemon re-limited over its control API
// keeps seeding without losing its peers, its port, or its registrations.
func (e *Engine) SetLimits(limits torrentx.Limits) error { return e.peer.SetLimits(limits) }

// EffectiveLimits is what the engine is running under right now: the configured
// caps reduced by the alt-speed window when it is open.
func (e *Engine) EffectiveLimits() torrentx.Limits { return e.peer.EffectiveLimits() }

// SetAltSpeed installs or clears the reduced-cap window on the engine's peer.
func (e *Engine) SetAltSpeed(window torrentx.AltSpeedWindow) error {
	return e.peer.SetAltSpeed(window)
}

// AltSpeedWindow is the window the engine is configured with.
func (e *Engine) AltSpeedWindow() torrentx.AltSpeedWindow { return e.peer.AltSpeedWindow() }

// AltSpeedActive reports whether the reduced caps are in force at this instant.
func (e *Engine) AltSpeedActive() bool { return e.peer.AltSpeedActive() }

// AssignRepository binds one seeded torrent to a repository, so that repository's
// own cap applies to it.
func (e *Engine) AssignRepository(infoHash, repositoryID string) {
	e.peer.AssignRepository(infoHash, repositoryID)
}

// SetRepositoryCap gives one repository caps of its own, shared by every torrent it
// owns; zero clears them.
func (e *Engine) SetRepositoryCap(repositoryID string, upload, download int64) error {
	return e.peer.SetRepositoryCap(repositoryID, upload, download)
}

// RepositoryCap reports the cap configured for one repository, zero when it has
// none of its own.
func (e *Engine) RepositoryCap(repositoryID string) (upload, download int64) {
	return e.peer.RepositoryCap(repositoryID)
}
