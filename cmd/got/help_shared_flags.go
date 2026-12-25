// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "strings"

// daemonFlagsHelp is the shared flag block for the daemon policy that
// docs/archive/plan/daemon.md §8 gives every transfer/publication command plus
// registration-only init. One variable keeps the six topics consistent.
var daemonFlagsHelp = strings.Join([]string{
	`--daemon MODE        daemon policy: auto, off, local, or remote (default "auto")`,
	`--no-daemon          run direct, without starting or contacting a daemon`,
	`--daemon-endpoint HOST:PORT  administer a remote daemon instead of the local one`,
	`--daemon-state-dir DIR  daemon state root (isolates registry, cache, IPC, logs)`,
}, "\n")

var relayFlagsHelp = strings.Join([]string{
	`--relay HOST:PORT   got-relay public exit for this publisher (default $GOT_RELAY)`,
	`--relay-key-file PATH  owner-only 32-byte key for a private relay (default $GOT_RELAY_KEY_FILE; never logged)`,
	`--relay-cert-pin HEX  optional SHA-256 of relay leaf certificate DER to verify before key proof: 64 hex chars, sha256:<hex>, or comma-separated pins for rotation (default $GOT_RELAY_CERT_PIN; explicit --relay-cert-pin= clears a saved daemon pin)`,
	`--relay-auto        publisher-only opt-in to public keyless relays from the DHT relay directory when no public direct address is proven (default $GOT_RELAY_AUTO, off by default; incompatible with --relay, --advertise, --offline, --no-announce; on daemon start --relay-auto=false or --relay= clears a saved auto policy)`,
}, "\n")

var trackerFlagsHelp = strings.Join([]string{
	`--tracker URL        announce tier instead of the default list; repeatable, commas join siblings (default $GOT_TRACKERS)`,
	`--tracker-list FILE_OR_URL  read announce tiers from a file or HTTP(S) URL (default $GOT_TRACKER_LIST)`,
	`--no-tracker         disable every tracker announce and carrier URL; DHT behavior is unchanged`,
}, "\n")

// freshnessNotesHelp is the shared three-class freshness note for resolve, clone, and pull.
var freshnessNotesHelp = `Freshness has three classes: integrity failures (equivocation, unsigned items, bad signatures or key
commitments, equal-sequence conflicts) are always fatal — never cache or pin, even with --allow-stale.
A beacon sequence below verified is refused non-zero unless --allow-stale serves the verified cache
(CheckSequence unchanged; GOT_ALLOW_STALE=1 for git-remote-got). DHT unavailability uses that cache
with a 'stale but authentic' warning; follow: pin fallback is availability-only, never on integrity.`

// encryptionFlagHelp is the shared handshake obfuscation switch: publish, serve,
// seed, clone, pull and daemon start all join the same swarm, so they all offer the
// same three words rather than four dialects of the same policy.
var encryptionFlagHelp = `--encryption MODE    BitTorrent header obfuscation: prefer (default), require, or disable
                     (default $GOT_ENCRYPTION): prefer offers an obfuscated handshake first and still
                     serves a plaintext peer, require refuses any peer whose handshake is not
                     obfuscated, disable offers plaintext first and never requires obfuscation`

// limitFlagsHelp is the shared bandwidth block: `publish`, `seed`, `serve`, and
// `daemon limits` all bound the same peer with the same names, so the help text is one
// string rather than four copies that drift.
var limitFlagsHelp = strings.Join([]string{
	`--max-upload RATE    cap what this node sends, e.g. 500k (default unlimited, or GOT_MAX_UPLOAD)`,
	`--max-download RATE  cap what this node receives (default unlimited, or GOT_MAX_DOWNLOAD)`,
	`--max-peers N        cap established connections per torrent (default the library's, or GOT_MAX_PEERS)`,
	`--max-total-peers N  cap established connections for the whole client, split across the torrents it holds`,
	`                     (default unlimited, or GOT_MAX_TOTAL_PEERS)`,
	`--alt-speed-upload RATE  reduced upload cap while the alt-speed window is open (default $GOT_ALT_SPEED_UPLOAD)`,
	`--alt-speed-download RATE  reduced download cap while the alt-speed window is open (default $GOT_ALT_SPEED_DOWNLOAD)`,
	`--alt-speed-start HH:MM  local time the alt-speed window opens (default $GOT_ALT_SPEED_START)`,
	`--alt-speed-end HH:MM  local time it closes; at or before the start it wraps over midnight (default $GOT_ALT_SPEED_END)`,
}, "\n")
