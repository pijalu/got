---
name: got
description: >
  Operate `got` (Git Over Torrent): initialise and commit without Git, publish and seed signed
  snapshots, clone and update them, reconcile divergence, run the daemon, and diagnose transfers.
  Covers every command, locator, discovery and tracker control, remote administration, optional
  got-relay and remote-seedbox availability, cache, resource limit, verification step, and common failure.
when_to_use: >
  Use when distributing, mirroring, archiving, or transferring a Git repository without a hosting
  server; when a machine needs local Git operations without a `git` executable; or when inspecting
  or debugging a `gotp1:`, `magnet:`, pointer, torrent, or `got1` publication.
---

# got agent operating manual

`got` publishes verified Git snapshots over BitTorrent. `git-remote-got` is the helper used by
Git-backed `got clone`, `got push`, and plain Git with `got::` URLs (canonical) or `got://` URLs
(accepted alias). It replies `unsupported` to every helper `option` command because it implements
no optional helper options; Git continues over `connect` (including `--depth 1` shallow fetches).
Inside `got::`/`got://` URLs and `source.For` locators, a `file:` URI (`got::file:///…`) is parsed
with `net/url` (percent-decoded once; host must be empty or `localhost` — remote `file://host/…`
authorities are refused, never mapped to UNC paths). ML-DSA-87 authenticates repositories and
snapshots; Ed25519 is used only to sign BEP-44 discovery records. There is no legacy repository
authentication mode and no anonymous write path.

Treat publications as **public**: torrents expose peer addresses and provide no access control.
Never send `.git/got/keys/`, an ML-DSA-87 private key, a got-relay key file, or daemon credentials.
Back up the publisher's
key privately; losing it means a new repository identity.

For prebuilt installation, macOS/Linux users can run
`curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh | bash`; Windows users can
run `irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 | iex`. Both installers
verify `SHA256SUMS` and install all three programs for the current user without sudo/admin. Pin a
release with `GOT_VERSION`; customize `GOT_INSTALL_DIR` and `GOT_DATA_DIR`. Windows updates the user
PATH unless `GOT_NO_PATH_UPDATE=1` or `-NoPathUpdate` is set. See `docs/install.md` for the manual
checksum/archive path and security boundary.

Start with `got version`, `got help`, and `got help COMMAND`. Install matching versions of both
programs for complete Git interoperability. However, got-only local, publish, serve, pull, push, and no-Git clone operations
need only `got`; `got push` without git uses the built-in engine. Git-backed `got clone`, `got push`, and plain Git
use the helper; only clone has an automatic fallback. Git-backed `got push` needs Git
2.40+ and the helper; plain Git needs Git and the helper on `PATH`, not the `got` CLI. `got clone`
uses a usable `git-remote-got` next to `got` or on `PATH`, but falls back to the same verified
built-in checkout when the helper is missing or broken. `GOT_NO_GIT=1` forces the built-in engine
and clone/push paths and forbids canonical Git subprocesses even when Git is installed. Relay
operators may install only `github.com/pijalu/got/cmd/got-relay`; consumers never need that addon
or its key. Keep `GOT_CACHE` and, for isolated tests,
`GOT_DAEMON_STATE_DIR` explicit.

## Publisher quickstart

Run ordinary commands with the checkout as the process working directory. Starting a new public
project needs no canonical Git executable:

```console
$ mkdir demo
$ cd demo
$ got init
$ printf '# My public project\n' > README.md
$ got add README.md
$ got commit -m "first commit"
$ got publish
```

Commits use the existing Git identity configuration. If no identity is configured, report the
resulting actionable error; never invent an identity or output.

For an existing Git checkout, `got init` is additive and idempotent. Preserve its history, refs,
remotes, config, and worktree. By default `got init` also
auto-starts (or reuses) the local daemon and registers the git dir with it — pass `--no-daemon` to skip
daemon contact and registration. Continue using familiar Git commands before publication:

```console
$ cd existing-checkout
$ got init
$ printf '\nPublic release notes.\n' >> README.md
$ git add .
$ git commit -m "prepare public release"
$ got publish
```

Wait for `daemon is seeding repository; publish complete` (default), or `serving; press ctrl-c to stop`
(foreground mode). Copy the complete **`beacon got1…`** line to the consumer.
A beacon is the stable, unique, public key identifying one repository, not the private signing key,
a peer address, a packed pin, or the DHT announcement. Copy the key without the word `beacon`;
the consumer uses the untruncated beacon as the locator. The same beacon clones the newest
publication and remains the origin for later pulls. Registered daemons automatically publish changed
commits, branches, and tags; a foreground `--no-daemon` publisher does so while it keeps running. The
`packed gotp1:…` diagnostic remains available when an immutable publication pin or an offline locator
is needed. The default pointer is `.git/got/pointer.json`. Its `snapshot` and artifact `torrent`
fields hold paths **relative** to the pointer file (such as `snapshots/<sequence>.json` and
`data/<hash>.torrent`), resolved against the pointer's directory with `..` escapes refused; absolute
paths are used only when explicitly present in a custom pointer. Do not hand a bare pointer file to
an off-machine peer without those referenced files — share the `got1…` beacon, magnet, or `gotp1:` link
for remote fetch, and pass a pointer path or `got::` pointer URL when the consumer can read that
pointer and its sibling state files.

Publication defaults to v1. For an explicitly hybrid sequence, run
`got publish --torrent-version=hybrid` (reapply it on each explicit hybrid update). This retains the v1
layer and adds the full 64-hex v2 SHA-256 identity/proof layers; v2-only publication is refused. The
beacon, snapshot format 2, ML-DSA-87 signature, and consumer commands do not change. Output keeps the
legacy-only `magnet` line and adds `magnet-v2`, whose dual URI carries
both `urn:btih` and `urn:btmh` exact topics, while `gotp1:` remains a legacy-v1 pin. Got accepts a
v2-only locator only after exact metadata matches valid hybrid metadata. `got serve` and `got seed`
resume both forms without converting them; returning to v1 means omitting the flag on the next publish.
Daemon-driven `got push` has no format flag and publishes v1; use explicit `got publish
--torrent-version=hybrid` in the registered source when hybrid is required. Never truncate a 64-hex v2
identity in a signed record, cache key, or verification call. See
[the hybrid publication guide](../../docs/bittorrent-v2.md).

`got publish` refuses committed Git LFS v1 pointer blobs by default: real LFS payloads live
outside Git and got never transfers them. The check inspects small blob content (not
`.gitattributes` filenames) on both Git engines for blobs reachable from published
`refs/heads/*` and `refs/tags/*`, runs before staging or committing pointer/state files, and
fails with `publish refused: repository contains Git LFS pointer blobs that got does not transfer (paths: big.bin); fetch LFS objects outside got or use got publish --allow-lfs-pointers if publishing pointer stubs is intentional`.
Pass `got publish --allow-lfs-pointers` to opt into publishing pointer stubs explicitly: it
prints a warning on stderr (never stdout, keeping locators clean) and clones receive pointer
files, not LFS payloads. Daemon auto-publish (source watcher and publish jobs) and push
always refuse LFS pointers; run `got publish --allow-lfs-pointers` in the registered source
to opt in each update that still contains pointers.

Use a second terminal to inspect the publisher:

```console
$ got daemon status
$ got daemon statistics
$ got daemon jobs list
$ got daemon repo list
$ got daemon repo show got1…
$ got cache info
$ got resolve --packed 'gotp1:…'
```

A running daemon with at least one repository and torrent is the basic health check. Statistics identify
each beacon and distinguish registered-only, serving, disabled, and degraded records. Mounted snapshot and
chunk counts explain the artifact totals; DHT desired/live and tracker announcement gauges are labeled in
user terms. `peers 0` is normal when idle; uploaded bytes increase after a peer actually receives verified content. `no jobs`
means no background work is pending, not that seeding stopped. `swarmReachability: private-only` or the
matching text warning means the publisher has no proven public mapping or direct public address. Forward
the swarm port and use `--advertise`/`GOT_ADVERTISE` after forwarding; a public-IP response by itself is
not proof of reachability. Transfer errors distinguish announced, discovered, dial-requested, and connected
addresses, so do not describe a dial request as a successful peer connection. A successful `got publish` hands verified
seeding to the automatically started per-user daemon and returns. With daemon use disabled or a failed handoff,
stopping the foreground process stops that source of bytes. Run `got serve` from the publisher checkout to re-seed recorded
publications without creating a sequence; share its fresh `packed` locator if addresses changed.

### Optional public exit versus persistent seedbox

Direct public binding or router mapping remains the default. If the publisher cannot accept inbound
connections, run `got-relay -listen :7443` on a genuinely public TCP host — a relay is public by
default and takes no key — and start the publisher with `got daemon start --relay HOST:PORT`. The
relay detaches by default and appends `got-relay.log`; use `-foreground` for service supervisors or
controlled tests, and `-log-file PATH` to select another detached log. Startup prints the listener,
PID, and log path. `GOT_RELAY` is the publisher environment form. For a relay that admits only known
publishers, provision a key with `got-relay -keygen PRIVATE_PATH`, run the relay with
`-key-file PRIVATE_PATH`, and add `--relay-key-file PRIVATE_PATH` (or `GOT_RELAY_KEY_FILE`) on the publisher. Never print or commit
the 32-byte key; Unix rejects group/world access. The publisher leg is always encrypted by a
handshake key, so no flag enables encryption. Do not
combine relay configuration with `--advertise`. To disable a persisted daemon relay, stop the daemon and
start it with the explicitly empty `--relay=`; this clears the saved endpoint, key-file path, pin, and
saved `relayAuto` (`--relay-auto=false` without `--relay=` disables only a saved `relayAuto`), while
omission preserves them. `--relay=` combined with explicit `--relay-auto=true` is refused. To clear
only a saved pin, use `--relay-cert-pin=`.

`--relay-auto` (or `GOT_RELAY_AUTO`) is an explicit publisher-only, off-by-default opt-in to public
keyless `got-relay` endpoints discovered from Got's DHT relay directory (BEP-5 infohash
`2722a3a61433495108c8ff5264564404adbd7f35`); relays appear there only when their operator ran
`got-relay -announce` (see the [relay and seedbox guide](../../docs/relay.md) section "Discover public
relays automatically with `--relay-auto`"). On `got daemon start` it sets `NetworkPolicy.RelayAuto`,
persisted as `"relayAuto"` under `"network"` in `daemon.json` (`omitempty` when false). On the first
start of a state root, truthy `GOT_RELAY_AUTO` (`1`, `true`, `yes`, `on`, case-insensitive, trimmed)
enables it and non-truthy values leave it off; on later starts of a stopped daemon, omitting
`--relay-auto` reloads the saved `daemon.json` value (a changed `GOT_RELAY_AUTO` is ignored because
daemon start passes flag-only overrides to policy resolution, while explicit `--relay-auto=false`
disables it and `--relay=` clears it). Detached children receive explicit `--relay-auto=true` or
`--relay-auto=false` in `ChildArgs` when set in `PolicyOverrides`.

Foreground `got publish`, `got serve`, and `got seed` also accept `--relay-auto` and `GOT_RELAY_AUTO`
(registered on `dhtFlags` only when `withAnnounce`, never on `clone`/`pull`/`resolve`): `f.relayAuto`
true wins, otherwise `envTruthy(os.Getenv("GOT_RELAY_AUTO"))` decides — so `--relay-auto=false` on
foreground commands does not mask a truthy `GOT_RELAY_AUTO`; use `GOT_RELAY_AUTO=0` to turn it off for
one foreground run. Foreground `RelayBootstrap` is `swarm.SplitList` of `--bootstrap` when non-empty,
else `GOT_DHT_BOOTSTRAP` (non-empty bootstrap never falls back to public routers); daemon
`RelayBootstrap` is `network.Bootstrap` verbatim (empty uses public routers). Auto state flows
through `RelayState()`/`RelayRouteConflicts()` into the existing status fields `relayEndpoint`,
`relayConnected`, `relayRegisteredHashes`, `relayRouteConflicts` (all `omitempty` in `--json` status
output; text `got-relay:` line prints only when `relayEndpoint != ""`). Before any candidate session
attaches those fields are zero/omitted, so check `network.relayAuto` in `daemon.json` to confirm the
policy is enabled. On `got publish` local daemon handoff, `opts.RelayAuto` is stripped on the
foreground peer and carried via `networkOverridesFromDHTFlags` + `mergeOverrides` to the daemon;
if handoff fails, `restoreForegroundRelayFallback` calls `Seeder.AttachRelayAuto` (warn-only on
failure). `got serve` and `got seed` keep their foreground seeder after registering with the daemon:
limit is two local holders competing for exclusive relay routes (`relayRouteConflicts`), remedy
`--no-daemon` for foreground-only seeding.

Auto mode engages only while enabled, holding at least one identity, and having no public-routable
direct announce address (`PublicRoutableAddr`); it withdraws the session and auto hints when direct
public reachability returns or the last identity drops, and an idle peer (zero held identities) never
looks up, dials, or registers on a relay. Per-infohash hints require `RouteReady(hash)`; unscoped hints
require connected, `ReadyRoutes() > 0`, and `RouteConflicts() == 0`. Candidates are filtered to public
IP literals (no DNS, loopback, RFC1918, link-local/metadata, CGNAT `100.64.0.0/10`, multicast, port 0,
or daemon `--blocklist` matches) before dialing; `RelayAuto` never adds a `publish.Options.IPBlocklist`
field. Limit: auto-discovered relays are unpinned (`InsecureSkipVerify` TLS 1.3, no `CertPin`) and
directory-unauthenticated — a relay or active network MITM can observe infohashes, source/peer IPs,
and timing, or refuse/stall/blackhole relayed traffic, but can never forge chunk hashes, ML-DSA-87
snapshots, or refs. Remedy for pinning or operator authentication: name a known relay explicitly
with `--relay HOST:PORT` plus `--relay-cert-pin HEX` (and `--relay-key-file` for a private relay)
instead of `--relay-auto`.

Relay publisher TLS is always TLS 1.3 with forward secrecy against passive observers, but unpinned by
default (the relay uses a self-signed certificate, so `InsecureSkipVerify` skips PKI chains). Add
publisher-only `--relay-cert-pin HEX` (or `GOT_RELAY_CERT_PIN`) to pin the SHA-256 of the relay's leaf
certificate DER and mitigate active man-in-the-middle impersonation of the relay to the publisher. Format:
64 hex characters with optional `sha256:` prefix, or a comma-separated list of pins for rotation. The pin
is checked in `VerifyConnection` with constant-time comparison during the TLS handshake — a mismatch
fails with `relay certificate pin mismatch` before the publisher sends its HMAC key proof or any
registration stream — and malformed pins are refused before any TCP dial. Compute the pin with
`openssl s_client -connect RELAY:PORT -alpn got-relay/2 </dev/null 2>/dev/null | openssl x509 -outform DER | shasum -a 256`
(first field). Limit: default `got-relay` generates a fresh ephemeral certificate on every process
start, so a pin must be recomputed and updated on the publisher after every `got-relay` restart. Pin is
never a consumer flag; content integrity still comes from chunk SHA-256 hashes and snapshot signatures.

The relay stores **no repository payload or metadata**. It accepts publisher registration — demanding
a key only when it runs private — and relays ordinary BitTorrent packets by exact 20-byte route over one
outbound publisher TCP session.
A hybrid artifact registers both its legacy route and truncated-v2 route over one publisher session;
two hybrid artifacts therefore mean four routes, not four TCP sessions. Non-conflict initial failures
roll back the new routes from that call; an exclusive route conflict refuses only the conflicting
hashes while non-conflicting routes in the same group stay live. Capacity, key, timeout,
route-conflict, and local ambiguity failures never justify direct dialing through the relay. Consumers
use the same beacon/locator, no relay flag, and no key. Check `got daemon status --json` for
`relayEndpoint`, `relayConnected`, and `relayRegisteredHashes`: `relayConnected` is yamux session
liveness, while `relayRegisteredHashes` counts currently held, ACKed idle ready routes, not physical
torrents or workers in backoff. When all routes are backing off you can see `connected=true` with
`registered routes 0`. Text status says `registered routes`. A single route's registration stream
failure closes only that stream and backs off (1s–30s) on the same session; the shared session is
replaced only when it is actually closed. Live per-infohash getters (`AdvertiseAddrsFor`/`Seeder.AddrsFor`)
and magnet/packed links built at publish time include the relay only while that infohash's route is
ready (`RouteReady`), so dropping a torrent immediately drops its relay hint from subsequent getter
results. Multi-hash pointers, `.torrent` files, and unscoped `AdvertiseAddrs`/`Seeder.Addrs()` include
a relay only when connected, conflict-free, and holding at least one ready route (snapshot at
write/call time). Already-written files, already-shared links, and already-published DHT peer-hint
items are never rewritten on drop: daemon DHT peer-hint items re-read `engine.AdvertiseAddrsFor(infoHash)`
on each non-empty put (sequence change, retry ladder, or `GOT_DHT_ITEM_REFRESH` else `45m`) and skip
empty peer lists, while foreground `publish`/`serve` DHT peer-hint items republish cached unscoped
`d.peers` captured at startup or last new sequence every 45m (#197). Ordinary BEP-5 `announce_peer`
on torrent hashes can advertise unreachable (NAT IP, TCP port) entries for NAT-blocked relayed
publishers (#196) — relay reachability comes from BEP-44 peer-hint items and `x.pe` hints, not `get_peers`.

By default on both public and private relays, one publisher session owns an infohash route exclusively
while it has idle or active claimed streams for it; a different publisher session registering the same
infohash gets an explicit wire route-conflict status (`got-relay route conflict`, `IsRouteConflict` in
`gotrelay`), released once the holder's last stream closes or disconnects. `gotrelay.Publisher.Register`
returns `errRouteConflict` on a conflicted initial route but keeps healthy sibling routes alive and
retries conflicted hashes with 1s–30s backoff until they reclaim the route automatically. At the
`torrentx` level a route conflict never fails `Hold`, daemon `Seed`, or fetch `track`: bytes keep
seeding/fetching over direct paths, `relayRouteConflicts` reports the count in `got daemon status`, and
the relay endpoint is withheld from peer hints while `RouteConflicts() > 0` so consumers of a conflicted
infohash never reach another holder's streams. Local `got publish` daemon handoff registers relay
routes from the daemon's publisher session only (foreground reattaches only if handoff fails). The
publisher's local `checkRelayRoutesLocked`
check is separate: it refuses mapping two different local identities onto one route (`ambiguous got-relay
route ...`). The relay operator can opt into multi-publisher co-seeding with `got-relay -allow-shared-routes`
(default `false`): warn that shared routes let co-holders attract consumers and see peer IPs/infohashes but
cannot forge chunk SHA-256 hashes or ML-DSA-87 snapshot signatures. `got-relay` quota flags and defaults:
`-max-publishers` (512) / `-max-publishers-per-ip` (16) cap live publisher sessions; `-max-idle` (1024) and
`-max-idle-per-publisher` (256, per source IP across all its sessions) cap idle routes; `-max-setup` (64) and
`-max-setup-per-ip` (8, held across `claimRoute` until claim resolves) cap setups; `-max-active` (128) and
`-max-active-per-ip` (32) cap active consumer relays; `-consumer-idle-timeout` (90s) closes a claimed relay
only when no bytes flow in either direction, so active transfers never expire. Publisher replenishment
backs off 1s–30s on conflict without closing other healthy routes on the shared session. Opt-in
directory advertising on `got-relay` uses single-dash flags: `-announce` (default false), with
`-announce-port` (default 0 = bound TCP listen port), `-announce-bootstrap` (explicit flag including
empty overrides `GOT_DHT_BOOTSTRAP`; unset falls back to `GOT_DHT_BOOTSTRAP`; empty result uses public
routers, non-empty never falls back to public routers), `-announce-listen` (UDP DHT socket address,
default `:0`), and `-announce-interval` (`20m`). `-announce` is public-only (refuses `-key-file` and
loopback-only `-listen`, refuses `-keygen` when combined with `-announce`, and refuses explicit
sub-flag use when `-announce` is false) and opens one UDP DHT socket alongside the TCP listener; DHT
bind, bootstrap, and announce failures are logged warnings only and never stop TCP relay serving.
Connected plus registered routes is readiness evidence, not proof of public Internet reachability. A
relay failure is an availability failure and never a reason to relax repository verification.

A **remote Got daemon seedbox** is different: configure authenticated remote control, submit a remote
clone/pull, and let that full daemon verify and persist its own mirror, chunks, metainfo, jobs, and
cache before reseeding them. This includes v1/hybrid snapshot and chunk metainfo; after the original
publisher stops, a fresh magnet consumer must still verify and clone through the seedbox. Independent relay or seedbox operators can serve a community without
becoming signing/discovery/repository authorities. A shared relay key does not isolate mutually
untrusted publishers from route abuse; use separate instances/keys. Loopback relay tests do not
prove a public deployment; final acceptance uses a fresh consumer HOME/cache, only the beacon, and
matching HEAD/content.

For authenticated push, use the focused [publisher push guide](../../docs/quickstart/push.md). It
requires a running publisher daemon holding the signing key in its registered source and Git 2.40+
on that daemon host for receive-pack. On the pushing client, `got push` needs only `got` without git
(built-in receive-pack engine) and uses `git push` when Git 2.40+ is installed; plain `git push` to
`got::` needs Git 2.40+ and `git-remote-got` on the client. From the second publisher checkout:

```console
$ got push origin main
```

The daemon checks the update, publishes the next signed sequence, rewrites the pointer, and seeds it.
A consumer without the publisher's key receives a read-only refusal. Running `got init` there creates
a separate fork identity, never write permission.

## Consumer quickstart

Omit the destination to resolve the signed snapshot and use the publisher's source directory name.
Quote the locator exactly as received and enter the directory printed by clone:

```console
$ got clone 'gotp1:…'
$ cd PROJECT
$ got remote
$ got pull
```

Append an explicit destination only when the user chooses one. The initial checkout is the pinned,
verified publication. Later `got pull` operations follow the newest publication and fall back to the
pin when discovery cannot answer. `Already up to date.` is a successful no-op. Inspect a publication
without changing the checkout with `got resolve --packed 'gotp1:…'`; `cached true` means a verified
local copy answered, not that a remote seeder is online. When the question is whether a beacon is
alive rather than what it contains, answer it with `got info`: the beacon form follows the same
locators (`got info --pointer PATH`, `got info --packed 'gotp1:…'`, or a positional BEACON), and
the swarm lines report the tracker's `seeders`/`leechers` counts and discovery's peers. The swarm
lines are best-effort; the signed facts above them are not.

After the publisher's command-line seeding has handed over to their daemon, the beacon alone
is enough — no packed locator, no pointer, no explicit peer:

```console
$ got clone got1…
```

The beacon resolves through its DHT announcement to the publisher's newest signed sequence. Use the
packed locator for the exact pinned publication; use the beacon for the repository's current state.

Retain a related source with `got remote add upstream got::got1…`. `got pull upstream` selects and
integrates it; `git fetch upstream` uses the same beacon through the helper without moving the
worktree. Each source has its own `refs/remotes/NAME/` namespace, a pull forgets the heads that source
stopped publishing, and no-argument pull still means `origin`. Tags are shared: a pull never moves a tag
that lies inside another remote's history — it is refused with `got tag -d NAME` as the remedy. Use
`got remote set-url NAME got::got1…` to change the first URL of a retained source; other URLs and the
refspec stay. A name `git remote add` would refuse (`..`, a leading `-`, an invalid ref) is refused at
`got remote add` and again by `got pull NAME`. Remote relationships are local configuration, not
trusted signed metadata.

Collaboration is pull-based: retain the other side's beacon, `got pull NAME --merge` (or `got rebase
refs/remotes/NAME/<branch>`), then `got publish` under your own beacon. Only the new chunks are
published because chunk boundaries derive from the objects themselves.

A read-only consumer can run `got init` in its clone to create an independent fork key and beacon,
then commit and publish without the upstream private key. The upstream `origin` remains configured.
Share the new beacon explicitly; it is a distinct identity, not write permission on the upstream. The
consumer guide has the recorded fork and named-source workflow.

After local commits, a pull can report that the branch and snapshot diverged. The pull records the
new snapshot tip at `refs/remotes/origin/<branch>` without discarding local work. Choose one remedy:

```console
$ got rebase                 # replay local commits onto the recorded origin tip
# Alternatively, retain both histories with a merge commit:
$ got pull --merge
$ got log --oneline -3
```

Rebase preserves authors and messages but creates new local commit IDs. File-level conflicts are
refused; resolve them with canonical Git when available. Neither remedy grants publish permission for
the upstream identity.

Monitor the consumer and explicitly seed its verified cache in a foreground terminal:

```console
$ got daemon status
$ got daemon statistics
$ got daemon jobs list
$ got cache info
$ got seed
```

`got seed` serves everything in the selected cache, not only one repository. Use a dedicated
`GOT_CACHE` when that scope is undesirable. Ctrl-C hands the cache seed to the consumer daemon.
Preview retention with `got cache prune --keep 2 --dry-run` before pruning anything.

Use the focused guides for [new repositories](../../docs/quickstart/new-repository.md),
[existing Git checkouts](../../docs/quickstart/existing-git.md), and
[consumers](../../docs/quickstart/consumer.md). The
[real terminal recording](../../docs/quickstart-transcript.md) is the provenance source for captured
output; the [troubleshooting guide](../../docs/troubleshooting.md) collects ordinary remedies. Never
invent output when reporting a run.

## Advanced repository and identity overrides

When working outside a checkout, select it explicitly with commands such as
`got publish --repo /path/to/checkout` and `got pull --repo /path/to/checkout`. Use this modifier only
when the process working directory cannot select the intended repository.

Resolve commit identity independently per key from an explicit author, `GIT_AUTHOR_NAME` /
`GIT_AUTHOR_EMAIL`, repository-local config, then global Git config. `got init --user` writes a
repository-local override. `got commit --author` overrides the author for one commit. Never invent an
identity or output.

## Diagnostic verbosity

Default output is errors/warnings plus normal command results. Select cumulative diagnostics with
`got -v COMMAND` (info), `got -vv COMMAND` (debug), or `got -vvv COMMAND` (trace). `--verbose` repeats
like `-v`; mixed repetitions add up. Prefer global flags before the command, especially for push:
`got -vv push origin main`; after `push`, `-v` belongs to canonical Git.

Info covers daemon connections/starts and fetch activity. Debug adds endpoints, daemon PIDs/readiness,
startup-log path, and verified snapshot metadata. Trace adds fine-grained source/RPC detail and library
debug output. Detached daemon children and `git-remote-got` inherit the selected level (`GOT_VERBOSE`
carries 0–3 to helpers). `GOT_DEBUG=1` remains the compatibility library-debug switch without explicit
flags. Diagnostics use stderr. Never log or expose `GOT_DAEMON_PASSWORD`, Basic credentials,
authorization headers, CA/private-key contents, or repository private keys.

## Locators and trust

Give exactly one locator to `got clone`, `got pull`, or `got resolve`:

| Locator | Invocation | Reachability and freshness |
| --- | --- | --- |
| Packed publication | `got clone 'gotp1:…' [DIR]`; `got resolve --packed 'gotp1:…'` | Pins repository, sequence, snapshot, and optional peers. Share the current complete token. Omit DIR to infer the `got1` ID. |
| Magnet | `got clone 'magnet:?xt=urn:btih:…&x.pe=HOST:PORT' [DIR]`; `got resolve --magnet 'magnet:…'` | Pins the snapshot torrent. Hybrid magnets add `xt=urn:btmh:1220` followed by the full 64-hex identity; v2-only exact topics are accepted only for valid hybrid metadata. Without `x.pe`/`GOT_PEERS`, DHT discovery must find a peer. |
| Pointer | `got clone --pointer P.json [DIR]`; `got resolve --pointer P.json` | Local/shared-file convenience; names machine-local paths. An existing positional file is always treated as a file. |
| Torrent metainfo | `got clone --torrent REPO.torrent [DIR]`; `got resolve --torrent REPO.torrent` | File transport for the pinned publication; clone records its magnet origin. |
| Repository identity | `got clone --id got1… [DIR]`; `got clone got1… [DIR]` | Follows the newest BEP-44 publication; requires DHT discovery. `--id` also verifies an expected identity with another locator. |
| Stable origin | `got pull` after `got clone got1…` | The bare `got::got1…` origin resolves the newest signed publication and synchronizes every published branch and tag. Beacon sequence rollback is refused non-zero by default (`--allow-stale` opts into the verified cache); availability failure uses the verified cache with a `stale but authentic` warning. |
| Packed follow origin | `got pull` on an origin recorded as `got::follow:…`; `got pull --follow --packed 'gotp1:…'` | Resolve newest first, then use the pin as a fallback on availability failure only — never on equivocation, unsigned items, bad signatures/key commitments, or equal-sequence conflicts. Integrity failures return immediately; if a pin fallback also fails, both errors are reported. `MetainfoFor` uses the branch `Resolve` selected. |
| Push remote | `git remote set-url origin 'got::/absolute/path/pointer.json'`; `(cd DIR && got push origin main)` | Writable only through the publisher daemon holding the key. A `follow:` origin is not a push target. |

All content still passes signature and repository checks, sequence monotonicity against `state.json`,
every requested full identity plus SHA-256/size and hybrid proof-layer checks, Git pack/index
validation, `git fsck --strict`,
and an exact signed-ref comparison. Hybrid snapshots bind legacy/full-v2 pairs through the existing
`got.bittorrent.v2` extension; DHT `got/v1` and `got/v2` records are routing hints, not trust anchors.
A locator is untrusted routing input, not a reason to skip verification. Never delete cache state to
bypass a rollback refusal — `--allow-stale` is the explicit, non-destructive opt-in for beacon rollback
and never relaxes integrity or `CheckSequence`.

Freshness has three classes: (1) **integrity/authenticity** failures (equivocation, unsigned or
malformed items, bad ML-DSA signatures/key commitments, equal-sequence different-digest conflicts)
are always fatal and never fall back to cache or pin, even with `--allow-stale`; (2) **beacon sequence
rollback** (beacon item sequence lower than `state.json`'s verified sequence) is refused with a
non-zero exit by default (`beacon sequence rollback`, `dhtx.ErrStaleBeacon`), with `--allow-stale` on
clone/pull/resolve as the explicit opt-in that serves the verified cached snapshot with a stderr
warning; (3) **availability/eclipse** (DHT unreachable, lookup timeout, non-integrity item miss)
uses the last verified local snapshot (`stale but authentic`) with a distinct stderr warning, while
caller cancellation (`context.Canceled`) never falls back.

## Command map

### Publication, transfer, and inspection

| Goal | Command and important controls |
| --- | --- |
| Create a repository/key pair | `got init [--repo PATH] [--branch main] [--bare] [--user "Name <email>"]`; additive on an existing repository and reuses its key. By default auto-starts (or reuses) the local daemon and registers the git dir with it (warns without failing init if registration fails); `--no-daemon` or `GOT_NO_DAEMON=1` skips daemon contact/registration. Does not sign or publish a snapshot. |
| Publish and seed | `got publish [--repo PATH] [--pointer P.json] [--listen ADDR] [--torrent OUT.torrent] [--torrent-version v1|hybrid] [--allow-lfs-pointers]`; every run mints the next sequence. Default v1; hybrid keeps v1 and adds full v2; v2-only is refused. Returns after verified daemon handoff unless foreground/no-daemon mode is selected. Refuses committed Git LFS pointer blobs by default; `--allow-lfs-pointers` publishes pointer stubs with a stderr warning. |
| Re-seed recorded publications | `got serve [--repo PATH] [--pointer P.json] [--listen ADDR]`; does not pack or increment the sequence. |
| Seed a whole cache | `got seed [--cache DIR] [--listen ADDR]`; no checkout required. |
| Clone/update a target | `got clone LOCATOR [DIR] [--allow-stale]`; omit DIR for the signed source directory name. Rerunning on an existing clone fetches the next snapshot. `--allow-stale` opts into verified cache on beacon sequence rollback only and passes `GOT_ALLOW_STALE=1` to `git-remote-got`. |
| Pull without Git | `got pull [REMOTE] [--repo PATH] [--follow] [--merge] [--allow-stale] [--timeout 5m]`; select origin or one named source, or use an explicit locator flag without a remote name. `--allow-stale` serves verified cache on beacon rollback only (never integrity errors). |
| Resolve without checkout changes | `got resolve --pointer P.json`, `--packed gotp1:…`, `--magnet 'magnet:…'`, `--torrent FILE`, or `--id got1…`; add `--allow-stale` to serve the verified cache on beacon sequence rollback (refused non-zero by default). |
| Authenticated push | `(cd DIR && got push [REMOTE] [REFSPEC…] [--force])`. With git on PATH, other arguments pass to canonical `git push`; without git, the built-in engine speaks receive-pack itself (plain refspecs, `--force`, `--repo PATH`). Default policy denies deletes and non-fast-forward updates. |
| Cache inventory/retention | `got cache info [--cache DIR]`; `got cache prune [--keep 2] [--dry-run] [--cache DIR]`. State, the newest mirror, and the torrent database are retained. |
| Version/help | `got version`; `got help`; `got help publish`; `got COMMAND --help`. |

Publish, serve, and seed accept `--chunk-bytes SIZE`, `--max-upload RATE`, `--max-download RATE`,
`--max-peers N`, `--max-total-peers N`, and the alt-speed flags `--alt-speed-upload RATE`,
`--alt-speed-download RATE`, `--alt-speed-start HH:MM`, `--alt-speed-end HH:MM` where shown by
`got help COMMAND`. Sizes/rates accept forms such as `256k` and `2M`.
`--chunk-bytes` defaults to 512 KiB; transfer rates are otherwise unlimited and peer count uses the
torrent library default. `--max-total-peers` is the client-wide peer budget: a publication holds one
torrent per chunk, so `--max-peers` alone multiplies by the chunk count, while `--max-total-peers`
splits one budget across every mounted torrent and re-derives each torrent's share as they are mounted
and dropped. The alt-speed window (`GOT_ALT_SPEED_UPLOAD`, `GOT_ALT_SPEED_DOWNLOAD`,
`GOT_ALT_SPEED_START`, `GOT_ALT_SPEED_END`) reduces both caps between two local times and wraps over
midnight when the end is at or before the start; it is refused unless a reduced cap and both times are
given. These limits do not weaken content verification. Publish/serve/seed also
accept the publisher-only `--relay HOST:PORT`, `--relay-key-file PATH`, `--relay-cert-pin HEX`, and
`--relay-auto` flags (`--relay-key-file` only for a private relay, `--relay-cert-pin` only with
`--relay`, `--relay-auto` incompatible with `--relay*`/`--advertise`/`--no-announce`/`--offline`); consumers reject
those flags.

### Local Git operations without a `git` executable

Use `--repo PATH` from outside a checkout, or run inside it. Go's flag parser does not combine short
flags: use `got commit -a -m "message"`, not `-am`.

| Operation | Commands |
| --- | --- |
| Stage and inspect | `got add [--repo PATH] [--] PATH...`; `got add -A .`; `got status`; `got diff [--cached|--staged] [FROM TO]`; `got show [REV]`. With no path, `got add` stages all changes including deletions. |
| Commit and history | `got commit -m MESSAGE [-a] [--amend] [--allow-empty] [--author "Name <email>"]`; `got log [-n N] [--oneline]`. Name and email independently use explicit author, `GIT_AUTHOR_*`, local config, then global Git config; identity is never invented. |
| Branches/worktree | `got branch [NAME]`; `got branch -d NAME`; `got checkout [-b|-c] [-f] NAME`; `got switch [-c] [-f] NAME`. `-f` discards local changes. |
| Tags/remotes | `got tag [-m MESSAGE] NAME`; `got tag -d NAME`; `got remote`; `got remote add NAME URL`; `got remote set-url NAME URL`; `got remote remove NAME`. |
| Merge/rebase | `got merge REF`; `got rebase [UPSTREAM]`. Merge is whole-file, not line-level. Rebase defaults to the recorded `refs/remotes/origin/<branch>` and linearises replayed merge sides. |

### Daemon lifecycle, repositories, and jobs

Normal init/clone/pull/publish/serve/seed operations automatically start or reuse one per-user daemon.
`--daemon auto|off|local|remote`, `--no-daemon`, `--daemon-endpoint HOST:PORT`, and
`--daemon-state-dir DIR` control that policy on daemon-touching transfer commands. The daemon has no
idle shutdown.

```text
got daemon start [--foreground] [--relay HOST:PORT [--relay-key-file PATH] [--relay-cert-pin HEX]]
got daemon start [--relay-auto]
got daemon start [--metrics-listen HOST:PORT|PORT]
got daemon start [--encryption MODE]
got daemon start [--max-upload RATE --max-download RATE --alt-speed-start HH:MM ...]
got daemon status [--json]
got daemon statistics [--json]
got daemon stop

got daemon limits [--json]
got daemon limits --max-upload RATE [--alt-speed-start HH:MM ...]
got daemon limits --repository REPOSITORY [--max-upload RATE] [--max-download RATE]

got daemon repo add PATH
got daemon repo list [--json]
got daemon repo show REPOSITORY [--json]
got daemon repo remove REPOSITORY
got daemon repo rescan [REPOSITORY]

got daemon jobs list [--json]
got daemon jobs show JOB_ID [--json]
got daemon jobs cancel JOB_ID
got daemon jobs watch JOB_ID
```

`got daemon limits` re-limits a running daemon: the new cap reaches the limiters the torrent client is
already reading, so transfers in flight follow it and no restart is needed. Without flags it prints
the policy in force (configured, plus what is actually in force while an alt-speed window is open).
`--repository REPOSITORY` scopes the change to one repository's own caps, shared by every torrent the
record owns; the caps are stored on the registry record, so they survive a restart. A daemon start
that names no cap reloads the policy saved in `daemon.json`, and one that contradicts the daemon
already running is refused.

Use `repo add` only for a Git repository with `got` records or a cache source, not an arbitrary
directory. `repo remove` unregisters it; it is not a request to delete the checkout. `rescan` refreshes
recorded publications. Job IDs come from `jobs list` or a submitted background operation. `cancel`
requests cancellation; `watch` follows one job; `show` retrieves its current state. Add `--json` only
where the command help lists it, and parse fields rather than matching human-aligned whitespace.

Against a remote endpoint, authorization is default-deny. An ordinary (non-admin) credential may
call only status, statistics, read-only limits, repository list, and job
`list`/`show`/`cancel`/`watch` for jobs that exact account owns — another owner's job and an
unknown job both fail with `no such job` (`NotFound`). `jobs submit` (`pull` or `publish`),
setting `limits`, `repo add`/`remove`/`rescan`, `cache prune`, and pushing through the daemon
(`ReceivePack`) all require a credential provisioned with `--admin`. Local IPC is unrestricted.
Idempotency keys are per user and bound to the request payload: reusing a key with different
arguments is `InvalidArgument`, and failed requests are not replayed from cache.

For remote administration, explicitly configure TLS and Basic authentication on the server:

```text
got daemon start \
  --remote-listen HOST:PORT \
  --remote-tls-cert server-cert.pem \
  --remote-tls-key server-key.pem \
  --remote-basic-file credentials.json \
  [--remote-source-roots /allowed/root] \
  [--remote-public]
```

`--remote-public` is required confirmation for a wildcard bind (`0.0.0.0` or `[::]`) exposed beyond
loopback. Restrict remotely registrable sources with `--remote-source-roots`; separate multiple roots
with the platform path-list separator (`:` on Unix, `;` on Windows). `start` and `stop` always
administer the local host and refuse a selected remote endpoint. The remote listener enforces fixed
bounds: 64 simultaneous TCP connections (extras closed immediately), concurrent TLS 1.3 handshakes
per connection with a 10s deadline cleared on success (established RPCs and streams are not cut off),
64 concurrent streams per connection, 1 MiB max inbound and 16 MiB max outbound gRPC messages (push
packs stream in 64 KiB frames), and panic recovery returning generic `Internal` errors. Reuse one
connection's streams and keep request metadata small rather than opening many TCP connections.

Manage Basic credentials on the host with `got daemon remote user` (local file operation; never
contacts a daemon):

```text
got daemon remote user [add] --file FILE (--user NAME | NAME) [--admin]
got daemon remote user rotate --file FILE (--user NAME | NAME)
got daemon remote user revoke --file FILE (--user NAME | NAME)
got daemon remote user enable --file FILE (--user NAME | NAME)
```

Passwords for `add` and `rotate` come from an echo-free terminal prompt or one stdin line, never a
flag, and are stored only as salted scrypt hashes. `add` (also the default with no subcommand) refuses
an existing user and is the only subcommand accepting `--admin`. `rotate` replaces the password,
sets `enabled=true`, keeps the existing admin role, and refuses a missing user. `revoke` sets
`enabled=false` (keeping the record/hash) and `enable` sets `enabled=true` with the existing password;
neither prompts for a password. All writes are atomic 0600 temp-file + fsync + rename replacements.
A running daemon using that `--remote-basic-file` hot-reloads changes on the next login without a
restart. An invalid or missing file at startup fails startup; after startup, a deleted, corrupt, or
invalid-KDF file fails **closed** (remote logins refused until a valid file is restored, never falling
back to cached credentials, daemon and local IPC keep running). Every record's KDF parameters are
validated at load (`N` power of two in `[16384, 1048576]`, `R` in `[8, 32]`, `P` in `[1, 16]`) and KDF
errors never panic (abusing KDF parameters requires local write access to the credential file).
Unknown and disabled users run one dummy scrypt derivation with identical throttle counting and the
same generic refusal so timing and throttles do not enumerate usernames. Throttling allows 5 failures
per minute per (user, IP) and 50 failures per minute per IP aggregate (decaying each window so shared
NATs recover; success clears only the user budget), with at most 8 concurrent scrypt derivations and
bounded O(1) 4096-entry rings; over-budget attempts fail before scrypt.

Clients select the endpoint and credentials with:

```console
$ export GOT_DAEMON_ENDPOINT=daemon.example:7073
$ export GOT_REMOTE_CA=/path/to/ca.pem          # or --remote-ca-file
$ export GOT_REMOTE_USER=operator               # or --remote-basic-user
$ export GOT_DAEMON_PASSWORD='use-a-secret-channel'
$ got daemon status --json
$ got daemon repo list --json
```

A terminal prompts without echo when a user is configured but no password is supplied. Prefer that
prompt: environment values can be visible to process or service inspection. Never put passwords in
repository files, transcripts, or URLs. Remote fetches still construct and verify a local
mirror; an endpoint does not turn the remote daemon into an unverified file proxy. A remote daemon
used as a seedbox deliberately retains that verified mirror and cache and keeps serving it after
the submitting client exits; submitting that seedbox pull (`jobs submit pull`) requires an
administrator credential over the remote endpoint because it consumes daemon disk/network and
persists a cache registration. This persistent storage role is not the stateless `got-relay` addon.

## Discovery, trackers, and offline operation

`--peer HOST:PORT[,HOST:PORT…]` adds direct byte-source hints; it does not replace the snapshot
locator or supply a missing BEP-44 repository name. `--bootstrap NODES` selects DHT bootstrap nodes.
`--offline` forbids network discovery and uses only supplied hints/cache. `--no-announce` seeds without
DHT or tracker announcements while leaving publication carriers intact. `--local-discovery` / `GOT_LSD=1`
adds BEP 14 local service discovery on `daemon start`: multicast announcements over every interface
(IPv4 only, off by default) let peers on one LAN find each other with no tracker, DHT entry, or hint.
It is LAN-only, applies to got's non-private torrents, and is refused by the loopback and offline
postures; `got daemon status` reports `lsd: on` or `lsd: off`. A peer-less magnet or bare
repository ID cannot work offline unless all necessary routing information is already available.
`--super-seed` / `GOT_SUPER_SEED=1` makes `daemon start` a BEP 16 initial seeder: each peer is
offered one piece at a time and gets the next only after another peer is seen with the offered one,
so a single publisher uploads each piece about once instead of once per consumer. Off by default,
and it is a one-seeder-swarm optimization — with two or three peers it costs throughput, because
consumers wait their turn for a single offered piece. It applies to complete seeds and `got daemon
status` reports `super-seed: on` or `super-seed: off`.
`--blocklist FILE` / `GOT_BLOCKLIST` names a file of addresses the daemon refuses: one entry
per line as an address, a CIDR range, or a PeerGuardian `label:first-last` line (`#`
comments and blank lines ignored). The daemon reads it at start, refuses to start if the
file is missing or malformed (naming the file and line), never dials or accepts a listed
address, and `--blocklist=` clears a saved file. It is separate from the library's own
smart ban: a peer that serves bytes failing a piece hash is banned by address for the life
of the process (client-wide, in memory, cleared on restart), and `got daemon status`
reports those as `banned peer IPs` while `got daemon statistics --json` carries
`banned_peer_ips`.

`--encryption MODE` / `GOT_ENCRYPTION` selects the BitTorrent header obfuscation (MSE/PE) posture:
`prefer` (default) offers an obfuscated handshake first and still serves a plaintext peer, `require`
refuses any peer whose handshake is not obfuscated in both directions, and `disable` offers plaintext
first and never requires obfuscation (the library still falls back to an obfuscated handshake when a
peer will not talk plaintext). It hides the protocol from a passive classifier, not from the peer:
got's artifacts are signed and public either way, so it is traffic shaping, not access control. The
flag exists on `publish`, `serve`, `seed`, `clone`, `pull` and `daemon start`; the daemon saves it in
`daemon.json` as policy, and `got daemon status` reports the effective posture as `encryption: MODE`
(`encryption` in `--json`). A mistyped mode refuses the command naming the three accepted words.

`--metrics-listen HOST:PORT|PORT` / `GOT_METRICS_LISTEN` serves a Prometheus text-format scrape
endpoint at `/metrics`: the verified byte counters, registered and serving repositories, mounted
torrents and active peers, piece progress, DHT and tracker announce gauges, job outcomes, and one
series per mounted torrent labelled by info-hash (`got_daemon_torrent_pieces_complete`,
`got_daemon_torrent_peers`, and friends). Off by default. A bare port, or a host-less `:port`,
binds loopback — metrics describe the machine the daemon runs on unless the operator names
another address — and a wildcard host is refused. Only GET and HEAD exist, `got daemon status`
reports the address actually bound as `metrics: on` or `metrics: off`, and an empty value clears a
saved endpoint.

`got daemon status` also lists each mounted torrent's piece progress and its live peers, and
`got daemon statistics` reports the process-wide piece counters, so the same observability is
reachable without a scraper.

Trackers are availability hints, never trust inputs. Announces use the refreshed/cached/embedded
`ngosang/trackerslist` default unless overridden on resolve, clone, pull, publish, serve, seed, or
daemon start:

- `--tracker URL[,URL…]` supplies one BEP-12 tier; repeat it for multiple tiers. `GOT_TRACKERS` uses
  newlines between tiers.
- `--tracker-list FILE_OR_URL` reads a local file, `file:` URL, or HTTP(S) list. Invalid explicit input
  fails rather than silently selecting public trackers. `GOT_TRACKER_LIST` is the environment form.
- `--no-tracker` / `GOT_NO_TRACKER=1` disables configured and carrier-provided trackers. Publishing
  also strips old announce URLs from reused metainfo. DHT behavior is unchanged.

Use `--offline --no-tracker --listen 127.0.0.1:0` and explicit isolated cache/state directories for
hermetic loopback tests. Such a locator's loopback peer works only on the same machine. For real
sharing, provide a routable listener and any required firewall/NAT configuration.

## Environment reference

Flags take precedence over their corresponding environment settings. Helper processes receive
configuration through the environment because canonical Git cannot pass CLI flags to them.

| Variable | Meaning / default |
| --- | --- |
| `GOT_CACHE` | Verified mirrors, chunks, torrent DB, and tracker cache; `$XDG_CACHE_HOME/got`, else `~/.cache/got`. |
| `GOT_CHUNK_BYTES` | Target chunk size; 512 KiB. |
| `GOT_MAX_UPLOAD`, `GOT_MAX_DOWNLOAD` | Send/receive byte-rate caps, e.g. `500k`, `2M`; unlimited. |
| `GOT_MAX_PEERS` | Established connections per torrent; library default. |
| `GOT_MAX_TOTAL_PEERS` | Established connections for the whole client, split evenly across the mounted torrents; unlimited. |
| `GOT_DHT` | `on`/`off` name and peer discovery; `on`. |
| `GOT_DHT_BOOTSTRAP` | Comma-separated DHT bootstrap nodes; public routers. |
| `GOT_DHT_LISTEN` | DHT UDP bind address; empty/all interfaces. |
| `GOT_DHT_ITEM_REFRESH` | Positive Go duration for the daemon's signed DHT name-item and peer-hint refresh cadence (default `45m`; invalid or non-positive values ignored). Affects future puts only — already-published peer-hint items are never overwritten with empty peer lists. |
| `GOT_LSD` | `1` enables BEP 14 multicast local discovery for `daemon start` (`--local-discovery`); unset/off. LAN-only, non-private torrents only. |
| `GOT_SUPER_SEED` | `1` makes `daemon start` a BEP 16 initial seeder (`--super-seed`): each peer is offered one piece at a time, so one publisher uploads each piece about once. Unset/off; it is a one-seeder-swarm optimization and costs throughput with few peers. |
| `GOT_BLOCKLIST` | File of addresses and ranges `daemon start` refuses to dial or accept (`--blocklist`): an address, a CIDR range, or a PeerGuardian `label:first-last` line per line. Unset; an empty value clears a saved blocklist, and a malformed file refuses the start. |
| `GOT_METRICS_LISTEN` | Bind the Prometheus text-format scrape endpoint at `/metrics` (`--metrics-listen`): a port or `:port` binds loopback, a wildcard host is refused. Unset/off; an empty value clears a saved endpoint. |
| `GOT_ENCRYPTION` | BitTorrent header obfuscation posture (`--encryption`): `prefer` (default, obfuscate first, still serve plaintext peers), `require` (refuse a peer whose handshake is not obfuscated), or `disable` (plaintext first, never require obfuscation). Unset means `prefer`; a mistyped value is refused. |
| `GOT_PEERS` | Comma-separated direct peer hints merged with discovered peers for both snapshot and chunk transfers; `--peer` sets it. No version-specific consumer setting exists; default none. |
| `GOT_ALLOW_STALE` | `1` lets `git-remote-got` serve the verified cached snapshot on beacon sequence rollback (never on integrity errors; `state.json` `CheckSequence` still enforced). `got clone --allow-stale` sets it automatically for the helper; clone, pull, and resolve themselves take `--allow-stale`. |
| `GOT_RELAY` | Publisher-only got-relay endpoint `HOST:PORT`; unset/direct. |
| `GOT_RELAY_KEY_FILE` | Owner-only 32-byte publisher key path for a private relay, paired with `GOT_RELAY`; never a consumer setting or logged value. |
| `GOT_RELAY_AUTO` | Publisher-only opt-in (`1`/`true`/`yes`/`on` case-insensitive) to unpinned public keyless relays from the DHT relay directory; unset/off. On `daemon start` first start it seeds `relayAuto`, on later starts omission reloads saved `daemon.json` (use `--relay-auto=false` or `--relay=` to disable); on foreground `publish`/`serve`/`seed` a truthy value applies unless overridden with `GOT_RELAY_AUTO=0`. Never on consumers. |
| `GOT_NO_GIT` | `1` forbids canonical Git subprocesses and forces built-in engine/clone/push paths; Git-only operations refuse. Set it on each existing daemon that must also avoid Git. |
| `GOT_NO_TRACKER` | `1` disables all configured and carried trackers; unset. |
| `GOT_TRACKERS`, `GOT_TRACKER_LIST` | Explicit announce tiers or a tracker-list file/URL; refreshed public default. |
| `GOT_DAEMON` | Daemon policy `auto`, `off`, `local`, or `remote`; `auto`. |
| `GOT_NO_DAEMON` | `1` bypasses starting/contacting a daemon; push then refuses. Explicit local daemon policy can override inherited bypass settings. |
| `GOT_DAEMON_STATE_DIR` | Isolates daemon registry, socket, logs, and profile; `$XDG_STATE_HOME/got`, else `~/.local/state/got`. |
| `GOT_DAEMON_ENDPOINT` | Remote daemon `host:port` for administration/push; none. Direct helper fetches refuse it. |
| `GOT_REMOTE_LISTEN` | Environment source for the opt-in remote-control bind; unset/local IPC only. TLS/auth flags remain mandatory. |
| `GOT_REMOTE_CA` | CA PEM used to authenticate a remote daemon; system roots. |
| `GOT_REMOTE_USER` | Remote Basic-auth user; none. |
| `GOT_DAEMON_PASSWORD` | Remote Basic-auth password; otherwise an echo-free terminal prompt when applicable. |
| `GOT_FETCH_TIMEOUT` | Go duration such as `90s`, `10m`, or `1h30m` (plain seconds accepted); bounds helper fetch and a pull without `--timeout`. Helper default is 10 minutes. |
| `GOT_VERBOSE` | Helper/process verbosity 0–3; normally inherited from `-v` flags rather than set manually. |
| `GOT_DEBUG` | `1` restores torrent-library debug logging without explicit verbosity; unset. |

## Reading output and proving a result

`got publish`/`got serve` print `beacon`, `sequence`, `packed`, `chunks`, `infohash`, `magnet`,
`pointer`, `seeders`, and one `tracker` line per configured announce URL. The `beacon` line is what a new
consumer needs; it contains the stable, unique public `got1` repository key. `packed` pins one sequence instead.
`sequence` must increase for changed source; `seeders` must be dialable by the intended consumer. `infohash` is
the snapshot torrent's hash, while `chunks` reports total/new/already-staged counts. Daemon status
adds `relayEndpoint`, `relayConnected`, and `relayRegisteredHashes` (currently ready idle routes)
without exposing the key file contents (`relayCertPin` is a non-secret public fingerprint persisted in
policy, never printed by status). `got serve` can also print
`publications` when old pinned sequences are available again. During serving, `upload <info-hash> <bytes>`
reports growing verified upload totals as peer activity occurs.

Publish/serve prints `preparing publication` and then each actual current phase (`resolving trackers`,
`packing repository`, verification, seeding, and pointer writing), with byte counts for real tracker-list downloads.
Clone prints `preparing clone`, real resolution/transfer phases with changing bytes and active-peer counts, then
verification and `clone complete`. Cached artifacts never fabricate network counters. These stderr reports are
progress, not errors or final results. Clone's `Cloning into …` line names the explicit destination or the verified
snapshot's signed source directory name.

`got resolve` reports beacon, sequence, digest, head, refs, artifacts, and `cached`. A nonzero exit
or missing expected head is not success. For a cloned result, also check:

```console
$ git -C DIR fsck --strict --no-dangling --no-progress
$ git -C DIR rev-parse HEAD
$ got daemon status
$ got daemon statistics
$ got cache info
```

State which locator and sequence were tested and whether an independent seeder was running. A cached
clone alone does not demonstrate remote reachability. Reproduce documentation workflows from a source
checkout with:

```console
$ make build
$ make check
$ make e2e
$ work=$(mktemp -d)
$ sh scripts/documentation-quickstart.sh "$work" "$PWD/bin"
$ make site
```

The script's successful final line is `quickstart workflow: PASS`. `make site` must render and validate
every canonical document locally. Do not claim a gate passed unless it was actually run.

For checkout work, `make tools` installs the pinned lint/protobuf tools, `make test` runs unit tests,
`make cross` compiles all six release targets and vets Windows, and `make check` is the complete
pre-commit gate. Optional real-environment checks are `make e2e-network` (LAN/container),
`make e2e-nat` (privileged Docker network namespaces), and `make e2e-interop` (aria2c); read their
prerequisites before running them. Releases are annotated `vX.Y.Z` tags on `main`, not a
`make release` command: only tag and push after the required gates pass, then let
`.github/workflows/release.yml`
re-run its gates, stamp binaries, package archives, and publish checksums.

## Failure modes and remedies

| Symptom | Meaning / action |
| --- | --- |
| `flag provided but not defined: -am` | Use separate Go flags: `got commit -a -m "message"`. |
| `git-remote-got` not found | Install both executables; put the helper beside `got` or on `PATH`. |
| DHT item/name not found | A bare `got1` identity or peer-less magnet needs discovery. Enable `GOT_DHT=on`, configure `GOT_DHT_BOOTSTRAP`, or use a pointer/packed link/magnet with a live peer. `--peer` alone cannot name a repository. |
| DHT announcement warning after publish | The signed snapshot is staged and seeded; only name discovery failed. Use the printed packed/magnet/pointer locator, fix bootstrap reachability, or use `--offline` intentionally for a hint-only test. A bare stable key cannot resolve while its DHT item is unavailable. |
| No peers / artifact transfer timeout | Nobody reachable served the bytes. Publisher recovery is `got serve`; cache recovery is `got seed`. Add a current `--peer`; for a packed pin, ask for its fresh `packed` line. Raise `GOT_FETCH_TIMEOUT` only for a legitimate slow transfer. |
| No peers and no discovery source | The locator had no usable peer hint and discovery was disabled. Drop `--offline`, add `--peer`, or use a locator with swarm hints. |
| `invalid packed link` | The `gotp1:` token was truncated/edited. Ask for the entire `packed` line again; never substitute an ellipsis. |
| Wildcard peer `0.0.0.0` is not dialable | The publisher advertised a bind address, not a routable host. It must publish with a reachable listener/address. |
| Snapshot is for a different repository | The supplied `--id got1…` expectation does not match the signed repository; do not bypass it. |
| Rollback/sequence refusal | Cache state already verified a newer sequence: either `CheckSequence` refused applying an older or equal-sequence-different-digest snapshot to `state.json` (always fatal), or a DHT beacon served a lower sequence than verified (`beacon sequence rollback` / `ErrStaleBeacon`, non-zero exit by default). Preserve `state.json` and investigate the stale publication; never delete `state.json` as a fix. If the operator explicitly chooses to use the already-verified cached snapshot for a beacon rollback, rerun with `--allow-stale` (or `GOT_ALLOW_STALE=1` for `git-remote-got`); it never bypasses equivocation, unsigned items, or bad signatures. DHT unavailability instead warns `beacon unavailable (...); using last verified local snapshot sequence N (stale but authentic)` automatically. |
| Follow integrity refusal (`follow newest beacon failed integrity check`) | The newest beacon under a `follow:` origin failed an integrity check; got never falls back to the pin on integrity errors. Compare the publisher's sequence/digest out of band and investigate equivocation or a compromised/forged beacon; do not try to force a pin fallback. |
| `got publish` output target refusal (`... output target ... is a directory` or preflight error) | `--pointer` and `--torrent` must be file paths (missing parent directories are created); choose file paths and re-run. Preflight runs before packing/seeding, commits run `.torrent` then pointer then `state.json` last with rollback, so a failed publish leaves `state.json` and `pointer.json` unchanged. |
| `publish refused: repository contains Git LFS pointer blobs that got does not transfer` | Committed LFS v1 pointer blobs are reachable from published refs and their LFS payloads are never transferred by got. Fetch LFS objects outside got, or run `got publish --allow-lfs-pointers` to publish pointer stubs explicitly (warns on stderr; clones get pointer files, not LFS payloads). Daemon auto-publish and push keep refusing LFS pointers on later updates. |
| Divergent pull | Choose `got rebase` or `got pull --merge`; the fetched tip is recorded under `refs/remotes/REMOTE/` (`origin` by default; name the ref for `got rebase refs/remotes/NAME/<branch>`). |
| Pull refused: tag points inside another remote's history | Two beacons published one tag name with different targets. Keep the current tag or drop it with `got tag -d NAME` and pull again; no ref was written. |
| `got remote add` refuses the name | Same rules as git: not empty, `.`, `..`, a leading `-`, or an invalid ref namespace. `got pull NAME` refuses such a hand-edited name before resolving anything. |
| Key requires mode `0600` | On Unix, restrict `.git/got/keys/repository.mldsa87.pem` or the configured got-relay key file with `chmod 600`; never weaken key handling. |
| Relay endpoint/key pair is refused | Give `--relay` a dialable `HOST:PORT` and remove `--advertise`. Add `--relay-key-file` only when that relay is private; a key path or `--relay-cert-pin` without `--relay` is refused. Pin must be 64 hex chars (optional `sha256:`) or a comma-separated list with no empty entries. Check key permissions and `got daemon status`; never pass relay credentials or pins to a consumer. |
| `relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin` or `relay-auto cannot be combined with --advertise` | `--relay-auto` replaces an explicit relay, not complements it. Drop `--relay`/`GOT_RELAY`, `--relay-key-file`/`GOT_RELAY_KEY_FILE`, `--relay-cert-pin`/`GOT_RELAY_CERT_PIN`, or `--advertise`/`GOT_ADVERTISE` to use auto-relay, or drop `--relay-auto` to keep the named/pinned relay or manual advertise pin. |
| `relay-auto cannot be used with the loopback profile` | `--profile loopback` has loopback-only listeners and DHT off (checked before the offline refusal). Use `--profile internet` (or omit `--profile`) for `--relay-auto`, or drop `--relay-auto`. |
| `relay-auto requires the DHT (incompatible with --offline)` | Auto-discovery looks up relays on the DHT. Remove `--offline` or set `GOT_DHT=on` (daemon `DHT` policy on), or drop `--relay-auto`/`GOT_RELAY_AUTO` (`GOT_RELAY_AUTO=0` on foreground runs). |
| `relay-auto cannot be combined with --no-announce` (or `relay-auto requires a public listener` from library `OpenPeer`) | Auto-advertising through a relay conflicts with suppressing peer announces or a non-public listener. Remove `--no-announce`/`--announce=false` on CLI commands, or drop `--relay-auto`; in Go pass `NoAnnounce: false` and `Public: true`, or `RelayAuto: false`. |
| `explicit relay disable cannot be combined with --relay-auto` (or `explicit relay disable cannot be combined with an endpoint, key file, or cert pin`) | `--relay=` already clears endpoint, key file, pin, and saved `relayAuto` to direct-only. Run `--relay=` alone on a stopped daemon (or with `--relay-auto=false`), and omit `--relay=` when enabling `--relay-auto=true`. |
| Running daemon mismatch containing `relay auto is off but this request enables it`, `relay auto is on but this request disables it`, `relay auto is on but this request names a relay endpoint`, or `relay is configured but this request names --relay=` (inside `running daemon uses ...; ...; stop it with 'got daemon stop' and start it again`) | A running daemon never switches network policy silently, and `got publish` local handoff keeps foreground seeding when registration mismatches. Run `got daemon stop`, then `got daemon start` with the desired `--relay-auto`, `--relay-auto=false`, `--relay HOST:PORT`, or `--relay=` policy. |
| `relay certificate pin mismatch` | Publisher's `--relay-cert-pin`/`GOT_RELAY_CERT_PIN` does not match the relay's current leaf certificate SHA-256, and the handshake is aborted before key proof. Default `got-relay` creates a fresh ephemeral cert on each start, so recompute the pin from the running relay and restart the publisher daemon with the updated pin (use `--relay-cert-pin=` to clear a saved pin). |
| `relayRouteConflicts` in `daemon status` or `got-relay route conflict` in logs/`gotrelay` errors | Another publisher session holds that infohash on this relay (exclusive ownership default). Verified data still seeds/serves over direct paths, relay hint is withheld while conflicted, and routes auto-recover (1s–30s backoff) once the holder disconnects. Check who else registers that hash on a public relay, or start `got-relay -allow-shared-routes` only for intentional community co-seeding. Distinct from `ambiguous got-relay route` (one local `Peer` mapping two distinct identities to one route hash). |
| Push needs a running/registered daemon | Run `got daemon start`, inspect `got daemon repo list`, and use the daemon host holding the signing key. `GOT_NO_DAEMON=1` intentionally disables this path. |
| Remote is read-only | Expected for a stranger or a daemon without the writable registration/key. Publish a separate fork identity instead of bypassing authentication. |
| Push needs the repository's own pointer | Set `origin` to `got::/absolute/path/pointer.json`; a `follow:` origin is for reading. |
| `receive-pack requires canonical git; this host has only the built-in engine` | The publisher daemon host lacks usable canonical Git 2.40+ (missing, too old, or `GOT_NO_GIT=1` on the daemon). Install/upgrade Git 2.40+ on the daemon host and restart that daemon without `GOT_NO_GIT`. The `got push` client does not need Git — it uses its built-in receive-pack client when git is absent; only plain `git push` needs git on the client too. |
| Daemon repo add rejects a path | Register only a repository with `got` records or a cache source. Check existing registrations with `got daemon repo list`. |
| Windows cannot access `.torrent.db` | Another `got` process still holds the cache. Let it exit; do not delete the database. |

## Deeper documentation

- [Concepts and verification](../../docs/concepts.md)
- [Publisher and seeding guide](../../docs/seeding.md)
- [Stateless relay and persistent seedbox guide](../../docs/relay.md)
- [Plain Git and push guide](../../docs/git.md)
- [Platform support](../../docs/platforms.md)
- [Production readiness](../../docs/production-readiness.md)
- [Architecture decisions](../../docs/decisions.md)

Retired plans live in the repository's `docs/archive/` for provenance. Follow the current binary help
and the rules above, never a superseded authentication or locator design.
