# Production readiness: support boundaries

`got` does what it claims in the small: publish, verify, clone, update, over a real network. This
page is the other half — the support boundaries. It records what a production audit examined, what
it found and fixed (each finding tracked as a GitHub issue), and what remains unproven.

Read it as an audit, not a roadmap. An item leaves the findings table when its acceptance test
exists and the issue is closed; today, every finding in the table is **fixed** and covered by a
test that runs in `make check` or `make e2e`.

## How this was audited

The audit drove the tool the way a user would, with the publisher and the consumer on separate
network stacks:

- `make e2e-network` — publish here, clone from a Linux container over the LAN
  ([`platforms.md`](platforms.md));
- five sequential publications of a fixture repository, measuring the consumer cache after each
  (`GOT_CACHE` fresh), to see what an update really costs;
- one-line publication against this repository, to see incremental chunking at realistic size;
- `lsof` on a running seeder, to see which sockets it opens and keeps;
- a clone from a pointer file followed by pulls, to see whether a pointer clone can move forward.

Where a claim needed code instead of a run, the file and function are named. Nothing here is a
guess about intent; each finding states the command, the output, and the consequence.

## Findings, worst first

| # | Finding | Blast radius | Issue | Status |
| --- | --- | --- | --- | --- |
| 1 | A clone from a **pointer file** can never be updated: `origin` is the pointer path, and a pointer pins one publication | A shared pointer is a dead end for updates — one of the five locators had no update path | [#8](https://github.com/pijalu/got/issues/8) | **fixed** |
| 2 | The **cache is never pruned**: every verified sequence's snapshot and chunk packs stay forever | Subscribers' disks grow with publication count, not repository size (132 KB → 4.3 MB in four pulls) | [#9](https://github.com/pijalu/got/issues/9) | **fixed** |
| 3 | A **successful clone prints library warnings** to stderr | Users cannot tell noise from failure; every clone of a healthy publication looks broken | [#13](https://github.com/pijalu/got/issues/13) | **fixed** |
| 4 | A seeder cannot **cap upload, download or peer count** | The tool cannot be left running on a shared or metered connection | [#10](https://github.com/pijalu/got/issues/10) | **fixed** |
| 5 | Small repositories **re-transfer in full** on every publication; chunk sizing is not configurable | Every update costs the whole repository for projects under one chunk | [#11](https://github.com/pijalu/got/issues/11) | **fixed** |
| 6 | A seeder **dials its own public address**, keeping dead sockets in `SYN_SENT` | Wasted sockets and retries, noisy logs, slower peer discovery | [#12](https://github.com/pijalu/got/issues/12) | **fixed** |
| 7 | A consumer arriving at a **seeder that is at its peer cap waits forever** instead of queueing | A capped seeder turns "busy" into "unreachable" for everyone who arrives later | [#17](https://github.com/pijalu/got/issues/17) | **fixed** |
| 8 | `got cache prune` did not **coordinate with a running daemon**: the engine held no cache lock and the wired `PruneCacheLocal` had no CLI caller | Prune deleted packs the daemon was serving; its statistics kept counting them and consumers starved — or, on Windows, prune failed outright | [#38](https://github.com/pijalu/got/issues/38) | **fixed** |

## What was fixed, and what proves it

Each fix ships with the acceptance test that gates it. Re-run the named test to see the property
hold today.

| # | Current behaviour | Proof |
| --- | --- | --- |
| 1 | A pointer clone records `got::follow:<pointer>`: newest publication first, the pinned file as the fallback — the same shape magnet and packed clones use | `TestE2EPullFromAPointerOriginFollowsToo` (publishes twice, asserts the pull lands the update), `TestFollowWrapsAPointerFile` |
| 2 | `got cache prune [--keep N] [--dry-run]` keeps the newest N snapshots, every snapshot at or above the state record's sequence, and every pack a retained snapshot references; never touches the rollback guard, the newest mirror, or the torrent database | `TestE2ECachePruneBoundsARealCache` (end to end), `internal/cache.TestPruneKeepsTheRollbackGuard` |
| 3 | Libraries report at Error by default; `GOT_DEBUG=1` hands them the process logger back. A healthy clone prints no library noise | `TestE2ECloneIsQuietOnSuccess`, `internal/logx.TestDebugSwitchRestoresLibraryLogging` |
| 4 | `--max-upload`, `--max-download`, `--max-peers` on `publish`/`serve`/`seed` (env: `GOT_MAX_*`); the seeder header reports `limits upload 500k/s, peers 20/torrent` | measured 512 KB at a 128k/s cap: 3.94 s vs 6 ms uncapped; limits installed per direction by `torrentx.Limits` |
| 5 | `--chunk-bytes` / `GOT_CHUNK_BYTES` (default 512 KB) bounds what an update costs: on a five-commit fixture, a 64 KB target rebuilds 1 of 5 chunks; this repository plans 13 chunks, a one-line commit rebuilds 1 | `TestE2EChunkBytesBoundsWhatAnUpdateCosts`, `TestE2EChunkBytesFlagIsHonoured` |
| 6 | One discovery owner (`internal/dhtx`); the torrent client's own DHT is off, PEX stays on, and `swarm.FilterSelf` drops this node's own addresses before any hint, DHT answer or PEX message is dialled | measured: zero outbound connections to the node's own address; `internal/torrentx.PublicConfig` sets `NoDHT` |
| 7 | A consumer arriving at a full seeder queues and retries (`reofferWhileStarved`) instead of giving up | `TestE2ESwarmServesManyLeechersAtOnce`: 24 consumers, 3 seeders, 3-peer cap — every clone verified, peak concurrency within the cap |
| 8 | `got cache prune` resolves daemon policy like the transfer commands: the daemon releases the exact selected cache root, prunes exclusively, rescans, resumes seeding; a failed RPC is fatal rather than an unsafe direct fallback | `TestE2ECachePruneCoordinatesWithRunningDaemon` (3 real publications, running daemon, dry-run stability, stale-advertisement check, fresh clone, `git fsck`) |

## What is already production-shaped

Worth stating so the list above is not mistaken for "nothing works":

- **Verification is ordered and tested**: signature, then repo/format, then sequence, then chunk
  digest, then `index-pack` + `fsck`, then refs against the signed map
  (`internal/fetch/fetch.go`), with rollback and equal-sequence conflicts fatal.
- **Crash safety on the publish path**: staging happens in scratch directories with atomic writes
  (`internal/publish/stage.go`, `internal/fsx`), and a failed publication does not advance state
  (`internal/publish/publish_test.go`).
- **Interruption is handled**: every command that touches the network runs under
  `signal.NotifyContext` and exits with a status.
- **Concurrency on the cache is guarded**: `internal/fetch/lock_{unix,windows}.go` takes an exclusive
  lock per cache.
- **The result is plain Git**: a verified bare mirror the user can read with `git` alone, which is the
  strongest durability property the project has.
- **A real network path exists and is proven**: `make e2e-network` clones over the LAN from a different
  kernel, with the announcement and listen behaviour asserted, not assumed. NAT traversal, UPnP port
  mapping and third-party client interop are measured
  ([`platforms.md`](platforms.md)), and swarm concurrency is asserted by a test that runs inside
  `make e2e`.
- **Availability roles have separate proofs**: a full remote daemon persists and serves its verified
  cache after the submitting client exits; the optional `got-proxy` relays real proxy-only publication
  and daemon transfers with no repository store. Resource bounds, authentication, reconnect, half-close,
  one-session route accounting, HEAD, and content are covered by focused/race/e2e tests. See
  [`proxy.md`](proxy.md).

## Hybrid publication evidence

The optional `--torrent-version=hybrid` path has focused real-transfer evidence, separate from the
longer-running v1 defaults:

- shared legacy/dual/v2-only locator contracts fetch the same exact artifact; legacy locators learn the
  stronger identity from exact BEP-9 metadata without bypassing the full signature/digest/ref checks;
- `TestHybridBeaconOnlyResolveAndFetch` completes private real-UDP discovery and a verified hybrid fetch
  with no peer hints, including signed dual-record selection and legacy fallback cases;
- two hybrid artifacts register four routes on one authenticated publisher TCP session, with concurrent
  consumers, capacity/ambiguity refusal, drop/re-hold, reconnect, shutdown, and no proxy repository files;
- `TestE2ERemoteDaemonPullJobPersistsAndServes` runs both v1 and hybrid, persists exact snapshot/chunk
  metainfo and the mirror, then completes a fresh magnet clone after the original publisher stops;
- `make check` covers unit/integration tests, static analysis, all six build targets, documentation and
  site validation; focused race suites and the daemon race package are also green.

These prove implementation behavior in local/private topologies. They do **not** prove a third-party
client's BEP-52 implementation, Internet scale, or the required fresh current-main macOS-to-Segfault
beacon-only public clone. See [hybrid publications](bittorrent-v2.md) for operator behavior.

## What remains unproven

Stated precisely instead of as a category:

- **Real-internet scale**: thousands of peers across networks has not been run.
- **Public hybrid/proxy reachability and capacity**: all hybrid and proxy transfers so far are local or
  private. No fresh current-main hybrid publication has crossed a mutually reachable public route from
  macOS to Segfault using only its beacon, fresh HOME/cache, and HEAD/content assertions; no deployed
  public proxy has done so either. The default connection/stream limits have not been sized by an
  Internet load test. A loopback, LAN, private-DHT, or seedbox clone is not a substitute.
- **Carrier-grade or symmetric NATs**: direct traversal is proven through a forwarding router and
  UPnP tests, not by making a CGNAT listener publicly reachable. A publisher may instead use a
  genuinely public `got-proxy` or a persistent remote-daemon seedbox; those choices improve
  availability, never repository authority.
- **Magnet/DHT-only clients in a public swarm**: third-party clients are proven over the tracker
  path (`make e2e-interop`), not by discovering the seeder through the DHT alone.

Two things are deliberately out of scope, because they are scope and not defects: **anonymous
writes** (writes exist and are keyed — `got push` authenticates with the repository's signing key,
[`git.md`](git.md) — so what stays out of scope is a write that needs no key) and **private
repositories** (BitTorrent has no access control; publishing is public, which
[`seeding.md`](seeding.md#advanced-read-only-guarantees-and-the-security-model) states). Webseeds
stay out for the same reason scope beats defect: nobody has to run one. A tracker is supported
rather than mandatory: a refreshed public list is the default, explicit lists and `--no-tracker`
are supported, and nobody has to run a tracker server ([`plan/tracker.md`](plan/tracker.md)).

## Related documents

- [`platforms.md`](platforms.md) — what runs where, and the cross-machine clone proof.
- [`seeding.md`](seeding.md) — the publisher guide: commands, sharing, troubleshooting, security.
- [`proxy.md`](proxy.md) — stateless publisher exits, persistent remote seedboxes, and their limits.
- [`concepts.md`](concepts.md) — snapshots, chunks, cache layout, verification order.
- [`decentralization.md`](decentralization.md) — the no-server model and its threat model.
