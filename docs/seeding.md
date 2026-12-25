# Publishing and seeding a repository

This guide is for the person who **publishes** a Git repository and keeps it available.
It covers the one-time setup, the first publication, sharing the key, and publishing
updates. Everything on this main path is copy-pasteable; advanced topics (forks,
rebases, the seeding daemon, trackers, NAT, the security model) have their own
sections at the end of the page. For cloning on the consumer side see
[the consumer quickstart](quickstart/consumer.md).

Every `console` block in the docs is a **recorded execution** of the current build:
the [complete recording](quickstart-transcript.md) shows each command and its real
output. Blocks in this guide show the essential lines; substitute your own paths.

---

## How publishing works

One `got publish` produces:

| Object | What it is |
| --- | --- |
| **chunks** | Self-contained Git packs of everything reachable from `refs/heads/*` + `refs/tags/*`, one file per chunk, named by the SHA-256 of its bytes. |
| **chunk torrents** | One torrent per chunk. Chunks that did not change keep their name, so they are never re-sent. |
| **snapshot** | Signed JSON naming the repository ID, the sequence, the refs map, and each chunk's digests. |
| **snapshot torrent** | A torrent whose content is the snapshot file itself — this is what a magnet link carries. |
| **pointer** | A small file naming the newest snapshot and the peers seeding it. Written last, so an interrupted publish leaves the previous pointer intact. |

Freshness is the snapshot **sequence**, never a timestamp: consumers refuse anything
that does not move the sequence forward.

You have two ways to run the publish/update loop:

- **With the daemon (default).** `got publish` hands the verified seed to a background
  daemon, reports `daemon is seeding repository; publish complete`, and returns. The daemon
  watches your refs every two seconds and publishes new commits, branches, and tags automatically.
- **Foreground.** `got publish --no-daemon` stays in your terminal, watching the same way,
  until you press ctrl-c. A failed daemon handoff also keeps publish in the foreground with a
  warning. `got serve` always remains a foreground serving command. These modes are useful inside
  a service manager or for one-shot shares.

Closing the terminal does not take a daemon-seeded repository offline — see
[Advanced: the seeding daemon](#advanced-the-seeding-daemon).

---

## Choose v1 or hybrid publication

The default `got publish` (and explicit `--torrent-version=v1`) creates legacy v1 metainfo. Use
`got publish --torrent-version=hybrid` to retain that v1 layer while adding the full BEP-52 SHA-256
identity and proof layers. Got refuses `--torrent-version=v2`: v2-only locators can consume valid hybrid
metadata, but v2-only publication is not offered.

The repository beacon and snapshot format (2) do not change between v1 and hybrid publications.
Hybrid publication keeps the legacy `magnet` line and adds `magnet-v2`: that dual URI has two exact
topics, the 40-hex `urn:btih` legacy identity and the `urn:btmh:1220` topic carrying the full 64-hex
v2 identity. The existing
`packed gotp1:…` output remains a legacy-v1 pin. Ordinary consumers use the same beacon or locator and
need no version flag. Explicit `--peer`/`GOT_PEERS` hints cover both snapshot and chunks.

The selection applies to the publication being created; reapply it for each explicit hybrid update.
`got serve` resumes recorded v1 and hybrid artifacts byte-for-byte without minting a format, and
`got seed` serves both forms from verified caches. To return to v1 for the next sequence, omit the flag;
there is no key migration or cache reset.

See [Hybrid BitTorrent publications](bittorrent-v2.md) for the DHT records, verification order, relay
route counts, persistent seedbox behavior, compatibility boundary, and what remains unmeasured.

---

## Before you start

You need `got` installed. Only Git-backed `got clone` and `got push` use `git-remote-got` among
`got`'s own commands. `got clone` uses `git-remote-got` when it can start and otherwise falls
back to the built-in verified checkout. Plain Git with `got::` URLs and Git-backed `got push` require
the helper. Git ≥ 2.40 is needed for plain-git interop (`git clone got::…` canonical, `git clone got://…`
alias) and Git-backed push;
every other workflow, publishing included, runs without Git. Install both binaries from a checkout,
or just `got` from the module:

```console
$ make build && make install   # ./bin/got and ./bin/git-remote-got, then both onto your PATH
```

```console
$ got version
got v0.1.2
```

One limit to know before you plan anything: **a publication is reachable as far as its
announced address is reachable.** `got` listens on every interface, tries UPnP, PCP, then
NAT-PMP for a public mapping, and puts a proven router edge or directly bound public IPv4/IPv6
address before private LAN hints. If the status says `private-only`, forward the swarm port or
configure `--advertise`/`GOT_ADVERTISE` after forwarding. Everything a consumer accepts is verified
no matter who served it, so an unreachable peer costs time, never integrity. Details:
[Advanced: reachability and NAT](#advanced-reachability-and-nat).

---

## One-time setup: keys and the beacon

Run this once per repository, inside the checkout:

```console
$ got init --user "You <you@example.com>"
beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q
key /work/myproject/.git/got/keys/repository.mldsa87.pem
```

- The **beacon** is the stable, public `got1…` key that identifies the repository forever.
  Commits and publications change the sequence, never the beacon.
- The key pair lives at `<git-dir>/got/keys/repository.mldsa87.pem` (mode `0600`).
  **If you lose it, the project becomes a different repository**: existing consumers will
  refuse snapshots signed by a new key. Back it up like any signing key; never commit it.
  There is no key migration — a deliberate new key pair creates a new beacon that
  consumers must learn.

`got publish` and `got serve` on a valid Git repository without a publisher key initialize it
automatically through the same path as `got init`, print a warning, and continue without prompting.

---

## First publication

From the checkout with at least one commit:

```console
$ got publish
```

That is the whole command. By default it listens on every interface, announces to the
public DHT and the default tracker list, hands the verified seed to the auto-started daemon,
and returns after that handoff. What it prints:

```console
$ got publish
preparing publication
resolving trackers
packing repository
verifying staged chunks
beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q
sequence 1
packed gotp1:AZc38oGhu0rbMkHcobtCwH94vnww3dnPNfZkouJTw42Mzj9NlLNoeKMJutqov-HbsjQIaJlDFivTR3L7vapyP-twahUwmvhpLwvFAEoeLC9QAVc7LZPFelI7RnT0suDkb_h-QdYBAQTAqACJwOg
chunks 1 (new 1, already staged 0)
infohash 573b2d93c57a523b4674f4b2e0e46ff87e41d601
magnet magnet:?xt=urn:btih:573b2d93c57a523b4674f4b2e0e46ff87e41d601&dn=…&xl=10459&x.pe=…&tr=…
pointer /work/myproject/.git/got/pointer.json
seeders [192.168.0.137:49384]
tracker http://127.0.0.1:49380/announce
daemon is seeding repository; publish complete
```

The fields that matter:

- `beacon` — **the one line to send.** The stable `got1…` repository key; a consumer
  clones the newest publication from it alone. It is not the private key, a peer
  address, or the announcement itself.
- `sequence` — the publication's version. Consumers refuse equal-sequence conflicts and integrity
  failures always, refuse a beacon sequence lower than their verified `state.json` by default
  (`--allow-stale` opts into the verified cache), and fall back to that verified cache ("stale but
  authentic") when discovery is unavailable.
- `chunks n (new n, already staged m)` — how many chunk torrents this publication serves
  and how many were already on disk. `already staged` is what makes republishing cheap.
- `preparing publication`, `resolving trackers`, `packing repository`, and later phase lines —
  the actual current operation, printed as that operation starts. Tracker-list downloads also
  report received bytes. These are progress lines, not errors.
- `upload <info-hash> <bytes>` — appears while peers fetch; a growing verified upload
  total for one torrent. Its absence just means nobody has asked yet.

The other lines — `packed`, `infohash`, `magnet`, `pointer`, `seeders`, `tracker` — are
documented in [Sharing what you published](#sharing-what-you-published) and
[Advanced: the output fields](#advanced-the-output-fields). `daemon is seeding repository;
publish complete` means the daemon owns the verified seed after the CLI returns
([Advanced: the seeding daemon](#advanced-the-seeding-daemon)).

Every command documents itself:

```console
$ got help            # every command, in one page
$ got help publish    # one command: synopsis, notes, every flag
```

---

## Sharing what you published

**Send the `beacon got1…` line.** One stable key clones the newest signed publication and
stays the origin for every later pull — consumers never need a fresh token from you:

```console
$ got clone got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q
Cloning into 'myproject'...
remote origin got::got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q
```

The other printed locators exist for cases the beacon does not cover:

| you want | send |
| --- | --- |
| one stable key for cloning and following | the `beacon got1…` line |
| an immutable pin of one exact sequence, or an offline handoff | the `packed gotp1:…` line |
| a link a BitTorrent-minded reader recognises | the `magnet:` line |
| a file for CI, a script, or the same machine | the pointer file |
| a file any BitTorrent tool recognises | the `.torrent` file (`got publish --torrent repo.torrent`) |
| v1 fallback plus a full v2 identity | a hybrid publication's `magnet-v2` line (its dual URI carries both exact topics); the legacy `magnet` line remains available |

A pin does not strand you: a clone from a `packed`/magnet/pointer locator records a
`follow:` origin, so later `got pull` tries the newest publication first and falls back
to the pin on availability failures only — never on equivocation, unsigned items, or bad
signatures. `got pull --follow` applies that behavior to any locator.

Whatever you send is only a *hint*: locators decide where bytes come from, and the
signature and digests decide what they are — a hostile link can waste time, but it
cannot inject content or roll you back.

---

## Publishing an update

Commit as usual — with Git, or with `got` alone (`got add`, `got commit`). Then:

- **Daemon seeding (default): nothing to do.** The daemon notices the new commit within
  two seconds, publishes the next sequence, seeds it, and advances the beacon's DHT
  announcement. No fresh beacon is needed.
- **Foreground:** run `got publish` again. Sequence +1; unchanged chunks keep their
  content addresses and are re-used, so only the chunk holding the new history is
  rebuilt. Consumers that hold the previous sequence fast-forward.

Committed Git LFS pointer blobs are refused by default here too: if the new commit contains
LFS v1 pointer blobs, daemon auto-publish or `got publish` fails before anything is staged
or committed, naming the offending paths, and the last published sequence stays live. LFS
payloads live outside Git and got never transfers them. To publish pointer stubs on purpose,
run `got publish --allow-lfs-pointers`: it prints a warning on stderr and clones receive
pointer files, not LFS payloads. Daemon auto-publish and push keep refusing LFS pointers, so
re-run `got publish --allow-lfs-pointers` for each later update that still contains them.

```console
$ got publish
sequence 2
chunks 1 (new 1, already staged 0)
serving; press ctrl-c to stop
```

To check exactly what a consumer would trust, resolve the pointer:

```console
$ got resolve --pointer .git/got/pointer.json
repository got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q
sequence 2
digest d375627138dc569033c827f763effc398f576efc4a75ac3bdb41a5958a400dbf
head refs/heads/main c9633217fae9d1d899067458f0fcaf0784fd63e4
ref refs/heads/main c9633217fae9d1d899067458f0fcaf0784fd63e4
artifact 731641a4b737dad82579e8cfb53540dd87fac383 8d41ab0734e2e54b75773395b40381f1b45c469a43ed026f51b6535bfae605a3 431 bytes
```

`got resolve` verifies the whole chain — signature, digests, Git integrity — exactly like
a consumer would. `cached true` on a later resolve means the descriptor came from the
local cache because the publisher is unreachable: a cache hit, not a freshness claim.

---

## Re-seeding after a restart

`got serve` re-seeds **every recorded v1 or hybrid publication** — same snapshots, same complete
info-hash identities, new listen address — without minting a sequence:

```console
$ got serve --pointer .git/got/pointer.json
publications [1 2]
serving; press ctrl-c to stop
```

Older sequences come back too: the archive under `.git/got/publications/` restores every
publication whose chunks are still staged, so a magnet handed out before the latest
update works again without asking you for a fresh one. Publications whose staged files
were deleted are skipped with a warning; the rest still come back. For seeding that
survives without a terminal in the way, use the daemon (next section); `got serve` stays
the tool for one-shot revivals under a service manager.

---

# Advanced

## Advanced: the seeding daemon

`got daemon` is one background process per user that keeps verified content seeding
after the command that started it has exited. Every `init`, `clone`, `pull`, `publish`,
`serve` and `seed` starts it once (daemon policy `auto`) and hands it the seed before
leaving. It has no idle timeout.

- **State**: plain JSON files under `$XDG_STATE_HOME/got`, else `~/.local/state/got`
  (`%LOCALAPPDATA%\got\state` on Windows). `registry.json` names what it seeds.
  `GOT_DAEMON_STATE_DIR` isolates a second profile; `GOT_NO_DAEMON=1` (or `--no-daemon`)
  runs a single command without it. There is no database.
- **One state root, one control endpoint**: `daemon.sock` inside it. Stale sockets from a
  killed daemon are detected and removed on the next start.

```console
$ got daemon start
$ got daemon status
daemon running: pid 45604, version v0.1.2, protocol 1, uptime 5s
trackers: http://tracker.example:6969/announce
swarm: announced at [2001:db8::10]:61833 (public), 192.168.0.137:61833 (private)
$ got daemon repo add /path/to/repository/.git
$ got daemon statistics
verified downloaded 0 B, uploaded 0 B; repositories 1, torrents 4, peers 0, announces 4 (live 4), tracker_announcing 4
repositories 1 registered, 1 serving; mounted 4 (snapshots 1, chunks 3, other 0)
DHT announcements 4 desired, 4 live; tracker announcements: 4 torrents
repository got1… (publisher): serving
  publisher example
  source got1…
  mounted 4 (snapshots 1, chunks 3, other 0); active peers 0
  verified downloaded 0 bytes, uploaded 0 bytes
$ got daemon stop
daemon stopped
```

- `repo add` registers a repository git-dir or a cache root and refuses anything else;
  `repo list`/`show`/`remove`/`rescan` manage registrations. `jobs list/show/cancel/watch`
  follows work in flight, and `jobs submit pull`/`publish` starts it. `status`,
  `statistics`, `repo` and `jobs` print JSON with
  `--json` for service wrappers. `start --foreground` keeps it in the terminal for a
  service manager. On local IPC all of these are open to the local user. Over a remote
  endpoint roles apply by default deny: a non-admin credential may read `status`,
  `statistics`, `limits`, and `repo list` and `list`/`show`/`cancel`/`watch` only jobs it
  owns (`NotFound` `no such job` for anyone else's job), while `jobs submit pull`/`publish`,
  changing `limits`, `repo add`/`remove`/`rescan`, `prune`, and pushing through the daemon
  require a credential provisioned with `--admin`.
- **It seeds only what it is told about**: publisher repositories seed straight from their
  existing `<git-dir>/got/data` (nothing is copied into a second store) plus its cache
  roots. It never scans arbitrary disks.
- **Network policy**: a freshly started daemon serves the internet profile (swarm on every
  interface, public DHT, announces for everything it holds) and persists that policy.
  `GOT_DHT=off` confines it to hints and trackers; `GOT_DAEMON_PROFILE=loopback` is the
  explicit loopback-only shape. A command handing off a differently-networked request to a
  running daemon is refused loudly with the `got daemon stop` remedy — never silently
  promoted or weakened.
- The two announce gauges answer different questions: `announces` counts DHT announce
  desires (including retries waiting), `(live N)` counts announces actually standing in
  the swarm. `tracker_announcing` counts mounted torrents that carry announce URLs.

### Advanced: pushing through the daemon

The swarm stays read-only for everyone without the key — a BitTorrent peer can fetch and
seed, but there is no way to publish into it anonymously. The one write path is a
publication signed by the repository's key, and the only thing that accepts one is a
daemon that holds that key with the repository registered writable:

```console
$ git remote set-url origin got::/path/to/pointer.json   # push reads the pointer file
$ got add feature.txt && got commit -m "pushed commit"
$ got push origin main
To got::/path/to/pointer.json
   b7d6607..053bba2  main -> main
```

`git push` to a `got::` remote hands git's receive-pack conversation to that daemon,
which validates the pack in quarantine, commits the pushed refs, signs the next sequence
and starts seeding it: **the push is the publication.**

A push that introduces committed Git LFS pointer blobs into published refs is refused before
its refs or publication commit: the candidate is checked for LFS v1 pointer content before
packing and before the push transaction commits, and the push fails with a per-ref reason
naming the paths and the remedy. LFS payloads live outside Git and are never transferred by
got. To publish pointer stubs intentionally, run `got publish --allow-lfs-pointers` in the
registered source: it prints a warning on stderr and clones receive pointer files, not LFS
payloads. Neither daemon auto-publish nor push accepts LFS pointers implicitly, so later
updates containing pointers also need an explicit `got publish --allow-lfs-pointers`.

A push needs canonical git ≥ 2.40 on the publisher daemon host (receive-pack runs git's plumbing
and refuses with `receive-pack requires canonical git; this host has only the built-in engine`
when the daemon engine is not canonical git), but not on the pushing client for `got push`:
`got push` drives `git push` through `git-remote-got` when git ≥ 2.40 is on `PATH` and uses its
built-in receive-pack client when git is absent (or `GOT_NO_GIT=1`). Plain `git push` to a `got::`
remote needs git ≥ 2.40 and `git-remote-got` on `PATH` on the client. Everything else in `got`,
the daemon included, works with no git on `PATH`. Each refusal names its remedy:

- push to a `follow:` pin → `git remote set-url origin got::<git-dir>/got/pointer.json`;
- no daemon → `got daemon start` + `got daemon repo add <git-dir>` (init/publish/serve
  register automatically);
- `remote is read-only` → you reached a daemon that does not hold this repository's
  writable registration with the signing key; push through the machine that holds the key.

Authorization is not "knows the pointer": the daemon account must be allowed by the
daemon's user policy, and default policy denies ref deletes and non-fast-forward updates.
For a **remote daemon**, its operator starts it with `got daemon start --remote-listen
ADDR --remote-tls-cert … --remote-tls-key … --remote-basic-file …` (`--remote-source-roots`
bounds where repositories may be registered from; `--remote-public` confirms a bind
beyond loopback). An administrator registers over TLS and pushes with `GOT_DAEMON_ENDPOINT`
pointing there. Remote TLS requires TLS 1.3 with X25519MLKEM768 hybrid key exchange and an
ML-DSA-87 certificate chain — classical chains are refused, there is no fallback — with
`GOT_REMOTE_CA`, `GOT_REMOTE_USER` and `GOT_DAEMON_PASSWORD` (or an echo-free prompt) for
authentication. `start`/`stop` always administer the local host and refuse a remote
endpoint; a remote clone or pull materializes the verified mirror on the daemon host —
the checkout on your machine is still yours.

## Remote daemon as a seedbox

A Got daemon on a well-connected host can be a persistent seedbox without holding the
repository's signing keys: an operator with an administrator credential on another machine
asks it (through `got daemon jobs submit pull`) to fetch and keep a publication, and the
daemon verifies and seeds that mirror on its own host. Remote `jobs submit pull`/`publish`
requires an administrator credential because it spends host disk/network (pull) or signing
keys (publish) and persists a cache registration; ordinary non-admin remote accounts can
read status/statistics/limits/repository lists and manage only jobs they own. Provisioning the
endpoint, starting the protected listener, submitting the job, and adding a relay exit is
[Advanced quick start: a daemon on a dedicated host](quickstart/remote-daemon.md).

The host resolves the source, fetches the torrents, verifies the signed snapshot, content
digests, Git objects, refs, and HEAD, and stores the resulting bare mirror, packs/chunks,
metainfo, and ordinary cache state. It keeps that verified data mounted and available to
later peers according to the daemon's registry and retention policy; a later restart reseeds
it rather than discarding it. For a hybrid publication this includes both exact
snapshot/chunk metainfo and both discovery/peer identities. That persistence proof comes
from the real pull-job tests; it says nothing about a public beacon-only clone from a macOS host to an external NATted test host, which
remains unmeasured.

This is different from [`got-relay`](relay.md). A remote Got daemon is a full verified peer
and **does store repository data**. `got-relay` stores no repository payload or metadata and
only passes live network packets for a publisher that cannot accept inbound connections. A
seedbox can use direct public binding or router mapping; if its own publisher connectivity
needs it, it can also use a relay exit — including a relay on the same host.

Independent community operators can run seedboxes for publications they choose to mirror.
Their TLS login authorizes control of their own daemon, not repository publication. They
cannot forge a snapshot or change what other consumers accept without the repository signing
key. Conversely, their refusal or shutdown can reduce availability but cannot invalidate
bytes another peer has already verified. Consumers still need only the normal beacon or
locator and the same verification chain; no seedbox account or relay credential enters the
BitTorrent data path.

---

## Advanced: consumers, forks, and divergence

### Serving a repository that already exists

`got init` fits an existing checkout — a project whose history was made entirely with
plain `git` — without rewriting anything: `got` reads `refs/heads/*` and `refs/tags/*` as
they are, packs them at publish time, and writes only under `.git/got/`:

```console
$ git init -q -b main /path/to/notes && cd /path/to/notes
$ git add README.md && git commit -q -m "Initial notes"
$ got init --user "Ada Lovelace <ada@example.com>"
$ got publish
```

A git-made history is published like any other, and from here on the publisher needs no
git binary either: the next commit can be made with `got add` + `got commit`.

### What `got` wrote into your `.git`

Nothing outside `.git/got/` is touched — the live `.git` directory is never published.

- `keys/` — the ML-DSA-87 authentication and Ed25519 discovery key pair (mode 0600).
- `snapshots/<sequence>.json` — the signed snapshot of each publication, kept for audit.
- `data/` — every chunk file with its `.torrent` beside it. The only directory a seeder
  serves. Chunk names are content addresses, so it never holds two copies of the same
  bytes and grows with *distinct* chunks, not with the number of publications.
- `publications/<n>.json` — superseded publications, archived by sequence so `got serve`
  can re-seed them all after a restart.
- `state.json` — the highest published sequence and chunk digests. Do not hand-edit. Committed last,
  after the `.torrent` file (`--torrent`) and pointer (`--pointer`, default `.git/got/pointer.json`).
- `.publish.lock` — advisory lock serializing concurrent `got publish` runs of this repository.
- `scratch/<sequence>/` — build workspace, deleted as soon as the publication is recorded.

Before packing or seeding, `got publish` checks that its `--pointer`, `--torrent` and `state.json`
targets are file paths rather than existing directories and that their parent directories (created
automatically when missing) accept temporary files. It stages and fsyncs all three files in their
destination directories before replacing any target, commits `.torrent` then pointer then `state.json`,
and rolls back replaced files if a commit rename fails. A failed `got publish` command therefore leaves
`state.json` and the pointer unchanged. Only a power loss between two renames can separate them, leaving
the pointer at most one sequence ahead of `state.json`; the next publish then starts above both sequences
(`max(state.json, same-repository pointer) + 1`) instead of reusing the pointer's sequence.

### Forks

A fork is a normal repository with its own key — and it publishes only what it added.
Clone the upstream, run `got init` (a fresh key pair and beacon, upstream `origin`
preserved), commit, publish. Because a chunk's name is the SHA-256 of its bytes, the
fork's chunks that match the upstream's keep the same info-hashes: the swarm serves the
fork from whoever holds the upstream's chunks, and the fork's publish creates torrents
only for the chunks it actually added. One chunk is re-cut — the one that held the
upstream's tip — because appending commits changes which commits belong together. See
[the consumer quickstart's fork walkthrough](quickstart/consumer.md#5-turn-a-read-only-clone-into-your-own-fork)
for the recorded workflow, and [concepts.md](concepts.md#named-sources-and-independent-forks)
for the full collaboration loop.

One thing a fork cannot do: sign with the upstream's key. A fork is a *different*
repository, so consumers pin whichever beacon they trust.

### Updating a clone: fast-forwards, merges, rebases

A clone is a working copy, not a burned CD: commit to it and pull the publisher's next
snapshot on top. `got pull` is the update half of `got clone` — verify, move the branch,
update the working files:

```console
$ got pull
from e46e429
to c963321
ref refs/heads/main
fast-forward e46e429..c963321
```

When both sides committed, the pull refuses, records the snapshot's tip at
`refs/remotes/origin/main`, and names both remedies:

```console
$ got pull
got: main and the snapshot have diverged; run 'got pull --merge' to create a merge commit, or 'got rebase' to replay main onto it
```

- `got pull --merge` keeps both sides' ancestry (consumers of either side keep
  fast-forwarding). Whole files only: if the same path changed on both sides, the merge
  is refused and you resolve by taking one side with git, or rebase.
- `got rebase` replays your commits onto the recorded snapshot tip — linear history,
  authors and messages intact. Prefer it when the branch is yours to rewrite.

A rebase rewrites history: publishing the replayed branch moves `refs/heads/main` without
a fast-forward, and `got publish` warns before sharing — clones holding the previous
publication will need `got pull --merge` (or a re-clone). `got pull --merge` keeps every
client fast-forwarding; `got rebase` keeps history linear at the cost of one stranded
generation. A fork that cares about its clones merges.

### Being a good peer

Every verified chunk stays servable, so a consumer is a peer, not a leecher.
`got seed` serves everything a client cache holds:

```console
$ got seed --cache ~/.cache/got
cache /Users/you/.cache/got
torrents 1
torrent 532751d572ed8cdb48bce7b0461ce95d88e28918
serving; press ctrl-c to stop
```

- `torrents`/`torrent <info-hash>` — what this cache can serve. Chunks live once in
  `<cache>/chunks` and are shared by every repository in the cache, so cloning a fork
  after its upstream serves both from one copy.
- `upload <info-hash> <bytes>` — the honest answer to "is this peer contributing?",
  printed every two seconds as counters grow.

Every fetching command (`got clone`, `got pull`, `git fetch` through the helper) also
holds a serving peer while it runs: a torrent is held once its bytes verified, and only
chunks of the repository being fetched are picked up during a download. The exception is
the cache hit — answering from a cache that already holds the exact publication registers
every torrent the cache describes for the duration of that command. Chunks are
content-addressed and shared across repositories by design; give a command its own
`--cache` if you do not want one pull to advertise the rest of your cache.

Only verified bytes enter the cache: a chunk is checked (info-hash, SHA-256, size)
against the signed snapshot before it is stored, and its `.torrent` is stored beside it.
The two files are one artifact — deleting the `.torrent` keeps the bytes cached but makes
them unservable, so leave the pair alone. A seed announcing with `--bootstrap` (or
`GOT_DHT_BOOTSTRAP`) re-announces every held torrent every 30 minutes; `--offline` (or
`GOT_DHT=off`) serves without advertising: legal, just not findable. An announce that
cannot reach a DHT node is reported and retried, never fatal — a publisher with no
network still publishes, signs, and writes the pointer; discovery is an addition to
publishing, never a prerequisite for it.

---

## Advanced: super-seeding (one publisher, many consumers)

A seeder normally uploads every piece once per consumer: five consumers means five copies
of the same bytes leaving your uplink. `--super-seed` (`GOT_SUPER_SEED=1`) makes the
daemon a BEP 16 *initial seeder* instead. Each peer is offered one piece at a time, and the
next only after another peer is seen holding the offered one, so each piece leaves your
machine about once and the swarm does the copying.

```console
$ got daemon start --super-seed
$ got daemon status | grep super-seed
super-seed: on (BEP 16 initial seeder; each piece uploaded about once, slower in a small swarm)
```

The status line reports what the seeded torrents actually do, not the flag you passed: it
reads `off` while the policy is on but nothing is seeded yet, and it is the honest answer
to "why is my publisher uploading every piece to every peer".

It is off by default because it is only worth it in one direction: **one seeder, many
consumers**. With two or three peers it costs throughput — each consumer waits its turn
for a single offered piece — and a consumer that stops as soon as its download finishes
(a one-shot `got clone --no-daemon`, which exits instead of staying seeded) receives one piece
and then waits, because BEP 16 wants pieces redistributed through a swarm rather than handed
out repeatedly. Turn it on for a release everyone pulls at once,
and leave it off for a small or short-lived swarm.

Dropping a torrent or stopping the daemon clears the mode, so a later registration never
inherits it by accident.

---

## Advanced: hostile peers and blocking an address range

A swarm peer that serves wrong bytes cannot corrupt anything — every chunk is checked
against the signed snapshot, and at the piece level the bytes must hash to the value in
the metainfo — but it can waste your bandwidth. `got` does not run its own strike counter:
the torrent library ships a **smart ban**, and `got` surfaces it.

- A piece that fails its hash with exactly one peer contributing bans that peer at once.
- When several peers contributed to a failed piece, nobody is banned from that failure
  alone. The library keeps track of which blocks came from whom, and once the piece hashes
  correctly it bans the peers whose blocks differ from the correct content.
- A ban is an IP address, client-wide, and in memory: `got daemon stop` forgets every ban.
  A peer that reports no IP address is dropped instead of banned.
- The banned addresses are visible:

```console
$ got daemon status | grep banned
banned peer IPs: 203.0.113.9 (served bytes that failed a piece hash; in memory, cleared on restart)
$ got daemon statistics --json | jq .banned_peer_ips
[
  "203.0.113.9"
]
```

A ban is what the library concluded about bytes it hashed. A **blocklist** is what you
decided before any byte arrived — the durable form:

```console
$ got daemon start --blocklist /etc/got/blocklist.txt
```

`--blocklist FILE` (`GOT_BLOCKLIST`) names a file of addresses the daemon never dials and
never accepts. One entry per line, in any of the three forms you already have:

```text
# plain address
203.0.113.9

# CIDR range
198.51.100.0/24

# PeerGuardian "plaintext" range line
bad-actor:192.0.2.10-192.0.2.20
```

Blank lines and `#` comments are ignored. Anything else refuses the start with the file
name and line number: a blocklist that silently drops a line you believed was in force
would be worse than one that refuses to load, so the daemon does not start unlisted by
accident. The file is read when the daemon starts, so an edit takes effect on the next
`got daemon stop && got daemon start`. `--blocklist=` clears a saved blocklist; omitting
the flag keeps it.

The two are separate on purpose: a blocklist survives restarts and is part of the daemon's
saved network policy, so a second `got daemon start` that names a different one is refused
with both spellings ("running daemon uses … blocklist /etc/got/blocklist.txt; …"), while a
ban is a per-process verdict listed in status and statistics as `banned peer IPs`.

A `got` peer passes every peer address it was given as a *hint*, never as a trusted peer:
marking a peer trusted would exempt it from both the ban and the blocklist.

## Advanced: watching a running daemon

Three surfaces report the same live state, and none of them is a second source of truth:

```console
$ got daemon status            # what is mounted, with piece progress and live peers
$ got daemon statistics        # counters and gauges for the whole process
$ got daemon start --metrics-listen 9719   # Prometheus text format at /metrics
```

`got daemon status` lists every mounted torrent with its verified piece counters and one
line per connected peer:

```text
metrics: off
torrents: 1 mounted
  a1b2c3d got-0.9.0.bundle: 3/3 pieces verified, 768/768 KiB, complete, seeding; 1 peers (0 seeders); up 768 KiB, down 0 B
    peer 127.0.0.1:51423 (direct, transmission 4.0.5): 3/3 pieces (100%); up 0 B, down 768 KiB
```

Progress is stated twice on purpose: pieces verified against the pieces the torrent is made
of, and bytes against its length. A piece in flight moves the byte count before its hash
matches, so the piece counters are the honest answer to "is this seeding making progress".
`got daemon statistics` reports those counters for the whole process as `pieces N/M verified`
(and as `pieces_complete` / `pieces_total` in `--json`), while `got daemon statistics --json`
carries the per-torrent detail under `torrents`.

Both lists are bounded, because a status request must not become a bulk export or an unbounded
metrics-cardinality endpoint: a reply lists at most 64 torrents and 32 peers per torrent, and a
cut peer list says so (`peers_truncated`) instead of leaving the reader to guess.

The **metrics endpoint** is off unless you name an address:

```console
$ got daemon start --metrics-listen 9719           # binds 127.0.0.1:9719
$ curl -s 127.0.0.1:9719/metrics | head -3
# HELP got_daemon_build_info Build information for the running daemon.
# TYPE got_daemon_build_info gauge
got_daemon_build_info{version="0.9.0"} 1
```

A bare port, or a host-less `:port`, binds **loopback**: metrics describe the machine the
daemon runs on unless you name another address, and a wildcard host is refused rather than
assumed. `--metrics-listen HOST:PORT` names an explicit address instead, `--metrics-listen=`
turns a saved endpoint off, and `GOT_METRICS_LISTEN` is the environment form. `got daemon
status` reports the address actually bound (`metrics: on|off`), which is how you learn the
port when you asked for an ephemeral one (`--metrics-listen 127.0.0.1:0`).

The exposition is the Prometheus text format (`text/plain; version=0.0.4`), served on
`/metrics`, GET and HEAD only. It reports the verified byte counters, registered and serving
repositories, mounted torrents and active peers, piece progress, DHT and tracker announce
gauges, job outcomes, and banned peer count; plus one series per mounted torrent labelled by
info-hash (`got_daemon_torrent_pieces_complete`, `got_daemon_torrent_pieces_total`,
`got_daemon_torrent_bytes_completed`, `got_daemon_torrent_peers`, `got_daemon_torrent_complete`).
Every series is present on every scrape, zero included: a missing series and a zero are
different answers, and the second one means the daemon looked.

Metrics are best-effort observability, never proof of publication: what proves a piece is
correct is its hash, and what proves a publication is the signed name item and the verified
artifact, not a counter. A scrape that cannot read the statistics still answers with the build
information and the zeros rather than failing and hiding why the daemon is up.

---

## Advanced: trackers

A tracker is BitTorrent's original way for swarm members to find each other. It is an
availability hint, never a verification input or a requirement: DHT, peer hints and PEX
work without one. `got` ships no tracker **server**, but tracker announces are enabled by
default: a cached copy of
[`ngosang/trackerslist`](https://github.com/ngosang/trackerslist)'s `trackers_best.txt`,
refreshed daily (GitHub first, then project-page and jsDelivr mirrors; 8-second bound; if
every source fails, the stale cache or an embedded snapshot is used). Updating the list
never changes an info-hash — announce URLs live outside the torrent's signed info
dictionary.

Three mutually exclusive flags replace the default on `resolve`, `clone`, `pull`,
`publish`, `serve`, `seed`, and `daemon start`:

- `--tracker URL[,URL…]` supplies an explicit BEP 12 tier; repeat for multiple tiers
  (`GOT_TRACKERS` is the environment equivalent, newlines between tiers).
- `--tracker-list FILE_OR_URL` reads tiers from a local file, `file:` URL, or HTTP(S) URL
  (`GOT_TRACKER_LIST`). Missing, oversized, malformed, and non-200 explicit inputs fail
  instead of silently selecting the public default.
- `--no-tracker` (`GOT_NO_TRACKER=1`) disables all trackers; publishing with it also
  strips old announce URLs from reused metainfo. DHT behavior is unchanged.

`got publish --tracker URL` writes the URL into every staged torrent, the pointer, and
the printed magnet. One down tracker never fails a publish, clone or fetch — announce
failures are debug-level noise. Announcing to a tracker tells the tracker operator your
address (the same disclosure the DHT and PEX make to every peer), so the default public
list has a privacy cost as well as an availability benefit; use `--tracker-list` for a
private set or `--no-tracker` to opt out. `--no-announce` is different: it seeds without
DHT or tracker announces but leaves publication carrier lists intact on disk. Changing a
running daemon's tracker list is a stop and a start; `daemon start` refuses to disagree
silently, and `daemon status` reports `trackers: disabled` for the kill-switch.

A magnet carrying `tr=` is accepted and announces to those URLs; with DHT off, those
trackers can be the only peer-discovery source, including for the initial metadata
exchange. With trackers disabled, a peerless magnet needs a peer hint or DHT.

---

## Advanced: the output fields

Full `got publish` output, field by field:

- `beacon got1…` — the stable public repository key to send. Not the private key, a peer
  address, or the DHT announcement itself.
- `packed gotp1:…` — the immutable locator for this exact sequence, carrying the identity
  payload, sequence, snapshot info-hash, and initial peer hints. For deliberate pins and
  offline handoffs; the beacon is the normal repository key.
- `sequence n` — the publication's monotonic version; consumers refuse a beacon naming a lower
  sequence than verified by default (`--allow-stale` opts into the verified cache) and always
  refuse equal-sequence conflicts.
- `chunks n (new n, already staged m)` — chunk torrents served and how many were already
  on disk from an earlier publish.
- `infohash` — the snapshot document's torrent info-hash: the magnet's `xt`. Immutable;
  the next sequence gets a new one. Per-chunk info-hashes are listed by `got resolve`.
- `magnet magnet:?xt=urn:btih:…` — the snapshot torrent's own info-hash (`xt`), file name
  (`dn`), length (`xl`), this process's address (`x.pe`), tracker hints (`tr`). The peer
  hint is optional: a link carrying only `xt` resolves through DHT discovery wherever
  `GOT_DHT=on`, which is how the link keeps working when your address changes — as long
  as some swarm member serves the bytes.
- `pointer` — where the mutable pointer file was written (default
  `<git-dir>/got/pointer.json`).
- `seeders` — the address(es) this process is seeding on, recorded in the pointer so
  consumers know who to dial. Reachability hints, not identities: a consumer on another
  network cannot use your loopback or LAN-only address.
- `tracker` — one configured announce URL per line; absent when trackers are disabled.
- `serving; press ctrl-c to stop` — this process is the swarm while it runs; the
  auto-started daemon takes over after ctrl-c.
- `upload <info-hash> <bytes>` — a growing verified upload total for one torrent while
  peers fetch. Number and timing depend on peer activity.

The pointer file is not portable — its `snapshot` and `artifacts` entries name paths on
the publishing machine; use the `packed` link for a compact off-host equivalent.

---

## Advanced: reachability and NAT

The advertisement ladder is explicit `--advertise`/`GOT_ADVERTISE`, an acknowledged public UPnP
mapping, an acknowledged public PCP TCP mapping, an acknowledged public NAT-PMP TCP mapping, a
directly bound public IPv4/IPv6 interface, then private addresses as secondary same-network hints.
PCP and NAT-PMP probes have bounded deadlines; an external-address answer without a TCP mapping, a
refused gateway, and carrier-grade NAT never count as public reachability. UDP mapping is best
effort after TCP succeeds.

There is deliberately **no default ipify-style third-party request**. Such a service can observe an
address but cannot prove that the external port reaches this socket, and contacting it would disclose
publisher activity without improving that proof. DHT- and tracker-observed addresses are likewise
hints, not forwarding evidence. Explicit operator configuration remains available for a manual forward.

Local and remote status add `swarmReachability` and `swarmDiagnostic` to JSON and print the same
private-only diagnosis in text. A `public` label means a publicly routed socket was selected; it is
not an end-to-end service guarantee. Loopback remains loopback-only and receives no forwarding claim.

Publishers without a proven public direct address can opt in to `--relay-auto` (or `GOT_RELAY_AUTO`)
on `got daemon start` and foreground `got publish`, `got serve`, and `got seed` to find keyless public
relays announced with `got-relay -announce` on the DHT relay directory; it is off by default and never
available on consumers. The publisher engages one auto session only while it holds at least one
identity and has no proven public direct edge, includes that relay endpoint in live per-hash address
getters only while its route is ready, and closes the session and removes it from subsequent live
getters when direct public reachability returns or the last identity is dropped (already-published
DHT peer-hint items and carriers already written refresh on their own put/publish cadence — see
[known open limitations](relay.md#known-limitations-tracked-in-open-issues)). Limit: auto-discovered
relays are unpinned (TLS skips PKI chain verification), so a relay
or active network man-in-the-middle can see infohashes and peer metadata or refuse/stall service
(never forge content or refs); `--relay-auto` is refused with `--relay`/`--relay-key-file`/
`--relay-cert-pin`, `--advertise`, `--offline`/`GOT_DHT=off`, the loopback profile, or `--no-announce`/
`--announce=false`. Remedy: pin a known relay with `--relay HOST:PORT --relay-cert-pin HEX` instead, or
turn auto-relay off (`--relay=` on a stopped daemon also clears saved `relayAuto`, `--relay-auto=false`
on `daemon start` disables only saved auto, and `GOT_RELAY_AUTO=0` overrides a truthy environment on
foreground runs). On `got publish` local daemon handoff, the foreground publisher suppresses its own
auto session and reattaches it if handoff fails; `got serve` and `got seed` keep their foreground
seeder alongside a registered daemon — pass `--no-daemon` to avoid two local processes competing for
exclusive relay routes. See [Discover public relays automatically with `--relay-auto`](relay.md#discover-public-relays-automatically-with---relay-auto-publisher-opt-in).

- **What is proven**: a clone crossing a real NAT through a forwarded port; a publisher
  behind a NAT becoming reachable through its own UPnP mapping; a mainstream third-party
  client fetching a publication byte for byte given torrents and a tracker; three seeders
  serving two dozen concurrent consumers. The transcripts are in
  [`platforms.md`](platforms.md).
- **What is not**: carrier-grade or symmetric NAT traversal, peer-to-peer traversal across
  hostile networks, and magnet/DHT-only clients in a public swarm at scale.
  [`decentralization.md`](decentralization.md) states the boundary.
- A name and a link can carry the same public-first address list: a repository name resolves
  through the DHT, while a link carries its locator hints. Private addresses remain available as
  secondary same-network hints, and a `follow:` origin merges both sources. When only private
  addresses exist, forwarding must be fixed on the publisher; a manual `--peer ADDR` is only an
  explicit alternative for a known reachable socket.
- Peer hints are validated, never refused for being non-loopback: any address another
  machine can dial is accepted, including DNS names.
- Cap a seeder that saturates the link: `got serve --max-upload 500k --max-peers 20`, or
  `GOT_MAX_UPLOAD`/`GOT_MAX_DOWNLOAD`/`GOT_MAX_PEERS` once in the service unit. A publication
  holds one torrent per chunk, so a per-torrent cap multiplies by the chunk count; bound the
  whole process instead with `--max-total-peers` (`GOT_MAX_TOTAL_PEERS`), which splits one
  budget across every mounted torrent. Capped
  consumers queue and retry until a slot frees — a cap slows a crowd instead of locking
  it out.
- Change the cap of a running daemon without restarting it: `got daemon limits --max-upload 200k`
  writes the new value into the limiters the torrent client is already reading, so transfers in
  flight follow it. `got daemon limits` with no flags prints the policy: the configured caps, the
  ones in force when an alt-speed window is open, and each repository's own caps. The change is
  persisted in `daemon.json`, so a restart serves it; a `got daemon start` that names no cap
  reloads it, and one that contradicts the daemon already running is refused.
- Favour one repository on a shared daemon: `got daemon limits --repository BEACON --max-upload
  300k` gives that repository's torrents their own cap, shared by all of them — the cap bounds the
  repository as a whole, so a publication split across many chunks cannot multiply it. The cap is
  stored on the registry record (`got daemon repo show BEACON` prints it) and survives a restart.
- Seed gently overnight: `got daemon start --max-upload 500k --alt-speed-start 22:00
  --alt-speed-end 06:00 --alt-speed-upload 64k --alt-speed-download 128k` reduces the caps between
  those local times, wrapping over midnight when the end is at or before the start. The window only
  ever tightens a cap, a mistyped schedule is refused instead of silently never applying, and the
  daemon re-reads the clock on its own. `got serve`/`got publish`/`got seed` take the same
  `--alt-speed-*` flags and `GOT_ALT_SPEED_*` variables.

---

## Advanced: read-only guarantees and the security model

**The swarm is read-only for anyone without the repository's signing key.** An anonymous
BitTorrent peer can fetch and seed, but there is no way to publish into it; the one write
path is the daemon's authenticated push. Inputs that cannot be published honestly are
refused loudly rather than published partially: SHA-256 repositories (`got supports
SHA-1 repositories only`), shallow or partial repositories, alternates, symlinks inside
the seeding data directory, Git LFS pointer blobs, and metainfo above the size cap. Refusing
LFS pointers is the default: `got publish` rejects committed LFS v1 pointer blobs by content
(LFS payloads themselves live outside Git and are never transferred) unless you explicitly
pass `--allow-lfs-pointers`, which prints a stderr warning and publishes pointer stubs that
clones receive as pointer files instead of LFS payloads.

What a consumer verifies before a single object reaches Git, in this order:

1. Repository ID, snapshot format 2, and the signed public key's SHA-384 commitment match.
2. ML-DSA-87 signature over the RFC 8785 JCS canonical snapshot bytes (`signature` member omitted)
   verifies with that committed key (Ed25519 repository signatures and all other formats are rejected).
3. Sequence monotonicity against `state.json` — rollback protection when applying snapshots
   (`CheckSequence`); beacon rollback refusal (`--allow-stale` opt-in) and availability cache
   fallback are distinguished in [Freshness policy](concepts.md#freshness-policy).
4. Per chunk: every requested full identity, signed SHA-256 and size, plus the signed legacy/v2 pair and
   hybrid proof layers when present. The `got.bittorrent.v2` snapshot extension binds the two hash
   families without changing snapshot format 2.
5. Every chunk is `git index-pack`ed into a staging mirror, then `git fsck --strict`.
6. Applied refs equal the signed refs map exactly.

Consequences for you as a publisher:

- **The ML-DSA-87 commitment is the project identity.** No migration or legacy mode; a
  new key pair means a new beacon consumers must learn.
- **Torrents leak peer IPs and have no access control.** Every peer can see the other
  peers' addresses, and a tracker your publication names sees everyone who announces to
  it. Publish public repositories only; there is no private mode.
- **Everything published is permanent-ish.** Sequence *n* stays verifiable forever; you
  cannot revoke a snapshot, only supersede it. If a secret lands in a published commit,
  rotate the secret — deleting history does not unpublish it.
- **Every locator is unauthenticated input** — only a hint. Signature, digests and
  info-hashes decide what gets used, which is why editing locations is harmless.

---

## Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| `Repository is not initialised for publishing; initializing automatically.` | Normal for the first `got publish` or `got serve` in an existing Git repository. The command creates `<git-dir>/got/keys/repository.mldsa87.pem` and continues without prompting. |
| `unsupported git object format: "sha256"` | SHA-256 repositories are out of scope; convert to SHA-1 or publish elsewhere. |
| `publish refused: repository contains Git LFS pointer blobs that got does not transfer` | Committed LFS v1 pointer blobs were found in objects reachable from published refs (paths are listed in the error). Real LFS payloads live outside Git and got never transfers them. Fetch LFS objects outside got and commit real blobs, or run `got publish --allow-lfs-pointers` to publish pointer stubs explicitly: it warns on stderr and clones get pointer files, not LFS payloads. Daemon auto-publish and push keep refusing LFS pointers, so repeat the explicit publish on later updates that contain pointers. |
| `peer address <addr> is not dialable: <host> names no single host` | A `--peer`/`GOT_PEERS` hint named a wildcard or multicast address (for example `0.0.0.0`). Pass the address another machine would use: `192.168.1.20:6882` or `publisher.example.net:6882`. |
| `peer address <addr>: <err>` / `peer address <addr:port> has no dialable port` | Hints need a real port: for `nas` the wrapped address error is missing-port (`peer address "nas": address nas: missing port in address`); for `nas:0` the port is not dialable. The seeding side printed `seeders [192.168.1.20:52413]`, use that whole value. |
| Only your own machine can clone | The publisher's announce address was a LAN address and the consumer is outside that LAN: the DHT advertises what the host can see, and NAT keeps the rest out. Put both on the same network, pass `--peer <public-host>:<port>`, or forward the port. |
| `daemon is seeding repository; publish complete` | Expected successful handoff: the CLI returns and the daemon keeps the publication seeded — check with `got daemon status`. If publish instead prints `serving; press ctrl-c to stop`, no verified daemon handoff completed; keep it running or restart later with `got serve --pointer <pointer>`. |
| `git push needs the repository's own pointer file: got::<git-dir>/got/pointer.json` | The origin pins a publication (`follow:…`) or names something else entirely. Pushes read the pointer file: `git remote set-url origin got::<path>/pointer.json`, then push. |
| `git push needs a running daemon with the repository registered` | No daemon answered at the state root: start one (`got daemon start`) and make sure the repository is registered — `init`, `publish` and `serve` register automatically, or `got daemon repo add <git-dir>`. |
| `remote is read-only: the daemon serving this pointer does not accept pushes` | The daemon you reached does not hold this repository's writable registration with the signing key. Push through the daemon on the machine that holds the key, or register the publisher source there (`got daemon repo add`; remote administrators do it over TLS). |
| `receive-pack requires canonical git; this host has only the built-in engine` | The publisher daemon host's engine is not canonical git — git is missing, older than 2.40, or disabled with `GOT_NO_GIT=1` on that host (git too old makes `gitx` selection fail with `git <version> is too old; got requires >= 2.40.0` and fall back to the built-in engine). Install or upgrade git ≥ 2.40 on the daemon host, unset `GOT_NO_GIT` there, and restart the daemon (`got daemon stop`, then `got daemon start`). `got push` itself works without git on the pushing client via its built-in engine. |
| Shell `git: command not found` (or `command not found: git`) on `git push` | Plain `git push` always runs `git`: install git ≥ 2.40 and put `git-remote-got` on `PATH`, or run `got push` with `GOT_NO_GIT=1` (or with no `git` on `PATH`) to use got's built-in receive-pack client without git. |
| Consumer says `Already up to date.` | The signed artifact digests, mirror refs, and `git fsck --strict --no-dangling` object check were all verified again for that exact snapshot. Commit a source change and let the publisher publish it to advance. A missing or corrupt cache/mirror warns, refetches damaged artifacts as needed, and rebuilds instead of printing false success. |
| `dht discovery is disabled: the locator names no peers and discovery is off …` | A magnet with no `x.pe` needs discovery to find its swarm: set `GOT_DHT=on` (and `GOT_DHT_BOOTSTRAP` for a private swarm), pass `--peer <addr>`, or use the `packed` line `got publish`/`got serve` printed, which carries the publisher's address. |
| `magnet could not be resolved and nothing is cached` | The publisher is gone and this cache never verified that info-hash: restart it (`got serve`) and use the `packed` line it prints. |
| `got resolve --magnet` prints `cached <bool>` | `cached true` means the publisher was unreachable and the descriptor came from the local cache. It is a cache hit, not proof the publication is still being served. |
| Publishing a small change re-sends too much | Chunks are the unit of transfer, so `--chunk-bytes 256k` (or `GOT_CHUNK_BYTES`) splits the history further and bounds what an update costs. The default is 512k; the trade is more torrents for a smaller update, measured in [`concepts.md`](concepts.md#what-an-update-costs-and-the-knob-that-decides-it). |
| The seeder saturates the link | Cap it: `got serve --max-upload 500k --max-total-peers 40`, or set `GOT_MAX_UPLOAD`/`GOT_MAX_DOWNLOAD`/`GOT_MAX_TOTAL_PEERS` once in the service unit. The header then reports `limits upload 500k/s, peers 40 total`; an absent flag means unlimited. `--max-peers N` caps one torrent, and since one chunk is one torrent here, `--max-total-peers` is the flag that bounds the process. A capped seeder queues the consumers it cannot admit: they keep retrying until a slot frees, so a cap slows a crowd instead of locking it out. |
| The cache keeps growing | Every verified snapshot stays by default until pruned. Bound it with `got cache prune --keep 2` — coordinated automatically with a running local daemon so it never deletes packs that daemon is seeding (see [`concepts.md`](concepts.md#the-consumer-cache)); `got cache info` shows what is there first, `--dry-run` shows what would go. |
| Output is noisier than expected, or you want the libraries' own detail in a bug report | Run the same command with `GOT_DEBUG=1`. The torrent libraries are silent by default, so anything they print then is theirs, not `got`'s. |
| `parameter <name> is not supported in magnet v1` | This build's strict magnet parser accepts `tr=` (trackers — see [Advanced: trackers](#advanced-trackers)) but refuses `ws`/`as`/`xs` magnet parameters rather than ignoring them. Webseeds are configured explicitly with `--webseed URL` (or `GOT_WEBSEED`), never taken from link parameters or peer-supplied `url-list`; remove `ws`/`as`/`xs` from the link. |
| `got clone 'magnet:…'` / `got clone 'gotp1:…'` printed an "invalid magnet/packed link" refusal | Locator parsing is strict on purpose — unknown parameters and malformed links are rejected with a reason instead of being half-honoured. Check the link for typos; see [concepts.md](concepts.md#locators-packed-link-pointer-magnet-torrent-file-name) for what each form accepts. |
| `got clone` warns that the remote helper is missing or unavailable | Expected fallback: the command continues through its built-in verified checkout. Install a matching `git-remote-got` beside `got` or on `PATH` if you also need plain-Git `got::` commands or Git-backed push; the helper remains mandatory for those routes. |

---

## Related documents

- [`../README.md`](../README.md) — what `got` is, install, the command map, limits.
- [`concepts.md`](concepts.md) — how a publication is built and verified: chunks, snapshots, cache layout, security model.
- [`quickstart/consumer.md`](quickstart/consumer.md) — the consumer side: clone, pull, forks.
- [`quickstart/push.md`](quickstart/push.md) — pushing through the daemon.
- [`git.md`](git.md) — using a publication from plain `git` through `git-remote-got`.
- [`platforms.md`](platforms.md) — OS coverage, NAT evidence, third-party client interop.
- [`decentralization.md`](decentralization.md) — the no-server model, threat model, offline behaviour.
- [`production-readiness.md`](production-readiness.md) — support boundaries, ranked, each with an issue.
- [`licensing.md`](licensing.md) — dependency-license audit.
