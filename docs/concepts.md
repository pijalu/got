# How `got` works

This is the model behind the [README](../README.md): what a publication is made of, what a
consumer checks before it trusts anything, where the cache lives, and what the security model
rests on. The publisher's step-by-step guide is [`seeding.md`](seeding.md); using a publication
from plain Git rather than the `got` CLI is [`git.md`](git.md).

## The two sides

```
publisher:  plan objects → chunk packs → verify → torrent per chunk → sign snapshot
            → snapshot torrent → seed all → stable got1 beacon + pointer/packed diagnostics
consumer:   pointer | magnet | name → verify signature → download missing chunks → verify
            → index-pack → mirror → upload-pack
```

One publication writes:

- **chunk files** — self-contained Git packs, one torrent each, named after the SHA-256 of their
  bytes, built from an explicit ref allowlist in a staging directory (the live `.git` directory is
  never published);
- **torrent metainfo** per chunk;
- a **signed snapshot** naming the repository ID, source directory `name`, a monotonic `sequence`,
  the refs map and each chunk's info-hash, sha256 and size;
- a **separate torrent whose only content is that snapshot document**, which is what makes a
  magnet link possible: the info-hash of the snapshot's own bytes is the whole locator;
- the single mutable **pointer**, rewritten last — after the artifacts are staged, hashed and
  seeding — so an interrupted publish leaves the previous pointer intact.

Consumers apply the snapshot to a verified bare mirror and serve that mirror to
`git upload-pack` through `cmd/git-remote-got`, which is why clones and pulls behave like any
other remote.

## Beacon and private keys

A **beacon** is the stable, unique, public `got1…` key identifying one repository. `got init`,
`got publish`, and `got resolve` print that same beacon; later commits and publications change the
sequence, never the beacon. Cloning a beacon asks its BEP-44 DHT announcement for the newest signed
publication. The beacon is neither that announcement nor a peer address.

`got init` creates two independent private keys per repository: an ML-DSA-87 key that authenticates
snapshots and an Ed25519 key used only for BEP-44 discovery routing. The PKCS#8 key pair lives at
`<git-dir>/got/keys/repository.mldsa87.pem` (mode `0600`). Its public name is `got1` plus lowercase
base32 of the 32-byte discovery public key followed by the 48-byte SHA-384 digest of the ML-DSA-87
public key (132 characters total). Every signed snapshot carries the ML-DSA-87 public key; the
consumer checks both its signature and its digest against that ID. Discovery can therefore locate
content, but cannot authenticate it.

Losing the key pair loses the identity — consumers reject snapshots signed by a different
repository ID. Never commit it; it is inside `.git`, not in the working tree. There is no key
migration: a lost key pair cannot be recovered, and a deliberate new key pair creates a new
repository ID that must be shared.

## Named sources and independent forks

A checkout can retain several source beacons as ordinary named Git remotes. A stable source is written
as `got::got1…`; for example, `got remote add upstream got::got1…` retains a second source named
`upstream`. `got pull` continues to select `origin`, while `got pull upstream` selects only that named
source. With Git and the remote helper installed, `git fetch upstream` verifies and downloads the same
source without integrating it. Heads are kept under `refs/remotes/upstream/`, not written over origin's
refs, and a head that source stops publishing is forgotten from its namespace on the next pull, because
a snapshot is the beacon's complete ref set. Tags are the one namespace every remote shares: a pull
never moves a tag whose current target lies inside **another** remote's recorded history. It stops before
writing any ref and names the remedy, `got tag -d NAME` followed by the pull again; inside the selected
remote's own history, and for new tags, recording works as it always did. Each tag is also mirrored under
the publishing remote's own namespace, `refs/remotes/upstream/tags/NAME`: the ordinary tag stays where
`git tag`, checkout and describe read it, and the mirror makes which remote published a tag a ref lookup
rather than an inference. A mirrored tag the remote stops publishing is forgotten on the next pull, like
a head. Unknown or ambiguous selections
are errors, and so is a name `git remote add` would refuse. Use `got remote set-url` to replace a
retained locator's first URL and `got remote remove` to forget it.

A remote's URL may be a got remote — canonical `got::<locator>` (or the accepted `got://<locator>`
alias, which strips `got://` to the inner locator in `source.For` and the helper) — or an ordinary
Git URL — `https://`, `ssh://`, `git://`, `file://` or `user@host:path` — because a repository got
publishes can still have an `https` origin. In got URLs, a `file:` inner URI (`got::file:///path/pointer.json`,
`got://file:///path/pointer.json`) names a local pointer or `.torrent` document: its path is
percent-decoded once via `net/url` and its host must be empty or `localhost` (a remote
`file://host/…` authority is refused with `file URI host … is not local` rather than ignored or
turned into a UNC path). A plain `file://` remote URL without `got` routing is an ordinary Git URL:
`got pull` routes such a remote through canonical Git's own `git fetch --prune`: tracking heads under
`refs/remotes/REMOTE/`, tags auto-followed into the shared tag namespace, deleted heads pruned, and the
same fast-forward or `--merge` integration as a beacon pull. The tag mirror is written there too. This
path needs `git` on PATH and is refused with the beacon remedy without it; credentials, ssh
configuration and proxies behave exactly as they do for `git fetch`.

These relationships are **local configuration, not signed snapshot metadata**. A publisher can
authenticate its own repository, but cannot choose which additional identities a consumer should trust.
A consumer opts into each named beacon explicitly. Peer addresses and other locator hints remain
untrusted routing information under the same rule.

A read-only clone can become an independent publisher without any upstream private key. `got init` in
that clone creates a fresh key pair and beacon, preserves the upstream `origin`, and starts a separate
publication sequence. The fork maintainer commits and runs `got publish` normally. Collaborators who
choose the new beacon can clone, fetch, and pull it just like the upstream; they can also retain both as
separate remotes. No central fork registry or write permission on the upstream is required.

The [consumer quickstart](quickstart/consumer.md) contains the complete recorded fork and named-remote
workflow.

### Collaborating through pull

Nothing in got grants write access to somebody else's repository, and nothing needs to: collaboration is
the Git flow it always was, with publication instead of push. Two people, Ada and Ben, work on one
project:

1. Ada publishes. Ben clones her beacon. The clone is read-only and already a seeder: while it runs it
   serves the chunks it verified, so every reader adds availability for the next one.
2. Ben wants to change something. `got init` in the clone creates his own key pair and beacon and leaves
   `origin` pointing at Ada. He commits and runs `got publish`; his sequence 1 is signed by his beacon.
   Only the chunks his commits introduced are published: every chunk boundary is derived from the
   objects themselves, so the chunks he shares with Ada keep their names, and the clones that already
   hold hers need none of them again.
3. Ben sends Ada his beacon line. Ada retains it as a second source, `got remote add ben got::got1…`,
   and looks at it without changing anything: `git fetch ben`, or `got pull ben` when she wants it in
   her checked-out branch. The heads land under `refs/remotes/ben/`; her own `origin` namespace and
   tags are untouched.
4. Ada's branch and Ben's have diverged, so `got pull ben` refuses and records his tip. She chooses
   `got pull ben --merge` for a merge commit, or `got rebase refs/remotes/ben/main` to replay her own
   commits on top of his. Both results are ordinary commits she can publish.
5. Ada runs `got publish`: her sequence 2 carries the merged history, and again only the new chunks —
   the merge commit, its tree, and whatever Ben added that her earlier chunks did not hold.
6. Ben runs `got pull` (origin, Ada) and gets the merged result; anyone cloning either beacon pulls
   from whichever of them is online, because both seed the chunks they share.

Steps 3–6 repeat for every exchange. Each side publishes under its own beacon, each consumer names the
beacons it trusts as remotes, and the only thing that ever moves is a signed snapshot. The fork is not a
special object: it is a second repository that happens to share most of its chunks with the first.

## Chunks, and why forks are cheap

A chunk's name is the SHA-256 of its bytes, so **identical objects always produce the same
torrent and the same info-hash**, whatever repository they appear in. Publishing a fork therefore
re-publishes only the chunks it actually added, and a peer that holds only the upstream's chunks
can still serve most of a fork's clone. Every repository in one client cache shares the same
content-addressed chunk directory. A cached or downloaded chunk is used only after its metainfo,
SHA-256, size, pack, and reconstructed refs satisfy the selected repository's signed snapshot. A seed
that learned common bytes through repository A can therefore serve repository B without becoming a
trust anchor for either one. Discovery and peer hints are merged per chunk info-hash, so a peer need
not hold either repository's complete publication.

One caveat: pack bytes are deterministic per engine, not across engines. The same objects packed by
canonical `git` and by the built-in go-git engine are both valid packs but produce different chunk
names, so a publication's chunks depend on the engine that built it. That is safe — the snapshot signs
the digests it produced — and it is proven safe, not assumed: tests make each engine index, verify and
read the other's pack, and a publisher with no `git` installed is exercised end to end in the suite.
The one practical consequence: a fork seeds its upstream's chunks only when it publishes with the same
engine.

## Locators: packed link, pointer, magnet, torrent file, name

| locator | what it is | why you would use it |
| --- | --- | --- |
| **beacon** | the stable, unique public `got1…` repository key, resolved through a BEP-44 DHT item signed by the discovery key | the normal handoff: one stable key for cloning and following the newest publication |
| **packed link** | `gotp1:…`, ~160 characters: got1 identity payload, sequence, snapshot info-hash, peers | an explicit immutable pin or offline handoff with peer hints |
| **pointer file** | a small JSON file naming the newest snapshot and the peers serving it | local convenience, CI, a hand-off that is not public |
| **magnet link** | `magnet:?xt=urn:btih:…` — the info-hash of the signed snapshot torrent, with optional `x.pe` peer hints | self-contained sharing; nothing mutable is transmitted |
| **torrent file** | `…torrent` — the standard BitTorrent document for the snapshot torrent, with the publisher's addresses under `nodes` | a file can travel where a message cannot: an attachment, a USB stick, a download directory, a script |

Apart from the beacon, these locators are **hints, never trust roots**. A beacon additionally pins
the repository identity that the snapshot signature must match. A locator decides *where* bytes are;
the signature and
the signed digests decide *what* they are. A hostile pointer, magnet, torrent file or packed link
can therefore only make a client fetch bytes that fail verification.

### What a packed pin is made of

The normal beacon is just the stable repository identity; the signed DHT item supplies the newest
sequence and snapshot info-hash. A packed pin instead carries the routing facts directly.

A packed pin has four facts a remote consumer cannot derive: the repository identity payload,
the pinned sequence (1-9 bytes), the snapshot info-hash (20 bytes) and the peers to ask (7 bytes
each for an IPv4 address and port). Gotp1 carries the 80-byte got1 payload, so the common one-peer
form is about 160 characters after binary packing and base64url encoding. Other prefixes, payload
lengths and wire-format versions are rejected.

A pointer file is not portable in the first place — its `snapshot` and `artifacts` entries name
paths on the publishing machine. The packed link carries identity and digests instead of paths,
which is compact and correct off-host. The one thing it omits, the artifact list, is in the signed
snapshot, so it is fetched, not trusted.

A packed link expands to a magnet link internally, so a consumer runs the magnet path — one
verification pipeline, not two. Its sequence is pinned in the snapshot torrent's name
(`<repoID>.<sequence>.snapshot.json`), which is why a packed link refuses a different publication
while a bare repository name follows the newest one.

### Following, with a stable key or an explicit pin

The normal workflow is direct: `got publish` prints `beacon got1…`, and cloning that key records
`got::got1…` as `origin`. Every later `got pull`, `git fetch`, or `git pull` resolves the newest
signed sequence through the DHT, including new branches and tags.

A packed link has a different compatibility requirement: clone *exactly* the publication it pins,
then allow later pulls to follow the repository. Got records both by writing a marker into `origin`:
a clone from a pin records `got::follow:<locator>`. A later `got pull` or `git pull` reads `follow:`,
asks the DHT for `<repoID>`'s newest snapshot, and — this is the part that makes it work on a LAN —
carries the link's peer hints into that lookup, because the DHT can only advertise the address it
sees from outside. If the name cannot be answered for availability reasons (offline, publisher
unreachable, lookup timeout) the pinned publication answers from the cache and the pull says so.
An integrity failure on the newest beacon — equivocation, an unsigned or malformed item, a bad
signature or key commitment, or an equal-sequence conflict — is fatal and never falls back to the
pin (caller cancellation never falls back either); if a pin fallback on availability failure also
fails, the pull reports both errors. Once `Resolve` chooses a branch, `MetainfoFor` asks that
branch's resolver directly, so a pinned fallback never stalls on per-artifact DHT lookups.
Following is an improvement over the pin,
never a requirement, so no locator form is made mandatory. `got pull --follow` applies the same
behavior to a locator you typed, and `got remote set-url origin got::follow:<locator>` makes it
permanent for an existing clone.

Every pin follows, including a pointer file: it names its repository inside its own document, so a
clone from `--pointer` records `got::follow:/path/to/pointer.json`. The path keeps answering when
discovery is off, which is why it is recorded rather than the name it contains.

A `.torrent` file is the same publication in BitTorrent's own document format. Its info dict is
copied byte for byte from the snapshot torrent, so the info-hash it carries is the one the magnet
and packed links carry; got adds a `nodes` list (BEP 5) holding the publisher's dialable
addresses, which is what makes the file work on its own. It is about 189 bytes — heavier than a
packed link, but a file can be attached, copied to a USB stick or fetched by a script where a chat
message cannot. Because the document carries the info dict, a consumer holding it needs no BEP-9
metadata exchange: the first request can already be for the snapshot's pieces. Cloning from a file
records the **magnet link** it names as the origin, not the path, because a path stops working on
the next machine.

Magnet parsing is strict on purpose. A legacy link has one `urn:btih` hash (40 hex or 32 base32).
A dual link adds one `urn:btmh:1220` topic followed by the full 64-hex SHA-256 identity; a v2-only
link has that BTMH topic alone and is usable only when the exact metadata is valid hybrid metadata.
Every parameter nothing here can honour — the webseed and discovery hints (`ws`, `as`, `xs`), and
anything else unknown — is **rejected with a reason** instead of being ignored, because a silently
dropped parameter would promise reachability the client cannot deliver. `tr` is the one exception:
it names announce targets the swarm honours (see [`seeding.md`](seeding.md#advanced-trackers)). The
[hybrid publication guide](bittorrent-v2.md) explains format selection and identity fallback:

```console
$ got resolve --magnet 'magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&ws=http://webseed.example/file'
got: invalid magnet link: parameter "ws" is not supported in magnet v1
```

`x.pe` peer hints are optional. A link that carries them dials exactly those
addresses and needs nothing else — the hints are the whole network definition
its publisher chose, so such a link never touches the DHT. A link that names its
swarm by info-hash alone (`magnet:?xt=urn:btih:<hash>` with no `x.pe`) is
usable wherever discovery is on: the same DHT announces that make a
name-only `got1…` clone work also answer per info-hash, so the snapshot and
every chunk are found without a single explicit address, and the client
announces what it just verified like any other swarm member. With `GOT_DHT=off`
(or `--offline`) the peer-less link is refused up front, naming the remedy:

```console
$ got resolve --magnet 'magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567'
got: dht discovery is disabled: the locator names no peers and discovery is off: set GOT_DHT=on (and GOT_DHT_BOOTSTRAP for a private swarm), pass --peer, or ask the publisher for the packed line `got publish`/`got serve` prints, which carries its address
```

Peer discovery has one owner: `internal/dhtx` resolves repository names and hands peer lists to
the torrent client, whose own DHT is switched off (`NoDHT`) so the two cannot disagree or
duplicate the work. PEX stays on, and both paths drop addresses that name this node, so a seeder
never dials itself through a router that will not hairpin.

`GOT_DHT=off` (or `--offline`) disables name discovery; `--bootstrap NODE` points a client at a
private DHT instead of the public routers.

## What an update costs, and the knob that decides it

History is split into chunks before anything is signed, and a chunk's identity is its bytes: an
update re-sends only the chunks whose object lists changed. Boundaries are content-defined — a
commit's own id decides whether it may end a chunk — so appending to a fork leaves the earlier
chunks identical to its upstream's.

That makes the chunk size the number that decides what an update costs. It is `--chunk-bytes`
(`GOT_CHUNK_BYTES`), default **512k**, measured on a five-commit fixture of 300 KB files:

| target | chunks | an update rebuilds |
| --- | --- | --- |
| 4 MB (the old behaviour) | 1 | 1 of 1 — the whole repository |
| 512 KB (default) | 3 | 1 of 3 — about a third |
| 64 KB (`--chunk-bytes 64k`) | 5 | 1 of 5 |

The trade is torrent count against update size: a smaller target means more torrents (and one DHT
announcement each) but a publication that costs roughly one chunk instead of the repository. This
repository (7 MB of history) plans 13 chunks at the default.

## Verification order

Fixed and load-bearing — every consumer runs it before a single object reaches Git:

1. Repository ID, snapshot format 2, and the ML-DSA-87 public key's SHA-384 commitment.
2. ML-DSA-87 signature over the RFC 8785 JCS canonical snapshot bytes with that committed public key.
   Ed25519 repository signatures and all other formats (including format 1) are rejected.
3. Sequence monotonicity against `state.json` — applying a snapshot lower than the recorded
   sequence, or an equal sequence with a different digest, is always fatal. (For a beacon naming
   an older sequence than `state.json`, see [Freshness policy](#freshness-policy).)
4. Per-chunk info-hash plus the signed sha256 and size.
5. `git index-pack` for every chunk and `git fsck --strict` (or the built-in engine's equivalent,
   which enforces the same rules — the parity suite runs every crafted hostile object past both
   engines and requires the same verdict).
6. Applied refs equal the signed refs map, exactly.

On the magnet path the snapshot torrent's bytes are bound to the link's info-hash by the torrent
piece hashes before the same order runs, which is why a hostile link fails at the signature stage
and a renamed snapshot torrent fails the name/content cross-check.

Discovery never becomes a verification step: anything that finds content may only decide what to
*request*. Availability failures are reported as availability failures, never as integrity
failures, or the reverse.

### Snapshot canonical bytes (RFC 8785 JCS)

Snapshot format 2 signs **RFC 8785 JSON Canonicalization Scheme (JCS)** bytes, not Go struct field
order. A non-Go implementation following RFC 8785 verifies the same signature.

The exact signed message is:

1. The 16-byte domain separator `got/snapshot/v1` followed by one NUL byte (`0x00`) — a fixed signature
   key-use tag kept unchanged; the schema version is the signed `"format":2` member.
2. Immediately followed (no separator byte between NUL and `{`) by the UTF-8 bytes of the JCS canonical
   JSON object **with `signature` omitted** (the field is absent, not `""` and not `null`).

JCS canonical rules for snapshots:

- **Keys sort by UTF-16 code units** in every object (`head`, `refs`, `extensions` including nested
  extension objects, and each artifact object). Astral characters like `😀` (U+1F600, lead surrogate
  `D83D`) sort before BMP characters `U+E000`–`U+FFFF` such as U+FFFD — the reverse of UTF-8 byte order.
- **Strings use minimal ECMAScript escaping:** `\"`, `\\`, `\b`, `\f`, `\n`, `\r`, `\t`, and lowercase
  `\u00xx` only for other characters below U+0020. `<`, `>`, `&`, U+2028, U+2029, and non-ASCII text
  (for example `é` or `日本語`) appear as literal UTF-8, never `\u003c` or `\u2028`.
- **Numbers are integers only:** optional `-`, digits with no leading zero, and `-0` normalized to `0`.
  `int64` and `uint64` values serialize as exact decimal digits (no `float64` rounding). Floats and
  exponents (`1.0`, `1e3`) are refused because no snapshot field is a float.
- **Arrays keep their element order** (the artifact list order is signed); separators are `,` and `:`
  with no spaces, and there is no trailing newline. `previous` and `upstream` are `null` when unset;
  `extensions` is `{}` when empty.

Malformed inputs fail before verification, never silently normalized: invalid UTF-8 in raw JSON or in
any Go string/key is rejected instead of replaced with U+FFFD; unpaired `\ud800`-style surrogate escapes
are rejected (so `"\ud800"` and literal U+FFFD cannot canonicalize identically); duplicate object keys
(including escape spellings like `"a"` and `"\u0061"`) are refused; nesting deeper than 64, unknown
top-level fields, trailing JSON values, and documents over 1 MiB are refused.

On the wire or on disk, the snapshot file is readable indented JSON that includes `"signature"` and a
trailing newline. The signature binds the **JCS value**, so a relay or tool reformatting whitespace,
reordering keys, or writing `\u0065` for `e` does not break verification. `Digest()` is SHA-256 over
the domain-prefixed JCS bytes and is what equal-sequence conflict checks compare.

Format 2 is a clean versioned break from format 1 (whose canonical bytes used Go struct field order and
an empty `"signature":""` member). Format-1 snapshots fail format validation immediately with
`unsupported snapshot: format 1, this build supports 2` before signature checking — there is no
legacy verifier or `--allow-stale` override for them (`--allow-stale` only relaxes sequence freshness,
never format or signature checks). Other version numbers are independent and unchanged: Git
`objectFormat` is still `"sha1"`, BitTorrent `--torrent-version` is still `v1` or `hybrid` (and the
`got.bittorrent.v2` extension `format` is still `1`), pointer files still use `format: 1`, and `got1`
identities and `gotp1:` links are unchanged. The normative byte-level specification and a fixed
cross-language test vector are in `docs/decisions.md` under *Snapshot bytes are RFC 8785 JCS with
format 2*.

### Freshness policy

Consumers distinguish three freshness failure classes; the normative rule is recorded in
[`decisions.md`](decisions.md):

1. **Integrity and authenticity failures — always fatal.** Equivocation (conflicting items at one
   DHT sequence, or equal snapshot sequence with a different digest), unsigned or malformed signed
   DHT items, bad ML-DSA-87 signatures, key-commitment mismatches, and snapshot digest or
   repository mismatches exit non-zero. They never serve from the cache or fall back to a `follow:`
   pin, and `--allow-stale` never overrides them.
2. **Beacon sequence rollback — refused non-zero by default, explicit `--allow-stale` opt-in.**
   When a DHT beacon names a sequence lower than the highest sequence `state.json` already
   verified, `got resolve`, `got pull`, and `got clone` fail with `beacon sequence rollback:
   beacon sequence X is older than verified sequence Y; pass --allow-stale to use the cached
   verified snapshot`. With `--allow-stale` (or `GOT_ALLOW_STALE=1` for `git-remote-got`, which
   `got clone --allow-stale` passes to the helper), they use the verified cached snapshot at the
   recorded sequence with a stderr warning naming both sequences and `--allow-stale`. The
   `state.json` `CheckSequence` guard is unchanged, so an older snapshot is never applied to local
   state.
3. **Availability and eclipse — last verified cache with a distinct warning.** When the DHT is
   unreachable, lookup times out, or the item is missing for non-integrity reasons, the resolver
   serves the last verified local snapshot (*stale but authentic*) and warns
   `beacon unavailable (...); using last verified local snapshot sequence N (stale but authentic)`.
   A caller cancellation (`context.Canceled`) never falls back to the cache.

`follow:` origins follow the same split for their pinned fallback: availability failures may use
the pin with a warning, integrity failures never do, and `MetainfoFor` queries the branch that
answered `Resolve`.

## The consumer cache

`$GOT_CACHE`, else `$XDG_CACHE_HOME/got`, else `~/.cache/got`, one directory per repository ID:

```
~/.cache/got/cache.lock                    cache-root lock: shared by fetch and the serving
                                           commands, exclusive for prune
~/.cache/got/repos/<got1-repository-id>
  mirror.git/                 verified bare mirror; upload-pack serves this
  snapshots/<sequence>.json   verified snapshot history
  state.json                  highest verified sequence + digest (rollback guard)
  lock                        one fetch at a time per repository
~/.cache/got/chunks/chunk-<sha256>.pack   content-addressed chunk store, shared by every
                                          repository in this cache root: cloning a fork after
                                          its upstream downloads only the new chunks
~/.cache/got/dht/<repository>/            DHT peer state for name resolution
~/.cache/got/magnets/<snapshot-infohash>/ snapshot torrent data dir (magnet path only)
```

`state.json` is the rollback guard: a snapshot whose sequence is lower than the recorded one, or
equal with a different digest, is refused before any artifact is touched (`CheckSequence`).
`--allow-stale` never relaxes that guard: beacon rollback opt-in serves this already-verified
cached snapshot rather than applying an older one.

That layout grows with every verified snapshot by default: without pruning, a verified snapshot
stays so the clone keeps working offline and so the guard keeps its evidence. A subscriber to an
active repository therefore accumulates snapshots until it runs `got cache prune`. `got cache info` shows what is there:

```console
$ got cache info
cache /work/consumer-cache
chunks 2 packs 783 bytes
repositories 1 total 51191 bytes
repository got1y2tpwo34au3kzgtmarlqdrsinihj4ups3lebaui3ecw5yw2ragrfry33ylwxv3gp3drm4t3b2lrbjppimuo3jjncaa6ehcrgy5j3bimkzxgafqc6hc2g6s7cmvyhgtq7
  sequence 2
  snapshots 2 1,2
  bytes 50408
```

`prune` keeps the newest `--keep` snapshots, every snapshot at or above the sequence the state
record names, and every pack a retained snapshot references — and deletes the rest, with each
deleted pack's torrent document. It never touches `state.json`, the mirror of the newest verified
snapshot, or the torrent database, so the guard still refuses an older sequence and offline work
still answers afterwards. A prune also waits for you: it takes the cache's exclusive lock, so it
will not start while a clone, fetch, `got seed` or `got serve` is using the cache, and the
serving commands hold that same lock so prune cannot delete a pack they have open. A running local
daemon is coordinated with as well: by default `got cache prune` asks it to quiesce its cache-root
seeds, run the prune under the exclusive cache lock, and rescan and resume surviving seeds (publisher
seeds in their own directories keep serving throughout). When no local daemon is running, prune
falls back to pruning directly; once a daemon answers or another daemon probe error occurs, that
error is reported rather than falling back to an uncoordinated direct prune. `--no-daemon` (or
`--daemon off` / `GOT_NO_DAEMON=1`) bypasses the daemon and prunes directly (reporting a lock
conflict if another process holds the cache). A remote `--daemon-endpoint` is refused: `cache prune`
is a local operation (`cache prune is a local operation; unset the remote daemon endpoint and retry`).

## Git is optional

`got` is an all-in-one Git client, not a wrapper: `init`, `add`, `commit`, `log`, `diff`, `show`,
`branch`, `checkout`, `merge`, `rebase`, `tag`, `remote`, `pull`, `publish`, `resolve`, `clone` and
`daemon` all work with no
`git` binary on `PATH`. If git is installed it is used, because it is the reference implementation
and the authoritative path; on a machine without git the built-in
[go-git](https://github.com/go-git/go-git) engine answers the same questions — pack assembly, pack
indexing, ref reconciliation and strict fsck parity (object re-hash, ref-root resolution and
reachability, plus `git fsck --strict`-parity content checks on tree modes/sort order/duplicate and
invalid names and commit/tag headers and identity-date grammar, in `internal/gitlocal/fsck_strict.go`), in the same verification order,
with the same refusals.

Two server-side wire operations still need canonical git. Serving `git clone got::<locator>` (canonical) or
`git clone got://<locator>` (alias) to a third party needs
it because that client *is* git — the helper serves the verified mirror through `git upload-pack`.
And the publisher daemon receiving a push needs canonical git ≥ 2.40 on its host to run `git receive-pack`
plumbing. On the pushing client, by contrast, `got push` works without `git` through its built-in
receive-pack client and drives `git push` (which needs canonical git ≥ 2.40 and the helper on the
client) only when canonical git is installed; plain `git push` against a `got::` remote always needs
canonical git and the helper on the client ([`git.md`](git.md#push)). `got clone` and `got pull` have no such requirement.

A repository `got` writes is an ordinary repository: canonical `git` opens it without repair and
`git fsck --strict` stays clean, which the test suite checks rather than asserts.

## Being a good peer

Every verified chunk stays servable, so a consumer is a peer, not a leecher:

```console
$ got seed --cache ~/.cache/got        # serve and announce everything this cache holds
$ got daemon start                     # the same job, kept alive past this terminal
$ got clone --peer 192.168.1.20:6881 --magnet 'magnet:?xt=…' dir   # dial an explicit peer for bytes
```

`--peer ADDR[,ADDR]` adds dial hints to any clone, fetch or resolve; it supplements discovery
rather than replacing the snapshot locator, because the bytes and the signed record are found
separately. A bare repository name still needs its DHT item; a pointer or a magnet already
carries everything except the addresses.

`got publish` and `got serve` announce what they seed immediately, refresh every 30 minutes, and
deregister on exit. The daemon announces what it holds for as long as it runs — `got publish`
hands its swarm over on ctrl-c, so the seed survives the terminal
([`seeding.md`](seeding.md#advanced-the-seeding-daemon)). A partial holder is useful: peers merge
their sources per chunk, so the chunks you happen to have count.
[`seeding.md`](seeding.md) covers what a cache node serves and what it costs.

## Security model

Trust rests on the repository key, not on the transport:

- a pointer or a magnet link is unauthenticated input, so a hostile one cannot inject content;
- equal-sequence conflicts, equivocation, unsigned or malformed items, and bad signatures or key
  commitments are integrity failures: always fatal, never served from cache or a `follow:` pin,
  never overridden by `--allow-stale`;
- a beacon naming a sequence lower than `state.json` is refused non-zero by default (`--allow-stale`
  opts into the already-verified cached snapshot with a stderr warning);
- DHT unavailability or eclipse serves the last verified local snapshot (stale but authentic) with
  a distinct stderr warning, while `state.json` `CheckSequence` still guards every applied snapshot;
- the swarm is read-only and writes are keyed: a push (`got push`) authenticates with the
  repository's own signing key, so there is no anonymous write path to attack — a stranger
  gets a refusal, not a write;
- published snapshots cannot be revoked, only superseded — if a secret reaches a published
  commit, rotate the secret;
- torrents add no privacy: publishing reveals peer addresses and there is no access control.

Refused loudly, never partially published: SHA-256 repositories, shallow or partial repositories,
alternates, symlinks inside artifacts, thin packs, Git LFS pointer blobs, oversized metainfo.

**Git LFS pointers.** Real LFS payloads live outside Git (in `.git/lfs/objects`) and got never
transfers them, so by default `got publish` refuses a repository whose Git objects contain committed
LFS v1 pointer blobs. Detection checks blob content, not `.gitattributes` filenames, and runs
identically on both Git engines through the shared `gitops` boundary: only blobs of 1–4096 bytes
whose content is a strict LFS v1 header (`version https://git-lfs.github.com/spec/v1`, `oid sha256:`
with 64 lowercase hex digits, `size` with non-negative decimal digits, optional LF or CRLF line
endings and optional `ext-` extension lines) match. Real binary payloads at LFS-tracked filenames and
ordinary text mentioning `git-lfs` publish normally. The scan covers blobs reachable from published
`refs/heads/*` and `refs/tags/*` (including non-HEAD branches, tags and older commits, never
unreachable or dangling objects). The error names offending paths (`oid <hex>` for blobs found only
in historical commits). The check runs before packing, staging, seeding or committing state and
pointer files, so a refused publish advances nothing. `--allow-lfs-pointers` is the explicit opt-in:
it prints a warning on stderr (never stdout) and publishes pointer stubs whose clones contain
pointer files, not LFS payloads. Daemon auto-publish (source watcher and publish jobs) and push
always refuse LFS pointers; run `got publish --allow-lfs-pointers` in the registered source to
publish a sequence containing pointers explicitly.

## What is proven, and what is not

Proven: the vertical slice end to end against real `git` (`make e2e` drives real clone, fetch and
pull), interop in both directions with canonical git, rollback and equivocation refusal, forged
signature and forged item refusal, path traversal and corrupt pack refusal, cross-machine transfer
over a LAN address (publish on one cache, clone and pull on another with `git` absent from `PATH`),
a clone crossing a real NAT through a forwarded port (`make e2e-nat`), a publisher behind a NAT
becoming reachable through its own UPnP mapping (`make e2e-nat`), a mainstream third-party
BitTorrent client fetching a publication byte for byte (`make e2e-interop`), two dozen concurrent
consumers served by three seeders within their peer cap (`make e2e`), and the per-target build/test
matrix in [`platforms.md`](platforms.md). These proofs run in CI, not only on a developer's machine:
`network proofs (docker)` in `.github/workflows/ci.yml` runs `make e2e-nat` and `make e2e-interop`
on `ubuntu-latest` on every pull request and push to `main` (with container images defaulting to
AWS Public ECR's Docker Hub mirror, and optional Docker Hub login only when repository credentials
are configured), and the `e2e` jobs run `make e2e` on `ubuntu-latest` and `macos-latest`.

Not proven: real-internet scale (thousands of peers across networks), carrier-grade or symmetric
NAT traversal, and clients that would have to reach the seeder by magnet or DHT alone. `got` listens
on every interface by default and advertises a routable address (the host it was told to bind, else
the host's outbound address, else the router's external address over UPnP, PCP, or NAT-PMP), so a
publication is
consumable from another machine on the same network, or through a router that maps ports — the
transcripts for each of those claims are in [`platforms.md`](platforms.md).
