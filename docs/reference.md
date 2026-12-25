# Command reference

Commands are grouped by task, in the style of the Git documentation. Each dispatched command has one
index entry. Ordinary commands discover the current repository from the working directory. Repository,
identity, discovery, and daemon overrides belong only in workflows that need them. Run the help command
for authoritative flags.

## Setup and creation

| Command | Purpose |
| --- | --- |
| `got init [--branch NAME] [--bare]` | Create a checkout or add got's signing identity to an existing one. An optional local identity override is available but not required. |
| `got clone LOCATOR [DIRECTORY] [--allow-stale]` | Clone a packed link, magnet, pointer, torrent, or repository ID. Omit DIRECTORY to resolve and verify the snapshot, then use its signed source directory name; an explicit directory skips that inference. Locator flags select explicit input forms. On beacon sequence rollback refuses by default unless `--allow-stale` serves the verified cache (never on integrity errors). |

## Local changes

| Command | Purpose |
| --- | --- |
| `got add [PATH…]` | Stage paths, or all changes when no path is given. |
| `got status` | Show staged, unstaged, and untracked changes. |
| `got commit -m MESSAGE` | Record a commit using explicit, environment, local, then global identity. |
| `got diff [--cached]` | Show unstaged or staged changes. |
| `got show [REVISION]` | Show a commit and its patch. |
| `got log [--oneline] [-n N]` | Read commit history. |
| `got branch [NAME]` | List or create branches; the deletion flag removes one. |
| `got checkout [-b] NAME` | Switch or create a branch. |
| `got switch [-c] NAME` | Switch branches with the Git-style spelling. |
| `got merge REF` | Fast-forward when possible; otherwise create a file-level three-way merge. |
| `got rebase [UPSTREAM]` | Replay local commits onto an upstream or recorded origin tip. |
| `got tag [-m MESSAGE] NAME` | Create a lightweight or annotated tag; the deletion flag removes one. |
| `got remote [add|set-url|remove]` | List remotes or manage a named remote and its retained `got::` beacon. |

## Sharing and updating

| Command | Purpose |
| --- | --- |
| `got publish` | Sign the next snapshot, print the stable `beacon got1…` repository key, and seed; refuses committed Git LFS pointer blobs by default (`--allow-lfs-pointers` opts in). Registered or foreground watchers publish later source-ref changes automatically. Publisher-only relay flags: `--relay` (with `--relay-key-file` for a private relay and `--relay-cert-pin` to pin its TLS certificate) or opt-in `--relay-auto` (`GOT_RELAY_AUTO`, unpinned public keyless DHT-directory relays while no public direct edge is proven; mutually exclusive with `--relay`). |
| `got serve` | Re-seed recorded publications without advancing an unchanged source, then watch for source-ref changes. Accepts the same publisher-only `--relay`/`--relay-key-file`/`--relay-cert-pin` and `--relay-auto` options as publish. |
| `got pull [REMOTE] [--follow] [--merge] [--allow-stale]` | Verify origin or one named source beacon, synchronize refs under that remote (dropping heads and mirrored tags it stopped publishing, never moving a tag another remote's history holds), and integrate the checked-out branch. A remote with an ordinary Git URL is fetched through `git fetch --prune` instead, with the same integration. Refuses beacon sequence rollback unless `--allow-stale`; `--follow` falls back to the pin on availability failures only, never on integrity errors. |
| `git fetch REMOTE` | With Git and the helper, verify a named `got::` beacon and update only its remote-tracking refs. |
| `got push origin BRANCH` | Push through the authenticated publisher daemon. With git on PATH it rides `git push`; without git, the built-in engine speaks receive-pack itself (plain refspecs and `--force`). |
| `got seed` | Serve every verified publication in the selected cache. Publisher-only `--relay` and `--relay-auto` exits apply here too; consumers never accept them. |

Publishing refuses committed Git LFS v1 pointer blobs by default, naming their paths before
packing or advancing state: LFS payloads live outside Git and got never transfers them. Passing
`--allow-lfs-pointers` to got publish prints a warning on stderr (never stdout) and publishes pointer
stubs only, so clones contain pointer files rather than LFS payloads. Detection checks blob
content on both Git engines, not `.gitattributes` filenames. Daemon auto-publication and got push
refuse LFS pointers too; passing `--allow-lfs-pointers` to got publish in the registered source opts
into a publication that still contains pointers.

A clone retains its source as **origin**. Additional named **got::** beacons use the remote-add command;
pass the remote name to pull, or to Git fetch, to select that source. With no remote argument, pull
always selects origin, and unknown or ambiguous selections are refused. Remote relationships remain
local Git configuration and are never accepted as signed snapshot metadata. Initializing a read-only
clone creates an independent fork beacon while preserving origin, after which ordinary commits and
publication use that new identity. The [consumer quickstart](quickstart/consumer.md) shows the exact
recorded commands and workflows. [Collaborating through pull](concepts.md#collaborating-through-pull)
walks through the exchange between two beacons end to end.

Freshness policy has three classes on clone, pull, and resolve (full rule in
[Freshness policy](concepts.md#freshness-policy)):

- **Integrity failures are always fatal**: equivocation, unsigned or malformed signed items, bad
  ML-DSA-87 signatures or key commitments, and equal-sequence different-digest conflicts exit
  non-zero and never fall back to the cache or a `follow:` pin. `--allow-stale` never overrides them.
- **Beacon sequence rollback is refused non-zero by default.** Passing `--allow-stale` to clone,
  pull, or resolve opts into serving the already-verified cached snapshot at `state.json`'s recorded
  sequence with a stderr warning naming both sequences and the flag. `GOT_ALLOW_STALE=1` is the
  environment form read by `git-remote-got` (so `git clone`, `git fetch`, and `git pull` honour it);
  the clone command with `--allow-stale` sets it automatically for the helper. The `state.json`
  `CheckSequence` monotonicity guard is never relaxed.
- **Availability and eclipse fall back to verified cache.** DHT unreachable, lookup timeout, or
  missing non-integrity item serves the last verified local snapshot (*stale but authentic*) with a
  distinct stderr warning, never on integrity errors and never on caller cancellation.

## Daemon and cache operations

| Command | Purpose |
| --- | --- |
| `got daemon COMMAND` | Manage the daemon with `start`, `stop`, `status`, or `statistics`; re-limit it while it runs with `limits`; manage sources with `repo add`, `list`, `show`, `remove`, or `rescan`; manage work with `jobs list`, `show`, `cancel`, or `watch`. Publisher relay policy flags `--relay` (with `--relay-key-file`/`--relay-cert-pin`) and `--relay-auto` are saved on `start` and changed only by stopping and restarting the daemon (`--relay=` clears endpoint, key path, pin, and saved `relayAuto`; `--relay-auto=false` disables only saved relay auto). |
| `got cache info \| prune` | Inspect verified mirrors and artifacts, or preview and apply retention with a keep count and dry-run control. |

## Inspection and diagnostics

| Command | Purpose |
| --- | --- |
| `got resolve LOCATOR [--allow-stale]` | Inspect a packed, magnet, pointer, torrent, or beacon publication without changing a checkout. On beacon sequence rollback exits non-zero unless `--allow-stale` serves the verified cache. |
| `got info BEACON` | Verify one beacon (pointer, magnet, packed, torrent, or id) and report what it is and whether it is alive: repository, name, sequence, digest, head, refs, artifacts, plus the tracker's seeder/leecher counts and the DHT's peers. |
| `got version` | Print the build version. |
| `got help [COMMAND]` | List commands or show one command's complete help. |

## Diagnostic verbosity

Diagnostics go to stderr and default to errors and warnings. Repetition increases detail without changing the command's normal stdout:

| Invocation | Level | Additional detail |
| --- | --- | --- |
| `got -v COMMAND` | info | Daemon connection/start activity and fetch start/completion. |
| `got -vv COMMAND` | debug | Local endpoints, daemon readiness/PIDs, startup-log path, and verified snapshot metadata. |
| `got -vvv COMMAND` | trace | Fine-grained source and RPC-client activity, plus library debug detail. |

`--verbose` is equivalent to `-v`; repeat either form, or combine them, to increase the level. Global
forms before the command work everywhere, including `got -vv push origin main`. Commands with their own
flag parser also accept trailing forms such as `got daemon status -v`. For `got push`, put got's flags
before `push`: arguments after it belong to canonical Git.

Detached daemon children and Git remote helpers inherit the selected level. `GOT_DEBUG=1` remains a
compatibility switch for library debug logging when no verbosity flag is selected. Logs never
intentionally include passwords, authorization headers, private keys, or Basic credentials.

## Normal output and slow-work activity

`got publish` and `got serve` print parseable `key value` result lines:

| Field | Meaning |
| --- | --- |
| `beacon` | The stable public `got1` repository key to copy into a clone; not the private key or a peer address. |
| `sequence` | The signed publication number. A changed source advances it; equal-sequence conflicts are always refused, a beacon naming a lower sequence than `state.json` is refused non-zero by default (`--allow-stale` opts into the verified cache), and DHT unavailability falls back to that verified cache as `stale but authentic`. |
| `packed` | An immutable `gotp1:` locator for this exact sequence, including initial peer hints. |
| `chunks` | Total chunk count, followed by newly staged and already staged counts. Reused counts show what did not need rebuilding. |
| `infohash` | The immutable snapshot torrent's legacy v1 info-hash, carried as its `urn:btih` exact topic; it is not a chunk info-hash. |
| `magnet` | The legacy-v1 snapshot locator, with optional name/length cross-checks, `x.pe` peer hints, and `tr` tracker hints. |
| `magnet-v2` | Printed for a hybrid publication. Despite the label, this is a **dual** locator: one URI carries both `urn:btih` and full-SHA-256 `urn:btmh` exact topics. See [hybrid publications](bittorrent-v2.md). |
| `pointer` | The local path of the mutable pointer file. It is a routing hint, not the portable repository identity. |
| `seeders` | Advertised seeder addresses. Consumers must be able to dial at least one available address directly or through discovery. |
| `tracker` | One configured tracker announce URL per line; absent when trackers are disabled. Trackers aid discovery but never authenticate content. |
| `publications` | On `got serve`, the recorded sequences restored for seeding, oldest first. |
| `limits` | Present only when something is capped: the bounds this seeder runs under. `peers N total` is the client-wide peer budget, the number of established connections the whole process may hold however many chunk torrents it mounts; `peers N/torrent` is the per-torrent cap, and when a global budget is set each torrent is given an equal share of it and the share is re-derived as torrents are mounted or dropped. |

`--encryption MODE` selects the BitTorrent header obfuscation (MSE/PE) posture this process joins the swarm
with; `GOT_ENCRYPTION` is its environment form and an explicit flag wins over it. `prefer` (the default, and what a
command that never mentions the policy runs) offers an obfuscated handshake first and still serves a plaintext peer;
`require` refuses any peer whose handshake is not obfuscated, in both directions, so it narrows the swarm to peers
that obfuscate; `disable` offers plaintext first and never requires obfuscation, though the library still falls back
to an obfuscated handshake when a peer will not talk plaintext. Obfuscation hides the protocol from a passive
classifier, not from the peer: got's artifacts are signed and public either way, so this is traffic shaping, not
access control. The flag exists on `publish`, `serve`, `seed`, `clone` and `pull`, the daemon stores it in
`daemon.json` as policy, and the daemon's status reports the posture in force as `encryption: MODE` (the field is
`"encryption"` in `--json`), which is the resolved mode rather than the operator's request. A mistyped mode is a
usage error naming the three accepted words, never a silent fallback to the default.

While a publisher or cache seeder runs, `upload` lines contain `<info-hash> <bytes>` and report growing verified
upload totals. Their number and timing depend on peer activity. A clone prints `Cloning into …` with either the
explicit destination or the verified snapshot's signed source directory name. A pull reports `from`, `to`, `ref`,
and its fast-forward/merge result, or `Already up to date.` Resolve prints `beacon`, `sequence`, `digest`, `head`,
`cached`, refs, and artifacts; `cached true` identifies a verified local answer, not a fresh network response
(such as a non-DHT locator, availability fallback, or `--allow-stale` rollback opt-in — availability fallback and
rollback opt-in print distinct stderr warnings, while default beacon rollback exits non-zero without a snapshot).

Publish and serve print `preparing publication` followed by the actual current phase, such as `resolving trackers`,
`packing repository`, `verifying staged chunks`, or `writing signed pointer`. Clone prints `preparing clone`, the
real resolution phases, `downloading artifact` with changing bytes and active-peer counts, then `verified artifact` and
`clone complete`. Cached artifacts report their verified reuse without fabricated network counters. Tracker-list
downloads report received bytes. These stderr lines appear as work starts, are not errors or final results, and need
no `-v` flag.

## Focused guides

- [Create a new repository](quickstart/new-repository.md)
- [Publish an existing Git repository](quickstart/existing-git.md)
- [Clone and update](quickstart/consumer.md)
- [Authenticated push](quickstart/push.md)
- [Publishing, discovery, and seeding](seeding.md)
- [Relay exits and public relay discovery](relay.md)
- [Hybrid BitTorrent publications](bittorrent-v2.md)
- [Plain Git interoperability](git.md)
- [Troubleshooting](troubleshooting.md)
