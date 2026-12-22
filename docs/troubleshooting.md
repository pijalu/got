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
