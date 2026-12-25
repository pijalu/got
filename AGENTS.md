# AGENTS.md

Project: **`got` — Git Over Torrent**. Signed, immutable snapshot distribution for public read-only Git repositories.
Read before changing anything: [`docs/decisions.md`](docs/decisions.md) — the normative decisions and the reasons behind them. The origin research and the retired plans are in `docs/archive/` for provenance only: they record the work that produced the code, not current behaviour, and are not published.

## Ground rules

- **Git is optional; two engines, one contract.** `got` is an all-in-one Git
  client: `init`, `add`/`commit`/`status`/`log`/`diff`/`show`/branch/`checkout`/`swap`/`tag`/`merge`/
  `rebase`/`remote`, plus `publish`, `resolve` and `clone`, all work on a machine with **no `git` binary on
  `PATH`**. Both engines implement the `gitops.Ops` contract (`internal/gitops`), so nothing above
  them branches on which one it got. `internal/gitx` runs canonical Git as a subprocess and stays
  the **authoritative, accelerated path** whenever it is usable: it is the reference
  implementation, what interop tests judge with, and what produced the bytes existing publications
  were named after. `internal/gitlocal` implements the same operations on `go-git` (pack assembly,
  pack indexing, ref reconciliation, integrity checking) and is used when git is absent or older
  than `MinVersion`. Never reimplement pack/object semantics outside these two engines. The
  contract is enforced by `TestGoGitStaysBehindTheBoundary`
  (`internal/gitlocal/boundary_test.go`, run by `make check`) plus the compile-time
  `var _ gitops.Ops` assertions, not by memory.
- **Canonical Git owns Git *semantics*; it does not own the *requirement*.** This replaces the
  earlier ground rule "canonical git owns Git semantics, so `got` shells out for anything whose
  bytes are published". The trust anchor never depended on the publisher owning a git binary: the
  snapshot signs the digests of the chunks that were actually produced, and the consumer checks
  signature → digest → rebuilt refs regardless of who packed them. What canonical git still owns
  is the *reference* answer, and the server-side wire operations it alone can perform: `upload-pack`,
  serving `git clone got::<locator>` (canonical) or `git clone got://<locator>` (alias) to a canonical
  Git client, and the publisher daemon's `receive-pack` plumbing, which requires canonical Git ≥
  `MinVersion` (`2.40.0`) on the daemon host (`internal/daemon/publisher_env.go`). Client-side
  `got push` needs no `git` on `PATH`: with canonical Git it drives `git push` through
  `git-remote-got`, and without it the built-in receive-pack client speaks the push itself.
  Byte-identity caveat: pack bytes are deterministic per engine, not across engines, so two
  publishers of the same objects on different engines derive different chunk names. Both
  publications are valid and self-verifying; a fork still seeds the chunks its upstream published
  only when it packs with the same engine.
- **Interop with canonical Git is a requirement, not a side effect.** A repository `got` writes
  through `internal/gitlocal` must be usable by canonical `git` without repair, and a repository
  canonical `git` writes — including a bare mirror materialised from verified chunks — must be
  readable through it. Every operation added to the backend needs a test in both directions
  (`git fsck --strict` clean outbound, `git rev-parse`/`git log` agreement inbound) in
  `internal/gitlocal/porcelain_test.go`, and any go-git compatibility gap that breaks a direction is
  a defect to fix or gate, not a footnote. The current set — `init` (with `--branch`/`--bare`),
  `add`, `status`, `commit` (with `--amend`), `log`, `diff` (worktree, `--cached`, revisions),
  `show`, branch/`checkout`/`switch`, `merge` (fast-forward when possible, otherwise a three-way
  merge commit — file-level granularity, conflicts and unrelated histories refused), `rebase`
  (replay the branch's own commits onto an upstream tip, authors kept, already-applied commits
  skipped), tag, remote, and `clone` of a
  local path — is reachable as `got init/add/status/commit/log/diff/show/branch/checkout/switch/
  tag/merge/rebase/remote` (`cmd/got/local.go`), each with its own help topic (`cmd/got/help.go`), and a
  round-trip `git clone`
  of a backend-built repository plus a published-and-cloned go-git-authored one
  (`internal/gitlocal/roundtrip_test.go`, `internal/fetch/gogit_author_test.go`) are part of the gate.
- **Never publish a live `.git` directory.** Only content-addressed chunk packs built from an explicit ref allowlist (`refs/heads/*`, `refs/tags/*`), into a staging dir.
- **Immutability first.** Artifacts are immutable content-addressed chunk packs (one self-contained Git pack per torrent, named after the SHA-256 of its bytes) and the signed snapshot is published as its own immutable torrent; the only mutable thing is the pointer. Freshness is `sequence`, never timestamps.
- **Reuse is a requirement, not an optimisation.** A chunk's name is its content address, so two repositories holding the same objects must derive the same torrent info-hash. Never let local state (pack layout, compression config, ordering) leak into published chunk bytes; a fork must seed the packs it shares with its upstream.
- **Verify before use, in this order:** repository/format + ML-DSA-87 key commitment → signature → sequence monotonicity → per-chunk info-hash + sha256/size → pack indexing per chunk + repository integrity check → applied refs equal the signed refs map. With git on `PATH` that is `git index-pack` + `git fsck --strict --no-dangling`; without it, `internal/gitlocal`'s `IndexPack` (self-contained pack only) and `Fsck` (resolves every ref root including `HEAD` and walks all reachable objects, re-hashing each against its OID, requiring every linked object to resolve, and applying `internal/gitlocal/fsck_strict.go` `git fsck --strict`-parity content checks on tree modes/sort order/duplicate and invalid names and commit/tag headers and identity-date grammar). Same order, same refusals either way.
  - **One repository-authentication protocol.** Snapshot format 2 (RFC 8785 JCS canonical bytes), `got1` identities and `gotp1:` links require ML-DSA-87. Ed25519 is exclusively for BEP-44 discovery. There is no Ed25519 or pre-JCS format-1 verification fallback, migration command or legacy environment opt-in.
- **Public, read-only for unauthenticated readers; writes are keyed.** Plain `git push` to an ordinary published `got::` remote — with no daemon registered for the repository or a daemon that does not hold its signing key — fails with a clear read-only / needs-a-daemon message and leaves refs unchanged. Explicit authenticated `got push` or `git push got::…` against a writable publisher daemon holding the signing key (admin/push authorization) is the separate keyed publisher workflow and publishes the next sequence (`got push` works gitless on the client via its built-in receive-pack client). Still no anonymous write path and no confidentiality claim.
- **A locator is a hint.** A pointer or a magnet link only says *where* bytes are; the signature and the signed digests say *what* they are. An omitted `got clone` destination comes from the verified snapshot's signed, safe `name`, never locator text; an explicit DIRECTORY bypasses name resolution. Legacy, dual, and v2-only magnet parsing must never weaken that: reject unknown/unsupported URI parameters loudly, retain every requested full identity, and never substitute a truncated v2 route for verification.
- **Every holder announces.** A process that has verified bytes serves them and, when discovery is
  on, announces them (`internal/swarm.Announces`: immediate, 30-minute cadence, deregistration on
  exit). Peer sets are merged per artifact info-hash from every source and capped
  (`internal/swarm.Normalize`); "no peers yet" is a bounded wait when discovery exists, never a
  fatal error, and never an integrity failure.
- **Discovery is never a trust anchor.** Anything that finds content — pointer, magnet, DHT item, PEX, peer hint — may only decide *what to request*. Nothing on a discovery path may construct an accepted snapshot, mutate the mirror, or advance client state before the verification order above completes. Exact info-byte identity and bounded-shape checks may reject hostile metadata before that point, but they are input validation, never a signature substitute or acceptance decision. Availability failures are never reported as integrity failures, or the reverse.
- **Direct operation never needs a server.** The default direct path must keep working without a tracker, webseed, HTTP pointer feed, official seeder, account or central index. The explicitly requested optional `got-relay` is the sole relay exception: it must remain a small, got-only reverse relay chosen by the publisher — encrypted by a handshaked key, public unless the operator gives it a key file — never mandatory, authoritative, consumer-configured, or general-purpose. Publisher choice is always explicit: the operator either names `--relay`/`GOT_RELAY` directly or explicitly opts into `--relay-auto`/`GOT_RELAY_AUTO` (off by default, never enabled silently or by consumers), which selects only public keyless relays from the DHT relay directory when no public direct reachability is proven and withdraws relay hints whenever per-hash routes are not ready. A relay operator's `-announce` directory advertisement on `got-relay` is likewise an explicit opt-in for public relays only. See [`docs/relay.md`](docs/relay.md).
- **Refuse unsupported inputs loudly:** SHA-256 repos, shallow/partial repositories, alternates, symlinks in artifacts, thin packs, LFS payload expectations, oversized metainfo.

## SOLID and substitutable implementations

These are correctness and change-safety requirements, not style preferences:

- **Single responsibility:** keep parsing, verification, persistence, discovery,
  transfer, and orchestration separate. A policy change belongs in one owner, not
  repeated across CLI, fetch, publish, daemon, and relay paths.
- **Open/closed:** add a representation or transport by implementing an existing
  capability contract. Do not add a parallel call path through application code.
- **Liskov substitution:** every implementation of a capability must preserve the
  same validation, failure, fallback, persistence, and shutdown semantics. Run all
  implementations through the same contract tests. Callers must not branch on an
  implementation name, version, hash length, engine, or concrete type.
- **Interface segregation:** define small contracts around the caller's actual
  operations. Do not expose a torrent engine, repository engine, or relay control
  surface when the caller needs only identity lookup, metadata, or byte transfer.
- **Dependency inversion:** application policy owns its contracts; codecs,
  databases, Git engines, torrent engines, DHT, and network transports adapt to
  those contracts. Version numbers and implementation-specific field names are
  confined to those adapters and serialized compatibility records.

In particular, an opaque multi-hash `torrentx.Identity` owns primary lookup,
aliases, exact-metainfo matching, peer routes, learning from validated metadata,
and engine attachment. Application code uses those operations uniformly. If
application logic needs to say "v1" or "v2" to choose behavior, the abstraction
is missing: introduce or refine the capability and refactor the older path rather
than copying it. Only the metainfo/magnet/DHT codecs and the anacrolix engine
adapter may name protocol-specific fields.

Older code may and should be refactored to satisfy these rules when a change
exposes a parallel or leaky path. Such cleanup is in scope, but must be covered by
legacy compatibility fixtures and the same behavior/contract tests; refactoring
never waives signature, hash, availability, timeout, or persistence gates.

## Layout

```
cmd/got/                CLI: init, publish/serve/seed, clone, resolve, pull, cache, version, help,
                        and the local Git vocabulary: add/status/commit/log/diff/show/branch/
                        checkout/switch/tag/merge/rebase/remote — every command with its own help topic
cmd/git-remote-got/     Git remote helper (capabilities, option unsupported, connect upload/receive-pack)
cmd/got-relay/          optional standalone reverse BitTorrent relay (public by default, keyed when private; opt-in in-process -announce DHT directory advertisement); no Git or torrent engine
internal/gitops/        the engine contract: Repo/RefSet/LoggedCommit types + Ops interface, no
                        implementation, imported by both engines and by the pipeline above them
internal/gitengine/     engine selection: canonical git when present and new enough, else go-git
internal/gitx/          canonical git exec wrappers (rev-parse, refs, pack-objects, index-pack,
                        fsck, upload-pack) — the authoritative/accelerated engine
internal/gitlocal/      go-git engine: the local repository vocabulary (discovery with
                        SHA-256/alternates/shallow refusal, init, status, log, add/commit (amend),
                        diff, show, branch/checkout/switch, merge (three-way merge commit when a
                        fast-forward is impossible; conflicts refused), rebase (replay onto an
                        upstream tip), tag, remote, local clone, identity) and the same Ops
                        pack/index/refs/fsck operations, used when
                        git is absent; no wire protocol (upload-pack and daemon receive-pack stay canonical)
internal/identity/      ML-DSA-87 authentication + Ed25519 BEP-44 discovery keys; got1 IDs
internal/refs/          ref name + OID validation under the publication allowlist (syntactic;
                        canonical git check-ref-format stays the authority)
internal/snapshot/      snapshot v2 schema, RFC 8785 JCS canonical bytes, ML-DSA-87 sign/verify
internal/chunk/         content-addressed chunk plan, pack bytes, publish-side verification
internal/artifact/      staging, sha256, v1/hybrid metainfo creation, VerifyData (piece/proof hashes)
internal/gotrelay/      small relay wire server and outbound publisher listener (TLS publisher leg); no Git/torrent imports
internal/relaydir/      BEP-5 public relay directory: opt-in announce loop, passive candidate lookup,
                        and SSRF public-address filtering (DHT only; no torrent client, swarm, or Git imports)
internal/torrentx/      anacrolix/torrent client config: hybrid peer (download + serve),
                        seeder, BEP-9 metadata exchange, optional outbound relay listener
internal/swarm/         swarm policy: peer-set merge/cap/validation, announce loop
                        (cadence + deregistration); consumed by fetch/publish/seed
internal/seed/          serve and announce everything a client cache holds (`got seed`)
internal/pointer/       the pointer Resolver interface and the pointer file form (a local path
                        or file: URL); http(s) locators are refused loudly by the router
internal/magnet/        strict legacy/dual/v2-only magnet codec + BEP-9 resolver (fetch.Source)
internal/packed/        the gotp1: packed link — a publication in ~160 characters
                        (parse/render/canonicalise, fetch.Source over its peer hints)
internal/dhtx/          BEP-44 signed items + the DHT resolver for a bare repository ID
                        (cancellation propagates, availability falls back to re-verified cache)
internal/source/        locator routing: one string, one resolver — pointer file, magnet, packed
                        link, torrent file, repository ID, follow; the disk wins over got1 prefix routing
internal/torrentfile/   the .torrent document form: a publication handed over as a file
                        (read, validate, render as its magnet link)
internal/mirror/        the bare Git mirror a verified snapshot is applied to: index-pack per
                        chunk, ref reconciliation, integrity check, atomic swap into the cache
internal/cache/         cache description + prune: retention, dry-run, the cache's exclusive lock
internal/state/         publisher state (<git-dir>/got) + client cache state
internal/fsx/           small filesystem helpers shared by got packages
internal/logx/          how much of the torrent libraries' own logging reaches the terminal
internal/version/       build version (linker stamp → module version → devel)
internal/publish/       plan → chunk → verify → metainfo → sign → seed → pointer
internal/fetch/         resolve → verify → download chunks → apply (mirror) → upload-pack;
                        owns the cache-root advisory lock (shared for fetch/seed, exclusive for prune)
internal/helper/        remote-helper protocol loop
internal/gittest/       test helpers driving real canonical git (test-only)
internal/testtracker/   test-only BEP-3 tracker + torrent rewriter, for client-interop proofs
internal/testigd/       test-only UPnP Internet Gateway Device, for NAT-mapping proofs
internal/e2e/           end-to-end suites (`go test -tags e2e`): real git, loopback torrents,
                        private DHT (`make e2e`)
```

Dependency direction: `cmd` → `internal/{helper,publish,fetch}` → shared packages. No package imports `cmd`.

## Commands

```console
$ make build       # build ./bin/got, ./bin/git-remote-got and ./bin/got-relay (version stamped)
$ make install     # go install all three CLIs into GOBIN (default GOPATH/bin), version stamped
$ make tools       # install pinned lint/actionlint/protobuf tools and Hugo into GOBIN
$ make hugo        # install or verify the pinned Hugo documentation renderer
$ make site        # stage canonical docs, render with Hugo, and validate dist/site
$ make test        # go test ./... -count=1 with pinned Hugo
$ make hooks        # install the versioned hooks: refuse direct commits/pushes to main (#75)
$ make release-tag-test  # main release tag allocation + release provenance assertions
$ make lint        # staticcheck (default+e2e tags) + gocognit/gocyclo + actionlint + file-size budget
$ make loc         # file-size budget: warn > 500 lines, fail > 1000
$ make license     # GPLv3 LICENSE text + SPDX headers on tracked non-research Go files
$ make check       # vet + lint + license + test + release-tag-test + cross + terminals-check + site
$ make cross       # cross-compile darwin/linux/windows on amd64+arm64, then vet windows (tests too)
$ make e2e         # end-to-end clone/fetch/pull tests against real git (loopback torrents),
                   # including the ID-only multi-seeder clone over a private DHT
```

Requires: `go` ≥ 1.27 and `git` ≥ 2.40 on `PATH` **for the test suite and the interop gate**, not for
`got` itself: the binary runs every base feature with no git installed. `make tools` once per toolchain bump;
`make lint` (and therefore `make check`) fails with `run 'make tools'` if the pinned binaries
are absent.

**Every target must keep compiling.** The product targets macOS, Linux and Windows on amd64+arm64
([`docs/platforms.md`](docs/platforms.md)); `make check` runs `make cross`, which fails on a POSIX-only
syscall, an untagged `golang.org/x/sys/unix` import or a Windows-hostile test file. Platform-specific
code goes in `_unix.go` / `_windows.go` files behind `//go:build` tags — never a `runtime.GOOS` switch
around a syscall — and the shared half stays in the untagged file. A test that needs a unix-only
facility lives in a `_unix_test.go` file or skips with `t.Skipf` naming the platform reason. Execution
on Windows is gated by the `windows-latest` CI job, not by the unix gate, which can only compile it.

CI jobs in `.github/workflows/ci.yml` by platform and commands (accurate per job, not identical everywhere):

- `check` (`check (ubuntu-latest)`, `check (macos-latest)`): runs `make tools` then `make check`, which
  expands to `vet lint license test release-tag-test cross terminals-check site` (`lint` runs `loc`,
  `staticcheck` on default and `e2e` tags, `gocognit -over 15 -exact-recursion`, `gocyclo -over 12`, and
  pinned `actionlint` on `.github/workflows/` plus embedded shellcheck).
- `e2e` (`e2e (ubuntu-latest)`, `e2e (macos-latest)`): runs `make e2e` (`record-terminals-check` then
  the tagged `E2E` suite against real git over loopback torrents). E2E is not run on Windows.
- `network` (`network proofs (docker)` on `ubuntu-latest`): runs `make e2e-nat` and `make e2e-interop`
  inside privileged Linux network namespaces on docker. Container images default to AWS Public ECR's
  mirror of Docker Official Images (`public.ecr.aws/docker/library/*` via Makefile `NAT_BOX_IMAGE`,
  `INTEROP_BOX_IMAGE`, and `NETWORK_BOX_IMAGE`); override a variable (for example
  `make e2e-nat NAT_BOX_IMAGE=alpine:3.20`) to pull from Docker Hub instead. CI optionally logs in to
  Docker Hub with a SHA-pinned `docker/login-action` only when repository secrets
  `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` are non-empty, so forks without secrets use the mirror.
- `windows` (`windows (build, vet, staticcheck, unit tests)` on `windows-latest`): runs PowerShell
  commands directly, not `make` — `go build ./...`, `go vet` on default and `e2e` tags, pinned
  `staticcheck` (read from Makefile `STATICCHECK_VERSION`) on default and `e2e` tags, and
  `go test ./... -count=1` with pinned `GOT_HUGO` and short temp paths. gocognit, gocyclo, actionlint,
  license, release-tag-test, terminals, and site checks stay on unix `make check`.

**Run the slow gates locally, keep CI fast.** `make check` and `make e2e` run locally before
push — CI exists to confirm on the platforms a developer does not have (a real Windows kernel,
a privileged Linux network namespace), not to discover what a local run would have caught.
Do not park a session watching CI poll; push after the local gates are green and continue with
the next task, reading the results when they land. A job that only reproduces a local run is
wasted minutes: if a workflow step duplicates something `make check`/`make e2e` already proves
locally, make it cheap (caches, native-only steps) or drop it.

**Close what you open.** A torrent peer keeps the cache's piece-completion database open, and
Windows will not delete an open file, so a leaked peer surfaces as a sharing violation in an
unrelated `t.TempDir` cleanup rather than as the leak it is. `fetch.Result.Close` releases the peer a
fetch leaves serving and `fetch.CloseSource` releases a discovery-backed resolver's peer and socket;
every caller that owns one closes it. Long-running commands (`got serve`, `got seed`) are the
deliberate exception: they hold their peer for as long as they run.

## Dev tooling (pinned)

The lint and documentation gates are only meaningful if they are the *same* gates locally and in
CI, so tool versions live in the Makefile and nowhere else. Unix workflows run `make tools`, and
`make lint` invokes the installed binaries by absolute `$(GOBIN)` path so a `staticcheck` or
`actionlint` earlier on `PATH` cannot satisfy the gate. Windows jobs cannot use the POSIX Makefile;
they read the `STATICCHECK_VERSION` and `HUGO_VERSION` pins from it (running `staticcheck` directly
by absolute `GOPATH/bin` path on default and `e2e` tags) and set `GOT_HUGO` to the resulting Hugo binary.

| tool | pinned version | source of truth | installed as |
| --- | --- | --- | --- |
| `staticcheck` | `v0.8.2` | `https://github.com/dominikh/go-tools` tag `v0.8.2` | `honnef.co/go/tools/cmd/staticcheck@v0.8.2` |
| `gocognit` | `v1.3.0` | `https://github.com/uudashr/gocognit` | `github.com/uudashr/gocognit/cmd/gocognit@v1.3.0` |
| `gocyclo` | `v0.6.0` | `https://github.com/fzipp/gocyclo` | `github.com/fzipp/gocyclo/cmd/gocyclo@v0.6.0` |
| `actionlint` | `v1.7.12` | `https://github.com/rhysd/actionlint` tag `v1.7.12` | `github.com/rhysd/actionlint/cmd/actionlint@v1.7.12` |
| `hugo` | `v0.161.1` | `https://github.com/gohugoio/hugo` | `github.com/gohugoio/hugo@v0.161.1` |

Rules:

- **Tags only, never `@latest`.** A floating lint gate makes a green build unreproducible.
- `github.com/dominikh/go-tools` declares the module `honnef.co/go/tools`, so its tag `v0.8.2` is
  `honnef.co/go/tools@v0.8.2` on the module proxy; installing by module path + tag is the same
  code as cloning the repo at the tag and building `./cmd/staticcheck`. The GitHub repo stays the
  documented source of truth for the pin.
- `make tools` re-verifies the installed binaries with `go version -m` and fails on a mismatch:
  module-version installs have no lock file to lean on.
- Dev tools are **not** module dependencies. They are installed with `go install pkg@version`,
  which never edits `go.mod`/`go.sum`, so they stay out of the GPL dependency audit in
  [`docs/licensing.md`](docs/licensing.md).
- Bumping a pin is one commit touching the Makefile version pair only; CI follows automatically.
- Workflow syntax and embedded shell scripts are validated by the pinned `actionlint` inside
  `make lint` (and `make check`): run `make tools && make lint`, or run `$(go env GOPATH)/bin/actionlint`
  from the repository root (must exit 0). Local shellcheck lets it lint every workflow `run:` block.

## Install & release

The module path is `github.com/pijalu/got`, which **must stay byte-equal to the repository
path** (`github.com/pijalu/got`); Go resolves `go install` through that path, and a mismatch
only surfaces as a confusing `not found` at install time. No major-version suffix is used while
the module is `v0`/`v1`; a `v2`+ tag requires a `/v2` module path change.

Users install without a checkout:

```console
$ go install github.com/pijalu/got/cmd/got@latest
$ go install github.com/pijalu/got/cmd/git-remote-got@latest
$ go install github.com/pijalu/got/cmd/got-relay@latest  # optional public publisher-exit addon only
```

That only works when a **semver tag exists on the pushed default branch**. With no tag, `@latest`
fails with `no matching versions for query "latest"`; only an explicit pseudo-version resolves,
and only after the relay has fetched the commit once.

Release procedure (`.github/workflows/release.yml` runs on every push to `main`):

1. Keep the working tree clean and run `make check` and `make e2e` on the dedicated feature branch
   before opening its pull request.
2. Merge the pull request into `main` through GitHub after the work is correct and its required
   checks are green; never push directly to `main`. `make hooks` installs `.githooks` (pre-commit and
   pre-push) into a clone: they refuse a commit made on `main` and a push updating `refs/heads/main` —
   checked on the remote ref, so a misconfigured upstream (`branch.X.merge=main` plus
   `push.default=tracking`) cannot land a branch's commits on `main` by accident. `--no-verify` is the
   visible override for a sanctioned correction only. The release workflow pushes tags, not branches,
   and is unaffected. The preparation job finds the highest stable
   semver tag reachable from the exact triggering commit and adds the number of subsequent commits
   to its patch component.
   This gives concurrent pushes unique, history-ordered tags without a queue that could discard
   pending runs. The job pushes an annotated `vX.Y.Z` tag, or reuses a stable tag already on the
   triggering commit. Every push gets its own tag; no manual version bump or release PR is needed.
   An explicit `v*` tag push still uses the same pipeline for minor/major releases.
3. The workflow runs the gates on `ubuntu-latest` and `macos-latest` (`make check` / `make e2e`) plus a
   native `windows-latest` gate (build, `go vet` on default and `e2e` tags, pinned `staticcheck` on
   default and `e2e` tags, unit tests), cross-builds `got`/`git-remote-got`/`got-relay` for linux,
   darwin and windows on amd64 and arm64 with the tag stamped in, concatenates the final `SHA256SUMS`
   once and leaves it unmodified, attests SLSA build provenance for every archive listed in it with
   `actions/attest-build-provenance` (pinned to a full commit SHA, `subject-checksums: dist/SHA256SUMS`,
   `id-token: write` and `attestations: write` granted only on the `publish` job), and creates the
   GitHub release with `got-vX.Y.Z-<os>-<arch>.tar.gz` (`.zip` with `.exe` binaries for windows),
   `SHA256SUMS`, and generated notes. A red gate publishes nothing. Do not enable GPG/SSH tag signing
   without a configured signing key; Sigstore keyless OIDC provenance is the trust anchor and
   `SHA256SUMS` stays for offline/installer verification.
4. To recover publication for an existing immutable tag, dispatch the `release` workflow with
   that tag. Recovery checks out the tag everywhere; never move a published tag to another commit.
5. Verify build provenance for a downloaded release archive with GitHub CLI (`gh auth login` first,
   network access to GitHub and Sigstore required), and verify the module proxy picked the tag up:

   ```console
   $ gh attestation verify got-vX.Y.Z-darwin-arm64.tar.gz --repo pijalu/got
   $ curl -fsS https://proxy.golang.org/github.com/pijalu/got/@latest   # {"Version":"vX.Y.Z",...}
   $ GOBIN=$(mktemp -d) GOMODCACHE=$(mktemp -d) go install github.com/pijalu/got/cmd/got@latest
   ```

   `gh attestation verify` proves the archive digest was attested by this repository's GitHub Actions
   release workflow via SLSA provenance signed into Sigstore, not merely checksummed beside the binary.

   The relay resolves a new tag within minutes. Caveat: querying `@latest` before the first tag
   caches a *not found* for that path, and the relay keeps serving it for several minutes after
   the tag appears; `@v/list` and `@v/vX.Y.Z.info` turning 200 is the signal to retry `@latest`.
   Never "fix" a slow `@latest` by re-tagging — a published tag is immutable, publish a new patch
   version instead.
6. `got version` reports the linker stamp, else the module version the go command embeds for
   `go install module@version`, else `devel` (plain source build). The stamp is verified by
   `internal/version` tests and by the release workflow's stamp assertion.

## Project site (GitHub Pages)

The site uses the Hugo baseline adapted from `git/git-scm.com`. Canonical Markdown stays in the
repository; `docs/hugo.yml` and `docs/layouts/` define the shared got shell, while `gotdocs` stages
sources, injects navigation data, preserves recordings, and validates final HTML. `make site`
installs/verifies the pinned Hugo binary and produces `dist/site`; `docs/.nojekyll` is copied into
that artifact. Deployment is `.github/workflows/pages.yml` on every relevant push to `main`: it
builds and validates the complete site, checks its entry points/assets, then uploads `dist/site`
via `actions/configure-pages` + `actions/upload-pages-artifact` + `actions/deploy-pages` with
`pages: write`/`id-token: write`/`actions: read` and the `github-pages` environment.
`actions: read` is not optional: the explicit `permissions` block replaces the token defaults, and
`deploy-pages` resolves the `github-pages` artifact through the Actions API — without it the step
fails with `Fetching artifact metadata failed` and then `No artifacts named "github-pages" were
found` even though the artifact exists in the run.

One repository setting is not code: **Settings → Pages → Build and deployment → Source must be
`GitHub Actions`**. With `Deploy from a branch` the workflow run fails at the deploy step. Pages
must also be enabled once for the `github-pages` environment to exist; enabling it is a single
API call, and `configure-pages` fails with `Get Pages site failed … HTTP 404` until it is done:

```console
$ gh api -X POST repos/pijalu/got/pages -f build_type=workflow
$ gh api repos/pijalu/got/pages   # confirms "build_type":"workflow"
```

`GITHUB_TOKEN` cannot do this (`enablement: true` needs admin rights), so it stays a maintainer
action. The generated site is served at `https://pijalu.github.io/got/`; every project Markdown
document has a corresponding local HTML page, and documentation links never redirect to GitHub
repository-file views.

Every code block on the site is a transcript of a real run — update the HTML when a command's
output changes, and keep `docs/seeding.md` (the canonical publisher guide) in sync with it.
`docs/concepts.md` is the deep dive: the site and the README stay high level and link to it rather
than explaining chunks, snapshots and the verification order themselves. Console blocks are the
only artifact of record — there is no screenshot, because a picture of a terminal goes stale as
soon as the output changes and no test can check it.

## Agent skill

`skills/got/SKILL.md` is a ready-made agent skill (YAML frontmatter + instructions) so an agent can
drive `got` without rediscovering the flags and the failure modes. It is user-facing documentation,
not part of the binary: update it in the same commit as any change to a command's flags, output
fields, or error strings.

## Documentation rules

Docs are part of the product: the README and the site are the first thing a reader sees, and the
agent skill is how an agent learns the tool. These rules exist because each one was broken once
and cost a reader time.

- **Write for two audiences, in that order.** README and site answer "what is this and can it do my
  job"; `docs/concepts.md`, `docs/seeding.md` and `docs/git.md` answer "how, exactly". The high-level
  page links to the deep dive rather than half-explaining it.
- **Locality of information.** Never send a reader somewhere else for a fact they need *now*. State
  it inline when it fits in a sentence ("the sequence must go up, so rollback is refused"), and
  link out only for depth. A bare section number or "see the design plan" in the middle of a
  procedure is a bug.
- **No internal shorthand in user-facing docs.** Milestone codes (`M7`, `M13`) and plan section
  numbers are bookkeeping for the work that produced the code: they belong in commit messages and
  archived plans, never in README, the site, `concepts.md`, `seeding.md`, `git.md`, `platforms.md`,
  `decentralization.md` or the agent skill. Say what is true or name the behaviour. Reasons live in
  `docs/decisions.md`, which a page may link once for depth.
- **Separate the command from the output.** A console block starts with `$ ` before what the user
types; output lines have no prompt. Multi-step flows show the command, then its output, then one
  line of interpretation — never a merged blob. Mark the parts that matter (a field name, a result)
  the way the surrounding page does.
- **Every console block is a real run.** Copy it from a terminal; never compose the output you expect.
  When output changes, update every block that quotes it in the same commit (README, site, seeding,
  `git.md`, skill). If a block cannot be reproduced, delete it rather than leaving it wrong.
- **Every command leaves a usable repository with no `git` installed.** Documented flows must work
  on a machine without `git`: if a step needs git, say so and give the `got` equivalent. A command
  that leaves a half-built or unreadable repository is a defect, not a caveat.
- **State limits plainly, with the remedy.** "Not proven: NAT traversal across carrier-grade NATs"
  is useful; "limited support" is not. Each limit gets the command or flag that works around it.

## Working a defect or a gap

Every defect, regression or missing capability is tracked in a GitHub issue — including one you
find yourself. The loop is fixed, and skipping a step is how a fix ships without a reason:

1. **Log it.** `gh issue create` with: what happens (the command and its real output), why it
   matters, and where the relevant code lives. A reproduction in the body beats a description of
   one.
2. **Review.** Read the code that produces the behaviour before deciding anything. The issue body
   lists options; the fix chooses one and says why in the commit.
3. **Plan.** Say what changes, what does not, and how it will be verified — which test fails now.
4. **Fix.** Smallest change that addresses the issue. A second defect found on the way is its own
   issue, not a silent bundle.
5. **Test against the original reproduction**, not only against a new test that happens to pass. The
   new test is added too, and it must fail before the fix.
6. **Commit referencing the issue** (`Fixes #N` / `Refs #N`), run the full gate, push.
7. **Close the issue** with the commit hash and what was verified: `gh issue close N -c "…"`.

If a defect cannot be fixed in scope it stays open with the evidence that blocked it. Never
document a defect away, and never leave a TODO where an issue belongs.

## Testing rules

- Tests that claim Git/torrent compatibility must run the real `git` binary and real loopback torrent transfers. No mocks of Git, no fake object stores.
- Network determinism: loopback only, `NoDHT`, trackers/PEX/uTP disabled, explicit peers. DHT tests are separate, explicitly skipped when the environment cannot support them (`t.Skip` with a reason — never a silent pass).
- Every security finding in the threat model gets a test: secret exclusion, rollback/equal-sequence conflict, forged/altered signature, torrent path traversal, symlink rejection, corrupt pack, oversized metainfo, unsupported inputs.
- Never weaken, skip, or hard-code a test to make it pass. A passing test that does not exercise the bug is not verification.
- Prefer table-driven unit tests for pure logic (snapshot canonicalization, ref selection, validation) and one honest end-to-end test per user-visible capability.

## License

- `got` is **GPL-3.0-or-later**. `LICENSE` at the repo root is the verbatim GNU GPL v3 text from `https://www.gnu.org/licenses/gpl-3.0.txt`; never edit it, never retype it.
- Every new `.go` file outside `research/` starts with:

  ```go
  // Copyright (C) 2026 Pierre Poissinger
  // SPDX-License-Identifier: GPL-3.0-or-later
  ```

  `make license` (part of `make check`) fails without it. `research/` is exempt as provenance, but is still covered by the project license.
- Adding, removing or bumping a dependency requires updating [`docs/licensing.md`](docs/licensing.md) in the same commit: the audit lists every compiled module with its license and records the GPLv3 compatibility argument.
- Allowed dependency licenses: MIT, ISC, BSD-2-Clause, BSD-3-Clause, Apache-2.0, MPL-2.0, public domain/Zlib. Refuse GPL-2.0-only, AGPL, SSPL, Commons-Clause, source-available or proprietary terms — they cannot be combined with GPLv3.
- Contributions are accepted under `GPL-3.0-or-later`; no CLA, no copyright assignment.

## Code conventions

- Errors: wrap with `fmt.Errorf("...: %w", err)`, lowercase, no trailing punctuation. User-facing failures include the next action.
- No global mutable state; pass `context.Context` and an explicit logger/callback for progress output. The single exception is `internal/version.stamped`, which the linker must be able to assign (`-X .../internal/version.stamped=...`); nothing else writes it.
- Complexity budget, enforced by `make lint`: `gocyclo` ≤ 12, `gocognit` ≤ 15. Applies to tests too — split a large test into helpers rather than lowering the gate.
- File-size budget, enforced by `make loc`: 500 lines per file is the target, 1000 is the hard cap. When a file grows past the target, split by responsibility, not by line count.
- SOLID, concretely here: one responsibility per file/package (`gitx` runs git, `snapshot` owns the schema, `publish`/`fetch` orchestrate only); interfaces are declared by the consumer that needs them (`pointer.Resolver`, `fetch.Source`), not by the implementation; dependency direction is `cmd` → `internal/{helper,publish,fetch}` → shared packages, and no package imports `cmd`; extension happens by adding an implementation of an existing interface, never by adding a type switch on concrete packages; no package reaches into another package's storage layout.
- **Any defect found must be fixed**, not documented away and not left as a TODO. If a fix is genuinely out of scope, stop and report it with the evidence.
- All filesystem writes: `os.OpenFile` with `0600`/`0700` for keys, atomic rename for state files.
- Never log private keys or full descriptors containing peer addresses at info level.

## Repository hygiene

- **Dedicated feature branches and pull requests are mandatory.** Do all work on a dedicated feature
  branch; never commit or push directly to `main`. When the work is correct and the required gates
  are green, push the feature branch and open a pull request. Use that pull request—not a direct
  push—to merge the completed work into `main`.
- `research/` holds feasibility evidence (`sources/`, `poc/`, `work/`). `research/sources/` and `research/poc/work|bin/` are **git-ignored** (92 MB / large binaries). `research/poc/*.go` + `go.mod` are tracked as provenance; do not "fix up" the PoC — it is a snapshot of a completed experiment.
- Commits: imperative subject ≤ 72 chars, body explains *why*, one logical change per commit.
- Update `docs/decisions.md` when a normative decision changes (schema, verification order, layout).
  The archived research evidence is provenance — do not rewrite it.
