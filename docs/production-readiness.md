# Production readiness: support boundaries

`got` does what it claims in the small: publish, verify, clone, update, over a real network. This
page is the other half — the support boundaries, stated plainly, so you can judge whether a
deployment can depend on it.

## What holds today

- **Verification is ordered and fatal at every step**: repository and format, signature, sequence
  monotonicity against `state.json` (`CheckSequence`), per-chunk digest and size, pack indexing and
  integrity, refs against the signed map. Integrity failures (equivocation, unsigned items, bad
  signatures, equal-sequence conflicts) are refused, not resolved, and never fall back to cache or
  pin. A beacon naming a sequence lower than `state.json` is refused non-zero by default
  (`--allow-stale` opts into the verified cache with a warning); DHT unavailability falls back to
  that verified cache as "stale but authentic" with a distinct warning.
- **Crash safety on the publish path**: staging happens in scratch directories with atomic writes.
  Output targets are preflighted and staged to fsynced temporary files in their destination
  directories before commit; `.torrent` and the pointer commit before `state.json` (last), and a
  failed publish command rolls back any target it already replaced so `state.json` and the pointer
  stay unchanged. A power loss between the pointer and `state.json` renames can leave the pointer one
  sequence ahead of `state.json`; the next publish moves past that sequence rather than reusing it.
- **Interruption is handled**: every command that touches the network runs under a context signal and
  exits with a status.
- **The cache is guarded**: an exclusive lock per cache root, and pruning coordinates with a running
  daemon instead of deleting what it is serving.
- **The result is plain Git**: a verified bare mirror you can read with `git` alone — the strongest
  durability property the project has.
- **A real network path exists**: a clone over the LAN from a different kernel, with the announcement
  and listen behaviour asserted rather than assumed. NAT traversal, UPnP port mapping and
  third-party client interop are measured ([`platforms.md`](platforms.md)).
- **Availability roles are separate**: a remote daemon persists and serves its verified cache after
  the submitting client exits; the optional `got-relay` forwards other peers' traffic and stores no
  repository data. See [`relay.md`](relay.md).

## What is not proven

- **Real-internet scale**: thousands of peers across networks has not been run, and the default
  connection and stream limits have not been sized by an Internet load test.
- **Public hybrid and relay reachability**: all hybrid and relay transfers so far are local or
  private. A public beacon-only clone across two administrative domains, using only the beacon, a
  fresh cache, and HEAD/content assertions, has not been recorded.
- **Public DHT relay directory and auto-relay across domains**: `got-relay -announce` and publisher
  `--relay-auto` are proven in unit/race and loopback integration/e2e tests (including a `got1`
  ID-only clone through DHT peer hints over a relay), not against the public Internet DHT with
  independent relay operators. Auto-discovered relays are unpinned (self-signed TLS accepted without
  a certificate pin) and unauthenticated by the directory: a chosen relay or active man-in-the-middle
  can observe publisher/route metadata or refuse or stall traffic, never forge chunks or signatures.
  Foreground DHT peer-hint items can also retain stale relay addresses until their next publication
  update (#197), and already-published peer-hint records are never overwritten with an empty set;
  live getters drop hints on their next call while published DHT items refresh on their put cadence.
  See [`relay.md`](relay.md#known-limitations-tracked-in-open-issues).
- **Carrier-grade or symmetric NATs**: direct traversal is proven through a forwarding router and
  UPnP, not by making a CGNAT listener publicly reachable. Behind double NAT or CGNAT, UPnP can
  report `Map` success with a private/CGNAT WAN external IP (#198), which proves gateway
  acknowledgement rather than public inbound reachability. Use a genuinely public `got-relay`
  (named, or opted in with `--relay-auto`) or a persistent remote-daemon seedbox; those improve
  availability, never repository authority. Consumers relying on BEP-5 `get_peers` should also know
  that NAT-blocked relayed publishers' `announce_peer` entries can carry undialable (NAT IP, TCP
  port) pairs (#196); Got's own consumers combine signed BEP-44 peer hints, pointer, magnet, and
  direct hints and verify content regardless.
- **Webseed fallback at Internet scale**: explicit webseeds are implemented on both sides
  (`--webseed` / `GOT_WEBSEED` on consumers, `--webseed-listen` on publishers) with local test
  coverage for piece-hash and signed-snapshot verification, not proven against public HTTP
  mirrors at Internet scale.
- **Magnet/DHT-only clients in a public swarm**: third-party clients are proven over the tracker path,
  not by discovering the seeder through the DHT alone.

## Deliberately out of scope

Two things are scope rather than defects: **anonymous writes** (writes exist and are keyed — `got push`
authenticates with the repository's signing key, [`git.md`](git.md) — so what stays out is a write that
needs no key) and **private repositories** (BitTorrent has no access control; publishing is public,
which [`seeding.md`](seeding.md#advanced-read-only-guarantees-and-the-security-model) states).
Webseeds are implemented as an optional verified fallback, not out of scope — nobody has to run one,
but an operator can pass HTTP(S) origins to `got clone` via `--webseed URL` (or `GOT_WEBSEED`) or serve
artifacts with `got daemon start --webseed-listen HOST:PORT`. Only origins the operator names are
dialled (`url-list` in peer-supplied metainfo and `ws=` magnet parameters are not trusted as origins),
and every webseed piece is hash-checked against metainfo before the signed snapshot decides
acceptance. A tracker is supported rather than mandatory: a
refreshed public list is the default, explicit lists and `--no-tracker` are supported, and nobody has
to run a tracker server.

## Related documents

- [`platforms.md`](platforms.md) — what runs where, and the cross-machine clone proof.
- [`seeding.md`](seeding.md) — the publisher guide: commands, sharing, troubleshooting, security.
- [`relay.md`](relay.md) — stateless publisher exits, persistent remote seedboxes, and their limits.
- [`concepts.md`](concepts.md) — snapshots, chunks, cache layout, verification order.
- [`decentralization.md`](decentralization.md) — the no-server model and its threat model.
- [`decisions.md`](decisions.md) — why the design is shaped this way.
