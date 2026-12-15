// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"os"
	"strings"

	"github.com/pijalu/got/internal/torrentx"
)

// limitFlags is the resource surface of the serving commands. Publishing from a laptop and
// seeding from a small server are the same command, and only the second one usually cares —
// so the defaults stay "unlimited" and the flags exist to say otherwise once.
type limitFlags struct {
	upload   string
	download string
	peers    string
	total    string
	// The alt-speed window: the reduced caps and the two local times they apply
	// between. They are set together, because a reduced cap with no schedule
	// would never apply and a schedule with no reduced cap would change nothing.
	altUpload   string
	altDownload string
	altStart    string
	altEnd      string
}

// register adds the flags to a command's set.
func (f *limitFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.upload, "max-upload", "",
		"cap what this node sends, e.g. 500k or 2M (default unlimited, or GOT_MAX_UPLOAD)")
	fs.StringVar(&f.download, "max-download", "",
		"cap what this node receives, e.g. 500k or 2M (default unlimited, or GOT_MAX_DOWNLOAD)")
	fs.StringVar(&f.peers, "max-peers", "",
		"cap established connections per torrent (default: the library's, or GOT_MAX_PEERS)")
	fs.StringVar(&f.total, "max-total-peers", "",
		"cap established connections for the whole client, shared by every torrent (default unlimited, or GOT_MAX_TOTAL_PEERS)")
	fs.StringVar(&f.altUpload, "alt-speed-upload", "",
		"reduced upload cap in force inside the alt-speed window (default GOT_ALT_SPEED_UPLOAD)")
	fs.StringVar(&f.altDownload, "alt-speed-download", "",
		"reduced download cap in force inside the alt-speed window (default GOT_ALT_SPEED_DOWNLOAD)")
	fs.StringVar(&f.altStart, "alt-speed-start", "",
		"local time the alt-speed window opens, HH:MM (default GOT_ALT_SPEED_START)")
	fs.StringVar(&f.altEnd, "alt-speed-end", "",
		"local time the alt-speed window closes, HH:MM; at or before the start it wraps over midnight (default GOT_ALT_SPEED_END)")
}

// resolve turns the flags, the environment and the defaults into one Limits value. A flag
// beats the environment so a one-off `--max-upload 200k` works in a shell that exports a
// different cap for the service.
func (f *limitFlags) resolve() (torrentx.Limits, error) {
	limits, err := torrentx.LimitsFromEnv()
	if err != nil {
		return torrentx.Limits{}, err
	}
	if f.upload != "" {
		if limits.UploadBytesPerSecond, err = torrentx.ParseRate(f.upload); err != nil {
			return torrentx.Limits{}, err
		}
	}
	if f.download != "" {
		if limits.DownloadBytesPerSecond, err = torrentx.ParseRate(f.download); err != nil {
			return torrentx.Limits{}, err
		}
	}
	if f.peers != "" {
		if limits.PeersPerTorrent, err = torrentx.ParseCount(f.peers); err != nil {
			return torrentx.Limits{}, err
		}
	}
	if f.total != "" {
		if limits.TotalPeers, err = torrentx.ParseCount(f.total); err != nil {
			return torrentx.Limits{}, err
		}
	}
	if err := f.resolveAltSpeed(&limits); err != nil {
		return torrentx.Limits{}, err
	}
	if err := limits.Validate(); err != nil {
		return torrentx.Limits{}, err
	}
	return limits, nil
}

// resolveAltSpeed folds the alt-speed flags onto a resolved budget. A window is a
// coherent choice like the tracker set: naming a reduced cap without both times, or a
// schedule with no reduced cap, is refused here rather than silently never applying.
func (f *limitFlags) resolveAltSpeed(limits *torrentx.Limits) error {
	window := &limits.AltSpeed
	if f.altStart != "" {
		window.Start = strings.TrimSpace(f.altStart)
	}
	if f.altEnd != "" {
		window.End = strings.TrimSpace(f.altEnd)
	}
	var err error
	if f.altUpload != "" {
		if window.UploadBytesPerSecond, err = torrentx.ParseRate(f.altUpload); err != nil {
			return err
		}
	}
	if f.altDownload != "" {
		if window.DownloadBytesPerSecond, err = torrentx.ParseRate(f.altDownload); err != nil {
			return err
		}
	}
	return window.Validate()
}

// applyOnto folds the flags this command actually named onto an already resolved
// budget, leaving every other cap as it was. `got daemon limits` reads the policy in
// force and changes only what the operator named, so this is how one cap moves
// without the rest of the policy moving with it.
func (f *limitFlags) applyOnto(limits *torrentx.Limits) error {
	var err error
	if f.upload != "" {
		if limits.UploadBytesPerSecond, err = torrentx.ParseRate(f.upload); err != nil {
			return err
		}
	}
	if f.download != "" {
		if limits.DownloadBytesPerSecond, err = torrentx.ParseRate(f.download); err != nil {
			return err
		}
	}
	if f.peers != "" {
		if limits.PeersPerTorrent, err = torrentx.ParseCount(f.peers); err != nil {
			return err
		}
	}
	if f.total != "" {
		if limits.TotalPeers, err = torrentx.ParseCount(f.total); err != nil {
			return err
		}
	}
	return f.resolveAltSpeed(limits)
}

// EnvChunkBytes is the environment variable a service sets instead of passing --chunk-bytes
// on every publication.
const EnvChunkBytes = "GOT_CHUNK_BYTES"

// resolveChunkBytes turns the flag, the environment and the default into a chunk target. A
// flag beats the environment, which beats chunk.DefaultTargetBytes (zero means "use it").
func resolveChunkBytes(flagValue string) (int64, error) {
	if flagValue != "" {
		return torrentx.ParseRate(flagValue)
	}
	value := os.Getenv(EnvChunkBytes)
	if value == "" {
		return 0, nil
	}
	return torrentx.ParseRate(value)
}
