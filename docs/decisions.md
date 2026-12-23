# Architecture decisions

Why `got` works the way it does. Each entry states a decision and the reason that forces it; the
manual pages describe how to use the result. If a reason stops holding, the entry is what has to
be argued with before the behaviour changes.

## Identity and trust

**Repository identity is a self-certifying key.** A repository is a `got1…` ID derived from its
ML-DSA-87 public key, and every snapshot carries that public key inside the signed bytes. An
identity is therefore created by the publisher alone and can be checked without asking anyone.
A name, domain, account, or certificate would put a third party in the position of minting and
revoking identities, and any such party is exactly the privileged node the design forbids.

**Discovery keys are separate from signing keys.** The BEP-44 DHT announcement is signed with an
independent Ed25519 key, which is the only key that goes into the short DHT item space. The DHT key
authorizes routing to content, never content itself: a compromised discovery key costs reachability,
not authenticity. Keeping one key for both would put snapshot acceptance inside a system whose
items are small, public, and gossiped.

**Verification order is fixed and fail-closed.** Snapshot format 2 and the requested repository first, then
the signature over the canonical bytes, then sequence monotonicity against the cache, then per-chunk
info-hash plus `sha256` and size, then `git index-pack` and `git fsck --strict`, then refs equality,
and only then `upload-pack` to Git. Each step is cheap and fatal, so the expensive steps never run on
bytes that already failed, and no partial chain is ever served. A consumer that cannot complete the
order refuses instead of degrading: no format downgrade, no hash fallback, no "trust on first use".

**Hints are never anchors.** Locators, pointers, trackers, relays and peers only say where to look.
Whatever arrives from them is judged by the signature and digest chain, so a hostile hint can waste
time or deny service but cannot change what is accepted.

**Sequence is the only ordering.** Equal sequence with a different digest is fatal, not a conflict to
resolve, because two signed snapshots at one sequence number mean the key leaked or the publisher
forked itself, and neither can be repaired by picking a winner.

**Freshness separates integrity, sequence rollback, and availability.** Three failure classes have
three different policies, reconciling fail-closed verification with eclipse survival:

1. **Integrity and authenticity failures are always fatal.** Equivocation (the same DHT sequence
   serving conflicting items, or an equal sequence with a different snapshot digest), unsigned or
   malformed signed items, bad ML-DSA-87 signatures, key-commitment mismatches, and snapshot digest
   or repository mismatches refuse immediately with a non-zero exit. They never fall back to the
   local cache or to a `follow:` pin, and `--allow-stale` never overrides them. Caller cancellation
   (`context.Canceled`) likewise never falls back to cache or pin.
2. **Beacon sequence rollback is refused non-zero by default, with an explicit `--allow-stale`
   opt-in.** When a DHT beacon names an item sequence lower than the sequence `state.json` already
   verified, resolution returns a typed `dhtx.ErrStaleBeacon` (`*StaleBeaconError{Got, Want}`)
   naming both sequences and the remedy flag, and `got resolve`, `got pull`, and `got clone` exit
   non-zero instead of silently succeeding with stale bytes. Passing `--allow-stale` (or
   `GOT_ALLOW_STALE=1` read by `git-remote-got`, which `got clone --allow-stale` sets for the helper)
   serves the already-verified cached snapshot with a stderr warning naming both sequences and the
   flag. The `state.json` `CheckSequence` backstop is never relaxed: applying any snapshot lower
   than the recorded sequence, or equal with a different digest, remains fatal.
3. **Availability and eclipse failures use the verified cache with a distinct warning.** When the
   DHT is unreachable, a lookup times out, or the item is missing for non-integrity reasons, the
   resolver serves the last verified local snapshot — **stale but authentic** — with an explicit
   `beacon unavailable (...); using last verified local snapshot sequence N (stale but authentic)`
   warning that is distinct from the rollback warning.

For `follow:` locators, the same split governs the pinned fallback: `following.Resolve` falls back
to `pinned` on availability failures (with a stderr warning) but never on integrity failures
(returning `follow newest beacon failed integrity check: ...` immediately without touching the
pin), reports both causes when the pin also fails, and records its chosen branch under a mutex so
`MetainfoFor` asks `pinned` (not `newest`) after a pinned fallback and `newest` after a newest
result. `following.String()` emits the full `follow:<inner-pin>` locator so parsing it back yields
the same pin locator and peer hints.

Why the split: an eclipse or offline publisher can only *hide* newer work, so answering from the
last verified cache is safe and keeps clones working; an actively served lower-sequence beacon is
an explicit regression signal, so it fails loudly unless the user opts into the verified cache;
and accepting or masking an authenticity failure is never a freshness trade-off a flag may buy.

**`got publish` commits staged outputs before publisher state, and rolls back on commit error.** Output
targets are preflighted before packing or seeding, every output (`.torrent`, pointer, `state.json`) and
link is computed in memory, and all files are staged to fsynced temporary files in their destination
directories before any target changes. Commit renames run `.torrent`, then pointer (still the last
consumer-reachable locator), then `state.json` last, under an exclusive per-repository lock
(`.git/got/.publish.lock`). If a rename fails mid-commit, targets already renamed in that transaction
are restored from in-memory prior bytes via atomic temp-and-rename (or removed if newly created) in
reverse order; rollback errors are joined with the primary error rather than masking it, and a rollback
failure explicitly reports that paths may have diverged. A seeder created by the failed publish is
closed only after rollback has been attempted, so no surviving pointer points at a closed seeder; a
caller-supplied shared seeder is never closed by publish. Multiple files cannot commit as one atomic
filesystem transaction across power loss: a crash between the pointer rename and the `state.json` rename
can leave the pointer one sequence ahead of `state.json`, so the next publish computes its sequence as
`max(state.json sequence, existing same-repository pointer sequence) + 1` and never reuses a sequence
already advertised on disk. Daemon pushes keep their separate push transaction-journal protocol.

## Formats and costs

**Snapshot bytes are RFC 8785 JCS with format 2; format 1 is refused, never dual-verified.** Signing
needs deterministic, language-neutral bytes. Format 1 canonicalized Go struct declaration order via
`encoding/json` (which also always escapes U+2028/U+2029 and includes `"signature":""` because the
`signature` JSON tag has no `omitempty`). Go struct order and Go escaping quirks are not a cross-language
standard: a non-Go `got` implementation cannot reproduce those signatures by following RFC 8785, and
quietly redefining format 1 would make pre-change signatures fail with misleading signature errors.
So snapshot `Format` is bumped to **`2`** (ML-DSA-87 over RFC 8785 JCS), and format 1 fails loudly during
format validation with `ErrUnsupported` (`unsupported snapshot: format 1, this build supports 2`)
before signature verification — no dual verifier, no legacy fallback, no migration command. Per the
pre-1.0 clean-break policy, old format-1 signatures are not accepted by format-2 builds; publishers
publish a new sequence that carries `format: 2` (sequence monotonicity and `ObjectFormatSHA1 = "sha1"`
are unchanged — snapshot `format` and Git `objectFormat` version independently, as do BitTorrent
v1/hybrid metainfo versions, pointer `format: 1`, `got.bittorrent.v2` extension `format: 1`, `got1`
identities and `gotp1:` links). Unknown top-level fields are still refused by `Decode`.

Normative signed-byte layout for snapshot format 2:

- **Message bytes** = `domain || canonicalBody`, where `domain` is the exact 16-byte sequence
  `"got/snapshot/v1\x00"` (ASCII `got/snapshot/v1` followed by one NUL byte; hex
  `676f742f736e617073686f742f763100`). The domain tag is a fixed signature key-use separator and keeps
  its literal string across snapshot format numbers so domain separation from every other ML-DSA-87
  use never shifts; the signed `"format":2` member plus mandatory format validation before verification
  distinguish format 2 from format 1.
- **`canonicalBody`** is RFC 8785 (JSON Canonicalization Scheme) applied to the snapshot JSON object
  with the top-level `signature` member **omitted** (never `"signature":null`, never `"signature":""`).
  This is a deliberate format-2 decision made while bumping `Format`: signing never covers a placeholder
  signature value, and `CanonicalBytes()` does not depend on `Signature` at all. All other 13 snapshot
  members (`artifacts`, `extensions`, `format`, `head`, `name`, `objectFormat`, `previous`, `publicKey`,
  `publishedAt`, `refs`, `repository`, `sequence`, `upstream`) are always present in canonical bytes:
  `previous`/`upstream` are `null` when nil, and `extensions` is `{}` when an empty non-nil map (publish
  always sets `{}`). `Encode()` for storage/wire transport still writes indented JSON with `signature`
  present and a trailing newline; the signature covers `CanonicalBytes()` (`domain || canonicalBody`),
  never the storage formatting. Verification decodes the wire JSON, re-canonicalizes with JCS, and runs
  `mldsa.Verify` with empty context — so different whitespace, key order, or equivalent string escapes
  on the wire verify against the same signature (standard RFC 8785 behavior, not malleability: the
  canonical value is identical). `Digest()` is lowercase hex SHA-256 of `CanonicalBytes()`.
- **Object key order (RFC 8785 §3.2.3):** keys are sorted by **UTF-16 code units**, recursively in every
  object (`head`, `refs`, `extensions` and nested objects inside `json.RawMessage` values, and each
  artifact object). This is neither UTF-8 byte order (`Go string <`) nor Unicode scalar order: for
  example U+1F600 (`😀`, UTF-16 `D83D DE00`) sorts **before** U+FFFD (`FFFD`) because `0xD83D < 0xFFFD`,
  whereas in UTF-8 bytes `EF BF BD` (U+FFFD) < `F0 9F 98 80` (U+1F600).
- **String escaping (ECMAScript `JSON.stringify` minimal escapes):** `"` → `\"`, `\` → `\\`, U+0008 →
  `\b`, U+0009 → `\t`, U+000A → `\n`, U+000C → `\f`, U+000D → `\r`, and every other U+0000..U+001F →
  `\u00xx` with **lowercase** hex digits (e.g. `\u000b`, `\u001f`). Nothing else is escaped: `<`, `>`,
  `&` are literal ASCII, U+2028 and U+2029 are literal UTF-8 `e2 80 a8` and `e2 80 a9` (never `\u2028`/
  `\u2029`), and all non-ASCII Unicode (and U+007F DEL, which is `>= 0x20`) is raw UTF-8.
- **Integer-only number domain:** the snapshot schema has only integer number fields (`format`,
  `sequence`, `size`, `creationToken`, and integer `format` fields inside extensions). Canonical
  numbers must match `-?(0|[1-9][0-9]*)` (no leading `+`, no leading zeros) with `-0` normalized to `0`
  per ECMAScript. Decimal points and exponents (`1.0`, `1.5`, `-0.0`, `1e3`, `1e+30`) are **rejected** by
  `CanonicalBytes` with an error. Serialization compares ASCII digits directly with no `float64`
  conversion, so `int64` min/max (`-9223372036854775808` / `9223372036854775807`), `uint64` max
  (`18446744073709551615`) and larger integers serialize losslessly with no rounding or exponent form.
  Restricting snapshot canonical numbers to integers deliberately narrows RFC 8785's IEEE-754 double
  domain so non-Go implementations never need ECMAScript shortest-float formatting.
- **Arrays and whitespace:** array element order is preserved (artifact chunk order is publisher plan
  order and is signed); arrays are never sorted. Separators are `,` and `:` with no spaces; there is no
  leading or trailing whitespace or trailing newline after `}`.
- **Strict input validation (parse path `Decode` and `CanonicalBytes` struct/extension path):**
  - Invalid UTF-8 is **rejected**, never silently replaced with U+FFFD. `CanonicalBytes` checks
    `utf8.ValidString` on every Go string field and map key (and `utf8.Valid` on every non-nil
    `json.RawMessage` extension value) **before** `json.Marshal`, because `json.Marshal` would otherwise
    replace invalid bytes with U+FFFD. `Decode`/`validateJSONDocument` checks `utf8.Valid` on the raw
    document bytes (which also rejects UTF-8-encoded surrogate halves per RFC 3629).
  - **Unpaired UTF-16 surrogate escapes are rejected** (`\ud800`..`\udbff` not immediately followed by
    `\udc00`..`\udfff`, or any standalone `\udc00`..`\udfff`, case-insensitive hex, in string values or
    keys): `encoding/json` decodes a lone `\ud800` to U+FFFD, which would make `"\ud800"` and a literal
    U+FFFD canonicalize to identical bytes. Valid surrogate pairs decode to the scalar and re-emit as
    raw UTF-8 per JCS.
  - **Duplicate object keys are rejected** after JSON unescaping (so `"a"` and `"\u0061"` collide and are
    refused), including inside `Extensions` values; `json.Unmarshal` into a map silently keeping the
    last value is never used on untrusted or canonical input. Nesting deeper than `64` (`maxJSONDepth`)
    and trailing tokens after the single JSON value are rejected on both paths.

Fixed cross-language test vector (asserted in `internal/snapshot/canonical_test.go`, independently
computed): pure canonical body for a snapshot with `format=2`, `repository="got1vec"`,
`name` = `demo<&>` followed by raw U+2028 (`demo<&>` + `e2 80 a8`), `sequence=7`, `objectFormat="sha1"`,
`head={ref:"refs/heads/main", oid:"0123456789abcdef0123456789abcdef01234567"}`,
`refs={"refs/heads/main":"0123456789abcdef0123456789abcdef01234567", "refs/tags/v10": "c"×40,
"refs/tags/v2": "b"×40}`, two artifacts (`{kind:"git-pack", role:"base", infoHash:"bbbb", sha256:"dddd",
size:200, creationToken:7}` then `{..., infoHash:"aaaa", sha256:"cccc", size:100, creationToken:3}` —
array order `bbbb` then `aaaa` preserved), `previous="prev-sha"`, `upstream=null`,
`publishedAt="2026-12-22T00:00:00Z"`, `extensions` = `{"a":[3,1,2],"b":{"a":2,"z":1}}` (input had `b` first
and unsorted inner keys `{z,a}` and whitespace in `[3, 1, 2]`), `publicKey="pk-test"`, and any non-empty
`signature` value (ignored).

In the display below, `\u2028` inside the JSON is notation for the single U+2028 character (three raw
UTF-8 bytes `e2 80 a8` in the actual bytes, **not** the six ASCII characters `\u2028`); every other byte
is the literal ASCII character shown:

```json
{"artifacts":[{"creationToken":7,"infoHash":"bbbb","kind":"git-pack","role":"base","sha256":"dddd","size":200},{"creationToken":3,"infoHash":"aaaa","kind":"git-pack","role":"base","sha256":"cccc","size":100}],"extensions":{"a":[3,1,2],"b":{"a":2,"z":1}},"format":2,"head":{"oid":"0123456789abcdef0123456789abcdef01234567","ref":"refs/heads/main"},"name":"demo<&>\u2028","objectFormat":"sha1","previous":"prev-sha","publicKey":"pk-test","publishedAt":"2026-12-22T00:00:00Z","refs":{"refs/heads/main":"0123456789abcdef0123456789abcdef01234567","refs/tags/v10":"cccccccccccccccccccccccccccccccccccccccc","refs/tags/v2":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"repository":"got1vec","sequence":7,"upstream":null}
```

Exact `canonicalBody` bytes (709 bytes) as hex:

```text
7b22617274696661637473223a5b7b226372656174696f6e546f6b656e223a372c22696e666f48617368223a2262626262222c226b696e64223a226769742d7061636b222c22726f6c65223a2262617365222c22736861323536223a2264646464222c2273697a65223a3230307d2c7b226372656174696f6e546f6b656e223a332c22696e666f48617368223a2261616161222c226b696e64223a226769742d7061636b222c22726f6c65223a2262617365222c22736861323536223a2263636363222c2273697a65223a3130307d5d2c22657874656e73696f6e73223a7b2261223a5b332c312c325d2c2262223a7b2261223a322c227a223a317d7d2c22666f726d6174223a322c2268656164223a7b226f6964223a2230313233343536373839616263646566303132333435363738396162636465663031323334353637222c22726566223a22726566732f68656164732f6d61696e227d2c226e616d65223a2264656d6f3c263ee280a8222c226f626a656374466f726d6174223a2273686131222c2270726576696f7573223a22707265762d736861222c227075626c69634b6579223a22706b2d74657374222c227075626c69736865644174223a22323032362d31322d32325430303a30303a30305a222c2272656673223a7b22726566732f68656164732f6d61696e223a2230313233343536373839616263646566303132333435363738396162636465663031323334353637222c22726566732f746167732f763130223a2263636363636363636363636363636363636363636363636363636363636363636363636363636363222c22726566732f746167732f7632223a2262626262626262626262626262626262626262626262626262626262626262626262626262626262227d2c227265706f7369746f7279223a22676f7431766563222c2273657175656e6365223a372c22757073747265616d223a6e756c6c7d
```

SHA-256 and ML-DSA-87 checks for the vector:

- SHA-256 of `canonicalBody` (709 bytes): `fdff304e94aa92b491305eb59bc3e56d4664784e81c704d0c921e290fde17323`.
- Signed message `CanonicalBytes()` = `676f742f736e617073686f742f763100` || `canonicalBody` (725 bytes);
  SHA-256 of the signed message (also `Snapshot.Digest()`) =
  `f102000491b4ae9221bac53da59f4abac618fde645533e5a34b03a5d5b754adf`.
- Deterministic ML-DSA-87 signature check over that exact 725-byte signed message: FIPS 204 **pure**
  ML-DSA-87 (not the HashML-DSA / `MLDSAMu` pre-hash variant), **deterministic** signing (`hedged=false`),
  context string **empty** (`ctx` length 0 — pass `ctx = ""`/`b""` to a FIPS 204 API and pass the 725-byte
  message directly; compliant libraries prepend FIPS 204's `0x00 || ctx_len` domain encoding themselves,
  so never manually prepend `00 00` to the message). With ML-DSA-87 seed
  `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f` (bytes `0x00`..`0x1f`): raw public
  key (2592 bytes) SHA-256 = `91dc389cfaa01470b7f66eee45a4ae9026d154817c754dfe22298b3fa241ffcd`; the
  deterministic signature (4595 bytes, base64-encoded with `base64.StdEncoding` into the JSON
  `signature` member on real publications) has SHA-256
  `c19ef8a4819139d4a4e36049efd898a9a693de4371e8e7f03350333041313e90`, and standard ML-DSA-87 verification
  of `(publicKey, message, signature, ctx="")` succeeds. On live snapshots `publicKey` is
  `base64.StdEncoding` of the raw 2592-byte ML-DSA-87 public key (3456 base64 characters).

**A chunk is a self-contained pack named after its own bytes.** Publishing slices the reachable
objects into size-bounded git packs and names each one `chunk-<sha256>.pack`, so an update that adds
commits reuses every chunk whose bytes did not change and stages only the new ones. There is no
delta artifact: content addressing already makes an update incremental, while keeping every chunk
independently verifiable — index-pack refuses a thin pack, which is what keeps a chunk
self-verifying, so it can be cached, served, and exchanged by hash with no ordering or context.

**Content addressing is what makes sharing free and safe at once.** A third-party BitTorrent client
holding the same bytes seeds the exact torrent another repository needs, and a consumer that has
verified a chunk can serve it immediately.

**Beacon and packed locator answer different questions.** A beacon follows the newest signed
publication under a stable key; a packed locator pins one exact snapshot. Publishing a pin cannot be
rewritten later, and following a beacon can only move to something the holder of the key signed.

**The wire format stays standard BitTorrent.** Artifacts are ordinary v1 or hybrid v2 torrents with a
strict magnet parameter set, so no `got` peer is ever required to leech and a `.torrent` copied out
of the data directory is valid on its own. Update semantics — turning a beacon into the newest signed
snapshot — are the part BitTorrent does not provide.

## Boundaries with Git

**Two Git engines behind one contract; canonical `git` is the reference.** `internal/gitx` runs
canonical `git` — packing, indexing, `fsck` — whenever a usable binary is on `PATH`, and
`internal/gitlocal` answers the same `gitops.Ops` contract on go-git when it is absent or below the
supported floor, so `got` works on a machine with no git installed. Nothing above the engines
branches on which one it got, and a repository either engine writes must be readable by the other,
which the suite checks both ways. The server-side wire operations that stay canonical-only are
`upload-pack` — serving `git clone got::<locator>` (or its `got://<locator>` alias) to canonical Git,
where that client is not a `got` dependency — and the publisher daemon's `receive-pack` plumbing,
which drives Git's quarantine, `index-pack` and ref transactions and refuses with `receive-pack requires canonical git; this host has only the built-in engine` when canonical Git ≥ 2.40 is unavailable on the daemon host. Client-side `got push` is not canonical-only: it drives `git push` through `git-remote-got` when canonical Git is on `PATH` and runs its built-in receive-pack client when Git is absent or `GOT_NO_GIT=1`.

**`got::` is the canonical remote prefix, `got://` an explicit alias, and `file:` URIs are parsed by
`net/url`, never string trimming.** Git strips `scheme::` before passing `argv[2]` to a remote helper
and passes full `scheme://…` for URL-shaped remotes, so `source.StripGotPrefix` removes one leading
`got::` or `got://` and refuses an empty `got://` with `empty got:// locator; use got::<locator> (e.g.
got::got1...)`. `source.For` and the remote helper both apply it; `got clone` continues to record
canonical `got::` origins. All `file:` URI parsing has one owner, `source.FileURIPath` (with pure
`FileURIPathForOS(target, goos)` for cross-OS testing), used by `source.For`, `follow:` document
inspection (`RepositoryOf`/`PeersOf`), and the helper's `connectReceivePack`. `net/url` percent-decodes
`u.Path` exactly once (never double-decoded; opaque `file:relative` paths unescape `u.Opaque` once);
only an empty host or case-insensitive `localhost` is accepted, and any other authority is refused
with `file URI host %q is not local; use a local file path` rather than ignored or turned into a UNC
path. On `goos == "windows"` a `/C:/…` prefix loses its leading slash and `/` becomes `\`; on Unix
paths are unchanged. Plain `file://…` without a `got` prefix remains Git's ordinary file transport.

**The remote helper replies `unsupported` to every `option` command.** `git-remote-got` advertises
`option` and `connect` only, and implements none of Git's optional helper options. Per Git's
remote-helpers protocol, replying `ok` claims the option is honored; replying `unsupported` lets Git
proceed cleanly to `connect git-upload-pack` / `connect git-receive-pack` without pretending an
option took effect. Shallow (`--depth 1`) requests still work because Git negotiates `deepen` inside
the pack protocol with `git upload-pack` over `connect`, independent of helper `option` support.

**Git LFS pointer blobs are refused by default; explicit opt-in publishes pointer stubs only.**
Real LFS payloads live outside Git objects in `.git/lfs/objects`, and got never transfers them, so
publishing committed LFS v1 pointer blobs silently hands clones pointer text files while the bytes
they expect stay behind. Publication therefore fails closed on LFS pointer content by default.
Detection lives once in `internal/publish` and uses only `gitops.Ops` (`WalkSmallBlobs`, which
prefilters by object size metadata at a 4096-byte cap before reading bodies and never visits
non-blobs, plus `BlobPaths` for tip-tree path labels), so canonical git and the built-in engine
behave identically with no engine branching and constant per-blob peak memory. Matching is on blob
content — exact `version https://git-lfs.github.com/spec/v1` line, `oid sha256:` with 64 lowercase
hex digits, non-negative decimal `size`, optional LF/CRLF and `ext-` lines — never `.gitattributes`
filenames, so real payloads at tracked patterns pass. Scope is blobs reachable from published
`refs/heads/*` and `refs/tags/*` (matching what chunk packs carry); unreachable objects are ignored.
The check runs at the top of `stageChunks`, shared by `Publish`, `PublishCurrent`, and
`PrepareCandidate`, before packing, staging, seeding, pointer/state commit, and the push ref
transaction. Refusals return a typed `*LFSPointerError` wrapping `ErrLFSPointers` with offending
paths (or `oid <hex>` when a blob survives only in historical commits). `Options.AllowLFSPointers`
and the CLI `--allow-lfs-pointers` flag are the explicit opt-in and print a warning on stderr (or
`Options.Warn`) without touching stdout locators. Daemon auto-publish, daemon publish jobs, and
keyed push deliberately do not opt in: they refuse LFS pointers every time (`FailedPrecondition` on
push), directing operators to run `got publish --allow-lfs-pointers` explicitly.

**`got` never rewrites history.** It publishes the refs it was told to publish and a consumer's
applied refs must equal the signed map exactly. Anything else would mean the signature describes
something other than what lands in the repository.

## Processes and services

**The daemon is the default because seeding is a service.** One process owns the swarm, the state,
and the sockets, and the CLI is a client of it; a per-invocation peer would leave and take its
listening port, DHT presence, and upload capacity with it. `--no-daemon` exists for scripted,
one-shot runs that must not touch a long-lived process, and it never silently falls back to one.

**The daemon is not a Git authority.** Checkout, commit, and ref updates stay in the CLI against the
working tree; the daemon owns transfers, seeding, and state. Putting a checkout on the far side of a
control API would make correctness depend on which machine ran the command, and it keeps BitTorrent
payload out of the control channel.

**Remote control is TLS 1.3 with an ML-DSA-87 chain and Basic credentials.** The endpoint is
operator-provisioned: a self-signed ML-DSA-87 certificate the client pins as its own authority, and
credentials stored as salted, memory-hard (scrypt) records. A remote endpoint never falls back to a
local daemon, because a script that meant to talk to a seedbox and instead drove the local machine is
a silent wrong action. There is no password flag: a password is supplied through the environment or
a prompt, because flags are visible in a process listing.

**Remote control TLS handshakes never run inside `Accept`.** The remote TCP listener only enforces the
64-connection cap (claiming a slot on accept and releasing it once, on close) and returns raw sockets
immediately; gRPC runs TLS in its per-connection handshake goroutines via `grpc.Creds` and a
`credentials.NewTLS` wrapper over a clone of `LoadTLSConfig` (keeping TLS 1.3, `X25519MLKEM768`,
ALPN `h2`, and ML-DSA-87 chain checks intact, and returning inner `credentials.TLSInfo` so
`peer.AuthInfo` is unchanged). Handshaking inside `Accept` serialized the gRPC accept loop behind
every slow or silent socket — one idle TCP connection cost 10 seconds of accept starvation.

Each remote connection's TLS handshake is bounded by an absolute socket deadline of 10s
(`remoteHandshakeTimeout`), set before `ServerHandshake` and cleared (`SetDeadline(time.Time{})`)
right after success. A socket deadline (not a sliding per-read timer or handshake goroutine that
could outlive its caller) bounds slowloris byte-dribbling to 10s of wall clock per connection while
concurrent handshakes never wait on one another, and clearing it on success guarantees established
RPCs and long-lived streams (such as `WatchJob` and `ReceivePack`) are never cut off. Failed
handshakes close the socket, releasing the connection slot; double close with gRPC is idempotent
via `sync.Once` on `countedConn`.

**Remote gRPC limits and panic recovery are bounded and non-leaky, local IPC unchanged.** The remote
`grpc.Server` (only — local IPC keeps its own options) sets `MaxConcurrentStreams` to 64,
`MaxRecvMsgSize` to 1 MiB (`maxRecvMsgBytes`, 16x the 64 KiB pack chunk real `ReceivePack` clients
stream, on top of the application-level `maxPushFrameBytes` and session byte limits), and
`MaxSendMsgSize` to 16 MiB (instead of gRPC's ~2 GiB default). Outermost unary and stream panic
recovery interceptors sit first in both chains — ahead of Basic authentication so a panic inside an
auth interceptor is also caught (defense in depth; KDF errors themselves now return cleanly from
`deriveAuthenticator` rather than panicking) —
log the panic type and `debug.Stack()` server-side without logging the panic value text (which may
contain credentials or private host paths), and return generic `codes.Internal` (`"internal server
error"`) to the client so a single bad request cannot crash the daemon.

**KDF parameters are validated at load and inside verify, and KDF errors never panic.** One shared
helper (`validateKDFParams`) enforces a power-of-two `N` in `[16384, 1048576]` (`1<<20` caps one
derivation at 128 MiB at `r=8`), `R` in `[8, 32]`, `P` in `[1, 16]`, salt length 16..1024 bytes, and
authenticator length exactly 32 bytes. `ReadCredentialRecords` checks every record at load and wraps
`ErrBadCredentialFile` naming only the file path and username (never salt or hash bytes), so an invalid
file fails daemon startup or a hot reload before any derivation runs. Record `Verify` repeats the check
defense-in-depth. `deriveAuthenticator` validates numeric parameters and salt bounds *before* calling
`scrypt.Key` and returns `([]byte, error)` (never `panic`), and `NewCredentialRecord` and provisioning
callers propagate errors. Honest precondition: abusing KDF parameters requires local write access to
`--remote-basic-file` (not a remote-unauthenticated vector); the remote-unauthenticated vectors were
the timing oracle, username-cycling scrypt exhaustion, and throttle table lock scans.

**Unknown and disabled users cost one dummy scrypt and identical throttle accounting.** `Enabled` is
honored on every verify. An unknown username, a disabled user, and a malformed record each run one
scrypt derivation with default parameters and a fixed public 16-byte dummy salt plus
`subtle.ConstantTimeCompare` before refusing, so response timing and throttle counters do not
reveal which usernames exist and probing nonexistent users trips the same throttles. The derive
function is an unexported `CredentialStore` struct field initialized to `deriveAuthenticator` by
constructors (never package-level mutable state), letting tests count derivations deterministically.
Every remote failure still returns the same generic `codes.Unauthenticated` message.

**Remote throttling uses two O(1) bounded rings, pessimistic counting, and a KDF semaphore.**
`ThrottledVerifier` (`internal/daemon/throttle.go`) layers a per-`(user, IP)` budget (5 per minute on
the listener) with a per-IP aggregate budget across all usernames (`10*limit` = 50 per minute). The
aggregate is higher than the per-user budget so one neighbor's 5 failures on a shared NAT do not lock
out everyone behind that address, while a single IP cycling usernames still cannot burn unbounded
scrypt CPU/RAM. Attempt counters increment under the mutex *before* running scrypt so concurrent
bursts cannot all pass a pre-KDF check simultaneously. Successful auth clears only that
`(user, source)` budget; the per-IP aggregate decays by its time window so one account's login never
clears an IP flood budget. Both tables are fixed-capacity circular rings (`ttlRing`, default 4096
slots) with a `key -> slot` map; overwriting a ring slot deletes the old key from the map only if it
still maps to that slot, giving strict O(1) insert/lookup/eviction and bounded memory with no O(n)
`evictOldest` scan under lock and expiry checked lazily on lookup. Budget checks run before semaphore
acquisition, and a per-instance channel semaphore (default 8 slots, at most ~256 MiB in flight at
32 MiB per derivation) caps simultaneous scrypt derivations, acquired via `select` on `ctx.Done()` so
an RPC cancelled while queued aborts promptly without running scrypt.

**Credential files are atomically written at 0600 and hot-reloaded fail-closed.** `WriteCredentialFile`
creates a temp file in the same directory with mode 0600, writes and fsyncs it, renames it over the
target, enforces 0600 on the result, and fsyncs the parent directory on non-Windows targets (a no-op
on Windows, where directory handles cannot be fsynced). Concurrent readers of the path therefore
never see partial JSON, and a pre-existing `0644` credential file is tightened to 0600. The
`got daemon remote user` subcommands provide `add` (default when omitted, flag-only syntax
compatible, refuses
an existing user, `--admin` accepted only here), `rotate` (new password, `Enabled=true`, preserves the
admin role, refuses a missing user or empty password), `revoke` (`Enabled=false` keeping the record
and hash auditable, no password prompt), and `enable` (`Enabled=true` with the existing password, no
prompt). `openRemoteListener` uses `NewFileThrottledVerifier`: startup loads strictly and fails on an
invalid file, while each verify stats the file (size, mtime, and `os.SameFile` identity, which changes
on every atomic rename) and synchronously reloads and swaps the store when it changes — rotation and
revocation apply on the very next login without restarting the daemon. If the file is deleted,
corrupt, or has invalid KDF parameters after startup, authentication fails *closed*: all remote
logins are rejected (never falling back to the cached store, which could still hold revoked
passwords), the failure is logged server-side once per broken file state with path and reason only
(no secrets), and the daemon and local IPC stay healthy until a valid file is restored. Auth
interceptors call `VerifyContext` and read `admin`/`Enabled` from the exact store snapshot that
verified the password, never from a second unsynchronized lookup.

**Remote role policy is default-deny: only an explicit allowlist is open to non-administrators.**
Every remote method on both registered services (`Daemon` and `Publisher`) is classified by its
generated `Daemon_<Method>_FullMethodName` or `Publisher_<Method>_FullMethodName` constant, never
by hand-typed string literals. Both unary and stream authentication interceptors enforce the same
`authorizeRemote` policy after Basic verification, so a non-administrator refusal on a stream
happens at stream open before a single frame is read or any push quota is claimed. The exact
non-administrator allowlist is `Health`, `Status`, `Statistics`, `GetLimits`, `ListRepositories`,
`GetJob`, `ListJobs`, and `CancelJob` (unary) plus `WatchJob` (stream). A table test cross-checks
this allowlist against both generated `_FullMethodName` constants and `ServiceDesc` so a newly
added RPC fails the test until explicitly classified instead of defaulting open.

**Only administrators change the node over remote control.** `SetLimits`, `Pull`, `Publish`,
`RescanRepository`, `Stop`, `AddRepository`, `RemoveRepository`, `Prune`, and `Publisher.ReceivePack`
require an administrator credential for remote callers (`PermissionDenied` naming the
administrator credential otherwise); everything not in the non-administrator allowlist is
denied by default. The rationale is what each call spends or persists: `Pull` downloads arbitrary
locators onto daemon disk and network and persists a cache registration in the daemon's
registry; `Publish` and `ReceivePack` spend the daemon's signing keys and advance signed
sequences; `SetLimits` changes node-wide QoS and persists it in `daemon.json` across restarts;
registry administration, `Prune`, and `Stop` mutate or stop the operator's node.
`SetLimits` also runs `requireAdminForRemote` inside its handler so a direct handler call with a
non-administrator remote context fails identically without touching `daemon.json`. Local IPC is
trusted and unchanged: `!callerIsRemote(ctx)` is treated as administrator for policy purposes,
local `grpc.NewServer` has no interceptors, and `start`/`stop` always administer the local host.

**`PruneRoot` is local IPC only, enforced in its own handler.** Its handler checks
`callerIsRemote(ctx)` first and returns `codes.PermissionDenied` (message
"PruneRoot is available only over local IPC") for every remote caller (admins too).
The role check is not in
`remotePathScrubUnaryInterceptor` (path scrubbing owns redaction only) and `PruneRoot` is
excluded from `remoteMutationMethods` (never replay-cached). `authorizeRemote` still passes
remote admins for `PruneRoot` so role policy and plane policy stay separate.

**Jobs are owned per canonical caller and scoped to that owner.** Every `Job` carries an immutable
`Owner` set at submission under `jobManager.mu`: `ipc` for local IPC submissions and `remote:<name>`
for remote submissions, where `<name>` is the exact case-sensitive Basic username stored in
`CredentialStore` (`remoteUser.name` — no case folding, matching `replayCache` keys). Local IPC
(`!callerIsRemote(ctx)`) and remote administrators may `Get`, `List`, `Watch`, and `Cancel` every
job. Non-administrator remote callers may do so only where `job.Owner` equals their own
`remote:<name>`: `List` filters to owned jobs, `Get`/`Cancel`/`Watch` check `job.Owner` (and
`WatchJob` also checks inside its stream handler using `stream.Context()` before streaming).
Unknown IDs and other-owner IDs return the identical `codes.NotFound` status with message
`no such job` (never echoing the probed ID), so sequential job IDs are not an existence oracle.
Jobs are held in memory only and not persisted across daemon restarts.

**Idempotency and replay are bound to owner, method, and request payload, and never cache errors.**
`jobManager` keys `m.keys` by `(owner, kind, key)` storing `{jobID, reqHash}` where `reqHash` is
SHA-256 of `proto.MarshalOptions{Deterministic: true}.Marshal(req)`. Check-and-insert happens
atomically under `m.mu` before the job is appended to `m.pending` and signalled, so concurrent
same-key submissions are single-flight and return one job. The same key and hash returns the
existing job; the same key with a different hash returns `codes.InvalidArgument` (`idempotency key
already used with a different request`); if a request cannot be deterministically hashed the key
is dropped rather than risk colliding distinct payloads. `keyOrder` keeps key retention bounded.
On the remote chain only, `replayCache` memoizes completed mutation responses by
`(user.name, fullMethod, idempotencyKey)` and stores `reqHash` alongside `resp` in a bounded LRU
(4096 entries, 30-minute TTL, monotonic touch sequence for clock ties). Non-proto or unhashable
requests pass through uncached without panicking; requests without an idempotency key pass
through. A matching `(key, reqHash)` hit returns the cached response without running the handler;
a mismatched `reqHash` returns `InvalidArgument` without running the handler and without evicting
the original entry. Handlers always run outside the cache mutex. Only successful replies are
stored: `err == nil` and, when the reply implements `GetCode() ErrorCode`, the code is
`ERROR_CODE_OK` or `ERROR_CODE_UNSPECIFIED` — gRPC errors and non-OK `JobReply`/`LimitsReply`
envelopes are never cached, so transient failures do not stick for the TTL. `Replay` stays outer
of `PathScrub` in the unary chain, so cached responses are already path-scrubbed.

**Remote path scrubbing covers every reply, event, and error message while local IPC keeps real
paths.** `remotePathScrubUnaryInterceptor` and `remotePathScrubStreamInterceptor` never authorize;
they scrub egress on copies (via `proto.Clone`, never mutating shared job, registry, or ring
events). Unary scrubbing covers `JobReply.Message`, every `ListJobsReply` item, `RepositoryReply`
(`Message`, and `Repository.Source = ""` with scrubbed `LastError`), `ListRepositoriesReply`,
`PruneReply` (`RemovedPaths` and `Removals` cleared, `Message` scrubbed), `LimitsReply.Message`,
`StopReply.Message`, and `StatisticsReply` `ServedRepositories` `Source`/`LastError`. Stream
scrubbing wraps `ServerStream.SendMsg` so `WatchJob` events (ring replay and live fan-out alike)
have `Message` and `Phase` scrubbed on a cloned `JobEvent`. Returned gRPC errors become fresh
`status.Error(code, scrubbedMessage)` with identical `status.Code` (and dropped details), and plain
errors map to `codes.Unknown` on the wire just as gRPC already does. Redaction removes the whole
path token from a known server root (`cacheRoot`, state root, registered repository source paths,
OS temp and home directories, plus symlink-resolved variants) up to the next whitespace or
punctuation delimiter (never stopping at `/` or `\`), replacing it with `[redacted]` so subpaths
and file basenames disappear while diagnostic text such as `: no such file or directory` and
repository URIs/`got1`/magnet locators remain intact.

**Job submission is asynchronous.** A fetch or publish outlives the session that asked for it, so
`jobs submit` returns an ID and the work continues under the daemon; the caller watches or comes back
later. A synchronous RPC would make every transfer hostage to a terminal staying open.

**Push goes through the daemon when one is running.** The daemon owns the swarm and the peer sockets,
so routing an authenticated push through it is what lets a publisher stay reachable without a second
process fighting for the same port and identity.

**Relay use is optional, stateless, and got-only.** `got-relay` gives a publisher behind NAT a
reachable address without becoming a privileged node: it registers routes for authenticated sessions
and forwards their own bytes, holds no repository data, is never required for direct peers, and is
selected by the publisher rather than configured by consumers. Availability must be something an
operator can add and drop, not a dependency baked into the protocol.

**One host can serve both.** A machine may run a public relay and a protected remote daemon because
they are separate listeners with separate trust domains: the relay carries routed peer traffic for
whoever authenticated to it, while the daemon's control plane is TLS-pinned and credentialed. Sharing
a host shares neither identity nor authority.

**Trackers are an addition, never a requirement.** A refreshed public tracker list is the default
announce carrier, `--no-tracker` and `--no-announce` decline it, and discovery keeps working with no
tracker at all: the DHT alone resolves an ID and finds peers. A tracker a consumer cannot avoid
would be mandatory infrastructure, and mandatory infrastructure makes the decentralised claim false.

**Webseeds are an optional verified fallback.** An HTTPS mirror is fetched like any other source and
must pass the same chunk verification, so it can improve availability without becoming a trust
anchor or an assumption.

**The listen port is proven before the library binds it.** One port serves TCP and UDP, and an OS can
reserve a range for one protocol, so the port is demonstrated bindable on every network the client
will open before it is handed over. Relying on a library retry loop walks consecutively allocated
ports, and a reserved block is longer than any such loop. An operator-pinned port is honoured as
given, because pinning is a statement about the deployment.

**Tests, recorders, and shell fixtures own their temporary daemons and binaries.** A daemon
started by a test, the documentation recorder, or an E2E shell script uses a state root in a
temporary directory created for that run, is tracked for graceful stop with a PID backstop, and
is stopped before its temporary directory or binary is removed, including when a test fails
or a script aborts early. Fixture-only `got init` in shell scripts passes `--no-daemon`, and
cleanup strips `GOT_DAEMON_ENDPOINT` before local stop. Stopping a daemon outside those
temporary state roots — in particular an operator's default `~/.local/state/got` daemon —
is never cleanup.

**Exclusive relay route ownership is the default; quotas are per source IP and global; idle
consumers expire by traffic, never by age.** A public relay authorizes nobody to register, so letting
any second publisher session co-register an already-held infohash handed it a share of that infohash's
consumers, and per-session idle budgets multiplied linearly with how many TCP sessions one IP opened.
By default on both public and private relays, an infohash belongs to one publisher session while it
has any idle or active claimed stream for that infohash, and closes out of ownership as soon as its
last stream closes; the same session may still refresh its idle stream, and distinct hashes still
multiplex over one session. Route ownership and local cross-identity ambiguity refusal are separate:
the client check (`checkRelayRoutesLocked`) keeps one local `Peer` from mapping two identities onto one
route, while the server check refuses remote co-registration with an explicit wire status (`2`)
reported as `got-relay route conflict` so clients never confuse it with capacity or credential refusal.
A conflicted publisher backs off 1s to 30s without tearing down other healthy routes on its shared
session and reports `relayRouteConflicts` in daemon status when nonzero. Community co-seeding remains
available as an explicit operator decision via `got-relay -allow-shared-routes`, with the documented
boundary that a co-holder can divert or stall consumers and observe metadata but cannot forge chunk
bytes (SHA-256 piece hashes) or signed snapshots (ML-DSA-87). Live publisher sessions are capped
globally (`MaxPublishers` 512) and per source IP (`MaxPublishersPerIP` 16) with decrement on every exit
path; idle streams are capped globally (`MaxIdle` 1024) and per source IP (`MaxIdlePerPublisher` 256
across sessions, retaining the flag's historical name); consumer relays are capped globally
(`MaxActive` 128) and per source IP (`MaxActivePerIP` 32); setup limits stay held across `claimRoute`
waits; and active relays close after `ConsumerIdleTimeout` (90s) without bytes in either direction,
with every byte resetting the shared activity clock so healthy long transfers never expire and
silently claimed slots always free themselves. No idle-registration TTL is imposed on healthy idle
streams, because publisher workers hold one idle stream open until claimed and session-level yamux
keepalives do not reset stream deadlines.

**Relay route conflicts never block verified data, never divert hints to another holder, and never
self-conflict on local daemon handoff.** Server-side ownership still refuses any cross-session
co-registration with status `2` (`got-relay route conflict`). On the publisher client, an initial
`RegisterRoutes` conflict returns `errRouteConflict` for callers that inspect it, keeps healthy new
routes from the same group registered, and starts conflict-retry workers per conflicted hash (1s–30s
exponential backoff) that reclaim ownership automatically once the holder disconnects; non-conflict
failures still roll back only new routes in that call. Inside `torrentx`, `Peer.registerRelay` treats
`errRouteConflict` as non-fatal so `Hold`, daemon `Engine.Seed`, and fetch `track` never fail verified
data transfers over a relay ownership dispute. Instead `relayRouteConflicts` in daemon status reports
the conflicted route count and unscoped session-wide `Peer.relayAddr` (used by `AdvertiseAddrs`,
announce rungs, and multi-hash pointer files) omits the relay endpoint whenever any route on the
session is conflicted or no route is held ready, preventing consumer diversion from multi-hash
locators; per-infohash hints for a specific hash `H` follow `RouteReady(H)` as recorded next. For
`got publish` handing off to a local daemon, the foreground seeder omits relay registration so only the
daemon's single publisher session claims the routes; on handoff failure it reattaches its relay
listener via `Seeder.AttachRelay` before continuing as the foreground server.

**Relay readiness counts held, acknowledged idle routes per wire hash; one registration stream
failure never kills a healthy shared session; relay certificate pinning is an explicit publisher
opt-in.** A publisher keeps one worker per 20-byte wire route hash on its single shared yamux session.
Readiness is tracked per held idle stream, not per worker lifetime: `startWorker` (after initial ACK)
and `runConflictWorker` (after conflict reclaim) and post-replenish replacement all hold the stream
as `idle` only after `openRegistration` has read the success status byte and call `holdIdle`, which
increments `readyRoutes[hash]` and the `registered` gauge together under `readyMu`. Each held stream
owns a `heldRoute` with a `sync.Once` guard (`markUnready`) so it leaves the ready count **at most
once**, whether it is claimed by a consumer (`readProxiedHandshake` returns a valid handshake), errors
or closes, is dropped, or the worker stops. `worker.stop()` is idempotent, sets `stopped` under the
worker's mutex before detaching the idle stream, then releases and closes it outside that mutex (lock
order is `workersMu` -> `worker.mu` -> `readyMu`, never reversed) and cancels the worker context. After
`Drop(hash)` returns synchronously, that worker's ready contribution is already zero and a late
replenish from the exiting goroutine fails `holdIdle` without counting. Counts commute per stream
rather than blindly assigning `readyRoutes[hash] = 0` from `stop`, so a concurrent re-`Register` of
the same hash cannot underflow or corrupt a newer worker's count. `ReadyCount(hash)` returns
`readyRoutes[hash]`, `RouteReady(hash)` is `Connected() && ReadyCount(hash) > 0`, and both
`Registered()` and `ReadyRoutes()` return the sum of currently held ready idle routes (`registered`),
so `registered` never reports worker objects sitting in backoff. On `Close()`, worker defers run
`worker.stop()` before `wg.Done()` and `Close()` waits on `wg` before zeroing the map and gauge.

In `torrentx`, `Drop` is reached from `Peer.dropRelay` when a torrent identity is retired (`Drop`,
`Unseed`, `ReleaseRoot`); it removes the wire hashes from `p.relayRoutes` and calls `publisher.Drop`
for each. `relayAddrFor(hash)` returns the relay host/port only when `Connected()` and
`RouteReady(hash)`; `AdvertiseAddrsFor(infoHash)` and `Seeder.AddrsFor(infoHash)` strip any cached
relay entry and append the relay endpoint only under that per-hash check. `Seeder.Addrs()` refreshes
the relay entry of its cached non-relay addresses on every call so cached NAT results never pin a
stale relay hint. Single-snapshot magnet/packed links in `publish`, daemon `magnet.New` locator links
for a known snapshot, and the daemon's DHT name-item peer hints (`namePublisher.peerHints(infoHash)`)
use `AddrsFor`/`AdvertiseAddrsFor` for that snapshot's infohash. Multi-hash signed pointer files,
`AdvertiseAddrs`/`AdvertiseAddrsCached` and announce rungs keep unscoped `relayAddr()`, which requires
`Connected()`, `ReadyRoutes() > 0`, and `RouteConflicts() == 0`. `RelayState()` continues to return
`(relayEndpoint, Connected(), Registered())`, so a live session whose routes are all backing off
honestly reports `connected=true, registered=0` (`relayConnected=true`, `relayRegisteredHashes=0`).
`checkRelayRoutesLocked` local cross-identity ambiguity checks and `RouteConflicts()` counting are
unchanged.

Registration failures are isolated to their own yamux stream: `openRegistration` closes only the
stream it opened on `session.OpenStream` (no stream to close), `stream.Write`, or `readStatus` errors,
records or clears `noteConflict(hash, ...)` (`errRouteConflict` sets it; other errors and success
clear it), and calls `p.invalidate(session)` **only when `session.IsClosed()`** is true. When the
session is still open, existing sibling workers keep their held idle streams and consumers keep
claiming routes on the same session pointer; a failed replenishment backs off 1s, 2s, … up to 30s
through `waitReconnect` on that session. When the session itself dies (`session.IsClosed()`), workers
reconnect through `getSession` and re-register their non-Dropped hashes; `invalidate` clears `session`
and `live` only if they still point at that exact session, never clobbering a newer one.

Relay certificate pinning lives in `PublisherOptions.CertPin` (passed per `DialPublisher` call, no
global mutable state) and is validated with `ParseCertPins` before any TCP dial in `DialPublisher`, in
`torrentx.loadPeerRelayConfig` (a pin requires a relay endpoint), and in `daemon.NetworkPolicy.Validate`.
Accepted syntax is one 64-hex-character SHA-256 digest of the relay leaf certificate DER with optional
`sha256:` prefix (case-insensitive), or a comma-separated list of such digests deduplicated in order;
an empty string means unpinned and an empty entry (e.g. trailing comma) is an error. `clientTransport`
keeps `InsecureSkipVerify: true` (self-signed relay certs have no CA chain) and `MinVersion:
tls.VersionTLS13` with ALPN `got-relay/2`, and sets `VerifyConnection` only when at least one pin is
configured. `VerifyConnection` computes `sha256.Sum256(cs.PeerCertificates[0].Raw)` and combines
`subtle.ConstantTimeCompare` results across all configured pins without early exit, returning an error
wrapping `ErrCertPinMismatch` (`relay certificate pin mismatch`) when none matches. Because
`VerifyConnection` runs inside `tls.HandshakeContext` before `clientAuthenticate` and before
`yamux.Client`, a wrong certificate fails the handshake before the publisher sends its magic bytes,
its HMAC-SHA-256 key proof, or any registration frame. Unpinned default behavior is silent and
unchanged so recorded transcripts do not change. Default `got-relay` mints a fresh ephemeral self-signed
certificate per process start, so an operator pin must be refreshed whenever that relay process
restarts; documentation states this limit and shows the verified OpenSSL commands for computing the
leaf DER SHA-256.

The publisher-only surface is `--relay-cert-pin` (registered on `dhtFlags` when `withAnnounce` is true
— `publish`, `serve`, `seed` — and on `daemon start`'s `networkFlags`; never on `clone`, `pull`, or
`resolve`) and `GOT_RELAY_CERT_PIN`. A foreground seeder resolves pin by explicit non-empty flag then
environment and passes it through `PeerConfig.RelayCertPin`/`loadPeerRelayConfig` and
`Seeder.AttachRelay`. `publish` handing off to a local daemon strips `RelayCertPin` together with
`RelayEndpoint` and `RelayKeyFile`, and includes pin in `PolicyOverrides` (`networkOverridesFromDHTFlags`
merged over `OverridesFromEnv`) so daemon handoff carries it. For daemon `NetworkPolicy`,
`relayCertPin` is a public fingerprint (not a secret) persisted in `daemon.json` and matched in
`CheckNetworkPolicyMatches`; `ClearRelay` (`--relay=` or explicitly empty `GOT_RELAY`) clears endpoint,
key-file path, and pin together and conflicts with setting a pin in the same override, while
`ClearRelayCertPin` (`--relay-cert-pin=` or explicitly empty `GOT_RELAY_CERT_PIN` in overrides) clears
only the pin, is rejected together with a nonempty pin, renders `--relay-cert-pin=` in `ChildArgs`, and
is checked in `policyConflicts`/`Empty()`. `transfer.Config`, `seed.Options`, and `publish.Options` all
carry `RelayCertPin` down to the peer. Content integrity never depends on the relay or pin: consumers
still verify SHA-256 chunk hashes and ML-DSA-87 snapshot signatures.

## Dependencies and maintenance

**The BitTorrent library is pinned exactly.** Upgrades land with measured evidence and a recorded way
back, and a local patch stays minimal and upstreamable, because swarm behaviour is the one part of
this design that other implementations also have to agree with.

**Workflow lint is a pinned Makefile tool, never a floating `@latest` run.** `actionlint` `v1.7.12`
is installed and module-verified by `make tools` into `GOBIN` and executed by absolute path inside
`make lint` (and therefore `make check`), exactly like `staticcheck`, `gocognit`, and `gocyclo`. A
workflow gate that runs `actionlint` or any other linter from `@latest` can turn green locally and
red tomorrow on unchanged code. Local shellcheck also lets `actionlint` check embedded `run:`
shell blocks on developer machines. `make check` stays the single source of lint truth on unix.

**Windows CI matches unix static analysis honestly rather than calling itself `make check`.** The
`windows-latest` job runs natively through PowerShell (a Windows runner has neither GNU make nor the
POSIX shell the Makefile assumes): `go build ./...`, `go vet` on default and `e2e` tags, pinned
`staticcheck` (read from Makefile `STATICCHECK_VERSION`) on default and `e2e` tags, and `go test`
with pinned `GOT_HUGO`. Staticcheck found three real Windows-only defects that `GOOS` cross-vet
never reported — unreachable-loop SA4008 from unreachable Windows `t.Skipf` SIGKILL stubs and
unused Windows IPC helpers (`U1000`) — so the SIGKILL soak test moved to `acceptance_unix_test.go`
(`//go:build !windows`) beside its unix helpers and the dead Windows IPC stubs were deleted, rather
than disabling checks. Makefile-only gates (`gocognit`, `gocyclo`, `actionlint`, license,
`release-tag-test`, terminal and site checks) and the tagged E2E suite remain on unix CI jobs, and
README/AGENTS.md state that platform split explicitly.

**Docker-backed network proofs pull from a public ECR mirror by default and run in CI.** Hosted
runners previously died before any `got` code ran when Docker Hub answered anonymous image pulls
with `429 Too Many Requests` (`authentication required` on retry). Both scripts and the Makefile
now default to AWS Public ECR's Docker Official Images mirror (`public.ecr.aws/docker/library/...`),
which allows anonymous pulls without Docker Hub's shared runner-IP rate limit. Makefile variables
`NAT_BOX_IMAGE`, `INTEROP_BOX_IMAGE`, and `NETWORK_BOX_IMAGE` (and the scripts' image environment
overrides) remain overridable to plain Docker Hub, and CI runs a full-commit-SHA-pinned
`docker/login-action` only when `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` repository secrets are
non-empty, so forks and secretless pull requests still work via the mirror. Re-enabling the
`network proofs (docker)` job (`make e2e-nat` and `make e2e-interop` on `ubuntu-latest`) turns the NAT/UPnP and
third-party-client interop claims into continuously verified CI evidence.

**Release provenance uses keyless Sigstore SLSA attestation over final `SHA256SUMS`, not GPG keys.**
`release.yml` generates `SHA256SUMS` once by concatenating and sorting the per-archive checksums and
never modifies it afterwards. A subsequent `Attest build provenance` step runs
`actions/attest-build-provenance` pinned to a dereferenced 40-character commit SHA (not a movable
tag) with `subject-checksums: dist/SHA256SUMS` — an input confirmed in the pinned `action.yml` —
attesting every archive digest the release uploads (`dist/*.tar.gz`, `dist/*.zip`), and only then
creates the GitHub release from those exact files. `id-token: write` (Sigstore OIDC) and
`attestations: write` are granted on the `publish` job alone alongside its existing
`contents: write`; top-level `permissions` stays `contents: read` and build/gate jobs never get
OIDC or attestation write scope. Annotated tags stay unsigned because no signing key is configured
(`git tag -s` without a key breaks releases). Consumers and installers keep verifying `SHA256SUMS`
offline (unchanged `install.sh`/`install.ps1` behavior, tested by `scripts/installer_test.go`), while
maintainers and users who want independent provenance run
`gh attestation verify <file> --repo pijalu/got`. Install docs show pinning both the installer script URL and `GOT_VERSION` to the same
release tag because piping a mutable `main` script can skew script and binary versions.

**Cross-platform parity fixes solve platform semantics, never skip the failing platform.** Running
the combined stack on real GitHub runners surfaced Windows, Linux, and macOS defects that local
macOS gates cannot see:

- Windows `os.Rename` is `MoveFileEx` and fails `Access is denied` whenever a reader holds the
  destination open (Go's `os.Open` omits `FILE_SHARE_DELETE`), and even `os.Root.Rename`
  (`FileRenameInformationEx` with `FILE_RENAME_POSIX_SEMANTICS`) cannot replace a destination
  pinned by handles opened without `FILE_SHARE_DELETE` — which a first GitHub Windows run
  demonstrated with concurrent readers. Credential readers (`ReadCredentialRecords` via
  `openCredentialFile`) now open with `FILE_SHARE_READ|FILE_SHARE_WRITE|FILE_SHARE_DELETE` on
  Windows (`os.Open` on unix), rotation uses `os.Root.Rename` and retries transient Windows
  sharing refusals (`Access is denied`, sharing violation, delete pending) within a 2s budget
  (never retrying on unix, where handles never block rename). The concurrent-rename test also
  holds the original handle open through `openCredentialFile` so neither ext4 inode-number
  recycling nor NTFS file-index recycling can make a 50-write start-vs-end `os.SameFile` check
  pass by accident.
- Go tests that slice repository text files normalise `CRLF` to `LF` on read
  (`scripts/workflow_hardening_test.go` `readRepoText`): Windows `core.autocrlf` checks out
  `Makefile` and workflow YAML with CRLF endings, so slicing by `"\n...\n"` or exact `"  header:"`
  lines found nothing and panicked on a `-1` offset. Normalising line endings tests the same
  structural invariants on both LF and CRLF checkouts rather than skipping them on Windows.
- Daemon shutdown stops and joins the job dispatcher and running job bodies before closing the
  transfer engine, fixing both production drain order and test `TempDir` `RemoveAll` races where
  cancelled-but-unjoined jobs kept writing cache files during cleanup.
- Mirror bare repositories persist `core.longpaths=true` in their own local `config`: a 138-character
  repository ID pushes `mirror.git/objects/pack/pack-<sha>.pack` paths past Windows' 260-char limit
  even when tests deliberately disable global and system Git config.
- File locators normalise local paths with `filepath.FromSlash`, accept a Windows drive-letter
  authority (`file://D:/...` as well as canonical `file:///D:/...`) on Windows only, and test
  helpers build canonical drive `file:///D:/...` URLs (a leading slash before `D:/` keeps `net/url`
  from parsing `D:` as the URL `Host`). Remote authorities stay refused on every OS.
- Scrubbing tests assert `syscall.ENOENT.Error()` rather than the Linux-only phrase `no such file`,
  and LFS opt-in clone tests pass `GIT_LFS_SKIP_SMUDGE=1` so runners with global `git-lfs`
  filter-process installed check out the expected pointer stub instead of smudging from a `got::`
  URL.
- Publisher `Registered`/`ReadyRoutes` count only currently held idle streams, so a claimed
  stream stops counting at `releaseIdle` and only returns to ready once `replenish` ACKs a
  replacement on the shared session. Route-health tests therefore synchronize consumer claims
  on route readiness plus a server-held idle stream and settle readiness with
  `waitForPublisherCondition` before asserting `ready/registered` counts: on loaded CI runners
  a worker goroutine can still be mid-replenishment when the consumer receives its echo, and
  sampling instantaneously read a healthy in-flight replenishment as `1/1` instead of `2/2`.

**User documentation describes behaviour; this page records reasons.** Plans, milestone tables, and
status narration are archived under `docs/archive/` and stay out of the published manual: they age
into statements that contradict the code, while a decision and its reason can be re-argued.
Contributor ground rules still bind the repository, and nothing here removes them.
