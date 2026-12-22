# Using got with `git`

`got` publishes a Git repository as signed snapshots over BitTorrent. You do not have to use `got`'s
own commands to consume one: `git-remote-got` is a standard Git remote helper, so ordinary
`git clone`, `git fetch`, `git pull` and `git ls-remote` work against a publication — as long as
`git` ≥ 2.40 and the helper binary are installed. So does `git push` — through the seeding daemon
when it holds the repository's key ([Push](#push)); without one it is refused with the remedy.

This page is about that integration. For publishing, sharing and the protocol itself, read
[`seeding.md`](seeding.md) and [`concepts.md`](concepts.md). Console blocks show real commands
and their recorded output from an isolated real workflow; the complete recording is
[quickstart-transcript.md](quickstart-transcript.md), and command-only blocks are syntax to adapt.

## Install Git integration

```console
$ go install github.com/pijalu/got/cmd/got@latest
$ go install github.com/pijalu/got/cmd/git-remote-got@latest
```

Git finds a remote helper by name: a URL starting with `got::` (the canonical form) or
`got://` (the URL alias) is handled by a program called `git-remote-got`. Plain Git needs Git and
`git-remote-got` on `PATH`; it does not need the `got` CLI.
If Git is absent, `got clone` uses the built-in engine and needs neither Git nor the helper.
For Git-backed `got clone` and `got push`, got looks next to itself first, then on `PATH`. Clone probes
the helper before creating a destination and falls back to the same verified built-in checkout if it is
missing or cannot start. Git-backed push retains its helper requirement. `GOT_NO_GIT=1` forces built-in
clone/push even when Git is installed. Install matching versions for complete interoperability (or put
`./bin` on `PATH` after `make build`).

```console
$ git --version
git version 2.50.1
```

The helper has no `--version` flag of its own: it speaks the remote-helper protocol on stdin and
reports version drift only through the errors it shares with `got`. Both binaries come from the
same build, so install them together — mixing versions is how a helper starts disagreeing with the
CLI about locators.

## URLs

A `got::` URL is the canonical Git remote-helper form of a locator: the prefix is `got::` and what
follows is the locator you would otherwise pass to `got clone`. `got://<locator>` is also accepted:
it strips `got://` and treats the remainder as the same inner locator, so `got://got1…`,
`got://file:///path/pointer.json` and `got:///path/pointer.json` (inner path `/path/pointer.json`)
all work. Prefer `got::` when writing new remotes (`got clone` records `got::` origins); `got://` is
the URL-shaped spelling. Both exist because Git hands helpers different argument forms: for
`got::X` Git passes `X` to the helper, while for `got://…` Git passes the full URL string.
`source.For` and the helper normalize both to the same inner locator. A bare `got://` with no inner
locator is refused with `empty got:// locator; use got::<locator> (e.g. got::got1...)`.

Every inner locator form works in every Git command that takes a remote:

| URL | what it names | needs |
| --- | --- | --- |
| `got::/path/pointer.json` | a pointer file: the newest snapshot, plus peers | a path the process can read |
| `got::file:///path/pointer.json` | a pointer file named by a local `file:` URI (percent-decoded path) | a local `file:` URI (host empty or `localhost`) |
| `got::magnet:?xt=urn:btih:…` | one publication, by snapshot info-hash (`x.pe` peer hints optional) | reachable peers, or discovery when the link names none |
| `got::gotp1:…` | the same publication in ~160 characters (ML-DSA-87 identity payload only) | reachable peers |
| `got::/path/repo.torrent` | the same publication as a BitTorrent document, with the publisher's addresses | reachable peers |
| `got::got1…` | the normal stable repository beacon, always resolving to the newest publication | discovery (see below) |
| `got::follow:gotp1:…` | follow the newest publication, falling back to the pinned one on availability failures only (never on integrity failures) | discovery, optionally |

Inside a got locator, a `file:` URI (`got::file:///…`, `got://file:///…`, or `source.For`) is parsed
with `net/url`, never by string trimming: percent escapes in the path are decoded exactly once
(`file:///tmp/a%20b.json` reads `/tmp/a b.json`, and `%25` stays literal `%`), the authority must be
empty or `localhost` (case-insensitive), and a relative form such as `file:dir/pointer.json` resolves
relative to the working directory. On Windows `/C:/…` paths drop the URL-only leading slash
(`C:\…`). A non-local authority such as `file://remotehost/share/x` is refused with
`file URI host "remotehost" is not local; use a local file path` — got never turns a remote host
into a UNC path (`//remotehost/…`) or ignores it. A bare `file://…` URL *without* a `got` prefix is
not a got locator at all: it stays Git's own local-repository transport (see
[`concepts.md`](concepts.md#named-sources-and-independent-forks)).

`got publish` prints the stable `got1…` repository key as its normal `beacon` line. Cloning that key records it
directly as `origin`; no new token is needed after later commits. Packed and other pinned forms keep
their explicit `follow:` compatibility behavior.

Pushes read the pointer file and nothing else: a push needs the repository's own pointer —
`got::/path/pointer.json`, conventionally the publisher's `<git-dir>/got/pointer.json` — because
that is what names the writable registered repository. A `follow:` pin is fetch-only. See
[Push](#push).

The disk wins over name matching: a locator that names an existing file is always read as that file,
even when the name starts with `got1` or `got1`. A repository-like string that is neither a file
nor a well-formed ID is refused with the expected shape (`got1` plus 52 base32 characters, or `got1`
plus 128) instead of being searched for on the DHT.

`got::follow:` is what `got clone` writes into `origin` when you clone from a link: the mirror is
exactly the publication that was shared, and later fetches ask for the repository's newest one.
Fetches fall back to the pinned publication when the newest beacon cannot be reached for
availability reasons, and refuse without pin fallback on integrity failures (equivocation,
unsigned items, bad signatures or key commitments). Beacon sequence rollback on a non-`follow:`
beacon URL is refused non-zero by default (`GOT_ALLOW_STALE=1` opts into the verified cache).

## The Git commands that work

```console
$ git clone "got::/tmp/got-share/pointer.json" copy
Cloning into 'copy'...
```

The helper says nothing on success beyond what Git prints: the sequence, the refs and the
verification result are visible with `got resolve` (or `got clone`, which reports them).

Everything below then behaves like any other remote:

| command | behaviour |
| --- | --- |
| `git clone got::… DIR` | verifies the snapshot, builds a bare mirror in the got cache, serves it through `git upload-pack`, checks out the worktree |
| `git fetch [REMOTE]` | resolves origin or the selected named beacon; transfers only missing chunks and applies every published head/tag through Git's normal per-remote refspecs |
| `git pull [REMOTE]` | selected remote `fetch` + fast-forward, through the same helper |
| `git ls-remote` | lists the snapshot's refs (`refs/heads/*`, `refs/tags/*`) without touching the worktree |
| `git remote add NAME got::…` | works; `origin` is what `got clone` records, and additional names retain independent source beacons |
| `git remote set-url origin got::…` | works; use it to upgrade an old clone to `got::follow:…` — or to the bare pointer path before a push |
| `git clone --depth 1 got::…` | works: the helper serves a full mirror over `connect` and `git upload-pack` negotiates `deepen` with Git (`option depth 1` itself is `unsupported`) |
| `git push` | through the key-holding daemon it publishes the next sequence and seeds it ([Push](#push)); without such a daemon it refuses with the remedy |

A fetch is a contribution, not just a download: while the clone runs, this process serves and
announces the chunks it verified, so the next consumer can get them from you. Named sources are
selected explicitly: `git fetch upstream` updates `refs/remotes/upstream/*` without moving the
worktree or overwriting `origin/*`. `got pull upstream` is the no-Git integration path for that same
retained beacon. Unknown names never fall back to origin, and no command implicitly merges every
configured source. A pull forgets the heads the selected beacon stopped publishing and never moves a
tag that lies inside another remote's history: that pull is refused with the remedy instead, as `git
fetch` refuses to clobber a tag. Every tag it records is also mirrored under
`refs/remotes/REMOTE/tags/`, so `git tag` and `got checkout` keep reading the ordinary tag while the
mirror names the remote that published it.

A named remote may point at an ordinary Git URL instead of a beacon. `got pull NAME` then runs
`git fetch --prune NAME` and integrates the same way — the one path that needs `git` on PATH, since the
URL is Git's contract, not a beacon's.

## A tour: publish with got, consume with git

One publisher, one git client, and not a single `got` command on the client side. The publisher
serves an existing checkout created with git alone — the whole run is in
[`seeding.md`](seeding.md), the section *Serving a repository that already exists*; here it has
just published that repository under `/tmp/got-docs/notes.pointer`.

```console
$ git clone "got::/tmp/got-docs/notes.pointer" client
Cloning into 'client'...
$ git -C client log --oneline
28b85ea Record the first design decision
e619a5b Initial notes
```

Cloning resolved the pointer, verified the snapshot against its signature, and served the mirror
it built through `git upload-pack`; from here on the remote behaves like any other. The publisher
then commits *"Sign the snapshots too"*; its registered daemon automatically publishes sequence 2,
and the client catches up with ordinary git:

```console
$ git -C client fetch
From got::/tmp/got-docs/notes.pointer
   28b85ea..c41e34a  main       -> origin/main
$ git -C client pull --ff-only
Updating 28b85ea..c41e34a
Fast-forward
 DESIGN.md | 1 +
 1 file changed, 1 insertion(+)
```

For `got clone` users, `got pull` likewise installs objects for every published branch and tag
before moving the checked-out branch. New `origin/*` refs and tags therefore appear even when main
is up to date or diverged; a following `got rebase` uses the freshly recorded origin tip.

`git pull --ff-only` is the shape to prefer: publications move forward, so the fast-forward is the
honest update — and it is also the check that notices the one situation git clients need to know
about.

### When the snapshot rewrote a ref

Publications are append-only by convention, not by force: a fork that rebased publishes a
rewritten `main`, and the publish prints a warning when it does
([`seeding.md`](seeding.md), the section *A fork is a clone that publishes*, walks through that
run). A git client that cloned the fork before the rebase sees `origin/main` move without a
fast-forward, and git refuses exactly as it would for any rewritten remote:

```console
$ git -C /tmp/got-docs/fork2client fetch
From got::/tmp/got-docs/fork2.pointer
 + 5a0b383...6ba7f48 main       -> origin/main  (forced update)
$ git -C /tmp/got-docs/fork2client pull --ff-only
hint: Diverging branches can't be fast-forwarded, you need to either:
hint:
hint: 	git merge --no-ff
hint:
hint: or:
hint:
hint: 	git rebase
hint:
hint: Disable this message with "git config set advice.diverging false"
fatal: Not possible to fast-forward, aborting.
```

Nothing is corrupted: the client holds a publication the new one simply does not build on. Git's
own merge resolves it locally, and the result is an ordinary clone of the fork:

```console
$ git -C /tmp/got-docs/fork2client merge origin/main
Merge made by the 'ort' strategy.
 FAQ.md | 3 +++
 1 file changed, 3 insertions(+)
 create mode 100644 FAQ.md
```

A `got` clone in the same position is offered `got pull --merge` and `got rebase` instead of
being left to figure it out — [`seeding.md`](seeding.md#advanced-consumers-forks-and-divergence)
shows both. Which
remedy a publisher prefers is the publisher's call, which is why the publish warns.

## Push

The anonymous swarm stays read-only: a BitTorrent peer can fetch and seed, but there is no way to
publish into it. The write path is the seeding daemon that holds the repository's signing key and
has it registered writable — a push to a `got::` remote hands the receive-pack conversation to that
daemon, which validates the pushed pack, commits the refs, signs the next sequence and starts
seeding it. The push is the publication; there is no server involved. The full walkthrough with the
daemon-side story and every refusal is
[`seeding.md`](seeding.md#advanced-pushing-through-the-daemon); the git-side
shape:

```console
$ git remote set-url origin got::/tmp/got-g11/pointer.json   # push reads the pointer file
$ git config user.name "Dev Clone"; git config user.email "dev@example.com"
$ printf 'pushed through the daemon\n' > pushed.txt
$ git add pushed.txt && git commit -m "pushed commit"
[main e7313ac] pushed commit
 1 file changed, 1 insertion(+)
 create mode 100644 pushed.txt
$ git push origin main
To got::/tmp/got-g11/pointer.json
   4f2bebd..e7313ac  main -> main
```

With canonical git on PATH, `got push` is that same `git push` — every argument passes through,
refspecs, `--force` and progress included.

Without git, `got push` runs the receive-pack conversation itself: it reads the daemon's ref
advertisement, computes the objects the daemon is missing, streams a pack, and reports per-ref
results. A machine with nothing but the got binary can therefore clone, commit and push end to
end:

```console
$ got clone got::/tmp/got-g11/pointer.json gitless-clone
$ cd gitless-clone
$ printf 'pushed without git\n' > pushed.txt
$ got add .
$ got commit -m "pushed without git"
$ got push origin main
pushed refs/heads/main
```

The built-in push accepts the plain forms — `got push`, `got push origin`,
`got push origin main`, `got push origin main:other` — plus `--force` for a non-fast-forward
update. A non-got remote always needs canonical git.

A second client that cloned the publication before the push just pulls:

```console
$ git pull --ff-only
From got::/tmp/got-g11/pointer.json
   4f2bebd..e7313ac  main       -> origin/main
Updating 4f2bebd..e7313ac
Fast-forward
 pushed.txt | 1 +
 1 file changed, 1 insertion(+)
 create mode 100644 pushed.txt
```

(The clones were made with `GOT_PEERS=<the daemon's swarm address> git clone "got::…", because
this run's publisher had already left the foreground — the daemon keeps seeding, and `GOT_PEERS`
is the git-side way to hand a client its address. The daemon-side story and the resolve/clone
steps proving sequence 2 are in
[`seeding.md`](seeding.md#advanced-pushing-through-the-daemon).)

What you get without a daemon that holds the key:

```console
$ git push                                   # origin still the clone's recorded pin (follow:…)
git-remote-got: git push needs the repository's own pointer file: got::<git-dir>/got/pointer.json: follow:/tmp/got-g11/pointer.json: read follow:/tmp/got-g11/pointer.json: stat follow:/tmp/got-g11/pointer.json: no such file or directory
$ GOT_NO_DAEMON=1 git push origin main       # no daemon running at all
git-remote-got: git push needs a running daemon with the repository registered: no daemon policy; start one with 'got daemon start' and register the repository with 'got daemon repo add'
$ git push origin main                       # a daemon that does not hold this repository
git-remote-got: rpc error: code = PermissionDenied desc = remote is read-only: the daemon serving this pointer does not accept pushes
```

There is still no force-push into the swarm and no anonymous write: pushes authenticate to the
daemon, default policy denies ref deletes and non-fast-forward updates, and everything that lands
is signed by the repository key exactly like a `got publish` would sign it. Publish a new snapshot
from the source repository (`got publish`) when you hold the key and prefer the explicit path.

## Environment variables

The helper is a child process of `git`, so flags cannot reach it — settings travel in the
environment. They are the same variables the CLI uses, which is why `got clone` can pass its flags
down.

| variable | meaning | default |
| --- | --- | --- |
| `GOT_CACHE` | client cache root: verified mirrors, downloaded chunks, the torrent database | `$XDG_CACHE_HOME/got`, else `~/.cache/got` |
| `GOT_DHT` | `on`/`off`: whether name resolution through the DHT is allowed | `on` |
| `GOT_DHT_BOOTSTRAP` | comma-separated DHT nodes to start from | the public routers |
| `GOT_DHT_LISTEN` | UDP address the DHT node binds (empty ⇒ every interface) | all interfaces |
| `GOT_PEERS` | comma-separated peer addresses to dial, merged with whatever discovery answers | none |
| `GOT_ALLOW_STALE` | `1` serves the last verified cached snapshot on beacon sequence rollback (never on integrity errors; `state.json` `CheckSequence` still enforced); set automatically by `got clone --allow-stale` | unset (rollback refused non-zero) |
| `GOT_WEBSEED` | comma-separated HTTP(S) origins (`--webseed`) a fetch may also read verified pieces from; every piece is hash-checked, and a metainfo's own `url-list` is never dialled | none |
| `GOT_VERBOSE` | Numeric 0–3 helper verbosity (error/warn, info, debug, trace); `got` sets this automatically from `-v` flags | 0 |
| `GOT_DEBUG` | `1` restores torrent libraries' debug logging when no explicit verbosity is selected | unset |
| `GOT_FETCH_TIMEOUT` | inactivity window for a fetch (`90s`, `10m`, `1h30m`): the run fails when no byte and no phase moves for that long, so a slow transfer survives it; raises the helper's 10-minute default and `got pull --timeout` when no flag is given | 10m for `git fetch` via the helper |
| `GOT_MAX_UPLOAD` | cap on what this node sends, e.g. `500k`, `2M` (plain bytes/s also accepted) | unlimited |
| `GOT_MAX_DOWNLOAD` | cap on what this node receives | unlimited |
| `GOT_MAX_PEERS` | established connections per torrent | the library's default |
| `GOT_MAX_TOTAL_PEERS` | established connections for the whole client, shared by every mounted torrent as an equal per-torrent share (`--max-total-peers`) | unlimited |
| `GOT_NO_GIT` | `1` forbids canonical Git subprocesses and selects the built-in engine and clone/push paths; Git-only operations refuse | unset |
| `GOT_NO_DAEMON` | `1` runs the helper without any daemon: fetches stay in-process, pushes refuse with the remedy | unset |
| `GOT_DAEMON_STATE_DIR` | which local daemon a push talks to (state root; also isolates a profile for every daemon-touching command) | `$XDG_STATE_HOME/got`, else `~/.local/state/got` |
| `GOT_DAEMON_ENDPOINT` | address of a remote daemon for pushes; a fetch refuses it — the helper works on the local verified mirror | none |
| `GOT_REMOTE_CA` | CA certificate (PEM) used to authenticate the remote daemon | system roots |
| `GOT_REMOTE_USER` | Basic-auth user on the remote daemon | none |
| `GOT_DAEMON_PASSWORD` | that user's password (a prompt without echo is offered when only the user is set) | none |

`GOT_NO_GIT=1` applies to the got process that receives it and its children. Auto-started daemons
inherit it; restart an already-running daemon with the variable if that daemon must also avoid Git.
Plain Git URL pulls, helper `upload-pack`, and receive-pack have no built-in equivalent and refuse
rather than bypassing the override.

`GOT_PEERS` is the escape hatch for a network where discovery lands on an address the machine
cannot dial:

```console
$ GOT_PEERS=192.168.0.137:58594 git fetch
```

A fetch that legitimately needs longer than the helper's ten-minute bound — a large publication
over slow peers — is raised the same way, before `git fetch`:

```console
$ GOT_FETCH_TIMEOUT=1h30m git fetch
```

Everything a `git` command does is verified before Git sees it: ML-DSA-87 snapshot signature and got1 key commitment →
repository/format → sequence monotonicity → per-chunk info-hash + SHA-256/size → pack indexing and
`fsck` → applied refs equal the signed refs map. A locator only decides *where* bytes come from.

## How the helper drives Git

`git-remote-got` implements two helper capabilities and nothing else:

```console
$ echo capabilities | git-remote-got origin "got::/tmp/got-share/pointer.json"
option
connect

```

- `option` — advertised so Git can negotiate options, but got implements no optional helper options,
  so every `option …` command is answered `unsupported` per Git's remote-helpers protocol instead of
  replying `ok` and silently ignoring it. Git treats `unsupported` as normal and continues. Requests
  that travel in the pack protocol over `connect` (such as `--depth 1` shallow fetches via `deepen`)
  still work with `git upload-pack`; options got never implements (such as partial-clone `filter`)
  are never falsely acknowledged.
- `connect` — Git asks for `connect git-upload-pack`; the helper resolves the locator, fetches and
  verifies the mirror, then hands its stdin/stdout to `git upload-pack`. That is why fetching and
  cloning both work through one code path, and why serving a Git client still uses canonical Git:
  the client is Git itself.
- `connect git-receive-pack` (a push) is piped byte for byte through the daemon's authenticated
  receive-pack ([Push](#push)); with no daemon to receive it, refused with the remedy above.

Warnings and progress go to stderr because stdout carries the Git protocol and must never be polluted.
The helper and `got clone` share the same renderer: resolution, real artifact bytes and active peers, signed-content
verification, and mirror upload-pack setup. The direct built-in clone ends the same phases with `clone complete`.

## Troubleshooting

| symptom | cause and fix |
| --- | --- |
| `exec: "git-remote-got": executable file not found in $PATH` | install the helper, or put the directory holding it on `PATH` |
| `git push needs the repository's own pointer file: got::<git-dir>/got/pointer.json` | the origin is a pin (`follow:…`) or another locator; pushes read the pointer file — `git remote set-url origin got::<path>/pointer.json` ([Push](#push)) |
| `git push needs a running daemon with the repository registered` | no daemon answered at the state root: start one and register the repository (the full remedy list in [`seeding.md`](seeding.md#advanced-pushing-through-the-daemon)) |
| `remote is read-only: the daemon serving this pointer does not accept pushes` | the daemon reached does not hold this repository's writable registration with the signing key — push through the daemon that does ([Push](#push)) |
| `receive-pack requires canonical git; this host has only the built-in engine` | the publisher daemon host lacks canonical git ≥ 2.40 (missing, older than 2.40, or disabled via `GOT_NO_GIT=1` on that host); install/upgrade git ≥ 2.40 on the daemon host and restart its daemon. `got push` itself needs no git on the pushing client — without `git` on `PATH` (or with `GOT_NO_GIT=1`) it uses its built-in receive-pack client |
| shell `git: command not found` on plain `git push` | plain `git push` always runs `git`: install git ≥ 2.40 and put `git-remote-got` on `PATH`, or use `GOT_NO_GIT=1 got push` / `got push` without git on `PATH` (built-in push client) |
| `got: no dht item found for repository …` | name-only URLs need discovery: set `GOT_DHT_BOOTSTRAP`, or use a pointer/magnet/`gotp1:` link instead of `got1…` |
| `got: cannot follow <repo> (<err>); using the publication the origin pins` | a warning when DHT discovery fails to start or look up a follow target (other than `GOT_DHT=off` / `--offline`): the pinned publication answers from the pin instead. `GOT_DHT=off` and `--offline` stay silent and serve the pin without warning |
| `got: following <repo>: <err>; using the publication the origin pins (if the publisher is on this network, add --peer ADDR and run again)` | the name resolved to an address this machine cannot dial (typical on the publisher's own LAN). Add `GOT_PEERS=<lan-address:port>` |
| `beacon sequence rollback: beacon sequence <got> is older than verified sequence <want>; pass --allow-stale to use the cached verified snapshot` | the DHT beacon served an older sequence than your verified `state.json` — refused non-zero by default. Check the publisher's sequence out of band; pass `--allow-stale` to `got clone`/`got pull`/`got resolve`, or `GOT_ALLOW_STALE=1` to `git fetch`, to use the already-verified cached snapshot. Never bypasses integrity failures |
| `follow newest beacon failed integrity check` | the newest beacon behind a `follow:` origin served an equivocating, unsigned, or badly signed item; got never falls back to the pin on integrity errors |
| `invalid magnet link: parameter <name> is not supported in magnet v1` | got's magnet parser honours `tr=` (trackers — see [`seeding.md`](seeding.md#advanced-trackers) for the tracker flags) and refuses `ws`/`as`/`xs`; pass a webseed origin explicitly to `got clone` via `--webseed URL` (or `GOT_WEBSEED`), or remove `ws`/`as`/`xs` from the link |
| clone hangs after `Cloning into …` | no reachable peer holding the bytes. Check a seeder is alive (`got daemon status`, or start one with `got serve`) and that its address is reachable from this machine; `GOT_PEERS` names one directly |

## Limits worth knowing before you plan around this

- **Public swarm, keyed writes.** Peer addresses are visible to the swarm; there is no access
  control on the torrent path. The one write path is the daemon's authenticated push ([Push](#push));
  anonymous peers stay read-only.
- **Whole snapshots, not partial fetches.** A fetch transfers the chunks the mirror lacks, but
  "fetch just this branch" is not a smaller transfer: refs are chosen at publish time.
- **A pin is reproducible, a follow is not.** A clone from a link is exactly the publication that
  was shared; `got::follow:` later moves it forward. Use the pinned form when you need to reproduce
  an exact state.
- **Interop with third-party BitTorrent clients works for the torrent path, and that is the tested
  boundary.** A mainstream client (aria2c) downloads a publication byte for byte when handed the
  seeder's torrent files through a tracker (`make e2e-interop`, transcript in
  [`platforms.md`](platforms.md)). Clients that would have to find the seeder by magnet or DHT in a
  public swarm are untested, and so is scale beyond one host.
