# Troubleshooting

Start with the symptom below. Commands run inside the relevant checkout unless they inspect the
cache or daemon. The [command reference](reference.md) links to authoritative flag help; the
[publishing guide](seeding.md) covers explicit network and daemon controls.

## A command cannot find the repository

Enter the checkout or one of its subdirectories, then retry. Use `--repo PATH` only when deliberately
operating on a checkout from elsewhere. With no explicit destination, `got clone` prints and uses the verified
snapshot's signed source directory name. Enter that reported directory, or pass an explicit `DIRECTORY` to clone.

## Committing asks for an identity

Set `user.name` and `user.email` in repository-local or global Git config. got resolves each value
from an explicit author, `GIT_AUTHOR_NAME` / `GIT_AUTHOR_EMAIL`, local config, then global config.
`got init --user "Name <email>"` is an optional local override, not a requirement for every clone.

## A beacon or packed link is invalid

For the normal workflow, ask the publisher for the complete `beacon got1…` line and copy the unchanged
key into `got clone` without the word `beacon`. For an immutable pin or offline transfer, use the
separate `packed gotp1:…`
line instead. Do not include the field name, truncate the token, or paste the documentary ellipsis
`…`. Inspect a packed token with `got resolve --packed`.

## Clone or pull cannot find peers

Keep the publisher's foreground `got publish` process running, or ask the publisher to run `got serve`.
The stable `beacon got1…` key remains unchanged; if you deliberately use packed pins, ask for the
fresh `packed` line for the desired sequence. Check that the printed seeder address is reachable from
the consumer. Transfer errors distinguish `announced`, `discovered`, `dial requested`, and `connected`
addresses. Dial requested is not a successful connection. `private-only` hints require publisher-side
port forwarding and, when automatic router mapping is unavailable, `--advertise` or `GOT_ADVERTISE`.
A loopback address works only on the same machine. For an isolated direct test, advanced
`--peer HOST:PORT`, `--listen`, `--offline`, and `--no-tracker` controls are documented in the
[publishing guide](seeding.md).

A bare `got1` beacon or a peer-less magnet needs discovery. Do not use `--offline` unless the
locator and cache already contain all required routing information. No locator can retrieve bytes
when nobody reachable seeds them.

If the publisher sits behind NAT or CGNAT where router port mapping fails, give it a public exit
on the publisher side: `--relay HOST:PORT` for a named relay you trust, or `--relay-auto` (or
`GOT_RELAY_AUTO=1` on foreground commands) for explicit opt-in to unpinned public keyless relays
from Got's DHT relay directory. Consumers never set relay flags. Relay endpoints reach consumers
through signed BEP-44 peer-hint items, pointer, magnet, or `packed` hints — BEP-5 `get_peers` on a
torrent infohash can carry undialable (NAT IP, TCP port) pairs for NAT-blocked publishers (open
issue #196; see [Relay exits and public relay discovery](relay.md)). On a publisher daemon, check
`got daemon status` for a non-empty `relayEndpoint`, `relayConnected` true, and
`relayRegisteredHashes` above zero (a zero route count with `relayConnected` true means routes are
claimed or in retry backoff, not permanently broken).

## Beacon sequence rollback is refused

`beacon sequence rollback: beacon sequence <got> is older than verified sequence <want>; pass --allow-stale
to use the cached verified snapshot` means the DHT beacon named an older sequence than your verified
`state.json`. Resolve, pull, and clone exit non-zero rather than silently serving cached bytes.

Verify the publisher's sequence out of band. If you deliberately accept the already-verified local
snapshot, rerun with `--allow-stale` (clone also passes it to `git-remote-got` via
`GOT_ALLOW_STALE=1`; `GOT_ALLOW_STALE=1` likewise applies to direct `git fetch`/`git clone` through
the helper). Never delete `state.json`: `--allow-stale` serves the cached snapshot at the verified
sequence and keeps `CheckSequence` enforced.

Integrity failures (equivocation, unsigned items, bad signatures or key commitments, equal-sequence
conflicts) are always fatal and never use cache or `follow:` pin fallback, even with `--allow-stale`.
DHT unavailability instead warns `beacon unavailable (…); using last verified local snapshot
sequence <n> (stale but authentic)` and answers from the verified cache automatically. See
[Freshness policy](concepts.md#freshness-policy).

## Pull reports divergence

The fetched tip is recorded under `refs/remotes/REMOTE/` (`origin` by default); local commits remain
intact. Run `got rebase`, or `got rebase refs/remotes/REMOTE/<branch>` for a named source, to replay
local commits, or `got pull --merge` / `got pull REMOTE --merge` to retain both histories. Rebase creates
new local commit IDs. Neither remedy grants publish permission for the upstream repository.

## Pull is refused over a tag

`<tag-ref> points at … inside the … remote's history; a pull from "…" must not move it`. Two beacons
in one checkout published the same tag name with different targets, and the selected one would have
overwritten the tag the other signed. Tags share one namespace, so got refuses before writing any ref.
Decide which target the name should carry: keep the current one and do not pull that tag, or drop the
local tag with `got tag -d NAME` and pull again so the selected beacon's target is recorded. Nothing
else in the checkout changed.

## Pull over an ordinary Git URL needs git

`pull <remote>: its URL is an ordinary Git remote, which needs git on PATH`. The remote's URL is an
`https://`, `ssh://` or `file://` address rather than a beacon, so the transfer is canonical Git's own
`git fetch --prune`; credentials, ssh configuration and proxies behave as they do for any fetch. Install
Git, or point the remote at a got beacon with `got remote set-url NAME got::<locator>` — the beacon
path is the one that works without a `git` binary.

## Push is refused

A read-only refusal is expected for a consumer without the publisher's ML-DSA-87 private key.
Authenticated push requires canonical Git 2.40+ on the publisher daemon host and a running publisher
daemon registered with the key-holding source. On the pushing client, `got push` works without Git via
its built-in receive-pack engine (plain `git push` to `got::` needs Git 2.40+ and `git-remote-got` on
the client). Follow the [authenticated push guide](quickstart/push.md); do not run `got init`
in a consumer to bypass authentication, because that creates a different repository identity.

A `follow:` origin is for reading. An authorized second publisher checkout needs the repository's
own `got::/absolute/path/pointer.json` push remote. Deletes and non-fast-forward updates are denied by
default.

## Publish or clone reports its current phase

Publish/serve phase lines begin with `preparing publication`; clone begins with `preparing clone` and reports real
resolution, artifact transfer, verification, and checkout work. Artifact transfer includes changing bytes and active
peers; verified cache reuse does not invent network counters. These stderr reports are not errors and do not replace
the final result. If the operation does not finish, use the verbosity controls below and investigate the phase shown.

If clone warns that `git-remote-got` is missing or cannot start, the built-in verified checkout is the intentional
fallback. Install matching `got`/`git-remote-got` binaries only when you also need Git-backed push or plain `git clone
got::…`; `make build`, `make install`, and the module-install command for the helper are the available remedies.

## Need connection or daemon-start detail

Run the same command with `-v` for activity, `-vv` for endpoints and daemon lifecycle detail, or `-vvv`
for trace output:

```console
$ got -vv daemon start
$ got -vv daemon status
$ got -vvv clone 'gotp1:…'
```

Use the complete current packed locator in the last command. A debug start prints the detached child's PID
and startup-log path; the child inherits the selected level. Git remote helpers inherit it too. Normal
stdout stays machine/consumer readable; diagnostics use stderr. Passwords, Basic credentials,
authorization headers, and private keys must never be logged. `GOT_DEBUG=1` is still accepted for
library debug output when no explicit verbosity is selected.

## The daemon or cache looks idle

Run:

```console
$ got daemon status
$ got daemon statistics
$ got daemon jobs list
$ got cache info
```

A running daemon with the expected repository and at least one torrent is the basic healthy state.
Statistics identify each beacon and distinguish `registered only`, `serving`, `disabled`, and `degraded`;
the mounted snapshot/chunk/other breakdown explains why one publication can have several torrents.
`no jobs` means no background work is pending. Zero peers is normal while idle. Verified upload bytes
rise when another peer fetches content. `cached true` from `got resolve` means a verified local copy
answered; it does not prove that a remote publisher is online.

Run `got serve` in the publisher checkout to re-seed recorded publications, or `got seed` to serve
the whole selected cache. `got daemon stop` deliberately stops daemon seeding. Preview retention with
`got cache prune --keep 2 --dry-run` before removing the dry-run flag.

## Relay or automatic relay problems

All relay flags and `GOT_RELAY*` variables belong on the publisher only; consumers accept none of
them. `got-relay -announce` is an explicit public-relay operator opt-in and adds one UDP DHT socket;
without `-announce` a `got-relay` is TCP-only. See the full refusal and mismatch tables in
[Relay exits and public relay discovery](relay.md#refusals-and-exact-substrings) and
[Directory announcement with `-announce`](relay.md#directory-announcement-with--announce-optional-public-relays-only).

| Symptom | Cause and remedy |
| --- | --- |
| `relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin` or `relay-auto cannot be combined with --advertise` | Auto-relay replaces a named relay or manual advertise pin, never complements them. Drop `--relay`/`GOT_RELAY`, `--relay-key-file`/`GOT_RELAY_KEY_FILE`, `--relay-cert-pin`/`GOT_RELAY_CERT_PIN`, or `--advertise`/`GOT_ADVERTISE`, or drop `--relay-auto`. |
| `relay-auto cannot be used with the loopback profile` or `relay-auto requires the DHT (incompatible with --offline)` | Auto-relay requires the internet profile with DHT enabled and peer announcing. Use `--profile internet` (or omit `--profile`), remove `--offline` or set `GOT_DHT=on`, and drop `--relay-auto` if you want offline or loopback-only operation. |
| `relay-auto cannot be combined with --no-announce` | Auto-relay advertises through a relay, so peer announcing must stay on. Remove `--no-announce` or pass `--announce` on foreground commands, or drop `--relay-auto`. |
| `explicit relay disable cannot be combined with --relay-auto` or `explicit relay disable cannot be combined with an endpoint, key file, or cert pin` | `--relay=` on a stopped daemon already clears endpoint, key path, pin, and saved `relayAuto`. Run `--relay=` alone (or with `--relay-auto=false`), and omit `--relay=` when enabling `--relay-auto=true`. |
| Running daemon refuses a start with a relay auto policy mismatch | A running daemon never switches network policy silently, and `got publish` handoff keeps foreground seeding on mismatch. Run `got daemon stop` first, then `got daemon start` with `--relay-auto`, `--relay-auto=false`, `--relay HOST:PORT`, or `--relay=`. |
| `relay certificate pin mismatch` | The relay's leaf certificate changed (default `got-relay` mints a fresh ephemeral certificate on every process start). Recompute the SHA-256 pin of the running relay's certificate and update `--relay-cert-pin`/`GOT_RELAY_CERT_PIN` (or `--relay-cert-pin=` on a stopped daemon to clear it). Auto-discovered `--relay-auto` relays are unpinned and cannot fail with a pin mismatch. |
| `-announce-port requires -announce`, `-announce cannot be combined with -key-file: directory relays must be public`, `-announce cannot announce a loopback-only -listen address`, or `-announce-interval must be positive` | Pass `-announce` for every `-announce-*` sub-flag and use the default interval or a positive one, or drop the sub-flags. Directory relays must be public: remove `-key-file` (and `-keygen`) and listen on a non-loopback address such as `:7443` before announcing. |
| Consumers cannot reach a publisher through relay hints even though `got daemon status` shows a relay | A relay or active man-in-the-middle can stall or blackhole relayed traffic (auto-relay relays are unpinned and unauthenticated by the directory). Per-hash hints require `RouteReady(H)` on live getters, but already-published DHT peer-hint items refresh only on put cadence (and never with an empty peer list), and foreground `publish`/`serve` DHT peer-hint items reuse a cached list between publications (#197). Give consumers a fresh pointer/magnet/packed locator, restart foreground publishing after a relay change, or name a trusted relay with `--relay` plus `--relay-cert-pin`. Integrity is still enforced by SHA-256 chunk digests and ML-DSA-87 snapshot signatures — hints never bypass verification. |

## Verify a completed clone

With Git installed, these checks inspect the checkout rather than merely trusting a successful
transfer message:

```console
$ git status
$ git rev-parse HEAD
$ git fsck --strict --no-dangling --no-progress
```

For deeper protocol and security failures, see [Concepts and security](concepts.md#security-model),
[Git interoperability](git.md), and the [production support boundaries](production-readiness.md).
