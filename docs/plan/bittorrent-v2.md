# BitTorrent v2: signed hybrid artifacts and dual-hash routing

Status: implementation and acceptance plan for issue #120. The specification gate landed as `0decc67`; V0–V6 implementation is committed and its release is tracked by PR #124. V7 public acceptance remains separate. Library field names alone were never treated as support. The tables in §14 are the restart record. Proxy work #115 and PCP work #116 are separate prerequisites and must not be claimed by this plan.

## 1. Problem and required outcome

Got currently builds single-file BEP-3 v1 metainfo, stores one 20-byte SHA-1 infohash in each signed artifact descriptor, and uses that hash for snapshot discovery, chunk metadata lookup, peer announces, and `got-proxy` registration. The pinned `anacrolix/torrent v1.63.0` engine exposes v2 metainfo and transfer APIs, but Got does not construct, validate, sign, discover, persist, or route v2 hashes.

The outcome is an explicitly selected hybrid publication that:

- serves the same content-derived Git pack through both BitTorrent v1 and v2;
- carries a full SHA-256 v2 infohash in addition to the v1 SHA-1 infohash;
- remains compatible with every already-signed v1 publication;
- lets a new consumer starting with only the beacon discover the snapshot's hash pair and verify the repository;
- lets an ordinary v2-capable peer transfer without Got proxy credentials or manual metainfo;
- registers both advertised hash versions on the same authenticated outbound publisher session when `got-proxy` is configured; and
- refuses malformed or ambiguous metadata before it can allocate excessively, panic the engine, escape storage, or alter verified Git bytes.

Infohashes locate and route data. They are never repository trust anchors. The got1 identity, ML-DSA-87 snapshot signature, signed content SHA-256 and size, rebuilt refs, canonical Git pack verification, HEAD, and content checks remain authoritative.

## 2. Evidence and compatibility decision

### 2.1 Pinned-engine evidence

The released pinned engine already provides the following APIs; the implementation must use them rather than fork or patch the module:

- `metainfo.Info.MetaVersion` and `FileTree` encode BEP-52 v2 metadata.
- `metainfo.MetaInfo.PieceLayers` carries compact piece layers outside the info dictionary.
- `metainfo.ValidatePieceLayers` and `metainfo.HashForPiecePad` support layer/root validation after Got has first rejected unsafe shapes.
- `infohash_v2.HashBytes` hashes the exact bencoded info bytes with SHA-256; `ToShort` derives the 20-byte wire/discovery hash.
- `torrent.AddTorrentOpts.InfoHashV2`, `InfoBytes`, and `PieceLayers` can construct a torrent with a full v2 hash, including one constructed without a v1 hash.
- `metainfo.MagnetV2` demonstrates the standard `urn:btmh:1220<64 lowercase hex>` multihash representation and dual-`xt` hybrid magnets.
- Engine source verifies full v2 info bytes and validates per-file Merkle roots during transfer. That does not replace Got's strict input bounds and signed digest checks.

Before each implementation keystone, rerun the focused upstream API fixture against the actual `go.mod` pin. If the pin changes, that is a separate upgrade review with changelog, transitive dependency, lockfile, and full-suite evidence; this plan does not authorize an opportunistic upgrade.

### 2.2 Decision: hybrid single-file v1+v2

Use **one hybrid single-file metainfo document and one payload**, not separately signed v1 and v2 pack artifacts.

Reasons:

1. Got artifacts are already immutable single files. A hybrid adds a v2 file tree and Merkle layer without multi-file alignment or padding files.
2. Separate v2 artifacts would duplicate every payload or introduce cross-artifact dependencies, complicate fork seeding and cache accounting, and create two descriptors for the same signed bytes.
3. Hybrid preserves a real v1 swarm fallback and permits a real v2-only protocol peer to consume the same payload.
4. The pinned engine supports both hash identities for one hybrid torrent and carries piece layers into the torrent before piece scheduling.

Consequences:

- v2-only metainfo is not a Got publication format in this milestone. It is refused clearly rather than silently treated as legacy v1. A **v2-only peer** is still supported and required in the real-transfer tests.
- Multi-file trees, directory trees, BEP-47 padding files, symlinks, and duplicate paths remain outside Got's artifact model and are refused. No padding or path can become part of a Git pack.
- Existing v1-only metainfo remains valid and keeps its original infohash and signed descriptor.

### 2.3 Rejected alternatives

| Alternative | Reason rejected |
| --- | --- |
| Merely upgrade anacrolix and call v2 supported | Does not create or validate trees, sign full v2 hashes, extend discovery, or register proxy routes. |
| Reinterpret the existing `infoHash` string as either 20-byte or 32-byte hash | Makes old descriptors ambiguous and invites truncated-v2 confusion. |
| Replace v1 hashes with v2 hashes in existing snapshots | Invalidates signatures, names, caches, and old publications. |
| Publish a second unsigned v2 sidecar | Allows route/metadata substitution and does not bind the v2 hash to the signed artifact. |
| Publish separately signed duplicate v2 packs | Duplicates transfer/storage and weakens the one-content/one-descriptor invariant. |
| Transparently rewrite every old publication as hybrid | Violates the no-silent-rehash requirement. Hybrid creation is explicit in this milestone. |
| Send repository identity, full destination addresses, or proxy keys to `got-proxy` | Violates the dedicated packet-relay boundary and is unnecessary for BitTorrent routing. |

### 2.4 Substitutable identity contract

All locator, discovery, metadata, download, persistence, and proxy callers use one
`torrentx.Identity` value. Legacy v1-only and hybrid v1+full-v2 identities are
interchangeable under the same contract: validation, primary lookup, alias
enumeration, metainfo matching, peer-route enumeration, and engine attach options.
Callers never select separate legacy and hybrid transfer paths.

Full-v2 verification and 20-byte v2 peer/DHT routing are methods of that contract;
only the route method truncates. A v1-only locator may learn full v2 from exact,
hash-checked BEP-9 info bytes and continue through the same identity contract.
Existing serialized fields remain for compatibility, but no caller may infer
protocol behavior from their lengths. Conformance tests run legacy and hybrid
through the same API, with protocol-vector tests confined to contract boundaries.

## 3. Versioned publication contract

### 3.1 Explicit mode and no mutation of old signed records

`got publish` gains `--torrent-version=v1|hybrid`; the initial default is `v1`. The daemon/detached publisher must forward the selected value explicitly and reject an empty or unknown value. Direct `got serve` and remote seedbox operations mount whatever valid metainfo the signed publication contains; they do not rewrite its version.

- `v1` preserves current metainfo construction and output behavior.
- `hybrid` deliberately builds hybrid metainfo for the snapshot and every artifact in the new publication and emits both hashes.
- Changing mode for a new sequence creates a new signed snapshot and new infohash descriptors. It never edits an old signed snapshot, reinterprets an old descriptor, or changes the payload's content-derived SHA-256 name.
- Reuse of staged v1 metainfo in hybrid mode is forbidden. The publisher must deliberately generate a hybrid metainfo generation from the already verified regular payload file, then verify both hash forms before signing or announcing. Failure leaves the prior signed publication intact.
- No automatic migration runs on cache open, seed, clone, pull, or daemon restart.

The default can only change through a later compatibility plan and release note. Support must not be advertised as enabled for publications that were actually created in v1 mode.

### 3.2 Payload and artifact names

The payload bytes, chunk plan, `sha256`, `size`, `creationToken`, ref set, and Git object semantics do not change. Content-derived SHA-256 artifact/chunk names remain unchanged. Neither v1 SHA-1 nor v2 SHA-256 infohashes become cache file names or Git object identities.

Old snapshots, pinned snapshots, cached v1 metainfo, and v1 locator links remain byte-for-byte meaningful. A new internal hash-pair value may be cached only as derived data; on reopen it is recomputed from the exact metainfo and checked against the signed extension before use.

## 4. Hybrid metainfo specification

### 4.1 Required shape

A Got hybrid artifact or snapshot torrent has exactly one regular payload file and:

- existing safe `name`, positive `length`, and v1 `pieces` fields;
- `piece length` within Got's existing bounds and a power of two, which `artifact.ChoosePieceLength` guarantees: it picks 256 KiB for payloads up to 256 MiB and doubles to 4 MiB as the payload grows, so the chosen value satisfies BEP-52's 16 KiB block requirement;
- `meta version` exactly `2`;
- a file tree representing exactly one root file, with no directory entries and no additional leaves;
- a file-tree length exactly equal to v1 `length`;
- a 32-byte `pieces root` for the non-empty file;
- exactly the BEP-52 compact piece layer required for a file larger than one piece, keyed by that root;
- no piece layer for a one-piece file where the root itself is sufficient, unless BEP-52 and the pinned reference vector explicitly require otherwise;
- no v1 `files` list, padding file, symlink attribute, webseed, or unsupported private/source extension introduced by this work; and
- tracker/announce changes outside the info dictionary only, preserving exact info bytes on re-announce.

BEP-52 hashing uses 16 KiB blocks, the specified zero-hash padding within pieces, and `HashForPiecePad(piece length)` for the piece-layer root. Construction must cover exact-one-block, partial-block, exact-one-piece, partial-piece, multiple pieces, and a non-power-of-two piece count. Known-answer vectors must come from independently calculated BEP-52 reference data or the pinned engine's checked test vectors, not from copying the implementation's output into the expectation.

Both infohashes are computed over the exact same canonical `InfoBytes`:

- `v1 = SHA1(infoBytes)`, encoded as 40 lowercase hex characters;
- `v2 = SHA256(infoBytes)`, encoded as 64 lowercase hex characters;
- `v2Short = v2[:20 bytes]`, used only where the BitTorrent wire or DHT API requires a 20-byte identifier.

The full 32-byte v2 value remains the Got metadata/API value. A 40-hex string by itself is never labeled as full v2.

### 4.2 Parse and verification order

For untrusted metainfo:

1. Enforce the existing outer metainfo byte limit before decode; reject empty, trailing, malformed, duplicate/conflicting dictionary data, and excessive piece-layer counts/lengths.
2. Decode into a bounded structural representation without calling helpers that can panic on a short root or negative length.
3. Require either the exact legacy single-file v1 shape or the exact hybrid shape above. Refuse v2-only, multi-file/directory, nested/conflicting/duplicate paths, absolute paths, `.`/`..`, separators/NUL/control characters, symlinks, padding, negative/overflowing lengths, invalid piece lengths, short/long roots, and unknown layers.
4. Compute v1 and, when present, full v2 hashes from the exact info bytes. Compare them with every locally supplied locator/signed expectation before starting data transfer.
5. Validate the file tree before any Merkle helper, then validate piece-layer cardinality, compact-hash widths, root match, and required padding mathematically. Recoverable malformed network input must return an error, never panic.
6. Verify all v1 piece hashes and the v2 pieces root against the actual payload before seeding or accepting cached bytes.
7. During fetch, retain the existing outer verification order: authenticated snapshot first, then signed descriptor hash pair, content SHA-256 and size, pack/index/fsck, refs/HEAD/state. Torrent piece verification never authorizes Git state by itself.

Legacy v1 input takes the legacy checks only. It must not acquire a v2 identity merely because SHA-256 can be computed over its info bytes: `meta version=2` and the complete hybrid shape are required.

### 4.3 Path and padding boundary

This milestone deliberately accepts no general file tree. Therefore there is no legal padding or duplicate path in a Got hybrid artifact. A hostile tree that names one is rejected, not sanitized. Storage continues to use the already validated single safe torrent name, and only its exact payload bytes flow to `index-pack`, `fsck`, mirror ref rebuilding, and HEAD validation. Merkle padding hashes are mathematical values, never payload bytes.

## 5. Signed snapshot schema

### 5.1 Keep snapshot format 1 and its `infoHash`

Do not change `snapshot.Format`, the ML-DSA-87 domain, canonical JSON algorithm, repository identity, or existing artifact fields. `Artifact.InfoHash` remains the v1 hash and all existing validation continues.

Use the already-signed top-level `Snapshot.Extensions` map under the exact key:

```json
"extensions": {
  "got.bittorrent.v2": {
    "format": 1,
    "artifacts": {
      "<artifact v1 infoHash, 40 lowercase hex>": "<full v2 infoHash, 64 lowercase hex>"
    }
  }
}
```

The extension is signed because canonical snapshot bytes include `Extensions`. It introduces no new top-level field and no per-artifact unknown field.

Rules for a new parser:

- Legacy snapshot with no `got.bittorrent.v2` extension: every artifact must use v1 metainfo and routing.
- Hybrid snapshot: the extension must be present, `format` must be `1`, and the map must contain exactly one entry for every signed artifact—no missing, extra, duplicate, empty, uppercase, malformed, or aliased entries.
- The extension's keys must exactly equal the descriptor v1 hashes. Values must be full v2 hashes and unique across the artifact set.
- Metainfo for artifact `A` must reproduce both `A.infoHash` and `extension.artifacts[A.infoHash]`; either mismatch is an integrity failure.
- A hybrid metainfo without its signed extension, a v1-only metainfo with an extension entry, or a partial extension is rejected. There is no silent downgrade after a signed hybrid descriptor has been selected.
- Unknown extension keys retain the existing snapshot-extension policy, but malformed data under `got.bittorrent.v2` is never ignored.
- Duplicate routing identities—including a v1 hash or truncated v2 hash colliding with another artifact's active 20-byte route—are detected before announce/registration. Got must not silently choose an arbitrary torrent for a colliding short key.

The snapshot torrent itself is located before its signed JSON is available, so its v1/v2 pair travels in the versioned locator/discovery contracts below. Once downloaded, the snapshot still has to pass the complete existing repository signature and sequence checks; its locator hashes do not authenticate it.

### 5.2 Artifact lookup and state

Introduce an explicit hash-pair/hashes value at package boundaries instead of overloading `InfoHash string`. Lookup by either advertised hash must return the same signed artifact only after exact full-hash/descriptor validation. Existing `ArtifactByInfoHash(v1)` behavior remains for v1 callers; a new dual lookup handles full v2 and explicitly derived v2-short routing.

Persistent verified state continues to store the signed snapshot and exact metainfo. On restart, hybrid routes are reconstructed and checked from those bytes. A crash between metadata generation and snapshot publication leaves unadvertised staged data only; it cannot advance verified client state or replace a prior snapshot.

## 6. Torrent engine and transfer behavior

### 6.1 One hybrid torrent, two identities

For a hybrid metainfo, mount one anacrolix torrent with exact info bytes, piece layers, and both identities where the API permits. Do not mount duplicate torrent clients or duplicate payload files for v1 and v2.

For a v2-only consumer test or v2-only magnet input, construct with the full `InfoHashV2`; the engine may derive the v1 identity only after receiving and validating hybrid info bytes. All outbound handshakes, BEP-9 metadata, BEP-5 announces, PEX, tracker requests, and incoming listener dispatch must preserve the engine's v1/v2 semantics. No Got code may truncate a full v2 hash and then treat that truncated value as sufficient for final metadata verification.

### 6.2 Selection and fallback

- A v1 locator selects only the v1 route initially. If validated hybrid metadata later reveals a signed v2 identity, the new client may also use it.
- A dual locator may try both routes with the existing bounded peer-merge/retry policy. Failure of one hash version is an availability failure and may fall back to the other.
- A v2-only locator has no v1 fallback until authenticated hybrid metadata supplies the matching v1 hash. A missing route never falls back to an unrelated hash or arbitrary destination.
- A signed hybrid chunk may use either swarm, but the final metadata pair and content digest must match. A corrupted peer or wrong metadata is not allowed to advance state.
- Legacy v1 transfer behavior, timeouts, direct addresses, PCP/NAT mappings, and proxy-first shutdown remain unchanged.

## 7. Locators and beacon discovery

### 7.1 Magnet links

Extend strict magnet parsing to a versioned hash-pair model while preserving all current v1 links.

Accepted exact-topic forms:

- one `urn:btih:` topic: legacy v1-only;
- one `urn:btmh:1220` plus exactly 64 lowercase/uppercase hex characters normalized to lowercase: v2-only;
- one of each: dual/hybrid, with deterministic v1-then-v2 rendering.

Reject repeated v1 topics, repeated v2 topics, more than two topics, bad multihash code/length, truncated/full-length confusion, non-hex values, empty values, and every currently rejected unknown parameter. Existing `dn`, `xl`, `x.pe`, and `tr` validation and caps apply unchanged. A v2-only snapshot magnet still needs the existing snapshot name/sequence rules or a valid discovery path; it does not bypass repository identity checks.

Publisher output keeps the existing v1 `magnet` line for scripts and v1 sharing, and adds a clearly labeled `magnet-v2` dual link in hybrid mode. Tests must not parse the new line as v1-only and accidentally omit the v2 assertion.

### 7.2 Packed links, pointers, and `.torrent` files

- `gotp1:` remains exactly v1-only and parseable. Do not overload its 20-byte field or change its prefix in place.
- This milestone does not require a `gotp2:` format. The dual magnet, hybrid `.torrent`, pointer, and beacon carry v2. If a packed dual link is later required, it needs a separately specified version and test vectors.
- Pointer format 1 remains readable. New consumers derive additional hashes from the pointer's exact hybrid `.torrent` metainfo and check artifact pairs against the signed extension. Legacy pointer fields remain v1 and are not rewritten.
- `.torrent` input directly exposes the hybrid pair through strict artifact parsing. Re-announce preserves both infohashes byte-for-byte.

### 7.3 Dual BEP-44 records for old-reader compatibility

The current `got/v1` value is exactly `v1|<40 hex>` and cannot carry another field without breaking old readers. Publish a second signed mutable record rather than changing it:

| Salt | Value | Writer/reader |
| --- | --- | --- |
| `got/v1` | `v1|<snapshot v1 hash>` | Continue writing for every publication; old and new readers. |
| `got/v2` | `v2|<snapshot v1 hash>|<snapshot full v2 hash>` | Hybrid publications and new readers; absent for legacy v1 publications. |

Both use the repository's existing Ed25519 discovery key, BEP-44 sequence, signature, target derivation, confirmation read, size bound, and refresh lifecycle. The v2 value is fixed-shape ASCII with exactly three fields and remains below BEP-44/Got value limits. Discovery authorization is still separate from ML-DSA-87 content authentication.

New beacon resolution queries `got/v2` and `got/v1` under bounded existing timeouts:

1. A valid v2 record supplies the snapshot pair; announce/discover both hashes.
2. Absence of a v2 record is the normal legacy fallback to v1.
3. Equal-sequence valid records must agree on the v1 hash; disagreement is equivocation and fatal.
4. Different sequences can occur while independent DHT records propagate. Select the highest valid sequence under the existing rollback/conflict rules; do not call ordinary propagation skew an integrity failure.
5. A signed malformed or conflicting record at the selected sequence is fatal, not silently ignored into a downgrade. Invalid third-party records remain untrusted discovery noise under the same selection rules as existing DHT replies.
6. Publisher refresh/shutdown updates or expires both records consistently. Failure of the required hybrid v2 put is not reported as a successful hybrid beacon publication; the legacy v1 put may still be available but must be reported as degraded.

The existing signed peer-hint record stays at `got/v1/peers`, keyed by the same sequence and v1 snapshot hash, and its validated addresses apply to both hash versions. No new peer authority is introduced. Perform ordinary BEP-5 peer announces/lookups for v1 and the 20-byte truncated v2 route while retaining full v2 verification locally.

## 8. `got-proxy` dual-hash contract

Proxy wire protocol v1 already carries a 20-byte registration route and consumes the standard 68-byte BitTorrent handshake. It can therefore carry `v2Short` without sending a full v2 hash or changing consumer behavior.

For every held hybrid torrent:

- register its v1 hash and its v2-short hash as two explicit routes on the **same authenticated outbound publisher TCP/Yamux session**;
- acknowledge initial registration for both before advertising the proxy as ready for both versions;
- replenish each consumed route independently and bound both by the existing per-publisher/global idle-stream limits;
- on reconnect, re-register only still-held v1/v2 routes, with generation checks preventing an old session from replacing a new one;
- on drop/shutdown, cancel both workers and close both unused registration streams;
- route a consumer only by the exact 20-byte handshake infohash, with no destination field, wildcard, prefix match, repository lookup, disk cache, or fallback to another hash;
- replay the original handshake unchanged and let anacrolix perform v1/v2 upgrade and metadata verification; and
- preserve ordinary consumer behavior: no key, proxy flag, Got-specific handshake, or `got-proxy` installation.

A publisher must reject an ambiguous duplicate 20-byte route within its own held set rather than attach it to an arbitrary full v2 torrent. Across independent publishers, equal 20-byte routes have ordinary BitTorrent swarm semantics; every consumer still validates full info bytes and signed content, and a wrong candidate fails rather than becoming trusted. Proxy authentication authorizes registration only and is not repository authentication.

Status must distinguish registered **routes** from physical torrents/payloads. One hybrid torrent normally contributes two routes and two idle registration streams, not two proxy TCP connections. Tests must count actual accepted publisher TCP sessions and streams instead of inferring efficiency from the architecture.

The proxy remains stateless with respect to repositories: no pack, snapshot, metainfo, Merkle tree, piece layer, or mirror is persisted. A remote Got daemon seedbox persists verified data and performs the same dual-hash mounting/announcing as any full daemon.

## 9. Security and resource limits

The existing snapshot, pointer, magnet, metainfo, artifact, DHT, peer, and proxy limits remain in force. New parsing must not add attacker-controlled unbounded maps, recursion, allocations, or gob-like values.

Required refusals include:

- malformed bencode, trailing data, duplicate/conflicting keys or paths, and excessive depth;
- absolute/traversal/NUL/control/separator-containing paths and symlink or padding attributes;
- directory, multi-file, v2-only, or mixed inconsistent shapes not explicitly supported;
- zero/negative/overflowing length, invalid piece length/count, short/long pieces root, missing/extra/unknown piece layer, and non-32-byte compact hashes;
- oversized metainfo/piece layers and snapshot extension maps;
- v1 hash mismatch, full v2 hash mismatch, v2-short collision in one publisher, extension/descriptor mismatch, or metainfo/content SHA-256/size mismatch;
- DHT equal-sequence disagreement, rollback, invalid v2 multihash, and ambiguous magnet topics;
- proxy route mismatch, unauthenticated registration, route exhaustion, and reconnect generation races.

Add fuzz seeds for v1, hybrid, v2-only, truncated roots, nested trees, piece layers, magnets, DHT values, and snapshot extensions. Fuzzing must assert no panic and bounded rejection, not merely no successful parse.

No new private key or license dependency is expected. If implementation discovers a new dependency, stop and update the licensing/dependency plan before adding it.

## 10. Test plan: RED first, then real proof

Each keystone begins with failing tests that name the missing behavior. Run and record the RED failure on the pre-implementation code, then make the smallest implementation change. Never delete or weaken an old v1 refusal without replacing it with a precise legacy/hybrid assertion.

### 10.1 Artifact and Merkle tests

- Hybrid snapshot/artifact construction returns exact v1 and full v2 known-answer hashes and parseable metainfo.
- BEP-52 vectors for one block, partial block, one piece, multiple pieces, final partial piece, and non-power-of-two piece counts.
- Exact info bytes survive tracker re-announce; both hashes remain fixed.
- Parse round-trip distinguishes legacy v1, hybrid, and refused v2-only.
- VerifyData validates both hash systems and rejects a final-byte change, bad v1 piece, bad v2 root/layer, and truncated payload.
- Hostile table covers every §9 shape, including malformed roots that previously could panic downstream helpers.
- Existing v1 fixture hashes, names, bytes, and descriptors remain unchanged.

### 10.2 Snapshot and persistence tests

- Legacy signed snapshot verifies and transfers with no extension.
- Hybrid extension signs/verifies and binds every v1/v2 pair; changing either hash breaks verification or matching.
- Missing, partial, extra, duplicate, wrong-format, wrong-case, and malformed extensions fail before download.
- Artifact lookup by v1 and full v2 selects the same descriptor; wrong/truncated full-v2 input does not.
- Cache close/reopen reconstructs both identities and reseeds without changing content names.
- Old cache/state opens without migration or descriptor rewrite; interrupted hybrid staging cannot advance state.

### 10.3 Real anacrolix transfers

Use actual torrent clients, sockets, metainfo exchange, and piece/data verification—not synthetic copy functions:

1. Existing v1 publication: legacy v1 seeder to current consumer; HEAD/content still match.
2. Hybrid publication with v1-only consumer construction: transfer through the v1 hash.
3. Hybrid publication with dual consumer: transfer and assert both identities refer to one payload.
4. Hybrid seeder to consumer constructed with **only full `InfoHashV2`**: transfer through the v2 protocol with no v1 fallback, then verify the exact payload and signed descriptor.
5. Multi-piece and larger-than-window payloads exercise piece layers and hash requests.
6. Wrong info bytes, wrong piece layers, and corrupted payload fail without advancing verified state.
7. Close/reopen and publisher restart reseed both versions without goroutine or listener leaks.

Run the focused transfer suite under `go test -race` as well as the normal suite.

### 10.4 Locator and DHT tests

- Strict table tests for every v1, v2-only, dual, duplicate, malformed, oversized, and unknown magnet form; canonical round trips.
- Hybrid `.torrent`, pointer, existing packed v1, and both printed magnet lines reach the same verified snapshot.
- Exact `got/v1` and `got/v2` BEP-44 values and signatures; old decoder still accepts the legacy record.
- Loopback UDP DHT: beacon-only hybrid clone obtains both hashes with no manual metainfo or peer; legacy beacon remains v1-readable.
- Missing v2 record falls back to legacy; propagation skew selects the valid highest sequence; equal-sequence disagreement and rollback fail closed.
- Both v1 and v2-short peer announces resolve to valid hints, with caps/timeouts unchanged.

### 10.5 Proxy and remote seedbox tests

- One authenticated publisher session holds at least one hybrid snapshot and one hybrid chunk; assert both routes per torrent and exactly one accepted publisher TCP connection.
- Real anacrolix consumers transfer through proxy-only hints using v1 and v2-short independently; consumers have no proxy credentials.
- Concurrent consumers of both versions, stream replenishment, hash drop, publisher/proxy restart, reconnect, and shutdown pass under the race detector.
- Unregistered v2-short, wrong-key registration, ambiguous route, and capacity refusal do not connect to arbitrary destinations.
- Existing remote-daemon pull job persists a hybrid verified mirror/metainfo/cache and serves it after the original publisher stops; repeat with v1 to prove no regression.
- Proxy storage assertions prove no repository payload/metadata files appear in its working/config directories.

### 10.6 CLI, compatibility, and full gates

- Help and flag tests cover `v1` default, explicit `hybrid`, detached daemon forwarding, invalid values, and secret-free output.
- Current v1 E2E fixtures remain valid; hybrid E2E checks HEAD and content, not merely command exit.
- `make check`, `make e2e`, focused race suites, documentation/site checks, and six-target cross-compilation pass on the final tree.
- Dependency/license counts match a fresh audit. No proxy binary links Git/torrent engine code as a result of v2 changes.
- CI must be green on Ubuntu, macOS, Windows, and Docker network proofs before merge.

## 11. Public-network acceptance

After #115/#116 and the v2 PR are merged, perform a fresh publication from current `main` on the local macOS publisher in explicit hybrid mode. Use the deployed public `got-proxy` when testing the blocked-publisher role. From Segfault:

1. Install/run the merged version with a fresh HOME and cache.
2. Supply only the `got1` beacon—no magnet, metainfo, `--peer`, pointer, proxy credential, tunnel, shared cache, or manual route.
3. Resolve both snapshot hash versions and clone through the intended public route.
4. Verify cloned HEAD equals the source HEAD and a known file/content hash equals the publisher's.
5. Record the commit, beacon, both snapshot hashes, publisher/proxy route evidence, and client output without exposing key files.
6. Repeat against an existing v1 publication to prove old signed data remains readable.

A loopback DHT, network namespace, direct-publication success, or remote seedbox test is useful evidence but never a substitute for this public gate. If no public proxy host is available, report that part as unverified; do not claim Internet CGNAT fallback.

## 12. Documentation deliverables

Documentation lands with the relevant keystone and is complete before merge:

- `docs/plan.md` and `AGENTS.md`: link this normative plan; distinguish legacy v1, hybrid, full v2, and v2-short; preserve verification order.
- New `docs/bittorrent-v2.md`: user/operator guide for explicit hybrid publication, dual magnets, beacon behavior, v1 fallback, v2-only peer support, cache identity, limitations, and rollback compatibility.
- `docs/protocol.md` or the current canonical protocol/security document: exact metainfo shape, signed extension JSON, DHT salts/values, magnet grammar, collision and downgrade handling, and trust boundary.
- `docs/proxy.md` and `docs/plan/proxy.md`: two routes per hybrid torrent on one publisher session, route-count semantics, no storage, no consumer credentials.
- `docs/seeding.md`: local/direct and remote seedboxes reopen and serve hybrid/v1 caches without rewriting signed publications.
- `docs/quickstart/existing-git.md`, consumer/share documentation, README, and CLI help: `--torrent-version=hybrid`, both link labels, compatibility expectations, and beacon-only example.
- `docs/platforms.md` and `docs/production-readiness.md`: exact tested engine/clients/platforms and remaining public-network/interoperability limits; no blanket third-party-v2 claim.
- `docs/decentralization.md`: dual-hash discovery changes availability/routing only, not repository authority.
- `docs/install.md`/`docs/licensing.md`: dependency and release inventory if changed, backed by an audit.
- `skills/got/SKILL.md`: create/verify/diagnose v1 and hybrid publications, beacon-only acceptance, proxy route counts, and truthful v2 limitations.
- `docs/navigation.json`: add the user guide and this plan with valid site links.

Command-help, navigation/site, link, and recorded-terminal tests must be updated intentionally; no stale “v2 is unsupported” statement may remain in a supported path without a version/context qualifier.

## 13. Rollback and migration policy

- The feature is opt-in per publication. Reverting to `--torrent-version=v1` for a later sequence does not alter any earlier signed hybrid snapshot.
- Old signed v1 snapshots require no migration. New readers must always support them.
- A failed hybrid publish leaves the prior verified snapshot and client state untouched. Staged unsigned metainfo can be discarded or regenerated; it is never selected as verified state solely because it exists.
- A consumer that cannot understand hybrid metainfo is not promised forward compatibility with new hybrid publications. It can continue reading old v1 publications; release notes must state this plainly.
- No rollback command rewrites repository identity, refs, content names, or old signatures. Cache pruning retains the existing verified-state protections.

## 14. Restartable implementation keystones

Each row is one reviewable commit after its tests are green. Update this table with the resulting commit/PR and any deviation before starting the next row. RED output belongs in the commit message or PR evidence. Do not implement a later row early merely because its code is nearby. On restart, use the first row not recorded as landed, inspect actual `git log`/`git status`, and rerun its focused gate rather than trusting this prose alone.

| Keystone | Scope and commit boundary | Gate required before commit | Current state |
| --- | --- | --- | --- |
| V0 — specification | This document and navigation/policy links only; no v2 production code | Documentation validation and maintainer-approved compatibility decision | **Landed as `0decc67` and pushed; implementation not started.** |
| V1 — metainfo core | Artifact hash-pair type, explicit hybrid builder/parser/verifier, vectors, hostile/fuzz tests | §10.1 RED then green; legacy artifact suite; package race test | **Landed as `3b3eae7`.** RED was the missing hybrid builder/full-v2 fields. Six independent known-answer vectors, exact legacy fixture, dual verification, hostile shapes, duplicate keys, race, and a 3-second/1.66M-exec fuzz run are green. |
| V2 — signed schema/state | Snapshot extension, dual lookup, hybrid publish option, staging/reopen persistence | §10.2 and §10.6 focused tests RED then green; legacy signature fixtures | **Landed as `c6353c6`.** RED was missing signed hash-pair APIs and publish mode/forwarding. Signed legacy/hybrid negatives, duplicate JSON keys, full-v2 lookup, exact metainfo matching, v1↔hybrid sidecar persistence, three-generation resume, CLI forwarding, and package race tests are green. |
| V3 — real transfer | Torrentx dual identity mounting, metadata/download APIs, v1/dual/v2-only real clients | §10.3 normal and race tests; no discovery/proxy shortcut | **Landed as `8ab2937`.** RED was missing full-v2 parsing/FetchSpec identity. Real TCP v1/dual/v2-only payload and exact-info tests pass; v2-only and Got full-v2 fetch validate complete layers. The engine never requests layers on v1-first mounts, so Got mounts v2-first and verifies the engine-installed v1 alias. Package suite/race and lint are green. |
| V4 — locators/discovery | Strict magnets, pointer/torrent integration, `got/v2` DHT record, dual announces, beacon E2E | §10.4 and beacon-only real UDP/transfer E2E | **Landed as `5243b3b`.** The application now consumes opaque single-/dual-hash identities; legacy-locator learning and shared real-TCP contracts pass. Dual magnet/codec negatives, independent signed records, equal-sequence conflict, propagation skew, legacy fallback, partial-route peer retention, and dual daemon announce lifecycle pass. `TestHybridBeaconOnlyResolveAndFetch` completes real private-UDP discovery and a full verified hybrid fetch with no peer hints. Affected package race suites and `make check` are green, including six-target cross-build. |
| V5 — proxy/seedbox | Dual registration on one session, lifecycle/status counts, remote-daemon persistence proof | §10.5 including measured TCP/stream counts and race tests | **Landed as `5082e23`.** Two hybrid artifacts expose four routes on exactly one authenticated publisher TCP session; concurrent real consumers use legacy and extended-short routes without credentials. Capacity rollback, wrong-key rejection, ambiguous-route refusal, drop/re-hold, proxy restart/reconnect, shutdown, and proxy no-repository-files checks pass. The remote-daemon pull E2E runs v1 and hybrid, persists exact snapshot/chunk metainfo and the mirror, and completes a fresh magnet clone after the original publisher closes; explicit peers now reach snapshot lookup. `make check`, affected race suites, and the full daemon race package (after test-only #122/#123 fixes in `b149a71`) are green. |
| V6 — documentation/release | All §12 documentation, skill/help/site updates, final plan evidence | §10.6 full local/cross gates and green PR CI | **Implementation `9e0c869`; release PR #124.** The operator guide, protocol/policy records, CLI help, seedbox/proxy/readiness documentation, and skill now describe the measured contract, including `magnet` versus dual `magnet-v2`, BTMH multihash normalization, and the unchanged v1 default. Final `make check` passed with six-target cross-build, terminal/site validation; final `make e2e` passed all 85 top-level tests; affected race suites and the full daemon race package passed. Green cross-platform PR CI plus merge is the release gate; this row does not satisfy V7. |
| V7 — public acceptance | Final plan update with merged commit and public transcript references | §11 fresh macOS→Segfault beacon-only HEAD/content proof plus legacy v1 check | Not started; no public proxy host currently known |

Commit messages should use `docs: specify BitTorrent v2 hybrid support`, `feat: create and verify hybrid metainfo`, `feat: sign dual artifact infohashes`, `feat: transfer hybrid torrents`, `feat: discover dual-hash publications`, `feat: route hybrid publications through got-proxy`, and `docs: publish BitTorrent v2 operations guide` respectively, subject to the actual reviewed diff.

## 15. Completion criteria

Issue #120 can close only when:

- [x] V0 specification is committed and linked (`0decc67`).
- [x] Legacy v1 publication fixtures and real transfer still pass unchanged (`make check`, V1–V4).
- [x] Explicit hybrid construction/parsing, signed full v2 hashes, strict hostile-input refusals, and persistence pass (V1–V4).
- [x] Real v1, dual, and v2-only anacrolix consumer transfers pass against hybrid metainfo (V3–V4).
- [x] Beacon-only discovery carries both snapshot hashes and verifies a hybrid clone without manual hints (`TestHybridBeaconOnlyResolveAndFetch`).
- [x] One authenticated publisher `got-proxy` session registers/serves every advertised v1 and v2-short route with measured connection counts (V5).
- [x] Remote daemon seedbox persistence and stateless proxy non-storage boundaries are tested and documented (V5).
- [x] All user/protocol/security/proxy/seeding/platform/skill documentation is updated and site/help checks pass (`9e0c869`).
- [ ] Full local, race, E2E, cross-build, and cross-platform CI gates are green; the PR is reviewed and merged.
- [ ] Fresh current-main public Segfault acceptance verifies HEAD and content, or the issue remains open with that specific gate explicitly unverified.

No row may be marked complete from code inspection or a library capability alone.
