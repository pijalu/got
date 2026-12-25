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

**Relay use is optional, stateless, got-only, and explicitly chosen by the publisher.**
`got-relay` gives a publisher behind NAT a reachable address without becoming a privileged node: it
registers routes for authenticated sessions and forwards their own bytes, holds no repository data,
is never required for direct peers, and is selected by the publisher rather than configured by
consumers. Publisher choice takes exactly two explicit forms: naming a relay with `--relay` /
`GOT_RELAY` (plus optional key file or certificate pin), or explicitly opting into public keyless
relays discovered from the DHT relay directory with `--relay-auto` / `GOT_RELAY_AUTO` (off by default,
never enabled silently, never a consumer setting). A relay operator advertises a public relay into
that directory only by starting `got-relay` with the explicit in-process `-announce` flag; by default
`got-relay` opens no UDP or DHT socket. Availability must be something an operator can add and drop,
not a dependency baked into the protocol.

### DHT relay directory and publisher auto-relay (issue #195)

The normative contracts below bind the relay directory package (`internal/relaydir`), the in-process
`got-relay` `-announce` mode, and publisher `--relay-auto` fallback. They extend, and where they
mention relay hints refine, the decisions above; every signature, default, refusal substring, and
shutdown rule stated here is part of the contract.

#### Why BEP-5 `announce_peer` is only a relay directory

BEP-5 `announce_peer` records `(UDP source IP, announced port)` at remote DHT nodes, so a node can
only announce its own source IP — never a publisher's third-party IP behind NAT. `announce_peer` is
therefore used solely for public relays to advertise their own relay TCP endpoint on one well-known
directory infohash, and `get_peers` on that infohash is used solely by a publisher to discover
candidate public relays for itself. Directory `get_peers` results are never fed into a repository's
swarm peer list or BitTorrent peer candidates.

Consumers continue to learn a publisher's relay endpoint exclusively through the publisher's
existing signed and locator carriers: signed BEP-44 `got/v1/peers` peer-hint items and `x.pe` / magnet
and pointer hints, all fed by `AdvertiseAddrs`, `AdvertiseAddrsFor`, `Seeder.Addrs`, and
`Seeder.AddrsFor`. Every consumer fetches with zero relay configuration and zero flags, and verifies
the ML-DSA-87 snapshot signature and SHA-256 chunk hashes before accepting a byte, so a relay or
directory entry is an availability hint, never a trust anchor.

BEP 43 and BEP 32 settings on the underlying `anacrolix/dht/v2` servers (`dht.ServerConfig`):

- The directory announcer uses `Passive: false`. `Passive: true` sets `ReadOnly` (`ro:1`) on every
  outgoing query, which BEP 43 nodes are entitled to ignore for `announce_peer`, and also makes the
  node refuse incoming queries (`server.go`). An announcer is a normal non-passive DHT node that sends
  non-`ro` `announce_peer` and answers incoming `get_peers`.
- The directory `LookupClient` uses `Passive: true`: it only sends `get_peers` / `find_node` (with
  `ro:1`, read-only participation), never `announce_peer`, and never answers incoming queries.
- Both set `DefaultWant: []krpc.Want{krpc.WantNodes, krpc.WantNodes6}` on `dht.ServerConfig`, for the
  same reason `internal/dhtx/node.go` sets it (`get_peers` replies must carry peers over IPv4 and
  IPv6), and `Logger: logx.Logger()` so anacrolix's internal logging stays quiet and consistent.

#### Package boundary: `internal/relaydir`

`internal/relaydir` may import only the standard library, `github.com/anacrolix/dht/v2` (and its
subpackages such as `krpc`), and `github.com/pijalu/got/internal/logx` (plus test-only
`anacrolix/dht/v2` subpackages in `_test.go` files). It must never import `internal/torrentx`,
`internal/dhtx`, `internal/swarm`, `internal/gotrelay`, or any Git package: `dhtx`, `swarm`, and
`torrentx` all pull the `anacrolix/torrent` client, and `torrentx` itself imports `relaydir`, so a
`torrentx` or `dhtx` import in `relaydir` would both create an import cycle and bloat `got-relay` with
the BitTorrent client. `got-relay` with `-announce` links the DHT client library, never a torrent
client, tracker client, or Git implementation.

Exact package-level identifiers:

```go
const DirectorySalt = "got-relay-directory/v1"

var DirectoryInfoHash [20]byte = sha1.Sum([]byte(DirectorySalt))

func InfoHashHex() string // lowercase hex encoding of DirectoryInfoHash

const (
	DefaultAnnounceInterval = 20 * time.Minute
	DefaultRoundTimeout     = 2 * time.Minute
	DefaultLookupTimeout    = 15 * time.Second
	DefaultLookupQuiet      = 750 * time.Millisecond
)
```

Bootstrap validation and selection shared by `AnnounceConfig` and `LookupConfig`:

- Each entry of `Bootstrap` must be a `host:port` string with a non-empty host, decimal port in
  `1..65535`, and successful `net.ResolveUDPAddr("udp", entry)`; otherwise config validation returns
  an error naming the bad entry. Entries are resolved once when building the DHT `StartingNodes`
  getter so malformed bootstrap entries fail before any UDP socket is opened.
- Public-router fallback rule matches `dhtx.startingNodes`: `global := cfg.GlobalBootstrap; if len(cfg.Bootstrap) > 0 { global = false }`.
  The `StartingNodes` getter returns `dht.GlobalBootstrapAddrs("udp")` when `global` is true and the
  resolved explicit nodes otherwise. An explicit non-empty `Bootstrap` list therefore never falls
  back to public routers, even if `GlobalBootstrap` is true.
- `ListenAddr` defaults to `":0"` when empty and must resolve via `net.ResolveUDPAddr("udp", addr)`.
  The UDP socket is opened explicitly with `net.ListenUDP("udp", udpAddr)` and passed as
  `ServerConfig.Conn` so socket and server lifetimes are owned and closed together.

`FilterPublicCandidates` is the SSRF guard applied before any TCP dial:

```go
func FilterPublicCandidates(addrs []string, blocked func(net.IP) bool) []string
```

For each candidate string:

- Split with `net.SplitHostPort`; on error, drop the candidate. Parse the port with `strconv.Atoi`
  and require `1 <= port <= 65535`.
- Parse `host` with `netip.ParseAddr` and call `.Unmap()`; if parsing fails (a DNS name or malformed
  literal), drop the candidate. DNS names are never resolved or dialled by the auto-relay selector.
- The resulting IP must be global unicast (`ip.IsGlobalUnicast()`) and not private (`ip.IsPrivate()`),
  loopback (`ip.IsLoopback()`), link-local (`ip.IsLinkLocalUnicast()` / `ip.IsLinkLocalMulticast()`),
  unspecified (`ip.IsUnspecified()`), multicast (`ip.IsMulticast()`), or inside carrier-grade NAT
  `100.64.0.0/10` (first two octets `100` and `ip[1]&0xc0 == 64`, matching `publicRoutableHost`).
- If `blocked != nil`, drop the candidate when `blocked(net.IP)` reports true (using the unmapped IP
  converted via `ip.AsSlice()` / `net.IP(ip.AsSlice())`).
- Surviving candidates are rendered canonically with `net.JoinHostPort(ip.String(), strconv.Itoa(port))`,
  deduplicated, sorted deterministically (`sort.Strings`), and returned (`[]string{}` or non-nil empty
  slice when nothing survives; never input-order dependent).

`AnnounceConfig`, `Validate`, and `RunAnnounce`:

```go
type AnnounceConfig struct {
	Port            int
	ListenAddr      string
	Bootstrap       []string
	GlobalBootstrap bool
	Interval        time.Duration
	RoundTimeout    time.Duration
	Logf            func(string)
}

func (c AnnounceConfig) Validate() error
func RunAnnounce(ctx context.Context, cfg AnnounceConfig) error
```

- `Validate()` refuses `Port < 1 || Port > 65535`, `Interval < 0`, `RoundTimeout < 0`, empty or invalid
  `Bootstrap` entries, and invalid non-empty `ListenAddr`, each with a descriptive error naming the
  field. `Interval == 0` selects `DefaultAnnounceInterval` and `RoundTimeout == 0` selects
  `DefaultRoundTimeout`.
- `RunAnnounce` calls `cfg.Validate()` first and returns its error without opening a socket when
  invalid. It then opens the UDP socket (`ListenAddr` or `":0"`) and creates a non-passive
  `dht.Server`, deferring cleanup so `srv.Close()` and `conn.Close()` both run before `RunAnnounce`
  returns on every exit path.
- It runs one announce round immediately, then waits on a `time.Timer` (not a bare unreset ticker)
  for `Interval` between rounds until `ctx` is done. `Logf` is always invoked through a nil-safe
  helper (`if cfg.Logf != nil { cfg.Logf(msg) }`).
- One announce round calls `srv.AnnounceTraversal(DirectoryInfoHash, dht.AnnouncePeer(dht.AnnouncePeerOpts{Port: cfg.Port, ImpliedPort: false}))`
  (`ImpliedPort` is explicitly false so remote nodes store the relay's public TCP `Port`, not the UDP
  DHT source port). `AnnounceTraversal` closes `ann.Peers` only after traversal stalls and
  `announceClosest` finishes, and its `getPeers` callback can block sending on `ann.Peers`, so each
  round must drain `ann.Peers` concurrently from the start and never block on an un-drained channel.
  The round runs under `roundCtx` bounded by `RoundTimeout` (and parent `ctx`) and finishes when
  `ann.Peers` closes or `roundCtx` ends; it then calls `ann.Close()` and joins its drain goroutine
  before returning from the round helper so rounds never overlap.
- Single-round traversal, startup-after-bootstrap, or round-timeout errors are logged via `Logf` and
  the loop continues on the next tick; they never return from `RunAnnounce`. Clean `ctx` cancellation
  (parent `ctx.Done()`) returns `nil` after all round helpers and sockets have closed.

`LookupConfig` and `LookupClient`:

```go
type LookupConfig struct {
	ListenAddr      string
	Bootstrap       []string
	GlobalBootstrap bool
	Timeout         time.Duration
}

type LookupClient struct { /* unexported fields */ }

func NewLookupClient(cfg LookupConfig) (*LookupClient, error)
func (c *LookupClient) Lookup(ctx context.Context) ([]string, error)
func (c *LookupClient) Close() error
```

- `NewLookupClient` validates `Bootstrap` entries, `ListenAddr` (empty means `":0"`), and refuses
  `Timeout < 0`; `Timeout == 0` selects `DefaultLookupTimeout`. Validation opens no socket.
- The UDP socket and passive `dht.Server` (`Passive: true`, `DefaultWant` set as above) are opened
  lazily on the first `Lookup`, guarded by a mutex so concurrent first `Lookup` calls open at most
  one socket and `Close` racing a `Lookup` cannot leak a socket. `Close()` is idempotent (`sync.Once`
  or mutex-guarded closed flag), safe before any `Lookup` (opens nothing, returns `nil`), and after
  `Close` a subsequent `Lookup` returns a non-nil error without dialling anything. `Close` closes
  `srv` and the `net.PacketConn` when open.
- `Lookup` runs `srv.AnnounceTraversal(DirectoryInfoHash)` with no `AnnouncePeer` option (pure
  `get_peers` traversal). It collects peers from each `dht.PeersValues` (`pv.Peers`, `krpc.NodeAddr`)
  whose `IP != nil` and `Port > 0`, formatted with `net.JoinHostPort(peer.IP.String(), strconv.Itoa(peer.Port))`,
  deduplicated and sorted, into a raw unfiltered result list (`Lookup` deliberately does not call
  `FilterPublicCandidates`; filtering is the caller's policy so callers and tests can apply it
  explicitly). Collection stops on whichever comes first: `ann.Peers` closing, the overall
  `Timeout` context deadline, a quiet timer of `DefaultLookupQuiet` after receiving a `PeersValues`
  message that carried at least one peer (reset on each non-empty `PeersValues`), or `ctx.Done()`.
  `defer ann.Close()` runs before `Lookup` returns. When `ctx.Err() != nil` it returns `nil, ctx.Err()`;
  otherwise it returns the collected peers and `nil` (an empty slice with `nil` error when no peers
  answered is valid and not an error).

#### `got-relay` `-announce` flags, validation, and lifecycle

`-announce` runs the DHT announcer inside the existing `got-relay` server process (`cmd/got-relay`),
never as a sidecar or subcommand. `internal/gotrelay` is not modified: it keeps no DHT, torrent, or Git
imports, and `got-relay` links `internal/relaydir` in `cmd/got-relay` only. Default `got-relay` without
`-announce` remains a TCP-only server with no UDP or DHT socket opened.

Flags are single-dash Go `flag` flags on the existing `flag.NewFlagSet("got-relay", flag.ContinueOnError)`
in `cmd/got-relay/main.go`, declared and wired through helpers in `cmd/got-relay/announce.go`:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-announce` | `false` | opt in to announcing this relay in the DHT relay directory |
| `-announce-port` | `0` | TCP port to announce; `0` uses the bound TCP port from `server.Addr()` |
| `-announce-bootstrap` | `""` | comma/whitespace-separated DHT bootstrap `host:port` list; unset falls back to `GOT_DHT_BOOTSTRAP`, empty uses public routers |
| `-announce-listen` | `""` | UDP listen address for the DHT announcer; `""` means `":0"` |
| `-announce-interval` | `20m` (`relaydir.DefaultAnnounceInterval`) | re-announce period; must be `> 0` |

Bootstrap value and splitting rules:

- `-announce-bootstrap` flag presence is tracked with `flags.Visit`: when the flag was not explicitly
  passed on the command line, `os.Getenv("GOT_DHT_BOOTSTRAP")` is read using the literal string
  `"GOT_DHT_BOOTSTRAP"` (never `dhtx.EnvBootstrap`, because importing `dhtx` would pull `torrentx`
  into `got-relay`). When the flag was explicitly passed, its value wins even if empty
  (`-announce-bootstrap=` explicitly selects public routers).
- Non-empty bootstrap text is split on commas and ASCII whitespace (`strings.FieldsFunc` on `','`,
  `' '`, `'\t'`, `'\n'`, trimming empties) by a local helper in `cmd/got-relay` — never `internal/swarm`,
  which imports `internal/torrentx`. A non-empty resulting list sets `Bootstrap` to that list and
  `GlobalBootstrap: false`; an empty list sets `Bootstrap: nil` and `GlobalBootstrap: true`.

Exact validation refusals and order. Validation runs synchronously inside `run` right after
`flags.NArg()` checking and before the `-keygen` early-return block, before `startDetachedRelay`, and
before `gotrelay.Listen`, so invalid `-announce` combinations fail immediately in both foreground and
detached invocations and never fork a child for a bad flag combination. All error strings are
lowercase, contain no trailing period, and contain the exact substrings below:

1. When `-announce` is false, explicit sub-flag use is refused in this fixed order, returning
   `"<flagname> requires -announce"` (`fmt.Errorf("%s requires -announce", name)`):
   `-announce-port` with non-zero value (`-announce-port requires -announce`), `-announce-bootstrap`
   non-empty effective flag value — specifically flag value non-empty when explicitly set
   (`-announce-bootstrap requires -announce`; a non-empty `GOT_DHT_BOOTSTRAP` env var alone without
   `-announce` is ignored, never a refusal, because ambient deployment bootstrap settings must not
   break plain `got-relay`), `-announce-listen` non-empty (`-announce-listen requires -announce`),
   or `-announce-interval` explicitly present in `flags.Visit` regardless of value
   (`-announce-interval requires -announce`).
2. When `-keygen` is non-empty together with `-announce`, refuse with an error containing
   `"-announce cannot be combined with -keygen"` (checked alongside the existing
   `-keygen and -key-file are mutually exclusive` check before key generation).
3. When `-announce` is true:
   - Non-empty `-key-file` returns an error containing
     `"-announce cannot be combined with -key-file: directory relays must be public"`.
   - A loopback-only `-listen` returns an error containing
     `"-announce cannot announce a loopback-only -listen address"`. Host is taken with
     `net.SplitHostPort(*listen)` (fallback raw `*listen` if unsplittable; `gotrelay.Listen` validates
     it later), brackets stripped: a loopback IP literal (`127.0.0.0/8`, `::1`) or the case-insensitive
     name `localhost` is refused. Wildcard hosts (`""` from `:7443`, `0.0.0.0`, `::`) and non-loopback
     IP literals are allowed. Tests for real serving pass `-listen 0.0.0.0:0` with
     `-announce-bootstrap 127.0.0.1:<dhtport>` against a loopback DHT node: `-listen` governs inbound
     TCP advertising eligibility, not the DHT socket's peer addresses.
   - `-announce-port < 0` or `-announce-port > 65535` returns an error containing
     `"-announce-port must be between 1 and 65535"` (with `0` allowed to mean the bound port).
   - `-announce-interval <= 0` returns an error containing `"-announce-interval must be positive"`.
   - Invalid `-announce-bootstrap` entries (after splitting) return an error containing
     `"-announce-bootstrap entries must be host:port"`, and invalid non-empty `-announce-listen`
     (`net.ResolveUDPAddr("udp", listen)` failure or missing port) returns an error containing
     `"-announce-listen must be a valid UDP host:port"`.

Serving and shutdown lifecycle in `cmd/got-relay`:

- After `gotrelay.Listen` succeeds, `run` prints `listening on %s\n` (`server.Addr()`) to `stdout`
  first, exactly as today and before starting any DHT work, so `startDetachedRelay`'s log scanner
  (`listenAddressFromLog` scans for `"listening on "`) never waits on DHT bootstrap or announce
  latency. When `-announce` is enabled, `announcePort` is `*announcePort` when non-zero, else the port
  extracted from `server.Addr()` (`net.SplitHostPort(server.Addr().String())` / `strconv.Atoi`, or
  `server.Addr().(*net.TCPAddr).Port`).
- The announcer runs in its own goroutine with a child context (`annCtx, cancelAnn := context.WithCancel(ctx)`)
  tracked by a `sync.WaitGroup`. `RunAnnounce` receives `Logf` set to a function that logs
  `log.Printf("got-relay: announce: %s", msg)` (or warnings on non-fatal errors); announcer log lines
  never contain the substring `"listening on "`, so detached readiness parsing can never match an
  announcer log line. DHT socket, bootstrap, and announce failures are warnings only: they never call
  `cancel()` on the serve context, never stop `server.Serve`, and never cause `run` to return an error.
- After `server.Serve(ctx)` returns (whether from `ctx` cancellation or a serve error), `run` calls
  `cancelAnn()`, waits `wg.Wait()` for `RunAnnounce` to return, and returns `server.Serve`'s result.
  `internal/gotrelay`'s server context and serving semantics are unchanged.
- Detached mode needs no extra forwarding code: `startDetachedRelay` already re-executes with
  `childArgs := append(append([]string(nil), args...), "-foreground")`, which carries every `-announce*`
  flag verbatim.
- The package doc comment in `cmd/got-relay/main.go` (currently claiming no DHT is linked) is updated
  to state accurately: `got-relay` serves TCP only and opens no DHT or UDP socket by default; it never
  links Git or torrent client implementations; passing `-announce` opts in to an in-process DHT
  (`anacrolix/dht/v2` via `internal/relaydir`) directory announcer without spawning a sidecar.
- Measured binary size in `docs/relay.md` (currently `~7.5 MB` near line 88) is updated by building
  with plain `go build -o <tmp>/got-relay ./cmd/got-relay` and recording the measured rounded size;
  never write comma-grouped byte counts in user-facing docs.

#### Publisher `--relay-auto` configuration, flags, and daemon policy

Exact struct fields added:

| Struct | Fields |
| --- | --- |
| `torrentx.PeerConfig` (`internal/torrentx/peer_config.go`) | `RelayAuto bool`, `RelayBootstrap []string` |
| `transfer.Config` (`internal/transfer/engine.go`) | `RelayAuto bool`, `RelayBootstrap []string` |
| `publish.Options` (`internal/publish/publish.go`) | `RelayAuto bool`, `RelayBootstrap []string` |
| `seed.Options` (`internal/seed/seed.go`) | `RelayAuto bool`, `RelayBootstrap []string` |
| `daemon.NetworkPolicy` (`internal/daemon/network.go`) | `RelayAuto bool` with JSON tag `json:"relayAuto,omitempty"` |
| `daemon.PolicyOverrides` (`internal/daemon/network.go`) | `RelayAuto *bool` |

Pass-through wiring:

- `internal/daemon/server.go` passes `RelayAuto: network.RelayAuto` and `RelayBootstrap: network.Bootstrap`
  into `transfer.Config` where the daemon network policy builds the transfer engine config. Daemon
  `network.Bootstrap` empty therefore means public routers (`GlobalBootstrap: true`), and non-empty
  `network.Bootstrap` is passed verbatim and never falls back to public routers.
- `transfer.New` (`internal/transfer/engine.go`) copies `RelayAuto` and `RelayBootstrap` into the
  `torrentx.PeerConfig` literal it passes to `torrentx.OpenPeer` (alongside the existing relay fields
  and `IPBlocklist`). `publish.Options` flows through `publishPeerConfig` into `PeerConfig.RelayAuto`
  and `PeerConfig.RelayBootstrap` (and `publish.Options.IPBlocklist` is not added; foreground blocklist
  policy is unchanged). `seed.Options` flows through `transfer.Config` in `internal/seed/seed.go`
  (`seed.Serve` builds `transfer.Config` at line ~208): add `RelayAuto: opts.RelayAuto` and
  `RelayBootstrap: opts.RelayBootstrap` there.
- `PeerConfig` validation in `torrentx.OpenPeer` runs before any socket is opened (right next to
  `loadPeerRelayConfig` at the top of `OpenPeer`), returns errors containing the exact substrings in
  the next section, and when valid and `cfg.RelayAuto` is true starts the auto-relay controller and
  registers its `autoRelayListener` on `p.client` once, after `peer.addrs = listenAddrs(client)` is
  recorded so `p.addrs` / `Peer.ListenAddrs()` never include the synthetic listener address.

CLI and environment surface (`--relay-auto` publisher-only):

- Registered on `networkFlags` in `cmd/got/daemonnetwork.go` (`got daemon start`) via
  `fs.BoolVar(&f.relayAuto, "relay-auto", false, "... (default GOT_RELAY_AUTO; explicit --relay-auto=false disables saved relay auto)")`,
  field `relayAuto bool` on `networkFlags`, and in `applyBoolOverrides` set `ov.RelayAuto` when `"relay-auto"`
  is present in the `fs.Visit` `set` map (explicit `--relay-auto=false` sets a non-nil pointer to `false`).
- Registered on `dhtFlags` in `cmd/got/dht.go` only inside `if withAnnounce { ... }` (`publish`,
  `serve`, `seed`), field `relayAuto bool` on `dhtFlags`, help text naming `(default GOT_RELAY_AUTO)`.
  Never registered on `clone`, `pull`, `resolve`, or any consumer/fetch command.
- Environment variable `GOT_RELAY_AUTO` (`daemon.EnvRelayAuto`, already declared in
  `internal/daemon/network.go` as `"GOT_RELAY_AUTO"`):
  - In `daemon.OverridesFromEnv()`: `if value, present := os.LookupEnv(EnvRelayAuto); present { auto := envTruthy(value); ov.RelayAuto = &auto }`
    — present non-truthy values (`0`, `false`, empty) mean an explicit `false` override, matching
    `EnvLocalDiscovery` / `EnvSuperSeed`.
  - In `ResolveNetworkPolicy` first-start (`errors.Is(err, ErrNoState)`) environment block, alongside
    `policy.RelayEndpoint`/`policy.RelayKeyFile`/`policy.RelayCertPin`: `policy.RelayAuto = envTruthy(os.Getenv(EnvRelayAuto))`.
    `GOT_RELAY_AUTO` is not stripped by `sanitizeEnv` (which removes only `GOT_DAEMON*` client
    variables), so first-start env inheritance works for both foreground and detached daemon starts,
    and `daemon start` continues to pass flag-only overrides (`network.overrides(fs)`) so a later start
    reloads the saved `daemon.json` value unless flags explicitly replace it.
  - Foreground `publish`/`serve`/`seed`: `relayAutoFromDHTFlags(f *dhtFlags) bool` in `cmd/got` returns
    `true` when `f != nil && f.relayAuto`, otherwise the `envTruthy`-equivalent result on
    `os.Getenv(daemon.EnvRelayAuto)` (truthy set `1`, `true`, `yes`, `on` case-insensitive). Foreground
    `RelayBootstrap` on `publish.Options` / `seed.Options` is `swarm.SplitList` of `f.bootstrap` if
    non-empty else `os.Getenv(dhtx.EnvBootstrap)` — the exact value `f.options().Bootstrap` already
    computes in `cmd/got/dht.go:75-81`, reused so relay lookup and DHT node share one bootstrap list
    (`GOT_DHT_BOOTSTRAP` non-empty never falls back to public routers).
  - Foreground offline refusal in `cmd/got` before starting a publisher/seeder (`runSeedCommand` in
    `cmd/got/main.go` and the `seed` path in `cmd/got/seed.go`, plus inside `publish`/`seed` if they
    accept offline config): when resolved `RelayAuto` is true and (`flags.dht.offline` or `dhtx.Off()`),
    return a usage error containing `"relay-auto requires the DHT (incompatible with --offline)"`
    before staging or opening a peer. Daemon `NetworkPolicy.Validate` covers daemon starts; `torrentx.OpenPeer`
    validates `!cfg.Public` and `cfg.NoAnnounce` on the peer config.

`PolicyOverrides`, persistence, `ChildArgs`, and conflicts:

- `NetworkPolicy.RelayAuto` is persisted in `daemon.json` like every non-secret `NetworkPolicy` field
  (`json:"relayAuto,omitempty"`). `CheckNetworkPolicyMatches` and `policyConflicts` compare it field-wise.
- `OverridesFromEnv` sets `ov.RelayAuto` via `os.LookupEnv(EnvRelayAuto)` as specified above;
  `networkFlags.overrides` / `applyBoolOverrides` sets it for explicit `--relay-auto` on `daemon start`;
  `networkOverridesFromDHTFlags` sets `ov.RelayAuto` to a pointer to `true` only when `f.relayAuto` is
  true (leaving it nil otherwise so `mergeOverrides` falls back to `env.RelayAuto`); `mergeOverrides`
  in `cmd/got/daemonnetwork.go` includes `flags.RelayAuto = firstBool(flags.RelayAuto, env.RelayAuto)`.
- `applyRelayOverrides` in `internal/daemon/network.go` is refactored to delegate to small helpers in
  `internal/daemon/relay_auto_policy.go` (or `relay_policy.go`) so `network.go` stays under the
  1000-line hard cap (`make loc` enforces `git ls-files '*.go' <= 1000` and warns above 500; all new
  `.go` files stay at or under 500 lines and are committed before `make loc` runs):
  - If `ov.ClearRelay` and (`ov.RelayEndpoint != "" || ov.RelayKeyFile != "" || ov.RelayCertPin != ""`
    or (`ov.RelayAuto != nil && *ov.RelayAuto`)): return `ErrBadNetworkPolicy`-wrapped error containing
    `"explicit relay disable cannot be combined with"` (when the conflicting member is `RelayAuto`,
    containing `"explicit relay disable cannot be combined with --relay-auto"`).
  - If `ov.ClearRelay`: clears `policy.RelayEndpoint = ""`, `policy.RelayKeyFile = ""`,
    `policy.RelayCertPin = ""`, and `policy.RelayAuto = false` (an explicit `--relay=` or empty
    `GOT_RELAY` is a true return to direct-only). It then still applies `ov.RelayAuto` when non-nil
    (though `ov.ClearRelay` with `ov.RelayAuto` non-nil and true already errored above; explicit false
    is consistent).
  - Otherwise: apply `ov.RelayEndpoint`, `ov.RelayKeyFile`, pin as today; if `ov.RelayEndpoint != ""`
    and `ov.RelayAuto == nil`, set `policy.RelayAuto = false` (explicitly switching a saved auto policy
    to a named `--relay` is coherent rather than leaving a conflicting pair behind); then if
    `ov.RelayAuto != nil` set `policy.RelayAuto = *ov.RelayAuto` (so `--relay --relay-auto` in the same
    override is refused by `Validate` with the exact conflict substring below).
- `PolicyOverrides.Empty()`: add `ov.RelayAuto == nil` inside `emptyRelay()` in `relay_policy.go`
  (`emptyAddresses()` already calls `ov.emptyRelay()`), and in `emptySwitches()` or `switchArgs()`:
  `switchArgs()` adds `{"--relay-auto", ov.RelayAuto}` to its bool-switch slice so `ChildArgs()` renders
  `--relay-auto=true` or `--relay-auto=false` whenever `ov.RelayAuto != nil`. No `--relay=` output from
  `ClearRelay` changes.
- `policyConflicts`: add a `relayAutoConflict(ov, saved)` helper (in `relay_auto_policy.go`, called
  from `policyConflicts` in `network.go` with one line) returning `""` when `ov.RelayAuto == nil ||
  *ov.RelayAuto == saved.RelayAuto`, else `"relay auto is off but this request enables it"` when
  `*ov.RelayAuto` is true, or `"relay auto is on but this request disables it"` when false. In
  `clearedConflicts`, extend the `ov.ClearRelay` check's saved condition to include `|| saved.RelayAuto`.
  Also in `policyConflicts` (or `relayAutoConflict` helper): when `ov.RelayEndpoint != ""` (non-empty
  explicit `--relay`) and `ov.RelayAuto == nil` and `saved.RelayAuto`, report a conflict naming that
  `relay auto` is on and this request names a relay endpoint, so `CheckNetworkPolicyMatches` against a
  running daemon never silently disagrees with `ResolveNetworkPolicy` semantics on a running process.
- `NetworkPolicy.Describe()`: when `p.RelayAuto` is true, include `"relay auto"` in `parts` (placed next
  to the other relay entries). `relay_policy.go` / `relay_auto_policy.go` host `validateRelayAutoPolicy`,
  `applyRelayAutoOverrides`, `relayAutoConflict`, and `relayAutoArgs` helpers to keep files small.

Exact `NetworkPolicy.Validate` refusal substrings (`validateRelayAutoPolicy` called at the start of
`validateRelayPolicy` in `internal/daemon/relay_policy.go`, wrapping `ErrBadNetworkPolicy` with
`fmt.Errorf("%w: %s", ErrBadNetworkPolicy, msg)` — `Validate` is called by `ResolveNetworkPolicy`,
`WithNetworkPolicy`, and `CheckNetworkPolicyMatches` paths). Evaluated in this exact order when
`p.RelayAuto` is true:

1. `p.RelayEndpoint != "" || p.RelayKeyFile != "" || p.RelayCertPin != ""` →
   `relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin`
2. `p.Advertise != ""` → `relay-auto cannot be combined with --advertise`
3. `p.Profile == ProfileLoopback` → `relay-auto cannot be used with the loopback profile`
   (checked before `p.Offline()` because `LoopbackPolicy` has both loopback profile and DHT off)
4. `p.Offline()` (i.e. `p.DHT != DHTOn`) →
   `relay-auto requires the DHT (incompatible with --offline)`
5. `p.NoAnnounce` → `relay-auto cannot be combined with --no-announce`

Exact `torrentx.OpenPeer` refusal substrings (`validatePeerRelayAutoConfig(cfg PeerConfig) error`,
called in `OpenPeer` before `startClient` and before `peerNAT` so invalid configs open zero sockets):
evaluated in this exact order when `cfg.RelayAuto` is true:

1. `cfg.RelayEndpoint != "" || cfg.RelayKeyFile != "" || cfg.RelayCertPin != ""` →
   `relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin`
2. `strings.TrimSpace(cfg.Advertise) != ""` → `relay-auto cannot be combined with --advertise`
3. `!cfg.Public` → `relay-auto requires a public listener` (loopback `torrentx` peers have discovery
   and DHT off and bind loopback; auto public relays are refused on non-public peer configs)
4. `cfg.NoAnnounce` → `relay-auto cannot be combined with --no-announce`

`got-relay` discovery announcement on `NoAnnounce` is unrelated to `torrentx` `PeerConfig.NoAnnounce`
on a peer: `PeerConfig.NoAnnounce` suppresses tracker announcing on the peer, and refusing it with
`RelayAuto` matches daemon `NetworkPolicy.NoAnnounce` ("seed without announcing" is incompatible with
auto-advertising through a relay). Foreground `publish`/`serve`/`seed` pass `NoAnnounce: !flags.dht.announcing()`
to `PeerConfig`, so `--relay-auto --no-announce` (or `--announce=false`) on foreground commands must
also be refused early in `cmd/got` with `"relay-auto cannot be combined with --no-announce"` (in the
same pre-staging validation block that checks foreground offline) rather than deep inside a publish.

Local daemon handoff competition rule (mirrors `docs/relay.md:170-177` and `docs/decisions.md`
exclusive route ownership decisions):

- In `cmd/got/main.go`, `publishSeedOptions(opts, handoffToDaemon)` additionally sets
  `opts.RelayAuto = false` when `handoffToDaemon` is true, so a `got publish` handing seeding to a
  local daemon never opens a foreground auto-relay session competing with the daemon's own session
  for the same infohash routes. `networkOverridesFromDHTFlags` + `mergeOverrides` carry `RelayAuto`
  to `registerWithDaemonPeers` so the daemon starts or matches the `relayAuto` policy.
- On failed local daemon handoff (`restoreForegroundRelayFallback` call site in `cmd/got/main.go`,
  where `handoff && !registered`), when the original foreground options had `RelayAuto` true, call a
  new narrow method on `torrentx.Seeder`:
  `func (s *Seeder) AttachRelayAuto(bootstrap []string) error`. `AttachRelayAuto` is idempotent: if
  auto-relay is already running on `s.peer` it updates `RelayBootstrap` (via controller under lock) and
  returns `nil`; if the peer was opened without auto-relay it initializes the auto controller and
  listener on that peer (using a single guarded helper on `Peer`, called at most once and safe against
  concurrent `Close`) and clears `s.announcedAt` so the next `Seeder.Addrs()` re-renders hints with
  the relay once routes become ready. Failure to start/attach is warned (`warnf`), never panics and
  never drops verified seeding.

#### Publisher auto-relay runtime contract (`internal/torrentx/autorelay.go`)

One active auto-relay session per `Peer`, all coordination on a background controller goroutine:

- `Peer` gains unexported fields `auto *autoRelayController` and `autoListener *autoRelayListener`
  (plus an attach guard if `AttachRelayAuto` is supported after `OpenPeer`). Explicit relay state
  (`p.relay`, `p.liveRelay`, `p.relayEndpoint`, `p.relayRoutes`) is used only for explicit `--relay`
  and stays untouched when `RelayAuto` is enabled (`p.relayEndpoint` remains `""`, `p.liveRelay` nil,
  so `registerRelay`, `dropRelay`, `relayAddr`, and `relayAddrFor` are no-ops in auto mode).
- Trigger to engage a session: only when auto-relay is enabled AND at least one identity is currently
  held (`len(p.heldHashKeys()) > 0`, equivalently held identities derived from held torrents) AND pure
  direct announce addresses contain no public edge. Pure direct addresses are computed as
  `direct := p.announceAddrs(p.listenHost, p.natProver(true))` — which includes only explicit relay
  addresses through `appendRelayAddr`/`addRelayAddr`, never auto addresses, because auto addresses
  are appended only at the outer `AdvertiseAddrs`/`AdvertiseAddrsFor`/`Seeder` entry points below.
  `hasPublicDirect` is true iff some `addr` in `direct` satisfies `PublicRoutableAddr(addr)` (the
  existing function at `announce.go:202`, which already excludes non-IP/DNS names, private, loopback,
  link-local, multicast, unspecified, and `100.64.0.0/10` CGNAT). Non-public or CGNAT `mappedHost` from
  UPnP and NAT mapper error strings are not treated as special triggers: `PublicRoutableAddr` on
  `direct` alone decides. An idle `Peer` holding zero torrents never dials, looks up, or registers
  anything on a relay and never advertises an auto relay hint. If direct public reachability later
  returns on a re-check (for example a route/port forward appears) or the last held identity is
  dropped, the controller tears down the active auto session (closing pump and `Publisher`) so relay
  routes and hints are withdrawn.
- Candidate lookup and filtering:
  - `relaydir.LookupClient` is created lazily (`relaydir.NewLookupClient(relaydir.LookupConfig{Bootstrap: cfg.RelayBootstrap, GlobalBootstrap: true})`
    — note `relaydir`'s `StartingNodes` rule forces `GlobalBootstrap` false automatically when
    `Bootstrap` is non-empty, so passing `GlobalBootstrap: true` works for both default public
    routers and explicit `RelayBootstrap`). Lookup runs with its own bounded `Timeout` (default
    `relaydir.DefaultLookupTimeout`, overridable through unexported controller fields for tests).
  - Raw lookup results are passed through the filter callback, which in production is
    `relaydir.FilterPublicCandidates(raw, blocked)`, where `blocked` is built from `cfg.IPBlocklist`
    (`PeerConfig.IPBlocklist`, an `iplist.Ranger`): when `IPBlocklist != nil`,
    `blocked = func(ip net.IP) bool { _, ok := cfg.IPBlocklist.Lookup(ip); return ok }`, otherwise `nil`.
  - Filtering always happens before any `gotrelay.DialPublisher` / TCP dial. Even if a hostile DHT
    node fabricates `get_peers` `values` (BEP-5 honest nodes bind IP to UDP source IP, but a hostile
    node can reply with arbitrary strings in `values`), loopback, RFC1918, link-local, metadata IPs
    (`169.254.169.254`), CGNAT `100.64.0.0/10`, multicast, port `0`, DNS names, and blocklisted IPs
    are never dialled.
- Dialing, non-fatal failures, rotation, and conflict handling:
  - Default dial function is `gotrelay.DialPublisher(dialCtx, endpoint, nil, gotrelay.PublisherOptions{})`
    with `nil` publisher key (public keyless relay, ALPN `got-relay/2`, default unpinned
    `InsecureSkipVerify` TLS 1.3) and a bounded `dialCtx` timeout (default 15s, cancelled on stop).
  - Dial/connect errors, capacity refusals, and non-conflict registration errors never propagate to
    `HoldIn`, `Hold`, `Seed`, `track`, `Drop`, `publish`, or `Engine.Seed`. Controller logs them via
    `logx` (or a nil-safe internal warn hook) at most once per failure/backoff step to avoid log spam,
    advances to the next candidate, and applies exponential backoff with context-aware sleep
    (default base 2s, max 2m, reset after a healthy attached session) when candidates are exhausted
    or lookups fail. Lookup returning zero filtered candidates sleeps the lookup retry interval
    (default 30s) before looking again.
  - Route conflicts are non-fatal (`gotrelay.IsRouteConflict(err)` / `errRouteConflict`): pass
    `RegisterRoutes` errors through `gotrelay.IsRouteConflict` handling so non-conflict errors on
    the initial registration trigger candidate rotation/backoff, while conflicted hashes are left to
    `gotrelay.Publisher`'s built-in conflict-retry workers (1s–30s backoff) just like explicit relay
    (`relay.go:85-96`). Never treat `IsRouteConflict` as a reason to fail seeding or tear down healthy
    routes on the same session.
  - `Publisher` handles brief session reconnects internally (`session.IsClosed()` invalidation). The
    controller rotates to a different candidate endpoint when the active session is closed
    (`!pub.Connected()` continuously beyond `disconnectGrace`, default 30s, checked each re-check
    tick) or when pump `pub.Accept()` exits with `net.ErrClosed` / error (treat persistent
    disconnection after grace as rotation signal; `Publisher` reconnect within grace is fine).
- Transport bridge (`autoRelayListener`) that avoids anacrolix `acceptConnections` spin:
  - Why: `anacrolix/torrent` `client.go` `acceptConnections(l)` runs `for { conn, err := l.Accept(); ... if err != nil { continue } }`
    and exits only when `cl.closed` is set (`Client.Close()` sets `cl.closed` first thing, and does not
    itself close listeners added via `AddListener`). Passing `gotrelay.Publisher` directly to
    `client.AddListener` in auto mode would spin a hot loop whenever the publisher is swapped or
    closed while `client` lives.
  - Design: when auto mode is enabled, create one `autoRelayListener` and call
    `p.client.AddListener(l)` exactly once on `p.client` (after `peer.addrs = listenAddrs(client)` in
    `OpenPeer`), and never call `p.client.AddListener(pub)` for auto `Publisher` instances.
  - `autoRelayListener` implements `torrent.Listener`:
    - `Accept() (net.Conn, error)` blocks on `select` over its incoming connection channel and its
      `done` channel; it returns a non-nil error (`net.ErrClosed`) only after `Close()` has been
      called, never on candidate rotation or session replacement.
    - `Addr() net.Addr` returns a `net.Addr` whose `String()` and `Network()` contain no colon (for
      example `String() == "got-auto-relay"`, `Network() == "got-auto-relay"`). `net.SplitHostPort`
      then fails on it, so `addrPortOrZero` returns `0` (`client.LocalPort()` ignores it) and
      `collectBoundAddrs` skips it.
    - `Close() error` is idempotent (`sync.Once`) and closes `done` to unblock `Accept`.
  - Per-session pump: when controller attaches a `*gotrelay.Publisher` `pub`, it starts one pump
    goroutine with a `pumpStop` channel and `pumpDone` channel. The pump loops calling `pub.Accept()`;
    on error it closes `pumpDone` and returns; on a connection `conn` it forwards `conn` via
    `select { case l.conns <- conn: case <-pumpStop: conn.Close(); return; case <-l.done: conn.Close(); return }`
    (a blocking select with `pumpStop` and `l.done` so backpressure is bounded by `client`'s own
    `Accept` loop and a connection is never leaked or sent after stop). Controller serializes all
    session swaps on its own goroutine (single controller loop owns `currentPub`, `endpoint`, and pump
    lifecycle — hint/status readers read an `atomic.Pointer` snapshot struct holding `pub` and
    `endpoint` so `RelayState`/`autoRelayAddr` never race with controller writes and never block on
    network calls).
  - Session replacement sequence on controller goroutine: close `pumpStop`, close `pub` via
    `pub.Close()` (unblocks in-flight `pub.Accept()`), wait `<-pumpDone` (with a bounded safety
    timeout or guaranteed termination because `pub.Close()` is idempotent and unblocks `Accept` and
    `pumpStop` select), clear active `pub` snapshot, then start the next candidate's `pub` and pump.
- Route reconciliation on the controller loop:
  - Desired wire route hashes are computed from currently held identities using the same helpers as
    `attachRelayHash` (`relay.go:305-320`): iterate `p.heldHashKeys()`, `t := p.torrentFor(hash)`
    (skip `nil`), `info, err := infoFromTorrent(t)`, `identity, err := IdentityFromInfo(info)`,
    deduplicate identities by `identity.Primary()`, then `identity.WireRoutes()` converted to
    `[][20]byte` (via `relayRouteGroup(identity)`).
  - Cross-identity route-hash ambiguity: if two distinct held identities map to the same 20-byte wire
    route hash, log a warning and exclude that ambiguous hash from the auto desired set (never
    register an ambiguous hash that could divert one repository's consumers to another's torrent);
    never fail seeding or return errors to `Hold`/`track` because of ambiguity. Also exclude any hash
    already claimed ambiguously rather than toggling.
  - Diff desired hashes against currently registered hashes on the active `pub`: call
    `pub.RegisterRoutes(ctx, missing)` for newly desired hashes (bounded `ctx` timeout, non-fatal
    error handling per above) and `pub.Drop(hash)` for hashes on `pub` no longer desired. After
    registering a new session's initial routes, store its route-hash set in controller state so
    subsequent `Drop`/`RegisterRoutes` diffs are exact.
  - `HoldIn` (after `registerRelay` succeeds, near `peer.go:235`), `track` (after `registerRelay`
    succeeds, near `peer.go:364`), and `Drop` (after `p.mu.Unlock()` and `dropRelay`, near
    `peer.go:273`) call `p.notifyAutoRelay()`, which is a non-blocking signal
    (`select { case ch <- struct{}{}: default: }` on a buffered size-1 channel owned by `auto`, no-op
    when `p.auto == nil` or `auto` already closed). `HoldIn`/`track`/`Drop` never perform lookup, dial,
    or registration synchronously and never return an error because auto-relay failed or was busy.
    The controller loop wakes on `ctx.Done()`, this notification channel, or a periodic re-check
    timer (default 30s, also used to re-evaluate direct public reachability and disconnect grace).
- Hint gating and stale-endpoint stripping:
  - Controller exposes non-blocking snapshot readers (atomic pointer to immutable session snapshot or
    small `sync.RWMutex` never held across blocking calls) and tracks `advertisedAutoAddr` (last
    auto `host:port` appended to hints, plus current active selected `endpoint` string even when
    not ready) so stale endpoints can always be removed.
  - `Peer` helpers:
    - `autoRelayAddr() (host string, port int)`: returns endpoint split via `splitRelayHostPort`
      only when active auto `pub != nil`, `pub.Connected()`, `pub.ReadyRoutes() > 0`, and
      `pub.RouteConflicts() == 0` (unscoped gate mirrors explicit `relayAddr()`). Otherwise `"", 0`.
    - `autoRelayAddrFor(hash [20]byte) (host string, port int)`: returns endpoint split only when
      active auto `pub != nil` and `pub.RouteReady(hash)` (which itself requires `Connected()`).
      Otherwise `"", 0`.
  - `withoutRelayAddr(addrs []string) []string` (`relay.go:194`) is extended to strip both the explicit
    relay `host:port` and any known auto relay endpoint (active selected endpoint and
    `advertisedAutoAddr`, deduped so a no-op auto leaves `addrs` unchanged apart from filtering
    matching entries). Direct non-relay hints in `addrs` are never removed.
  - Outer publication entry points append auto hints; `p.announceAddrs` itself is left unchanged so
    direct reachability checks never self-feed on auto hints:
    - `Peer.AdvertiseAddrs()` and `Peer.AdvertiseAddrsCached()` (`peer_status.go:59-70`): when
      `p.auto == nil` return exactly the existing `p.announceAddrs(p.listenHost, p.natProver(...))`
      unchanged; when `p.auto != nil` compute `addrs := p.announceAddrs(p.listenHost, p.natProver(true))`
      (or `p.natProver(false)` for `AdvertiseAddrsCached`) and return
      `p.appendAutoRelayAddr(p.withoutAutoRelayAddr(addrs))`, where `withoutAutoRelayAddr` strips
      only known auto endpoints (active endpoint and `advertisedAutoAddr`, leaving explicit relay
      entries untouched) and `appendAutoRelayAddr` appends `autoRelayAddr()` via `appendRelayEndpoint`
      and records it in `advertisedAutoAddr` when non-empty. `withoutRelayAddr` strips both
      explicit relay and known auto endpoints and is what `AdvertiseAddrsFor`/`AddrsFor` use.
    - `Peer.AdvertiseAddrsFor(infoHash)` (`relay.go:329`): after `addrs := p.withoutRelayAddr(p.AdvertiseAddrs())`
      (now strips both explicit and auto), append explicit `p.relayAddrFor(route)` as today and append
      `p.autoRelayAddrFor(route)` via `appendRelayEndpoint` (for `RelayAuto` explicit `relayAddrFor`
      returns `"", 0`, and for non-auto `autoRelayAddrFor` returns `"", 0`, so both modes compose).
    - `Seeder.refreshRelayAddrs(cached)` (`relay.go:344`): strip via `s.peer.withoutRelayAddr(cached)`
      (which now strips explicit and known auto), then append explicit `s.peer.relayAddr()` (as today
      via `appendRelayEndpoint`) and `s.peer.autoRelayAddr()`. Because `Seeder.Addrs()` calls
      `refreshRelayAddrs(s.announcedAt)` on every call and `s.announcedAt` comes from `announceAddrs`
      (no auto entries), `Seeder.Addrs()` automatically refreshes both explicit and auto relay hints
      on every call.
    - `Seeder.AddrsFor(infoHash)` (`relay.go:350`): `addrs := s.peer.withoutRelayAddr(s.Addrs())`,
      then on valid `ParseRouteInfoHash` append both `s.peer.relayAddrFor` and `s.peer.autoRelayAddrFor`.
    - Multi-hash pointer files, announce rungs, and daemon pointer/magnet code that already call
      `AdvertiseAddrs`/`AdvertiseAddrsCached`/`Addrs` and single-hash BEP-44 peer hints
      (`namePublisher.putPeerHints` and `peerHints(infoHash)`, `publish` magnet/pointer creation) pick
      up these gated lists automatically through existing plumbing — do not modify BEP-44 hint
      formats, signing, or `dhtx` resolver trust rules.
- Status reporting:
  - When `p.auto != nil`, `Peer.RelayState()` returns `(endpoint, connected, registered)` from the
    active auto session snapshot: `endpoint` is the selected auto endpoint (`"host:port"`) or `""`
    before a candidate session is attached, `connected` is `pub != nil && pub.Connected()`,
    `registered` is `pub.Registered()` (ready held idle routes count) when `pub != nil` else `0`.
    When `p.auto == nil`, `RelayState()` is byte-for-byte the existing explicit-relay behavior.
  - `Peer.RelayRouteConflicts()` returns `pub.RouteConflicts()` when `p.auto != nil` and active
    `pub != nil` (else `0`), and the existing explicit-relay value when `p.auto == nil`.
  - These flow unchanged through `transfer.Engine.RelayState()` / `RelayRouteConflicts()` into
    `got daemon status` fields `relayEndpoint`, `relayConnected`, `relayRegisteredHashes`, and
    `relayRouteConflicts` — no protobuf or proto changes.
- Full shutdown join in `Peer.Close()` (inside `p.closeOnce.Do`):
  1. Stop auto controller first (`if p.auto != nil { p.auto.close() }`): `cancel()` the controller
     context, run the controller's `stopSession` (close `pumpStop`, `pub.Close()`, join pump) or wait
     for the controller goroutine to exit having stopped its session and joined all pump goroutines,
     `wg.Wait()` on controller + pumps, and close the lazily created `relaydir.LookupClient`
     (`Close()` safe even if never opened). No goroutine touches `p.client` or `autoListener` after
     `p.auto.close()` returns. Use bounded/non-blocking internal channels so shutdown never hangs
     on DHT lookup (all lookups/dials carry controller-derived cancellable contexts).
  2. Keep existing `p.closeRelay()` (explicit relay cleanup; nil-safe).
  3. Stop QoS tick, clear super-seeding, and call `errs := p.client.Close()` as today — anacrolix's
     `Client.Close()` sets `cl.closed` as its first statement and does not join `acceptConnections`.
  4. Immediately after `p.client.Close()` returns, call `p.autoListener.Close()` when non-nil. Because
     `cl.closed` is already set, the `acceptConnections` goroutine unblocked from `autoListener.Accept()`
     acquires `cl.lock()`, observes `closed == true`, and returns at `client.go:690-694` with zero
     spin and no leaked listener channel. (`p.nat.Release()` and error aggregation remain unchanged.)
  Zero leaked goroutines, UDP sockets, TCP relay sessions, or blocked `Accept` loops is a tested
  invariant.

#### Security boundary, test seams, and separately tracked defects

Security boundary stated plainly to users and in `docs/relay.md`:

- Auto-discovered public relays are unpinned: default public `got-relay` uses an ephemeral self-signed
  TLS certificate, and `DialPublisher` without `CertPin` uses TLS 1.3 `InsecureSkipVerify` with ALPN
  `got-relay/2`. Neither BEP-5 directory entries nor DHT lookup prove who operates a relay IP.
- An active network MITM between publisher and relay, or a malicious relay operator, can observe
  publisher source IP, route infohashes registered on that relay, consumer source IPs connecting
  through the relay, and timing/volume metadata, and can refuse service, stall connections, or
  blackhole relayed traffic. Because routes are exclusive per infohash on a relay and consumers
  verify every SHA-256 chunk hash and ML-DSA-87 snapshot signature, a relay or MITM can never forge
  content, snapshots, refs, or repository identity. Unrelayed direct hints (LAN/direct addresses when
  present) remain untouched alongside relay hints and consumers can still reach direct seeders.
- SSRF defense in depth is mandatory: even though honest BEP-5 DHT nodes store `(UDP source IP, port)`
  for `announce_peer`, hostile DHT nodes can fabricate `get_peers` replies. Therefore `FilterPublicCandidates`
  plus the operator `IPBlocklist` must run on every candidate before any socket is dialled, and must
  never be relaxed in production.

Test seams and test rules:

- Production code adds no test-only environment variables and no test-only CLI flags.
- Test overrides live on unexported fields of `autoRelayController` (for `package torrentx` internal
  tests): `lookup func(ctx context.Context) ([]string, error)` (default wraps lazy `LookupClient.Lookup`),
  `filter func(addrs []string, blocked func(net.IP) bool) []string` (default
  `relaydir.FilterPublicCandidates`), `dial func(ctx context.Context, endpoint string) (*gotrelay.Publisher, error)`
  (default dials public keyless `gotrelay.DialPublisher`), and timing fields (`recheckInterval`,
  `lookupRetry`, `backoffBase`, `backoffMax`, `disconnectGrace`, `lookupTimeout`, `dialTimeout`) with
  production defaults applied when zero.
- For cross-package tests in `package torrentx_test` (auto-relay directory discovery, SSRF canary,
  real Git over auto-relay without CLI flags in `internal/torrentx`), narrow helpers live exclusively
  in `internal/torrentx/export_test.go` (`package torrentx`, filename ending `_test.go` — Go compiles
  `_test.go` files only into test binaries, never into `go build` outputs). `export_test.go` may expose
  only narrow test constructors/hooks that build on the real `OpenPeer`/controller code (allowing a
  loopback/hermetic `Peer` to attach the auto controller with injected `lookup`/`filter`/`dial`/`outboundAddrs`
  or fake `NATMapper` and shortened timings) so production `PeerConfig` validation and API stay clean.
  Where `OpenPeer` with `Public: true` is used in unit tests, `NATMapper` is always faked via
  `PeerConfig.NATMapper` and `outboundAddrs` pinned so tests never depend on real routers or public
  Internet reachability.
- Tests use real loopback DHT sockets (`net.ListenUDP` on `127.0.0.1:0`) for `relaydir` and directory
  integration tests — with a literal peer store implementing `peer_store.Interface` in `_test.go`
  (modelled on `internal/dhtx/peers.go` `memoryPeerStore`, which exists because the upstream
  `anacrolix/dht/v2` in-memory peer store keys by raw IP bytes and decodes them wrongly), a real
  `gotrelay.Server` (`gotrelay.Listen`), real `torrentx` peers/torrents, and real `git` repositories
  verified with `git fsck --strict` and HEAD/file content comparison. Never mock Git or BitTorrent
  piece transfers. SSRF tests leave the production `filter` in place and assert both a real loopback
  canary listener receives zero connections and an instrumented `dial` hook records zero dial attempts
  to private/loopback/link-local/CGNAT/metadata/port-0/DNS candidates from a poisoned directory.
- Complexity and file size gates apply to tests and new files: `gocyclo <= 12` and `gocognit <= 15`
  per function (`make lint`), Go files `<= 500` target lines and never `> 1000` (`make loc` over
  `git ls-files`), `internal/daemon/network.go` stays under 1000 lines by putting new `RelayAuto`
  policy helpers in `internal/daemon/relay_policy.go` or a new `internal/daemon/relay_auto_policy.go`.

Related defects filed during review are tracked separately and are not silently bundled into this
feature's behavior claims: issue #196 (DHT `announce_peer` advertises unreachable local endpoints for
relay-only NAT-blocked publishers, and prior lack of an ID-only `got1` DHT clone E2E over a relay — this
feature's E2E adds that missing `got1` ID-only coverage over an explicit relay as proof of consumer
hint plumbing while #196 remains tracked for direct `announce_peer` semantics), #197 (foreground stale
`d.peers`/`d.port` in DHT peer-hint republication), #198 (UPnP `NATMapper` marking private/CGNAT external
IP as proven and re-adding `mappedHost`), and #199 (`Seeder.setRelayTarget` changing endpoint without
replacing session). `--relay-auto` deliberately uses `PublicRoutableAddr` on `announceAddrs` rather
than trusting mapper error strings so #198's `mappedHost` quirk never tricks auto-relay into engaging
or disengaging incorrectly.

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
