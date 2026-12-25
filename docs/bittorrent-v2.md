# Hybrid BitTorrent publications

Got publications use ordinary BitTorrent metainfo and peer traffic. The default remains **v1** for the
widest existing-client compatibility. Publishers that want BEP-52 SHA-256 content identities while
retaining v1 compatibility can explicitly create a **hybrid** publication.

This choice does not change repository authentication. The beacon is still the same `got1…` key,
snapshots use format 2 (RFC 8785 JCS canonical bytes) and ML-DSA-87, and the full Git verification chain
still runs before any object enters a checkout.

## Choose the publication format

| Selection | Meaning |
| --- | --- |
| `got publish` or `got publish --torrent-version=v1` | Publish v1 metainfo. This is the unchanged default. |
| `got publish --torrent-version=hybrid` | Publish metainfo with both the v1 piece hashes and full v2 SHA-256 identity/proof layers. |
| `--torrent-version=v2` | Refused. Got accepts a v2-only locator when its exact metadata is valid hybrid metadata, but does not create v2-only publications. |

The flag selects the publication being created; it is not a repository-key or snapshot-format
migration. Reapply `--torrent-version=hybrid` whenever you explicitly publish a new hybrid sequence.
`got serve` does not mint a replacement format: it re-seeds the exact v1 and hybrid publications already
recorded, and their magnet links retain their original identities. `got seed` likewise serves verified
v1 and hybrid artifacts already in its cache.

Returning to v1 requires no conversion or key change: publish the next sequence without the flag. Old
snapshots remain immutable and consumers still enforce signature verification, sequence monotonicity,
content digests, pack integrity, and exact signed refs.

## What changes in the handoff

The **beacon does not change**. Send the complete `beacon got1…` line for ordinary clone/follow use.
Consumers run the same `got clone`, `got pull`, or plain-Git remote workflow; there is no consumer torrent
version flag and no v2-specific route to configure.

Hybrid publication keeps the existing legacy-only `magnet` line and adds a clearly labeled
`magnet-v2` line. The **`magnet-v2` URI is the dual link**: its two exact topics carry both identities.
The label names the added output field, not a v2-only link; the URI still contains `btih`.

- `xt=urn:btih:<40 lowercase hex>` is the legacy v1 snapshot identity;
- a second `xt=urn:btmh:1220<64 lowercase hex>` is the full SHA-256 v2 snapshot identity, including the
  mandatory SHA-256 multihash prefix `1220`.

Either output line resolves the same signed publication. The dual magnet therefore supports v1 fallback
without discarding the stronger identity. Got also accepts a v2-only magnet when the retrieved metadata
is a valid hybrid artifact; the full v2 identity is matched before its bytes are used. Hexadecimal hashes
are accepted in either case and rendered in lowercase. Got deliberately refuses duplicate, truncated,
ambiguous, or unknown exact topics instead of silently selecting one.

The packed `gotp1:…` form remains the small legacy-v1 publication pin; its 20-byte field is not
redefined to mean a truncated v2 hash. Pointer files may carry the full v2 hashes beside the legacy
hashes, and a `.torrent` file preserves the exact hybrid metadata. `got resolve` still prints the
established legacy `infohash` and artifact fields; inspect the magnet or exact metainfo for the full v2
identity.

Explicit `--peer`/`GOT_PEERS` hints apply to both snapshot and chunk transfers. Once metadata has been
verified, the same physical artifact can satisfy legacy, dual, and v2-only identity requests without a
second repository format.

## Discovery and conflict rules

A hybrid publication produces two independently signed BEP-44 discovery records under the same beacon:

- the existing `got/v1` record retains its exact legacy value and wire format;
- `got/v2` carries the sequence, legacy hash, and full v2 hash under a separate rendezvous salt.

Consumers query both records with the same timeout and legacy fallback policy. Equal valid sequences
must name the same legacy hash; a mismatch is a discovery failure, not a choice between plausible
publications. A malformed or bad-signature record cannot silently downgrade the stronger lookup. If one
peer route is unavailable, usable peers returned by the other route are retained.

These records and every magnet/pointer/peer hint remain **untrusted routing information**. Got checks the
requested full identity against the exact BEP-9 info bytes before snapshot decoding. It then verifies the
beacon's key commitment and ML-DSA-87 signature as before. In a hybrid snapshot, the existing
`extensions["got.bittorrent.v2"]` map binds each signed legacy chunk hash to its full v2 hash; it works
under snapshot format 2 and changes neither the snapshot format nor the repository-key version.

For hybrid content, both the legacy piece data and the v2 proof layers must hash correctly. The existing
signed SHA-256, size, pack-index, Git-integrity, and ref checks remain mandatory. Truncated v2 values are
only DHT/peer/relay routing keys; they are never substituted for full-identity verification, cache
identity, or a signed hash pair.

## Relay routes and persistent seeding

The three availability roles remain distinct:

1. **Direct public publisher/daemon or router mapping** is the default.
2. **Publisher-only `got-relay`** is an optional authenticated, stateless packet relay.
3. **A remote Got daemon seedbox** is a full peer that verifies and persists its own mirror, snapshot and
   chunk data, exact metainfo, cache, and job state.

A hybrid artifact needs two 20-byte relay routes: its legacy hash and the first 20 bytes of its full v2
hash. Two hybrid artifacts therefore produce **four routes**, all carried by **one authenticated
publisher TCP session**. Each route is acknowledged on its stream before it can carry a consumer.
Local route-ambiguity checks run before opening routes, and a capacity, key, or timeout failure rolls
back the new routes opened by that call. An exclusive route conflict refuses only the conflicting
hashes: non-conflicting routes from the same call stay registered and conflicted hashes are retried in
the background with 1s–30s backoff until the other holder disconnects.
Consumed and dropped routes replenish or close independently, including after relay reconnection.

`got daemon status --json` reports `relayRegisteredHashes`, whose value is
a **route count**, not a count of physical torrents. The human status calls this `registered routes`.
Neither count proves that an arbitrary Internet consumer can reach the relay.

The relay key authorizes packet registration only. It is not repository authorship, consumer access, or a
reason to trust bytes. Consumers never install `got-relay`, receive its key, or use relay flags. The relay
has no repository/metainfo store and provides no arbitrary dialing, SOCKS/HTTP proxy, VPN, tracker, DHT
authority, or signing service. Optional `got-relay -announce` advertises a public relay on the DHT
relay directory inside the same process (no sidecar, still no torrent client or DHT authority), and
a publisher that opts in with `--relay-auto` registers the same hybrid route group on a discovered
public keyless relay and exposes each route only while it is ready. A remote daemon is the component
that deliberately stores verified repository data; [the relay and seedbox guide](relay.md) gives the
operating procedures.

## Compatibility and evidence limits

Hybrid metadata keeps the v1 layer, so ordinary v1-capable clients can consume the legacy identity.
Got-to-Got real transfers are tested with legacy, dual, and v2-only locators, including beacon-only
private-DHT resolution, relay routing/reconnection, and persistent remote-daemon seeding after the
original publisher stops. Those tests are not evidence that a particular third-party client implements
BEP-52 hybrid exchange, nor are they a claim of public-Internet scale.

A successful loopback, LAN, or private-DHT test also does not prove that two NATed hosts can meet. A
public beacon-only clone from a macOS host to an external NATted test host remains unmeasured until a mutually reachable public route
exists and the recorded HEAD/content checks pass. See
[platform readiness](platforms.md) and [production readiness](production-readiness.md) for the measured
boundary and remedies.
