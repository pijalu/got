# Webseed plan (BEP 19, BEP 17)

Status: proposed. Extends [`../plan.md`](../plan.md), [`proxy.md`](proxy.md), and
[`udp-seeding.md`](udp-seeding.md). **MUST**, **MUST NOT**, **SHOULD**, **MAY** keep
their RFC 2119 meanings.

## 1. Current state, stated honestly

got refuses webseeds at three places, and each refusal is deliberate:

| Place | Behavior |
| --- | --- |
| `internal/torrentx/torrentx.go:115` | `DisableWebseeds = true` in `PublicConfig`; comment: this protocol has none |
| `internal/artifact/hybrid.go:149-150` | a metainfo carrying `url-list` is rejected as `ErrUnsafeMetainfo` |
| `internal/torrentx/trackers.go:88` | a `ws://` URL is rejected as a tracker URL with the note that v1 has no webseed surface |

The library, by contrast, supports both dialects: `metainfo.UrlList`
(`metainfo/metainfo.go:28`, also mirrored into the magnet `ws` parameter at
`metainfo/metainfo.go:94`) and `Torrent.AddWebSeeds([]string, ...AddWebSeedsOpt)`
(`torrent.go:3339`) with `WebSeedPathEscaper` and
`WebSeedResponseBodyRateLimiter` options. v1.64–v1.66 also brought webseed fixes
(dropped-torrent scheduling state, v2 short pieces between files, planned request
whose chunk is no longer wanted).

## 2. The leverage, and why it is larger than it looks

A webseed is an ordinary HTTP range reader over the same files a torrent describes,
with every piece still verified against the infohash. For got that means the
publisher can expose its own artifacts over HTTPS — an endpoint the daemon and
`got-proxy` already know how to front — and a consumer behind an unhelpful NAT
fetches the same verified bytes without a tracker, DHT, relay, or punch.

Compared with the alternatives:

- **vs `got-proxy`** ([`proxy.md`](proxy.md)): a proxy joins a real swarm session for
  the consumer; a webseed needs no swarm at all and no proxy protocol. It is less code
  and it fails in fewer places.
- **vs hole punching** ([`udp-seeding.md`](udp-seeding.md)): a punch needs a third
  connected peer; a webseed needs one reachable HTTP origin, or none at all if the
  consumer can reach the publisher's normal git transport.
- **Cost**: centralization. A webseed is a single origin, so it MUST be an
  optimization layered on top of the swarm, never the only path, and it MUST NOT
  become a trust anchor: pieces are verified as pieces, exactly like a peer's.

## 3. Work, in order

### W1 — separate "metainfo names a webseed" from "operator named a webseed" (got only)

`url-list` is currently treated as hostile, which is correct for a metainfo of unknown
provenance: a remote torrent could make got fetch attacker URLs. The rule should be
provenance-based, not blanket:

- `url-list` inside a *signed artifact* the publisher authored MAY be used.
- `url-list` from an unverified or third-party metainfo MUST stay rejected, with the
  existing `ErrUnsafeMetainfo` text kept for tests.
- An operator flag (`--webseed URL`, repeatable, `GOT_WEBSEED`) MAY add webseeds to a
  fetch even for a metainfo with no `url-list`.

Gate: hybrid metainfo test — signed with `url-list` accepted, unsigned with `url-list`
rejected, operator flag accepted on an unsigned metainfo with no `url-list`.

### W2 — diagnostics surface (got only)

`got status` MUST report webseed attempts separately from peers: bytes served by
webseed, last error, and a distinct `source = webseed` row. Without this, a fetch that
succeeds through a webseed looks like a swarm fetch, and a broken webseed looks like a
slow swarm.

Gate: a fetch with webseed-only availability reports `source = webseed`; an unreachable
webseed URL surfaces its HTTP error and does not stall the swarm path.

### W3 — publisher-side seed server (got daemon)

Serve the staged artifact directory over HTTP with `Range` support, keyed by infohash,
mounted in the existing control plane (`internal/daemon`, gRPC today; this is the first
HTTP listener, so it MUST be opt-in, bound to an explicit host, and off by default):

- `GET /webseed/<infohash>/<path>` with `Accept-Ranges: bytes`, `200` full body or
  `206` partial for a validated `Range`, `416` for an unsatisfiable one.
- Path resolution MUST reuse the same sanitizer the chunk reader uses; no traversal, no
  symlink escape.
- Response SHOULD reuse `WebSeedResponseBodyRateLimiter` so a webseed obeys the same
  `GOT_MAX_UPLOAD` bound as the swarm (`internal/torrentx/limits.go`).
- The URL MUST be included in the publication's `url-list` only when the operator opted
  in and the origin is reachable from outside the host; otherwise the field stays empty.

Gate: `curl` a byte range and compare against the file; a traversal path returns 404
without touching the filesystem outside the artifact root.

### W4 — consumer-side wiring (got only)

Set `DisableWebseeds = false` for the fetch path only (public peers), pass
`Torrent.AddWebSeeds` for operator URLs, and keep `LoopbackConfig` webseed-free so tests
stay hermetic. Suite runs MUST NOT depend on a live webseed.

Gate: end-to-end fetch with the swarm disabled and one local HTTP webseed succeeds and
verifies; a webseed returning corrupted bytes MUST be rejected at piece verification and
MUST NOT corrupt the artifact.

### W5 — interop check against a conventional client (evidence, not code)

Verify with `libtorrent`-based tooling (`~/dev/libtorrent`, 2.1.3.0) that a got-authored
metainfo with `url-list` seeds to a third-party client, and that got consumes a
third-party metainfo's webseed. Record results next to the gates in
[`../plan.md`](../plan.md); no interop claim without a run.

## 4. Non-goals

- `ws://` / WebTorrent webseeds: not a BitTorrent webseed, stays rejected
  (`internal/torrentx/trackers.go:88`).
- BEP 17 (HTTP seeding, "GetRight") as an *origin* protocol: BEP 19 range requests cover
  the got use case; the library's BEP 17 support MAY remain unused.
- Making a webseed a verification shortcut: a piece fetched over HTTP is hashed like any
  other piece, and no gate may be satisfied by HTTP reachability alone.

## 5. Acceptance summary

| Gate | Check | Pass condition |
| --- | --- | --- |
| S1 provenance | signed/unsigned `url-list` tests | signed accepted, unsigned rejected, flag override works |
| S2 visibility | status output during a webseed fetch | distinct `webseed` source row + error text |
| S3 server | range and traversal requests | correct bytes, 416 on bad range, 404 on traversal |
| S4 verification | corrupted webseed bytes | piece rejected, fetch fails, artifact untouched |
| S5 interop | libtorrent ↔ got with `url-list` | both directions succeed, recorded |
