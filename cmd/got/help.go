// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// helpEntry is one command's help topic: `got help COMMAND` and `got COMMAND
// --help` print the same thing. The synopsis is spelled out rather than derived
// from the FlagSet because the flag package can only print names and defaults,
// and a user reading `got help clone` needs to see which combinations are legal
// (exactly one locator, the optional directory, the positional repository ID).
type helpEntry struct {
	summary string   // one line, the title of the topic
	usage   []string // synopsis lines, without the leading "got "
	notes   []string // paragraphs printed under the synopsis
	flags   []string // flag reference lines, one per flag
}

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

// helpTopics is the single place a command is documented. Every command run
// dispatches must have an entry: TestEveryCommandHasAHelpTopic fails otherwise,
// which is what keeps the binary's help from rotting.
var helpTopics = map[string]helpEntry{
	"init": {
		summary: "create a repository here if needed, and the signing key it publishes with",
		usage: []string{
			`got init [--repo PATH] [--branch NAME] [--bare] [--user "Name <email>"]`,
		},
		notes: []string{
			"Creates the repository at PATH when there is none (built-in engine, no git needed), sets",
			"its default branch on creation, records the --user identity in the repository config",
			"when given (so later `got commit` is attributable), and mints independent Ed25519 BEP-44",
			"and ML-DSA-87 snapshot-authentication keys. Repositories use got1 from the start.",
			"",
			"It is idempotent and additive: on an existing repository it records --user identity only",
			"when given, reuses the key already there and leaves history, refs and worktree alone —",
			"which is how a `git init`-ed project becomes publishable.",
			"",
			"By default init also contacts the local daemon (auto-starting it when needed) and registers",
			"the git dir in its registry; nothing is signed or published by init itself. The daemon",
			"listens for swarm peers on :0 (all interfaces, OS-assigned port) unless configured. A",
			"registration failure warns on stderr without failing init. --no-daemon (or --daemon off,",
			"GOT_NO_DAEMON=1) skips daemon contact and registration.",
			"",
			"Prints the beacon and private-key path. A beacon is the stable, unique, public got1 key identifying this repository; it is safe to share. The private key never leaves the machine.",
		},
		flags: []string{
			`--repo PATH          repository to initialise (default ".")`,
			`--branch NAME        default branch when a repository is created here (default "main")`,
			`--bare               create a bare repository (no worktree)`,
			`--user "Name <email>"  identity to record in the repository`,
			daemonFlagsHelp,
		},
	},
	"publish": {
		summary: "publish a snapshot of the repository and seed it",
		usage: []string{
			"got publish [--repo PATH] [--pointer PATH] [--listen ADDR] [--torrent PATH]",
			"            [--torrent-version v1|hybrid] [--relay HOST:PORT [--relay-key-file PATH] [--relay-cert-pin HEX]]",
			"            [--bootstrap NODES] [--peer ADDRS] [--tracker URL] [--no-announce] [--offline]",
			"            [--encryption MODE] [--allow-lfs-pointers]",
		},
		notes: []string{
			"Packs the reachable history, signs a manifest with the repository key, splits it into",
			"content-addressed chunks, seeds them over BitTorrent, and writes a pointer (or prints a",
			"magnet link) that a cloner can verify. Every publication bumps the sequence; a cloner",
			"refuses a sequence that goes backwards. The first `beacon got1…` line is the stable, unique",
			"public key identifying this repository. Send that beacon to let someone clone and follow",
			"the newest signed publication through its DHT announcement. The beacon is not the private",
			"signing key, a peer address, or the announcement itself. The `packed` line remains an",
			"immutable one-publication locator, including for offline use.",
			"",
			"The default --torrent-version=v1 preserves legacy metainfo and clients. Explicit",
			"--torrent-version=hybrid adds the full v2 SHA-256 identity/proof layers while retaining v1",
			"piece hashes, keeps magnet, adds the dual-identity magnet-v2 line, and publishes both beacon records.",
			"v2-only publication is refused. Serve and seed re-serve either recorded form unchanged.",
			"",
			"If an existing Git repository has no publisher key, publish and serve create it automatically",
			"through the same got init path, print a warning, and continue without prompting.",
			"",
			"Committed Git LFS pointer blobs are refused by default because their payloads live outside",
			"Git and got never transfers them. The check reads small blob content (not .gitattributes",
			"names) on both Git engines before staging or advancing state/pointer files, and names the",
			"offending paths. --allow-lfs-pointers explicitly publishes pointer stubs instead, printing",
			"a warning on stderr (never stdout); clones then receive pointer files, not LFS payloads.",
			"Automatic publications (daemon source watcher, daemon publish job, keyed push) always refuse",
			"LFS pointers; run got publish --allow-lfs-pointers in the source for updates that still",
			"contain pointer blobs.",
			"",
			"After a successful local daemon handoff, publish reports that the daemon is seeding and returns.",
			"The daemon automatically publishes changed commits, branches, and tags. With --no-daemon, a remote",
			"endpoint, or a failed handoff, publish stays in the foreground and watches until interrupted. `got serve`",
			"resumes recorded publications, or creates sequence 1 after first-time initialization, and serves in the foreground before watching.",
			"",
			"Trackers are on by default: got refreshes ngosang/trackerslist trackers_best once a day,",
			"trying GitHub and its mirrors before cached and embedded copies. --tracker or",
			"--tracker-list replaces that set; --no-tracker strips it from every publication carrier.",
		},
		flags: []string{
			`--repo PATH          path inside the repository to publish (default ".")`,
			`--pointer PATH       pointer file location (default <git-dir>/got/pointer.json)`,
			`--listen ADDR        torrent listen address (default ":0", every interface)`,
			`--torrent PATH       also write the publication as a .torrent file at this path`,
			`--torrent-version FORMAT  v1 (default) or hybrid (v1 plus full v2; v2-only is refused)`,
			`--allow-lfs-pointers  publish Git LFS pointer stubs explicitly (default refuses them); warns on stderr`,
			relayFlagsHelp,
			daemonFlagsHelp,
			`--bootstrap NODES    comma-separated DHT nodes to start from (default: the public routers)`,
			`--peer ADDRS         comma-separated peer addresses to dial directly (no discovery needed)`,
			trackerFlagsHelp,
			`--no-announce        seed without DHT or tracker announces; publication carriers stay intact`,
			`--offline            forbid network discovery; use only hints and the cache`,
			`--chunk-bytes SIZE   chunk size to aim for, e.g. 256k (default 512k, or GOT_CHUNK_BYTES)`,
			encryptionFlagHelp,
			limitFlagsHelp,
		},
	},
	"serve": {
		summary: "re-seed every recorded publication and keep the source current",
		usage: []string{
			"got serve [--repo PATH] [--pointer PATH] [--listen ADDR] [--torrent PATH]",
			"          [--relay HOST:PORT [--relay-key-file PATH] [--relay-cert-pin HEX]]",
			"          [--bootstrap NODES] [--peer ADDRS] [--tracker URL] [--no-announce] [--offline]",
			"          [--allow-lfs-pointers]",
		},
		notes: []string{
			"With no publisher key, serve initializes it automatically and creates sequence 1 without prompting.",
			"Otherwise it reads the pointer `got publish` left behind, verifies it still matches the local",
			"chunks, and seeds it again. Publications archived under <git-dir>/got/publications",
			"come back too, as long as their chunks are still staged; one whose files are gone",
			"is skipped with a warning. Resuming an unchanged source does not move the sequence; later",
			"source changes are published automatically by the registered daemon or this foreground",
			"process when daemon mode is off.",
		},
		flags: []string{
			`--repo PATH          path inside the repository to serve (default ".")`,
			`--allow-lfs-pointers  publish LFS pointer stubs on foreground auto-publish (warns on stderr; resumed sequences unchanged)`,
			daemonFlagsHelp,
			`--pointer PATH       pointer file to re-seed (default <git-dir>/got/pointer.json)`,
			`--listen ADDR        torrent listen address (default ":0", every interface)`,
			`--torrent PATH       also write the publication as a .torrent file at this path`,
			relayFlagsHelp,
			`--bootstrap NODES    comma-separated DHT nodes to start from (default: the public routers)`,
			`--peer ADDRS         comma-separated peer addresses to dial directly`,
			trackerFlagsHelp,
			`--no-announce        seed without DHT or tracker announces; publication carriers stay intact`,
			`--offline            forbid network discovery; use only hints and the cache`,
			encryptionFlagHelp,
			limitFlagsHelp,
		},
	},
	"seed": {
		summary: "serve and announce everything the cache holds (be a peer)",
		usage: []string{
			"got seed [--cache DIR] [--listen ADDR] [--relay HOST:PORT [--relay-key-file PATH] [--relay-cert-pin HEX]]",
			"         [--bootstrap NODES] [--tracker URL] [--no-announce] [--offline]",
		},
		notes: []string{
			"Serves the chunks and snapshot documents already downloaded into the got cache, so a",
			"clone you made keeps working for the next cloner. No repository is needed.",
		},
		flags: []string{
			`--cache DIR          cache root to serve (default GOT_CACHE or the XDG cache)`,
			daemonFlagsHelp,
			`--listen ADDR        torrent listen address (default ":0", every interface)`,
			relayFlagsHelp,
			`--bootstrap NODES    comma-separated DHT nodes to start from (default: the public routers)`,
			`--peer ADDRS         comma-separated peer addresses to dial directly`,
			trackerFlagsHelp,
			`--no-announce        seed without DHT or tracker announces; publication carriers stay intact`,
			`--offline            forbid network discovery; use only hints and the cache`,
			encryptionFlagHelp,
			limitFlagsHelp,
		},
	},
	"resolve": {
		summary: "verify a pointer, magnet link, packed link, torrent file or repository name and print the snapshot",
		usage: []string{
			"got resolve --pointer PATH [--id BEACON] [--peer ADDRS]",
			"got resolve --magnet URI [--id BEACON]",
			"got resolve --packed gotp1:…",
			"got resolve --torrent FILE.torrent",
			"got resolve --id got1… [--timeout 2m]",
		},
		notes: []string{
			"Resolves the way `got clone` would and stops at the verified snapshot: beacon, sequence, digest,",
			"head, every ref and artifact, then prints what it took from the cache (read-only reachability).",
			"",
			"Give exactly one locator. --id resolves through the DHT, the others need no network.",
			"",
			freshnessNotesHelp,
		},
		flags: []string{
			`--pointer PATH       pointer file to resolve`,
			`--magnet URI         magnet link to resolve`,
			`--packed gotp1:…     packed link to resolve (about 160 characters)`,
			`--torrent PATH       .torrent file to resolve`,
			`--id got1…           expected repository beacon, or the only locator (DHT)`,
			`--timeout DURATION   bound on a magnet resolution (default 2m)`,
			`--bootstrap NODES    comma-separated DHT nodes to start from`,
			`--peer ADDRS         comma-separated peer addresses to dial directly`,
			`--offline            forbid network discovery; use only hints and the cache`,
			`--allow-stale        use verified cache on beacon sequence rollback (never bypasses integrity)`,
			trackerFlagsHelp,
		},
	},
	"clone": {
		summary: "clone a published repository with Git or the built-in engine",
		usage: []string{
			"got clone --pointer PATH [--] [DIRECTORY]",
			"got clone --magnet URI [--] [DIRECTORY]",
			"got clone gotp1:… [DIRECTORY]",
			"got clone --torrent FILE.torrent [--] [DIRECTORY]",
			"got clone --id got1… [DIRECTORY]",
			"got clone got1… [DIRECTORY]",
			"got clone POINTER.json [DIRECTORY]",
		},
		notes: []string{
			"With canonical Git available, runs `git clone` using `git-remote-got` beside `got` or on `PATH`.",
			"If that helper is missing or cannot start, clone warns and falls back to the built-in checkout without creating a partial destination.",
			"Without Git, the built-in engine verifies the transfer and creates the checkout itself, so it",
			"needs neither Git nor the helper. GOT_NO_GIT=1 forces this path even when Git is installed.",
			"Both paths produce an ordinary Git repository from a verified bare mirror in the cache.",
			"Re-running clone on an existing clone fetches the next snapshot instead of failing.",
			"",
			"Give exactly one locator and an optional target directory. Without a target, got first resolves",
			"and verifies the snapshot, then uses its signed source directory name. An explicit target skips",
			"this destination-resolution step.",
			"A locator can be the first argument, so a pasted magnet or `gotp1:…` link, a pointer path or",
			"a repository beacon works as-is. A path that",
			"exists on disk is always read as a file, even one whose name starts with `got1`. --id",
			"resolves through the DHT; the others need no network.",
			"",
			"A locator that pins one publication is recorded in `origin` with a `follow:` marker: the",
			"clone is exactly the publication that was shared, and later `got pull` or `git pull` follows",
			"the repository's newest one.",
			"",
			freshnessNotesHelp,
		},
		flags: []string{
			`--pointer PATH       pointer file to clone from`,
			`--magnet URI         magnet link to clone from`,
			`--packed gotp1:…     packed link to clone from (about 160 characters)`,
			`--torrent PATH       .torrent file to clone from (recorded as its magnet link)`,
			`--id got1…           repository beacon to resolve through the DHT`,
			`--bootstrap NODES    comma-separated DHT nodes to start from`,
			`--peer ADDRS         comma-separated peer addresses to dial directly`,
			`--offline            forbid network discovery; use only hints and the cache`,
			`--allow-stale        use verified cache on beacon sequence rollback (never bypasses integrity)`,
			`--webseed URL        HTTP(S) origin to fetch verified pieces from as well; repeatable (default $GOT_WEBSEED)`,
			trackerFlagsHelp,
			daemonFlagsHelp,
			encryptionFlagHelp,
		},
	},
	"cache": {
		summary: "inspect the cache, and drop what no retained snapshot references",
		usage: []string{
			"got cache info [--cache DIR]",
			"got cache prune [--keep N] [--dry-run] [--cache DIR]",
		},
		notes: []string{
			"A cache grows with every verified snapshot by default: snapshots stay so the clone keeps",
			"working offline and so the rollback guard keeps its evidence. A subscriber to an active",
			"repository accumulates every publication until it runs `got cache prune`.",
			"",
			"`info` prints the root, how many repositories and chunk packs it holds, and per repository the",
			"highest verified sequence, the snapshots on disk and the bytes they occupy. `prune` keeps the",
			"newest N snapshots per repository, plus every snapshot at or above the sequence the state record",
			"names (pruning never resolves a disagreement between the disk and the guard), and deletes the",
			"chunk packs that no retained snapshot references, plus their torrent documents.",
			"",
			"Three things are never removed, because losing them would cost the user something real: the",
			"state record that enforces sequence monotonicity, the mirror of the newest verified snapshot",
			"(offline work), and the torrent database. `--dry-run` reports what would go and changes nothing.",
			"",
			"By default `prune` coordinates with a running local daemon: it quiesces cache-root seeds,",
			"prunes, and resumes surviving seeds. With no local daemon it prunes directly; once a daemon",
			"answers, RPC failures are fatal (no direct fallback). `--no-daemon` prunes directly.",
			"Remote endpoints are refused: `cache prune is a local operation` — run prune where the cache is.",
		},
		flags: []string{
			`--cache DIR          cache root to work on (default: GOT_CACHE, else the user cache)`,
			`--keep N             snapshots to keep per repository, newest first (default 2)`,
			`--dry-run            report what would be removed and change nothing`,
			daemonFlagsHelp,
		},
	},

	"daemon": {
		summary: "control the local seeding daemon",
		usage: []string{
			"got daemon start [--foreground] [--tracker URL] [--local-discovery] [--super-seed]",
			"got daemon start [--webseed-listen HOST:PORT]",
			"got daemon start [--metrics-listen HOST:PORT|PORT]",
			"got daemon start [--blocklist FILE]",
			"got daemon start [--relay HOST:PORT [--relay-key-file PATH] [--relay-cert-pin HEX]]",
			"got daemon start --remote-listen ADDR --remote-tls-cert FILE --remote-tls-key FILE",
			"                 --remote-basic-file FILE [--remote-source-roots DIRS] [--remote-public]",
			"got daemon start [--max-upload RATE] [--max-download RATE] [--alt-speed-start HH:MM ...]",
			"got daemon remote cert --cert FILE --key FILE --host NAME|IP [--host NAME|IP] [--days N]",
			"got daemon remote user --file FILE --user NAME [--admin]",
			"got daemon remote user [add] --file FILE (--user NAME | NAME) [--admin]",
			"got daemon remote user rotate --file FILE (--user NAME | NAME)",
			"got daemon remote user revoke --file FILE (--user NAME | NAME)",
			"got daemon remote user enable --file FILE (--user NAME | NAME)",
			"got daemon stop",
			"got daemon status [--json]",
			"got daemon statistics [--json]",
			"got daemon limits [--json] [--max-upload RATE] [--alt-speed-start HH:MM ...]",
			"got daemon limits --repository BEACON [--max-upload RATE] [--max-download RATE]",
			"got daemon repo add PATH | list | show BEACON | remove BEACON",
			"got daemon repo rescan [BEACON]",
			"got daemon jobs list | show JOB_ID | cancel JOB_ID | watch JOB_ID",
			"got daemon jobs submit pull LOCATOR | publish REPOSITORY",
		},
		notes: []string{
			"The daemon seeds every repository got knows, survives the CLI that started it, and",
			"has no idle shutdown. It is one daemon per user, started for local operations only;",
			"a remote host is administered by running got there.",
			"",
			"GOT_DAEMON_STATE_DIR isolates the state root (tests, profiles). GOT_DAEMON_ENDPOINT",
			"selects a remote daemon for client commands; authenticate it with",
			"--remote-ca-file/$GOT_REMOTE_CA, --remote-basic-user/$GOT_REMOTE_USER and a password",
			"from $GOT_DAEMON_PASSWORD or an echo-free terminal prompt. Remote access is",
			"default-deny: an ordinary (non-admin) credential may read status, statistics,",
			"limits, and repo list, and list/show/cancel/watch only jobs it owns (other",
			"owners' and unknown job IDs alike report no such job). jobs submit, limits",
			"changes, repo add/remove/rescan, and cache prune against a remote daemon require",
			"an administrator credential (--admin). start/stop always administer the local",
			"host and refuse a remote endpoint. A wildcard remote bind needs the explicit",
			"--remote-public confirmation.",
			"",
			"`got daemon remote cert` and `got daemon remote user` manage the artifacts that",
			"listener needs from the CLI alone; neither command contacts a daemon. cert writes",
			"an ML-DSA-87 certificate and its owner-only private key for the names and addresses",
			"clients dial (`--host`, repeatable); the certificate is its own trust anchor, so",
			"the client pins that same PEM as --remote-ca-file/$GOT_REMOTE_CA. cert refuses to",
			"overwrite an existing certificate or key, and provisioning alone exposes nothing",
			"until `got daemon start` names the listener and every artifact.",
			"",
			"user writes to the Basic credential database (`--file`, served as the daemon's",
			"`--remote-basic-file`). Passwords for add and rotate are read without echo from a",
			"terminal, or as one stdin line from a protected file, and stored only as salted",
			"scrypt authenticators (never a flag). Subcommands:",
			"  add (default when no subcommand is given) adds a new user and refuses an existing",
			"    name; --admin grants administrator rights (add only).",
			"  rotate replaces the password, re-enables the account (enabled=true), and keeps",
			"    its admin role; it refuses a missing user (use add).",
			"  revoke sets enabled=false without deleting the record or changing its hash,",
			"    and never prompts for a password.",
			"  enable sets enabled=true with the existing password; no password prompt.",
			"Credential files are written atomically (0600 temp file + fsync + rename), so a",
			"pre-existing 0644 file is tightened to 0600 and readers never see partial JSON.",
			"A running daemon using that file as --remote-basic-file reloads changes on the",
			"next login without a restart. After startup, a deleted, corrupt, or invalid-KDF",
			"file fails closed: remote logins are refused until a valid file is restored,",
			"while the daemon and local IPC keep running (an invalid file at startup fails",
			"startup). Records must use valid scrypt parameters (power-of-two N in [16384,",
			"1048576], R in [8, 32], P in [1, 16], bounded salt and hash lengths); KDF errors",
			"never panic. Choosing KDF parameters requires local write access to the file.",
			"Unknown and disabled users run one dummy scrypt derivation with the same generic",
			"refusal so timing and throttles do not reveal whether a username exists. Throttles",
			"bound repeated failures to 5 per minute per (user, IP) and 50 per minute per IP",
			"across all usernames (decaying each window so shared NATs recover), with at most 8",
			"concurrent scrypt derivations; over-budget attempts are refused before any KDF runs.",
			"",
			"`got daemon jobs submit pull LOCATOR` asks the daemon to resolve, fetch, verify, and retain",
			"one publication for seeding on its own host; `submit publish REPOSITORY` re-stages a",
			"repository already registered there. Over a remote endpoint both require an",
			"administrator credential (--admin): pull spends the host's disk/network and persists a",
			"cache registration, and publish spends signing keys. Those are the commands an",
			"administrator on another machine runs to make a seedbox daemon seed with no checkout",
			"of its own. The reply names the job that `got daemon jobs watch JOB_ID` follows, and",
			"the job keeps running after the submitting command exits; only its owner (or an",
			"administrator) can show, watch, or cancel it remotely. An idempotency key is bound to",
			"the exact request payload and user: reusing one with a different payload is refused",
			"with InvalidArgument, and errors are not replay-cached. A pointer locator is a path on the",
			"daemon host, so give a magnet, a gotp1 link, a repository id, or a pointer path that host can read.",
			"",
			"--relay and, for a private relay, --relay-key-file select an optional stateless public publisher",
			"exit. A relay runs public by default: it accepts any publisher and needs no key, and owns",
			"each infohash route exclusively for one publisher session unless the relay operator starts",
			"it with -allow-shared-routes. The relay stores no repository data; consumers need no relay",
			"flag or key. A full remote daemon used as a seedbox is separate: it verifies and persists its",
			"own mirror and cache. Status reports relayEndpoint, relayConnected (yamux session live), and",
			"relayRegisteredHashes (currently held ACKed idle ready routes, not routes in backoff or",
			"claimed) without exposing key contents, plus relayRouteConflicts when routes conflict with",
			"another publisher session on the relay. Unscoped relay hints also require no conflicts and",
			"at least one ready route; per-snapshot magnet/peer hints follow that snapshot's ready routes.",
			"Publisher relay TLS is encrypted and forward-secret but unpinned by default (vulnerable to",
			"active MITM on that leg; content integrity stays protected by hashes and signatures). The",
			"default got-relay generates a fresh ephemeral cert per process start, so --relay-cert-pin",
			"($GOT_RELAY_CERT_PIN) mitigates active MITM only against a relay with a stable cert you pin",
			"out-of-band; a pin mismatch fails the TLS handshake before the publisher key proof is sent.",
			"After `got daemon stop`, `got daemon start --relay=` clears the saved relay endpoint, key",
			"file, and pin and restores direct-only operation; --relay-cert-pin= clears only the pin, and",
			"omitting both flags preserves the saved settings.",
			"",
			"--local-discovery ($GOT_LSD=1) turns on BEP 14 local service discovery: multicast announces",
			"over every interface, IPv4 only, so peers on the same LAN find each other with no tracker,",
			"DHT entry, or hint. Off by default because it is the one carrier that broadcasts where got",
			"otherwise does not, and it only applies to got's non-private torrents. The loopback and",
			"offline postures refuse it. `got daemon status` reports it as `lsd: on|off`.",
			"",
			"--super-seed ($GOT_SUPER_SEED=1) makes the daemon a BEP 16 initial seeder: each peer is",
			"offered one piece at a time and the next only once another peer is seen with the offered",
			"one, so a single publisher uploads each piece about once instead of once per consumer.",
			"Off by default, and worth it only when one seeder feeds many: with a handful of peers it",
			"costs throughput, because every consumer waits its turn for one offered piece. It applies",
			"to complete seeds, is cleared when a torrent is dropped or the daemon stops, and stops by",
			"itself once every piece has spread. `got daemon status` reports it as `super-seed: on|off`.",
			"",
			"--webseed-listen HOST:PORT ($GOT_WEBSEED_LISTEN) serves the staged artifacts over",
			"HTTP at that address, so a consumer can read a publication from this origin alone",
			"instead of the swarm. Off by default, and the host must be explicit: a wildcard bind",
			"would publish every staged artifact on every interface, so it is refused. GET and HEAD",
			"are the only methods, /webseed/<info-hash>/<name> answers 200, 206 for a byte range and",
			"416 for an unsatisfiable one, path resolution is the staging sanitizer plus a",
			"staging-root-scoped open, and reads spend the same GOT_MAX_UPLOAD budget as the swarm.",
			"A staged publication carries the origin in its url-list only when this is on and the",
			"address is reachable from another machine; `got daemon status` reports `webseed: on|off`.",
			"",
			"--metrics-listen HOST:PORT|PORT ($GOT_METRICS_LISTEN) serves a Prometheus text-format",
			"scrape endpoint at /metrics reporting the daemon's seeding and transfer counters: the",
			"verified byte counters, repositories, mounted torrents and peers, piece progress, DHT",
			"and tracker announce gauges, and job outcomes, plus one series per mounted torrent",
			"labelled by info-hash. Off by default. A bare port, or a host-less \":port\", binds",
			"loopback, which is the default posture for metrics: they describe the machine the",
			"daemon runs on unless the operator names another address, and a wildcard host is",
			"refused rather than assumed. Only GET and HEAD exist, and metrics are best-effort",
			"observability, never proof of publication. `got daemon status` reports the address",
			"actually bound as `metrics: on|off`.",
			"",
			"--blocklist FILE ($GOT_BLOCKLIST) names a file of addresses the daemon refuses: it never",
			"dials them and never accepts them. One entry per line, as an address, a CIDR range, or a",
			"PeerGuardian `label:first-last` line; blank lines and # comments are ignored, and anything",
			"else refuses the start with the file and line number, because a filter that silently drops",
			"a line is worse than one that refuses. The file is read at daemon start, `--blocklist=`",
			"clears a saved blocklist, and omitting the flag keeps it. This is durable policy, not the",
			"library's ban: a banned peer is one that served bytes failing a piece hash, it is banned by",
			"address for the life of the process, and `got daemon status` reports it as `banned peer IPs`.",
			"",
			"--encryption MODE ($GOT_ENCRYPTION) sets the BitTorrent header obfuscation posture the",
			"daemon serves and fetches under: prefer (default, obfuscate first and still serve a",
			"plaintext peer), require (refuse any peer whose handshake is not obfuscated), or disable",
			"(offer plaintext first, never require obfuscation). Obfuscation hides the protocol from a",
			"passive classifier; it is not access control and not confidentiality, because got's",
			"artifacts are signed and public either way. A mistyped mode refuses the start rather than",
			"falling back to the default, the choice is saved in daemon.json like every other policy",
			"field, and `got daemon status` reports the effective posture as `encryption: MODE`.",
			"",
			"--max-upload/--max-download/--max-peers/--max-total-peers ($GOT_MAX_UPLOAD and friends) cap",
			"what the daemon's swarm peer sends, receives, and holds. `got daemon limits` changes those",
			"caps while the daemon runs: the new value reaches the limiters the client is already",
			"reading, so a running transfer follows the new cap instead of a restart being needed. The",
			"change is persisted in daemon.json, so a restart serves the same policy; a `daemon start`",
			"that names no cap reloads what was saved, and one that contradicts the daemon already",
			"running is refused. Reading limits works for any remote credential; changing limits on",
			"a remote daemon requires an administrator credential.",
			"",
			"`got daemon limits --repository BEACON` caps that repository alone: what the torrents it owns",
			"may send and receive, shared by every one of them rather than granted to each, so a",
			"publication split into many chunks cannot multiply its allowance. The cap lives on the",
			"registry record, so it survives a restart with the rest of the registration; an empty cap",
			"hands the repository back to the daemon's process-wide caps.",
			"",
			"--alt-speed-upload/--alt-speed-download/--alt-speed-start/--alt-speed-end ($GOT_ALT_SPEED_*)",
			"describe a reduced-cap window: between two local times of day the caps drop to the reduced",
			"ones, and an end at or before the start wraps over midnight, which is the shape a seeding",
			"night has (22:00 to 06:00). The window only ever tightens, a mistyped schedule is refused",
			"rather than silently ignored, and the daemon re-reads the clock on its own, so the reduced",
			"caps come and go without a command. `got daemon limits` prints both the configured caps and",
			"the ones in force when the window makes them differ.",
		},
		flags: []string{
			`--foreground         run in this terminal instead of detaching (service managers use this)`,
			`--local-discovery    BEP 14 multicast LAN discovery, off by default (default $GOT_LSD; loopback and offline refuse it)`,
			`--super-seed         BEP 16 initial seeding: upload each piece about once, off by default (default $GOT_SUPER_SEED; slower in a small swarm)`,
			`--webseed-listen HOST:PORT  serve staged artifacts over HTTP for swarm-free reads, off by default (default $GOT_WEBSEED_LISTEN; explicit host required, wildcards refused)`,
			`--metrics-listen HOST:PORT  serve a Prometheus text-format scrape endpoint at /metrics, off by default (default $GOT_METRICS_LISTEN; a bare port binds loopback, wildcards refused)`,
			`--blocklist FILE     file of addresses and ranges the daemon refuses, one per line (default off, or $GOT_BLOCKLIST; explicit --blocklist= turns a saved blocklist off)`,
			encryptionFlagHelp,
			limitFlagsHelp,
			`--repository BEACON  apply the caps to one repository instead of the whole daemon (limits only)`,
			relayFlagsHelp,
			trackerFlagsHelp,
			`--json               machine-readable output (status, statistics, repo list/show, jobs list/show/submit)`,
			`--remote-listen ADDR  opt-in remote control listener, host:port (requires the other remote flags)`,
			`--remote-tls-cert FILE  TLS server certificate PEM for the remote listener`,
			`--remote-tls-key FILE  TLS server private key PEM for the remote listener`,
			`--remote-basic-file FILE  operator-provisioned Basic credential database (JSON)`,
			`--remote-source-roots DIRS  directories a remote administrator may register repositories from`,
			`--remote-public      confirm a wildcard remote bind (0.0.0.0 or [::]) exposed beyond loopback`,
			`--remote-ca-file F   CA PEM used to authenticate a remote daemon (default $GOT_REMOTE_CA, else system roots)`,
			`--remote-basic-user U  Basic auth user for a remote daemon (default $GOT_REMOTE_USER)`,
			`--cert FILE          ML-DSA-87 certificate PEM to write (daemon remote cert)`,
			`--key FILE           ML-DSA-87 private key PEM to write, owner-only (daemon remote cert)`,
			`--host NAME|IP       DNS name or IP a client dials; repeat or comma-separate (daemon remote cert)`,
			`--days N             certificate lifetime in days, default one year (daemon remote cert)`,
			`--file FILE          credential database to create or update (daemon remote user)`,
			`--user NAME          identity a client authenticates as, no spaces (daemon remote user)`,
			`--admin              grant administrator rights on add: register repos, submit jobs, push, set limits (daemon remote user add)`,
		},
	},
	"pull": {
		summary: "update a clone to the newest published snapshot, without git",
		usage: []string{
			"got pull [REMOTE] [--repo PATH]",
			"got pull [--repo PATH] --pointer PATH | --magnet URI | --packed gotp1:… | --torrent FILE | --id got1…",
		},
		notes: []string{
			"Fetches and verifies the newest snapshot of the origin this working copy was cloned from,",
			"then fast-forwards the checked-out branch and brings the files with it — the update half of",
			"`got clone`, with no `git` binary involved.",
			"",
			"With no argument the origin is used, so `got pull` in a fresh clone needs no arguments. Name",
			"another retained beacon as `got pull upstream`; an unknown name is refused instead of falling",
			"back to origin. A remote name cannot be combined with an explicit locator flag. A clone made",
			"from a link records it with a `follow:` marker: the clone itself is",
			"the publication that was shared, and later pulls follow the newest one, falling back to the",
			"pin on availability failures only — never on integrity failures. `--follow` applies the",
			"same behaviour to a locator you typed.",
			"",
			freshnessNotesHelp,
			"",
			"A branch that has diverged from the snapshot is refused with the reason, and the snapshot's",
			"tip is recorded at refs/remotes/REMOTE/<branch> either way. `--merge` reconciles the",
			"divergence with a merge commit (file-level: conflicting paths are refused); `got rebase`",
			"replays your commits onto the recorded tip instead. Either result is publishable.",
			"",
			"Every published branch is recorded under refs/remotes/REMOTE/ (origin by default), and every",
			"published tag is updated locally, even when the checked-out branch is up to date or diverged.",
			"Heads REMOTE no longer publishes are forgotten from its namespace. Tags are one shared namespace:",
			"a tag whose current target lies inside another remote's history is never moved — the pull stops",
			"before any ref is written and names `got tag -d NAME` as the remedy; within REMOTE's own history,",
			"and for new tags, recording works as it always did. Canonical `git fetch REMOTE` consumes the same",
			"retained beacon without moving the worktree.",
			"When the clone already holds that snapshot no network transfer is needed: it prints `Already up to date.`",
		},
		flags: []string{
			`--repo PATH          path inside the working copy (default ".")`,
			`--pointer PATH       update from this pointer file instead of the origin`,
			`--magnet URI         update from this magnet link`,
			`--packed gotp1:…     update from this packed link`,
			`--torrent PATH       update from this .torrent file`,
			`--id got1…           update from this repository beacon, resolved through the DHT`,
			`--follow             follow the newest publication of the selected remote`,
			`--allow-stale        use verified cache on beacon sequence rollback (never bypasses integrity)`,
			`--merge              merge the snapshot into a diverged branch instead of refusing it`,
			`--timeout DURATION   inactivity window for discovery and transfer (default 5m)`,
			`--bootstrap NODES    comma-separated DHT nodes to start from`,
			`--peer ADDRS         comma-separated peer addresses to dial directly`,
			`--offline            forbid network discovery; use only hints and the cache`,
			`--webseed URL        HTTP(S) origin to fetch verified pieces from as well; repeatable (default $GOT_WEBSEED)`,
			trackerFlagsHelp,
			daemonFlagsHelp,
			encryptionFlagHelp,
		},
	},
	"push": {
		summary: "push commits to a got repository through the daemon's receive-pack",
		usage: []string{
			"got push [--repo PATH] [--force] [REMOTE [REFSPEC…]]   built-in engine, no git needed",
			"got push [--] [<repository> [<refspec>…]]              with git on PATH: git push through the helper",
		},
		notes: []string{
			"A push rides the daemon's authenticated receive-pack: the daemon checks the update",
			"against the push policy, commits it atomically, publishes the next sequence, and seeds it right away.",
			"The pointer at the recorded location is rewritten, so consumers holding it see the push.",
			"",
			"With canonical git on PATH, everything is passed through to `git push` with the got",
			"remote helper in front of it — refspecs, --force, upstream setup and progress behave",
			"exactly as `git push` documents them.",
			"",
			"Without git, the built-in engine runs the same conversation itself: it reads the ref",
			"advertisement, computes the objects the daemon is missing, streams a pack, and reports",
			"per-ref results. It accepts the plain forms — `got push`, `got push origin`,",
			"`got push origin main`, `got push origin main:other`, `--force` for a non-fast-forward",
			"update. A machine with nothing but the got binary can therefore clone, commit and push.",
			"GOT_NO_GIT=1 forces this built-in path even when git is installed.",
			"",
			"The push target is the repository's own pointer file, `got::<git-dir>/got/pointer.json`,",
			"which `got clone` records as `origin`. A non-got remote always needs canonical git.",
			"",
			"A push needs the daemon that holds the signing key: the local one for the repository,",
			"or a remote daemon with administrator credentials (GOT_REMOTE_CA, GOT_REMOTE_USER,",
			"GOT_DAEMON_PASSWORD). By default the push policy denies ref deletes and non-fast-forward",
			"updates, and accepts only refs/heads/* and refs/tags/* (other namespaces refused).",
			"",
			"Push publishes before refs move, so a candidate containing committed Git LFS pointer",
			"blobs is refused by default: the push fails with a per-ref reason naming the paths and",
			"got publish --allow-lfs-pointers. Fetch LFS payloads outside got, or run",
			"got publish --allow-lfs-pointers in the registered source to opt into pointer stubs",
			"explicitly; daemon auto-publication and push refuse pointers on later updates too.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (built-in engine, default ".")`,
			`--force, -f          allow a non-fast-forward update (built-in engine)`,
			"With git on PATH, all other arguments are passed through to `git push` unchanged.",
		},
	},
	"info": {
		summary: "verify a beacon and report what it is and whether it is alive",
		usage: []string{
			"got info BEACON [--timeout 2m]",
			"got info --pointer PATH | --magnet URI | --packed gotp1:… | --torrent FILE | --id got1…",
		},
		notes: []string{
			"BEACON is any locator: a pointer path, a magnet link, a packed gotp1: link, a .torrent",
			"file, or a got1… repository id (positional or flag). The beacon is verified first —",
			"the signature, the sequence guard and any locator digest — then described: repository,",
			"display name, sequence, digest, head, every published ref, every artifact.",
			"",
			"The live swarm follows: the seeders and leechers the publication's tracker reports",
			"(one announce with numwant=0 per tracker; the strongest answer wins and a tracker that",
			"does not answer is a line saying so, never a failure), and the peers discovery names",
			"when the locator resolves through the DHT. A publication with no tracker reports",
			"`seeders unknown leechers unknown` and explains why.",
			"",
			"Swarm lines are best-effort by design; the signed facts above them are not.",
		},
		flags: []string{
			`--timeout DURATION   bound on a magnet resolution (default 2m, $GOT_FETCH_TIMEOUT)`,
			daemonFlagsHelp,
		},
	},
	"add": {
		summary: "stage changes (all of them by default)",
		usage: []string{
			"got add [--repo PATH] [--] PATH...",
		},
		notes: []string{
			"With no path, everything that differs from HEAD is staged, deletions included. Paths are",
			"repository relative, or relative to the current directory when run from a subdirectory.",
			"-A and --all say the same thing, for the benefit of `git add -A` muscle memory.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-A, --all            stage every change, which is already the default`,
		},
	},
	"status": {
		summary: "report what differs from HEAD",
		usage: []string{
			"got status [--repo PATH]",
		},
		notes: []string{
			"One line per path, in git's two-column form: the index state, the worktree state, and a short reason.",
			"A clean tree says so instead of printing nothing, because silence reads like a failure.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
		},
	},
	"commit": {
		summary: "record the staged tree",
		usage: []string{
			`got commit -m MESSAGE [--repo PATH] [-a] [--amend] [--allow-empty] [--author "Name <email>"]`,
		},
		notes: []string{
			"Writes the index as a commit and prints its hash. The author comes from --author, then",
			"the repository config written by `got init --user`, then the environment; the commit",
			"fails rather than inventing an identity.",
			"",
			"-a stages tracked changes first, --amend replaces HEAD instead of adding a commit.",
		},
		flags: []string{
			`-m MESSAGE           commit message`,
			`--repo PATH          path inside the repository (default ".")`,
			`-a                   stage tracked changes first`,
			`--amend              replace the commit HEAD points at`,
			`--allow-empty        record a commit that changes nothing`,
			`--author "Name <email>"  identity to attribute the commit to`,
		},
	},
	"log": {
		summary: "print history, newest first",
		usage: []string{
			"got log [--repo PATH] [-n N] [--oneline]",
		},
		notes: []string{
			"Prints the commits reachable from HEAD. --oneline is the abbreviated hash and subject,",
			"the shape a script or a branch listing wants.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-n N                 number of commits to print (default 10)`,
			`--oneline            one line per commit`,
		},
	},
	"diff": {
		summary: "unified diff of the worktree, the index, or two revisions",
		usage: []string{
			"got diff [--repo PATH] [--cached] [FROM TO]",
		},
		notes: []string{
			"No revision diffs the worktree against the index; --cached diffs the index against HEAD;",
			"one revision diffs it against the worktree, two compare history. Output is a unified",
			"patch canonical git applies.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`--cached             diff the index against HEAD, like git diff --cached`,
			`--staged             same as --cached, the spelling a newer git user expects`,
		},
	},
	"show": {
		summary: "print one commit and its patch",
		usage: []string{
			"got show [--repo PATH] [REV]",
		},
		notes: []string{
			"Prints the commit header, the message and the patch against its parent. REV defaults",
			"to HEAD and accepts anything git resolves: a hash, a branch, a tag, HEAD~1.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
		},
	},
	"branch": {
		summary: "list, create or delete a branch",
		usage: []string{
			"got branch [--repo PATH] [-d] [NAME]",
		},
		notes: []string{
			"No NAME lists branches, with the current one marked by * and its commit abbreviated.",
			"NAME creates it at HEAD, -d deletes it.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-d                   delete the named branch`,
		},
	},
	"checkout": {
		summary: "switch the worktree and HEAD",
		usage: []string{
			"got checkout [--repo PATH] [-b|-c] [-f] NAME",
		},
		notes: []string{
			"A name that is a branch switches to it; -b (or -c) creates it first; any other name is resolved",
			"as a revision and detaches HEAD. Local changes are refused unless -f, which discards them.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-b, -c               create the branch first`,
			`-f                   discard local changes`,
		},
	},
	"switch": {
		summary: "switch the worktree and HEAD, spelled the newer git way",
		usage: []string{
			"got switch [--repo PATH] [-c] [-f] NAME",
		},
		notes: []string{
			"The same operation as `got checkout`, under the name `git switch` introduced. -c creates",
			"the branch.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-c                   create the branch first`,
			`-f                   discard local changes`,
		},
	},
	"tag": {
		summary: "list, create or delete a tag",
		usage: []string{
			"got tag [--repo PATH] [-m MESSAGE] [-d] [NAME]",
		},
		notes: []string{
			"No NAME lists tags; an annotated tag prints its subject and a lightweight one its name.",
			"NAME tags HEAD, annotated when -m is given — the form `got publish` records in the",
			"snapshot manifest.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
			`-m MESSAGE           annotate the tag with this message`,
			`-d                   delete the named tag`,
		},
	},
	"merge": {
		summary: "merge a ref into the current branch",
		usage: []string{
			"got merge [--repo PATH] REF",
		},
		notes: []string{
			"A fast-forwardable ref moves the branch without a commit, like `git merge --ff-only`.",
			"A ref the branch has already contained prints `Already up to date.`",
			"",
			"Diverged histories are merged with a merge commit built from a three-way tree merge.",
			"The merge is file-level: got compares content addresses, so a path both sides changed",
			"differently is a conflict, refused before the branch or the worktree moves — resolve",
			"by taking one side with git when it is installed, or replay your side with 'got rebase'.",
			"The worktree must have no uncommitted tracked changes (untracked files are fine).",
			"",
			"For a fork tracking its upstream: `got pull` records the snapshot tip at",
			"refs/remotes/origin/<branch> even when it refuses to move the branch, so the usual",
			"reconciliation is `got pull --merge` or `got rebase` from the clone, not a bare ref.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
		},
	},
	"rebase": {
		summary: "replay this branch's commits onto an upstream ref",
		usage: []string{
			"got rebase [--repo PATH] [UPSTREAM]",
		},
		notes: []string{
			"Rewrites the branch onto UPSTREAM, preserving every replayed commit's author and",
			"message; the committer is the current identity. With no argument the upstream is",
			"refs/remotes/origin/<branch>, which `got pull` records even when it refuses a diverged",
			"branch — so the fork workflow is: commit your work, `got pull` (refused), `got rebase`.",
			"",
			"Merge commits in the replayed range are not re-created: replaying their surviving",
			"sides linearises the branch. A commit whose change upstream already has is skipped.",
			"A conflicting commit stops the rebase with the path named; the branch and worktree",
			"stay exactly where they were, because the replay happens in memory.",
			"",
			"A rebase rewrites published history: clones of the branch before the rewrite cannot",
			"fast-forward to it and will need `got pull --merge` or a re-clone. `got publish`",
			"warns when a snapshot moves a ref without a fast-forward for this reason.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
		},
	},
	"remote": {
		summary: "list or manage named remotes",
		usage: []string{
			"got remote [--repo PATH]",
			"got remote [--repo PATH] add NAME URL",
			"got remote [--repo PATH] set-url NAME URL",
			"got remote [--repo PATH] remove NAME",
		},
		notes: []string{
			"Prints NAME and URL tab separated. The URLs are ordinary git remotes, so a repository",
			"`got` publishes can still have an https origin.",
			"A name is refused when `git remote add` would refuse it: empty, `.`, `..`, a leading `-`, or a",
			"name that cannot form a remote-tracking ref. `got pull NAME` refuses such a name from a",
			"hand-edited config before it resolves anything.",
			"Retain another source with `got remote add upstream got::got1…`, then select it with",
			"`got pull upstream` or `git fetch upstream`. `set-url` replaces the remote's first fetch URL in",
			"place — further fetch URLs, push URLs and the fetch refspec stay as they are, as with `git remote",
			"set-url` without `--all`. Remote relationships stay in this checkout's config; they are not",
			"signed into snapshots or shared automatically.",
		},
		flags: []string{
			`--repo PATH          path inside the repository (default ".")`,
		},
	},
	"version": {
		summary: "print the build version",
		usage: []string{
			"got version",
		},
		notes: []string{
			"A tagged build reports the tag; a working copy reports the nearest tag plus a dirty",
			"marker, so a bug report can name the code it came from.",
		},
	},
	"help": {
		summary: "this text, or one command's help",
		usage: []string{
			"got help [COMMAND]",
			"got COMMAND --help",
		},
		notes: []string{
			"With no argument, the list of commands. With a command name, that command's synopsis,",
			"notes and flags — the same text `got COMMAND --help` prints.",
		},
	},
}

// errUnknownTopic is returned for `got help NOSUCH`.
func errUnknownTopic(topic string) error {
	return fmt.Errorf("no help topic for %q; run `got help` for the command list", topic)
}

// runHelp implements `got help [COMMAND]`.
func runHelp(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stdout, usage)
		return nil
	}
	if len(args) > 1 {
		return fmt.Errorf("help takes at most one command name, got %d", len(args))
	}
	if err := printCommandHelp(os.Stdout, args[0]); err != nil {
		return err
	}
	return nil
}

// printCommandHelp writes one command's help topic.
func printCommandHelp(w io.Writer, command string) error {
	entry, ok := helpTopics[command]
	if !ok {
		return errUnknownTopic(command)
	}
	fmt.Fprintf(w, "got %s — %s\n\nUsage:\n", command, entry.summary)
	for _, line := range entry.usage {
		fmt.Fprintf(w, "  %s\n", line)
	}
	fmt.Fprintln(w)
	for _, paragraph := range entry.notes {
		if paragraph == "" {
			fmt.Fprintln(w)
			continue
		}
		fmt.Fprintf(w, "%s\n", paragraph)
	}
	if len(entry.flags) > 0 {
		fmt.Fprint(w, "\nFlags:\n")
		for _, flag := range entry.flags {
			fmt.Fprintf(w, "  %s\n", strings.ReplaceAll(flag, "\n", "\n  "))
		}
	}
	fmt.Fprint(w, "\nDiagnostics (place before COMMAND):\n  -v / --verbose  info; repeat for -vv debug or -vvv trace\n")
	return nil
}

// wantsHelp reports whether the arguments ask for help rather than for work.
// Everything before a "--" counts: `got commit -m --help` is a mistake worth
// answering with help, and `got diff -- --help` is a path.
func wantsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "-h", "--help":
			return true
		}
	}
	return false
}

// errorfNoSuchCommand is the shared failure for an unknown command, with a hint
// that costs one line and saves a user a guess.
func errorfNoSuchCommand(command string) error {
	return fmt.Errorf("unknown command %q; run `got help` for the command list", command)
}
