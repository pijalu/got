# Reachability implementation plan

Status: proposed, not started. Executes the decisions recorded in
[anacrolix-pin.md](anacrolix-pin.md), [udp-seeding.md](udp-seeding.md), and
[webseeds.md](webseeds.md). **MUST**, **MUST NOT**, **SHOULD**, **MAY** keep their
RFC 2119 meanings. Each phase below is one goal; phases run in the listed order, and a
phase starts only when the previous phase's gate passes.

## 0. What this plan changes, in one table

| Phase | Goal | Value | Risk if wrong | Rollback |
| --- | --- | --- | --- | --- |
| P1 | punch counters in status | makes any punch claim checkable | none (read-only) | revert commit |
| P2 | LSD (BEP 14) opt-in | LAN peers with no tracker, DHT, or hint | announces to the LAN if defaulted on | flag off |
| P3 | super-seeding opt-in | publisher uploads each piece once | worse throughput for a 2-peer swarm | flag off |
| P4 | webseed consumer | swarm-independent fetch path | fetching operator URLs | flag off |
| P5 | webseed publisher | HTTPS origin for the staged artifact | new listener | listener off |
| P6 | punch retry after first PEX | closes the timing window P1 was meant to measure | extra rendezvous messages | revert commit — **closed, not needed: P1 has no counter for the no-eligible-relay class (§7)** |

Dependency: P4 depends on P2's flag plumbing shape (config → `PeerConfig` → status);
P5 depends on P4's provenance rule; P6 MUST NOT start unless P1 data shows timing
misses.

## 1. Ground rules

1. Every phase lands as its own commit set with tests, and each names its gate in the
   commit message.
2. No phase MAY change the verification order ([`../plan.md`](../plan.md) §3.1). Punch
   availability, LSD discovery, webseed reachability, and super-seed policy are
   *availability* inputs; a piece still passes or fails on its hash.
3. Every new capability is default-off except P1, which changes only what is printed.
4. Loopback/test configs stay hermetic: `LoopbackConfig`
   (`internal/torrentx/torrentx.go:71`) MUST NOT gain LSD, webseeds, or punch knobs.
5. A phase that cannot pass its gate is abandoned, not weakened. The gate table in the
   phase is the definition of done.

## 2. P1 — punch counters in status

**Goal.** Print what the library already measures, so punch claims stop being guesses.

**Files.** `internal/torrentx/peer.go` (beside `ActivePeers`, `peer.go:403`),
`internal/transfer/engine.go`, `internal/daemon/server.go` (`Statistics`),
`cmd/got/daemon_statistics.go`, `proto/gotd/v1/daemon.proto` (`StatisticsReply`,
fields near `active_peers = 5`).

**Steps.**
1. Add `Peer.PunchStats()` returning the library's `ClientStats` holepunch gauges:
   `NumPeersUndialableWithoutHolepunch`,
   `NumPeersUndialableWithoutHolepunchDialedAfterHolepunchConnect`,
   `NumPeersDialableOnlyAfterHolepunch`,
   `NumPeersDialedSuccessfullyAfterHolepunchConnect`,
   `NumPeersProbablyOnlyConnectedDueToHolepunch` (`client-stats.go:31-42` in the
   pinned lib). Two corrections to the first draft of this phase, both from the
   pinned source: the counters live on `ClientStats`, not `TorrentStats`, so they are
   client-wide and `PunchStats` takes no info-hash; and there is no
   `NumPeersSuccessfullyHolepunched` — the success gauges are the Dialed/Connected
   pairs above. Name them as counters in Go, never as booleans.
2. Surface them as new `StatisticsReply` fields (no renames), and print one human line
   only when a value is non-zero: the JSON shapes always carry a `punch` block with
   the zeroes, so "nothing happened" stays observable without changing ordinary
   output.
3. Tests: a peer with no client and a loopback peer both report zeroes without
   panicking; a table test covers the human formatting function and both JSON shapes
   (the `punch` block is nested, so aggregate keys scripts already read are
   untouched).

**Gate H1.** `go test ./internal/torrentx/... -run 'Punch|Status'` and
`go test ./cmd/got/... -run 'Punch|Statistics'` pass, and a loopback run reports the
counters as `0` in the JSON `punch` block rather than omitting it.

**Status: done.** Counters are wired end to end; no library capability is enabled.
No loopback or LAN run has produced a non-zero counter yet, so the punch evidence P6
needs does not exist until a run crosses two NATs.

**Rollback.** Revert; nothing was enabled.

## 3. P2 — LSD / BEP 14 opt-in

**Goal.** Discover same-LAN peers without a tracker, DHT entry, or hint.

**Files.** `internal/torrentx/torrentx.go` (`PublicConfig`, `torrentx.go:107`),
`internal/torrentx/peer.go` (`PeerConfig`), `cmd/got` flag registration,
`docs/router-port-mapping.md` if the announce ladder is mentioned.

**Steps.**
1. `PeerConfig.LocalDiscovery bool`; `PublicConfig` sets
   `cfg.LocalServiceDiscovery = &torrent.LocalServiceDiscoveryConfig{}` only when the
   caller asks (library field: `config.go:305`; empty `Ifi` means every interface,
   `Ip6` false by default).
2. Flags: `--local-discovery` (`GOT_LSD=1`), default **off**, documented as LAN-only and
   non-private-torrents-only. got's torrents are non-private, so LSD applies.
3. Status: report `lsd: on|off` where the announce ladder is reported, so an operator
   can tell why LAN peers appeared.
4. Test: two clients, no trackers, no DHT, no hints, same explicit interface (or skip
   when multicast is unavailable, matching how the repo skips gateway tests).
   Assert `ActivePeers > 0` on both.

**Gate H2a.** `go test ./internal/torrentx/... -run LSD` passes with multicast
available, or skips with a printed reason; a manual two-process run on one host shows
the peer discovered with `--local-discovery` and not without it.

**Status: landed, one manual step outstanding.** The config seam is a constructor
choice: `PublicConfigWithLocalDiscovery` sets `cfg.LocalServiceDiscovery` (empty `Ifi`,
`Ip6` false) and plain `PublicConfig` plus `LoopbackConfig` never carry it, so no caller
can enable the broadcasting carrier by forgetting a flag. `--local-discovery`
(`GOT_LSD=1`) is off by default, refused by the loopback and offline postures, carried
into a detached child, and reported by `got daemon status` as `lsd: on|off` (the JSON
document always carries `localDiscovery`).

The automated half of the gate passes on a multicast-capable host: two clients sharing
no tracker, DHT entry, or hint complete one full verified transfer over BEP 14, and the
same pair with the switch off times out. Two real processes were also checked: a daemon
started with `--local-discovery` reports `lsd: on`, one started without the flag reports
`lsd: off`, and `--profile loopback --local-discovery` is refused with "local discovery
needs discovery, and the loopback profile with dht off has none".

Cross-process **discovery** is still unshown. Two seeder daemons on one host never dial
each other because neither needs bytes, and got refuses BEP 14 in the offline posture,
so a daemon-side fetch cannot be limited to LSD alone. Proving it needs two hosts on one
LAN, or a fetch client allowed to multicast with discovery off — a policy question, not
a missing code path.

**Rollback.** Flag defaults off; revert removes the surface.

## 4. P3 — super-seeding opt-in

**Goal.** A single publisher serving N consumers uploads each piece about once.

**Files.** `internal/torrentx/peer.go` (seeding path, next to `Hold`/`track`),
`internal/torrentx/torrentx.go` (`Seeder`), `cmd/got`.

**Steps.**
1. `PeerConfig.SuperSeed bool` → after a torrent starts seeding, call
   `t.SetSuperSeeding(true)` (`superseed.go:21` in the pinned lib). Idempotent; ALSO
   call `SetSuperSeeding(false)` on `Drop`/`Close` so a reused torrent is not left in a
   mode nobody asked for.
2. Flag `--super-seed` (`GOT_SUPER_SEED`), default off, documented as an optimization
   for one-seeder swarms with a warning for small ones.
3. Status: expose `t.SuperSeeding()` where seeding state is reported.
4. Test: publisher with `SuperSeed` + two consumers; assert both complete and verify,
   and assert the flag is visible in status. Do not assert upload counts (timing).

**Gate H3.** `go test ./internal/torrentx/... -run SuperSeed` passes; `./internal/e2e`
seeding flow still green.

**Rollback.** Flag off; `SetSuperSeeding(false)` on close is already the revert path.

**Status: landed, with one swarm-topology caveat.** `PeerConfig.SuperSeed` calls
`t.SetSuperSeeding(true)` on both seeding paths — `HoldIn` once the bytes verify, and
`track` when a torrent's metadata arrives mid-transfer — and `SetSuperSeeding(false)` on
`Drop` and `Close`, so a torrent object the client reuses is never left in a mode nobody
asked for. `--super-seed` (`GOT_SUPER_SEED=1`) is off by default on `daemon start`,
refused nowhere (it is an upload policy, not a discovery carrier), persisted like every
other explicit field, carried into a detached child, and compared field-wise against a
running daemon's policy. `got daemon status` prints `super-seed: on|off` and the JSON
document always carries `superSeeding`, read from `t.SuperSeeding()` rather than from the
request: it is false while the policy is on but nothing is seeded, which is the honest
answer to "is this publisher metering its uploads right now".

The automated half of the gate passes: `go test ./internal/torrentx/... -run SuperSeed`
covers opt-in only, the Drop/Close clear with re-application on a re-registration, and
one super-seed publisher whose two consumers both complete and verify (no upload-count
assertions). The e2e seeding flows stay green (`TestE2ESeedHandsTheCacheToTheDaemon`,
`TestE2EDaemonKeepsSeedingAfterCommandExits`). A real daemon was also checked: started
with `--super-seed` and seeding a published repository, status printed `super-seed: on`;
a restart without the flag reloaded the saved policy (`on`); `--super-seed=false`
replaced it and printed `super-seed: off` with `"superSeeding": false` in JSON.

Caveat worth knowing before turning it on (BEP 16 as implemented in the pinned library):
`superSeedPieceSeenElsewhere` only scans the seeder's own connections, so a peer is
offered the next piece once another *connected* peer holds the offered one. A star-shaped
swarm whose consumers only ever dial the publisher therefore stalls after one piece each,
and a purely seedless consumer (got's `NoSeed`/`Download`) can never receive more than a
first piece. The gate test hands the two consumers each other's address because
`LoopbackConfig` disables PEX; in production DHT and PEX supply those addresses, which is
why super-seeding is documented as a one-seeder-swarm optimization and not a default.

## 5. P4 — webseed consumer (provenance-gated)

**Goal.** Fetch verified pieces from an HTTPS origin when the swarm cannot be reached,
without letting a third-party metainfo point got at arbitrary URLs.

**Files.** `internal/artifact/hybrid.go:149` (the `url-list` rejection),
`internal/torrentx/torrentx.go:115` (`DisableWebseeds`), `internal/torrentx/peer.go`
(`Fetch`, `attach`), `internal/fetch`, status plumbing.

**Steps.**
1. Split the rejection by provenance: a `url-list` inside a *signed* artifact MAY be
   used; an unverified metainfo keeps `ErrUnsafeMetainfo` with its current text. Add
   `--webseed URL` (repeatable, `GOT_WEBSEED`) to inject an origin for any fetch.
2. Consumer path: `DisableWebseeds = false` for the fetch client only; call
   `t.AddWebSeeds(urls)` (`torrent.go:3339` in the pinned lib) with
   `WebSeedResponseBodyRateLimiter` bound to the existing download limit
   (`internal/torrentx/limits.go`).
3. Status: distinguish `source = webseed` from peer sources; report last webseed error.
4. Tests: (a) signed metainfo with `url-list` accepted, unsigned rejected, flag override
   works; (b) swarm disabled + local HTTP webseed fetches and verifies; (c) corrupted
   webseed bytes are rejected at piece verification and the artifact is untouched.

**Gate H4.** `go test ./internal/artifact/... ./internal/fetch/... -run 'Webseed|UrlList'`
passes, including the corruption case.

**Rollback.** `DisableWebseeds = true` again; the provenance split stays (it is a
tightening, not a loosening).

**Status (implemented, gate H4 green).** Three provenance states, one per entry point
in `internal/artifact` (`Parse`, `ParsePeerMetainfo`, `ParseAuthored`): a document
nobody vouches for still gets `ErrUnsafeMetainfo` with its original wording; a
document that arrived from a peer for an info-hash already bound to a signed
descriptor is tolerated but its `url-list` is **dropped**, so a publisher that names
an origin cannot break a consumer and no peer-chosen URL is ever dialled; a document
got authored may name origins, which are bounded (`MaxWebseeds`) and must be plain
`http`/`https` with a host and no credentials or fragment. The consumer therefore
dials only operator origins (`--webseed`, `GOT_WEBSEED`) — sub-task (b) — and the
fetch client is the only one constructed with `Webseeds: true`, which is sub-task
(c); its `WebSeedResponseBodyRateLimiter` is the client's own `DownloadRateLimiter`,
so an origin shares the `GOT_MAX_DOWNLOAD` budget instead of adding a second one.

Two consequences worth stating, because P5 inherits them. First, the *signed*
carrier for a publisher's `url-list` does not exist yet: until the signed snapshot
carries the origins, a consumer ignores them rather than believing a peer's copy, so
P5 must extend the signed descriptor before its `url-list` can shorten a fetch.
Second, status reports the source where the bytes were moved: the run prints
`fetched from webseed` with the origin and byte count, and any failed or empty
webseed prints the library's own last warning (`internal/torrentx/webseed.go`
captures it from the client logger, which exposes no accessor), so a broken origin
never looks like a slow swarm.

## 6. P5 — webseed publisher (HTTPS origin)

**Goal.** Serve the staged artifact so a consumer needs only the origin, never the
swarm.

**Files.** `internal/daemon` (new HTTP listener, opt-in), `internal/artifact`
(staging dir layout, `artifact.Dir`), `internal/chunk` (path rules), flags in `cmd/got`.

**Steps.**
1. Opt-in listener `--webseed-listen host:port` (`GOT_WEBSEED_LISTEN`), off by default,
   bound to an explicit host, no wildcard without an explicit flag.
2. Routes: `GET /webseed/<infohash>/<path>` with `Accept-Ranges: bytes`, `200`/`206`/`416`.
   Path resolution MUST reuse the artifact staging sanitizer and MUST NOT follow
   symlinks out of the staging root.
3. Rate limit responses with the same limiter as swarm upload (`GOT_MAX_UPLOAD`).
4. Publication: include the URL in `url-list` only when the operator opted in,
   reachable from outside the host, and the artifact is signed. Otherwise leave it empty.
5. Tests: byte-range equality against the file; traversal 404 without filesystem
   escape; `416` on unsatisfiable range; `url-list` appears only when opted in.

**Gate H5.** `go test ./internal/daemon/... -run Webseed` passes; a manual `curl`
range read matches the file; `got status` shows the listener state.

**Status (implemented, gate H5 green).** The origin is one opt-in listener
(`--webseed-listen` / `GOT_WEBSEED_LISTEN`) resolved as a network-policy field,
so it travels the same path as every other daemon setting: an explicit value
persists in `daemon.json`, an explicitly empty one (`--webseed-listen=`) clears a
saved origin, a later start reloads without reshaping it, and a request that
disagrees with the running daemon is refused instead of ignored. Off is the
default in both profiles. The host must be explicit: `Validate` refuses a
wildcard (`0.0.0.0`, `::`, `:port`) rather than deciding for the operator, while
port 0 stays legal and status reports the address actually bound.

The route is `GET|HEAD /webseed/<infohash>/<name>`. `http.ServeContent` does the
status work — 200, 206 with `Content-Range`, 416 for an unsatisfiable range, and
`Accept-Ranges: bytes` — so the range semantics are the standard library's, not a
second implementation. The name goes through `artifact.ValidateName` and the open
goes through `os.OpenRoot` on the seeding directory, so a symlink pointing out of
the staging tree is refused by the filesystem layer; the staged `.torrent`
sidecar next to the payload must name the same info-hash, so one artifact's hash
cannot be paired with another artifact's bytes. Every other method is a 405 and
every resolution failure a 404.

Reads spend one budget: `torrentx.Limits.UploadLimiter()` builds the same rate and
burst the swarm peer uses from `GOT_MAX_UPLOAD` (`Limits.Apply` now calls it), and
the origin waits per read against it. The origin serves the roots the engine
already seeds from — each publisher's own state directory plus the owned cache —
resolved per request, because publisher data is staged inside each repository and
there is no single staging directory to serve.

Publication side (step 4): `publish.Options.WebseedBase` is set from the origin's
`BaseURL()`, which is empty for a loopback bind because a URL nobody else can open
is not worth writing. The carrier is reconciled where the publications are
served, not where they were staged (`publish.ReconcileWebseeds` in `sourceSeeds`):
an origin is a property of the running daemon, so a publication staged by
`got publish` advertises the origin while it is on and stops advertising it when
the operator turns it off, and `--webseed-listen=` strips the list from every
staged sidecar. Each entry is `artifact.WebseedURLFor` — the route this origin
actually serves — and only the top-level `url-list` changes, so every info-hash,
chunk name and signed digest is byte-identical (the artifact is signed before
staging, so a url-list is only ever written for a signed document).

Verified by hand as well as by tests: a daemon started with
`--webseed-listen 127.0.0.1:18080` answered `curl` with `200` +
`Accept-Ranges: bytes`, `206` and a `Content-Range` whose bytes `cmp` matched the
staged file, `416` for an unsatisfiable range, and `404` for `../` traversal; with
the origin on a LAN address the staged sidecars carried
`http://<lan>:18081/webseed/<info-hash>`, and `--webseed-listen=` removed them
again.

The daemon binds the origin before it reports ready, so a named origin that
cannot bind fails startup; `got daemon status` reports `webseed: on|off` with the
bound address.

One consequence reaches beyond the publisher: a staged torrent now carries a
`url-list`, so every path that reads a document got itself wrote — the stored
sidecars (publication records, daemon recovery, served-repository statistics), a
handed-over `.torrent` file, a cache sidecar, a peer's copy of a torrent mounted
from a signed link — must not refuse it. Those paths now use the provenance they
actually have: `ParseAuthored` where got wrote the document, `ParsePeerMetainfo`
where a signed link or a stored record proves the info dict, which tolerates the
list and drops it. Nothing dials a URL that arrived inside a document, and the
strict `Parse` (refuses a `url-list` outright) stays the entry point for a
document nobody vouches for.

**Rollback.** Listener off; no metainfo written with `url-list` while off.

## 7. P6 — punch retry after the relay's first PEX (conditional)

**Goal.** Close the timing window P1 measured, with no dependency patch.

**Precondition.** P1 counters MUST show `no eligible relays`-class misses while a relay
is connected to the target. Without that evidence this phase does not start.

**Files.** `internal/torrentx/discovery.go` (peer re-offer loop,
`discovery.go:113` `reofferWhileStarved`), `internal/torrentx/peer.go`.

**Steps.**
1. Re-offer the undialable address once after the first PEX interval rather than on the
   existing starved-refresh cadence, so a rendezvous is attempted after the relay has
   advertised the target.
2. Bound it: at most N re-offers per address, no new goroutine per peer, and stop when
   the address connects or the fetch ends.
3. Test: three-peer loopback with the target introduced only via the relay; assert a
   punch attempt happens after the first PEX message and not before.

**Gate H6.** `go test ./internal/torrentx/... -run 'Reoffer|Punch'` passes; P1's counters
show the retry path firing.

**Status: closed, not needed.** The precondition cannot be met by the data P1 added, and
no run has produced punch data at all, so the phase does not start (ground rule 5).

1. **No P1 counter counts this class.** The five `ClientStats` gauges P1 reports are
   address *sets* (`client-stats.go:31-42`): undialable, undialable-then-dialed,
   dialable-only-after-punch, dialed-after-punch, probably-connected-due-to-punch. A
   rendezvous refused for having no eligible relay never enters any of them: the
   library returns `errors.New("no eligible relays")` from
   `trySendHolepunchRendezvous` (`torrent.go:3953`) and its only caller discards the
   returned error (`client.go:936`). The one counter-visible site,
   `cl.undialableWithoutHolepunch`, is filled *before* that call and regardless of its
   outcome (`client.go:931-934`, the error at `torrent.go:3973`), so
   `peers_undialable_without_holepunch > 0` beside a connected relay is the nearest
   proxy and still cannot tell a timing miss from an ineligible relay.
2. **The mapping is pinned, so the gap is checkable rather than asserted.**
   `TestPunchGaugesCoverLibraryOnly` proves got reports every holepunch gauge the
   pinned library has — there is no sixth counter to read — and
   `TestPunchNoRendezvousEligibilityGauge` fails the moment one appears, which is the
   condition that reopens this phase.
3. **No run could show it either.** §2 records all-zero counters on every run so far,
   the loopback half of gate H1 asserts the zeroes
   (`TestPunchStatsLoopbackStaysZero`), and BEP 55 is uTP-only over mapped UDP paths,
   which neither loopback nor a single host provides. The three-peer loopback test this
   phase planned could not fire a rendezvous on a network where every address dials.

**Consequence.** No retry loop is added and no dependency is patched. Hint addresses
keep the library's own re-offer cadence (`reofferWhileStarved`, `discovery.go:113`),
which the fetch already drives; the timing window this phase wanted to close is real
but unmeasured, and adding a retry now would be the guess P1 exists to prevent.
Reopening needs a counter for rendezvous refusals — upstream, or an expvar wrapper
around the discarded error — observed non-zero while a relay holds the target.

**Rollback.** Revert; the library still retries on its own cadence.

## 8. Deferred, explicitly

- TCP simultaneous open (`TestTcpSimultaneousOpen` exists upstream): no knob, no plan.
- IP filter / blocklists shipped as `--blocklist FILE` / `GOT_BLOCKLIST`, an
  `iplist.Ranger` on the daemon's torrent client ([plan.md](../plan.md) §9.7.1);
  per-peer-class limits and MSE policy stay deferred: not on the reachability
  critical path, revisit only with an operator request.
- Any dependency fork: see [anacrolix-pin.md](anacrolix-pin.md) §2.4 — patch file, gate,
  then talk.

## 9. Cross-phase acceptance

| Gate | Meaning |
| --- | --- |
| A1 | `go build ./...` and `go test ./internal/...` green at every phase boundary |
| A2 | every new flag appears in `got --help` and in the cheat-sheet |
| A3 | no phase changes what a piece hash decides |
| A4 | `research/patches/` still contains no consumed patch |
