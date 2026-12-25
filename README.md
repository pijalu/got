<p><img src="assets/raven.svg" width="96" height="84" alt="got raven messenger logo"></p>

# `got` — Git Over Torrent

**Your repository, without a server.** `got` publishes a Git repository once and lets everyone
clone it from each other over BitTorrent instead of from one host. What a consumer downloads is
not trusted because of where it came from: the publisher signs a snapshot with ML-DSA-87, and
every clone verifies that signature, the chunk checksums and a full Git integrity check before a
single object reaches your working copy.

You get a mirror that keeps working when the origin, the DNS name or the hosting provider does
not — as long as someone, anywhere, still seeds.

- **One repository, one beacon.** A beacon is the stable, unique, public `got1…` key that
  identifies the repository. Clone and follow by that key; `got publish`, `got serve`, and `got seed`
  provide its signed snapshots over BitTorrent. The beacon is not the private signing key.
- **Read-only swarm, keyed writes.** Anonymous peers can only read. A push publishes through the
  daemon that holds the repository's signing key (`got push`, or `git push` to a `got::` remote) —
  the same torrents, the same signatures, no server, no forge.
- **Public by design.** Torrents carry no access control and expose peer addresses. Publish
  public repositories only.
- **No server in the path.** No index, account, official seeder, or tracker is required. Public
  trackers are on by default, refreshed daily with cached and embedded fallbacks; use `--tracker`
  or `--tracker-list` for a specific set, and `--no-tracker` to opt out without disabling DHT.

Project site: <https://pijalu.github.io/got/>

`got` is the main CLI; `git-remote-got` is the helper for Git-backed `got clone`, `got push`, and
plain Git operations on `got::` remotes. Got-only workflows and clones without Git need only `got`;
plain Git needs Git and `git-remote-got`, not the `got` CLI. The optional `got-relay` addon gives a
blocked publisher a public packet exit that runs public by default and demands a key only when it is
private; the publisher's leg is encrypted by a handshake key, the relay stores no repository data,
and consumers never install or configure it. A full remote Got daemon is the different,
persistent-seedbox option.
BitTorrent v1 remains the publication default. `got publish --torrent-version=hybrid` adds full v2
SHA-256 identities while retaining v1 compatibility; consumers keep the same beacon and need no new
flags. See [Hybrid BitTorrent publications](docs/bittorrent-v2.md). Set `GOT_NO_GIT=1` to force got's
built-in paths and forbid canonical Git subprocesses even when Git is installed. See
[Install](docs/install.md) for the
workflow matrix and recommended matching-version installation.

## Quick start

<p class="assembly-sheet"><img src="assets/quickstart-assembly.png" width="1920" height="819" alt="Assembly sheet: 1 install the tools, 2 have a repository, 3 share one beacon, 4 clone from peers"></p>

Four steps: install, add a repository, share one beacon, clone it. The
[focused quickstart](docs/quickstart.md) walks them with the commands; all ordinary commands
below run in the current checkout, because got discovers it just as Git does. Publish
**public content only**.

### Publisher quickstart

Starting a new project needs `got`, but not a `git` executable:

```console
$ mkdir demo
$ cd demo
$ got init
$ printf '# My public project\n' > README.md
$ got add README.md
$ got commit -m "first commit"
$ got publish
```

<!-- GOT_TERMINAL:publisher-publish -->
<div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish sequence 1 and print its beacon</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">preparing publication</span>
<span class="terminal-line terminal-output">resolving trackers</span>
<span class="terminal-line terminal-output">reading repository refs</span>
<span class="terminal-line terminal-output">packing repository</span>
<span class="terminal-line terminal-output">verifying staged chunks</span>
<span class="terminal-line terminal-output">signing snapshot</span>
<span class="terminal-line terminal-output">staging snapshot</span>
<span class="terminal-line terminal-output">starting seeder</span>
<span class="terminal-line terminal-output">writing signed pointer</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
<span class="terminal-line terminal-output">reading daemon seed addresses</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:ARjsC4z66rk-cSd-ffKzhnuw5SSFjYTbNyKzaiJp28G_e2KNPKwZ1UsbmbDe9yuJDWBs6IF8H_AbMf9Jgw_9gImLb7sskTQLyUJ7e_o2CptmATMCdvWNLHLgr4PDRo0Aipsq-XbHAgYqAhgRLAvSADmCQMmuIS-r7x0EwKgAie8d</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:330276f58d2c72e0af83c3468d008a9b2af976c7&amp;dn=got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json&amp;xl=10459&amp;x.pe=[2001:db8::1]:61213&amp;x.pe=192.168.0.137:61213&amp;tr=http%3A%2F%2F127.0.0.1%3A61210%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:61213 192.168.0.137:61213]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:61210/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Leave `got publish` running while the first consumer clones. It signs sequence 1, writes
`.git/got/pointer.json`, prints one **`beacon got1…`** line, and seeds in the foreground. The beacon
is the stable, unique public key identifying this repository—not its private key, a peer address, or
its DHT announcement. Ctrl-C hands availability to the automatically started daemon. Send the complete
beacon line to a new consumer; they copy the untruncated key without the word `beacon`. The registered
daemon automatically publishes later commits, branches, and tags; a `--no-daemon` foreground publisher
does so while it remains running. Never share `.git/got/keys/` or daemon credentials.

The other publication fields are an immutable `packed gotp1:…` pin, total/new/reused `chunks`, the snapshot
`infohash` and `magnet`, a local `pointer`, and advertised `seeders`/`tracker` hints. While peers fetch,
`upload <info-hash> <bytes>` lines report growing verified upload totals. The
[command reference](docs/reference.md#normal-output-and-slow-work-activity) explains every result field.

For an existing checkout, got adds publication state without replacing Git history, refs, remotes,
config, or the worktree. By default `got init` also auto-starts (or reuses) the local daemon and
registers the repository's git dir with it — the daemon listens for swarm peers per its network
defaults — while `--no-daemon` (or `--daemon off`) skips all daemon contact and registration:

```console
$ cd existing-checkout
$ got init
$ printf '\nPublic release notes.\n' >> README.md
$ git add .
$ git commit -m "prepare public release"
$ got publish
```

See [Create a new repository](docs/quickstart/new-repository.md) or
[Publish an existing Git repository](docs/quickstart/existing-git.md) for the focused procedures.

### Consumer quickstart

Copy the `got1…` beacon from the publisher's complete beacon line. As with Git, the destination is
optional; got resolves the newest signed snapshot and uses the publisher's source directory name:

```console
$ got clone 'got1…'
$ cd publisher # use the source directory printed by clone
$ got remote
$ got pull
```

That same key remains the origin: `got pull` and ordinary Git fetches resolve the newest publication
through the DHT. Add a related source with `got remote add upstream got::got1…`; `got pull upstream`
integrates it and `git fetch upstream` only updates its separate remote-tracking refs. Collaboration is
pull-based: pull the other beacon, `--merge` or rebase, publish under your own beacon — only the new
chunks are published, because chunk boundaries derive from the objects themselves. The
[walkthrough](docs/concepts.md#collaborating-through-pull) shows the exchange end to end. Use the separate
`packed gotp1:…` line only when deliberately pinning one publication or transferring offline with peer hints.

<!-- GOT_TERMINAL:consumer-clone -->
<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata a0fb16093c248b23c2eb74dbbce30f5f0cd64104</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The first checkout is the pinned signed publication. Its `follow:` origin lets later pulls discover
newer sequences and fall back to the pin. A consumer receives no publisher private key and cannot
push over that identity.

After local commits, a divergent pull records the new origin tip without discarding work. Run
`got rebase`, or `got pull --merge` to retain both histories. Monitor availability with
`got daemon status`, `got daemon statistics`, `got daemon jobs list`, and `got cache info`.
`got seed` explicitly serves the whole verified cache; Ctrl-C hands it to the daemon. See
[Clone and update](docs/quickstart/consumer.md) and [Troubleshooting](docs/troubleshooting.md).

### Push, recovery, and advanced controls

`got push origin main` is an optional keyed-publisher workflow, not a requirement for publication.
It needs the writable publisher daemon holding the key and canonical Git 2.40+ on that daemon host
(for `receive-pack` plumbing). On the client, `got push` needs no Git: without `git` on `PATH` it uses
its built-in receive-pack engine; with canonical Git 2.40+ installed it drives `git push` through
`git-remote-got`. Plain `git push` to a `got::` remote always needs Git 2.40+ and the helper on the client.
Follow the [authenticated push guide](docs/quickstart/push.md). A consumer without that key receives
a read-only refusal; running `got init` there creates a separate fork identity while preserving the
upstream `origin`. The consumer can commit and publish under its new beacon without the upstream
private key. See the [recorded fork and named-source workflow](docs/quickstart/consumer.md).

To operate on a checkout from another directory, pass its path with `--repo`, for example
`got publish --repo /path/to/checkout`. Commits use `user.name` and `user.email` from environment,
repository-local, or global Git config. `got init --user "Your Name <you@example.com>"` writes a
repository-local identity override; `got commit --author "Your Name <you@example.com>"` overrides one
commit.

Run `got serve` in the publisher checkout to re-seed recorded publications without minting a new
sequence. `got daemon stop` deliberately stops daemon seeding. Explicit repository, pointer,
listener, discovery, tracker, and daemon overrides belong to the
[publishing guide](docs/seeding.md) and [command reference](docs/reference.md), not the ordinary path.
If inbound connections are blocked, configure the publisher with `--relay HOST:PORT`, adding
`--relay-key-file PATH` only when that relay is private (and optionally `--relay-cert-pin HEX` to pin
the relay's TLS certificate SHA-256 against active man-in-the-middle impersonation); direct public
seeding remains the default. Alternatively, `--relay-auto` (or `GOT_RELAY_AUTO`, off by default) on
the publisher (`daemon start` or foreground `publish`/`serve`/`seed`) opts in to public keyless relays
announced on Got's DHT relay directory while no public direct address is proven — never on consumers.
Limit: those auto-discovered relays are unpinned and require the DHT, so prefer `--relay` with
`--relay-cert-pin` when you need to pin a known relay; see
[Discover public relays automatically with `--relay-auto`](docs/relay.md#discover-public-relays-automatically-with---relay-auto-publisher-opt-in).
Alternatively, a remote daemon
can retain and reseed its own verified copy. The [relay and seedbox guide](docs/relay.md) explains the
boundary: the relay forwards packets and stores nothing, while the remote daemon stores verified data.

## Diagnostics and verbosity

Fast successful commands stay quiet apart from their normal results. A slower publish or serve prints
the real phase it is in, one stderr line per step — `preparing publication`, `resolving trackers`,
`packing repository`, `verifying staged chunks`, `publication ready` — and a clone prints `preparing
clone`, `downloading artifact <name> (<bytes>/<total>) peers=<n>` while pieces arrive, `verifying
artifact <name>`, and `clone complete`. Phase lines print as each step starts; repeated transfer updates
are throttled to one every 200 ms. None of these lines is an error or replaces the final result. Add `-v` before
any command for additional connection, transfer, and daemon-start activity; `-vv` adds endpoints, readiness, PIDs,
and snapshot metadata; `-vvv` adds trace detail. `--verbose` is repeatable and equivalent to `-v`:

```console
$ got -v daemon start
$ got -vv daemon status
$ got -vvv clone 'gotp1:…'
```

Detached daemons and Git helpers inherit the selected level. Diagnostics go to stderr and must not
contain passwords, authorization headers, Basic credentials, or private keys. `GOT_DEBUG=1` remains
available for library debug logging when no explicit level is selected. See the
[diagnostic reference](docs/reference.md#diagnostic-verbosity) and
[troubleshooting guide](docs/troubleshooting.md).

## Five things worth knowing

1. **A key commitment is the identity.** `got init` creates an ML-DSA-87 authentication key and a
   separate Ed25519 BEP-44 discovery key (one 132-character `got1…` name per repository). Lose the
   key pair and consumers treat the project as a different repository; never commit it. Snapshot
   format 2 (RFC 8785 JCS canonical bytes) always requires ML-DSA-87; there is no legacy
   repository-authentication mode.
2. **Content, not copies.** A publication is split into Git pack **chunks** named after the
   SHA-256 of their bytes. Within the same Git engine and chunk layout, identical objects produce
   the same chunk torrent, so a fork publishes only the chunks it added and a peer holding only
   the upstream's chunks helps its clone. Pack bytes are deterministic per engine, not across
   engines: canonical `git` and built-in `go-git` pack bytes differ, so cross-engine forks re-pack
   and share upstream chunks only when packed with the same engine.
3. **Freshness is a number, with three failure classes.** Each publication signs a snapshot with
   a `sequence` — timestamps never decide anything. Integrity failures (equivocation, unsigned
   items, bad signatures or key commitments, equal-sequence different-digest conflicts) are always
   fatal. A beacon naming a sequence lower than this client already verified is refused with a
   non-zero exit by default (`--allow-stale` opts into the verified cache and never bypasses
   integrity). DHT unavailability or eclipse falls back to the last verified cache as "stale but
   authentic" with a warning. Details: [Freshness policy](docs/concepts.md#freshness-policy).
4. **One stable beacon, with explicit pins when needed.** The 132-character `got1…` beacon is
   the normal handoff and follows the newest publication through its DHT announcement. A packed
   `gotp1:…`
   link pins one sequence with peer hints; pointer, magnet, and `.torrent` forms cover local and
   BitTorrent-native handoffs. Other locators are hints; the beacon pins repository identity and the
   signature decides what is accepted.
5. **Git is optional.** `got` is an all-in-one client: `init`, `add`, `commit`, `log`, `diff`,
   `branch`, `merge`, `rebase`, `tag`, `publish`, `clone`, `pull`, `daemon` work with **no `git`
   binary on `PATH`**. When git is installed, `got` uses it as the authoritative engine. For a
   push, the receiving publisher daemon host always needs canonical Git 2.40+ for its receive-pack
   plumbing, while on the client `got push` drives `git push` when canonical Git is installed and
   falls back to its built-in receive-pack client when it is not.

## Install

See the [focused installation guide](docs/install.md) for releases, verification, and next steps.
Install the latest prebuilt suite on macOS/Linux:

```console
$ curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh | bash
```

On Windows PowerShell:

```console
PS> irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 | iex
```

Both installers verify the release archive against `SHA256SUMS` and install `got`, `git-remote-got`,
and `got-relay` for the current user. Those one-liners fetch the mutable `main` branch script while
installing a release, so they carry version skew risk; to pin both script and binary to the same tag
and review before running:

```console
$ TAG=v0.1.145
$ curl -fsSLO "https://raw.githubusercontent.com/pijalu/got/$TAG/install.sh"
$ less install.sh
$ GOT_VERSION="$TAG" bash install.sh
```

On Windows PowerShell (pinning the script URL and `GOT_VERSION`, or passing `-Version $Tag` when running
the downloaded file directly):

```console
PS> $Tag = "v0.1.145"
PS> Invoke-WebRequest -Uri "https://raw.githubusercontent.com/pijalu/got/$Tag/install.ps1" -OutFile "install.ps1"
PS> Get-Content .\install.ps1
PS> $env:GOT_VERSION = $Tag
PS> powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1
```

`SHA256SUMS` alone is not an independent signature because it is hosted next to the binaries. Releases
that include build provenance also attest every archive digest listed in `SHA256SUMS` via SLSA / Sigstore
keyless OIDC. Verify a downloaded archive independently with GitHub CLI (`gh auth login` first, network
to GitHub and Sigstore required; installers themselves keep working offline against `SHA256SUMS`),
run `gh attestation verify got-vX.Y.Z-darwin-arm64.tar.gz --repo pijalu/got` on macOS/Linux or
`gh attestation verify got-vX.Y.Z-windows-amd64.zip --repo pijalu/got` on Windows PowerShell against
the downloaded archive.
The guide covers install locations, pinned versions, provenance verification, and PATH behavior.

Installing from source requires **Go 1.27 or newer** for ML-DSA-87 signing and TLS. Apple platforms
require **macOS 13 or newer**. The `got` binary does not need Git for ordinary workflows, but the
test suite and plain-Git interop (`git clone got::…` canonical, `git clone got://…` alias) require **Git 2.40 or newer**.

```console
$ go install github.com/pijalu/got/cmd/got@latest
$ go install github.com/pijalu/got/cmd/git-remote-got@latest
```

`got clone` falls back to its built-in verified checkout when `git-remote-got` is missing or cannot
start. Git-backed `got push` still needs the helper; plain Git commands need only the helper, not the
`got` CLI. Keep both Got binaries at the same version; the helper reuses only a compatible existing local
daemon and otherwise keeps its own transfer peer alive for the connection. Relay operators can install
only the optional addon with `go install github.com/pijalu/got/cmd/got-relay@latest`; release archives
also contain it.

<!-- GOT_TERMINAL:publisher-version -->
<div class="terminal" data-terminal-id="publisher-version" data-expected-status="0"><div class="terminal-meta"><span><strong>Print the got version</strong> · <code>publisher-version</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-version">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-version"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got version</span></span>
<span class="terminal-line terminal-output">got v0.1.135-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

## Everyday commands

| you want to… | command |
| --- | --- |
| start a repository (and its signing key pair) | `got init` (uses your Git identity; `--user` is an optional local override; auto-starts and registers with the local daemon unless `--no-daemon`) |
| work as usual | `got add .` · `got commit -m "msg"` · `got status` · `got log --oneline` · `got diff` |
| branch, merge, tag, remotes | `got branch topic` · `got checkout topic` · `got merge topic` · `got tag -m "release" v1` · `got remote add origin URL` |
| publish and automatically follow source changes | `got publish` (then the registered daemon keeps publishing; `--no-daemon` watches in the foreground) |
| publish with v1 plus full v2 identities | `got publish --torrent-version=hybrid` (default `v1`; v2-only publication is refused) |
| hand the publication over as a file | `got publish --pointer pointer.json --torrent repo.torrent` |
| re-seed every recorded publication | `got serve` |
| serve everything this cache holds | `got seed` |
| keep seeding after ctrl-c | the daemon does it — check with `got daemon status` · `got daemon statistics`, stop with `got daemon stop`, run one explicitly with `got daemon start` |
| give a blocked publisher a public exit | `got daemon start --relay HOST:PORT` (add `--relay-key-file PATH` only for a private relay, `--relay-cert-pin HEX` to pin its TLS certificate); no relay credential or flag on consumers |
| auto-discover a public exit when direct reachability is unproven | `got daemon start --relay-auto` (or `GOT_RELAY_AUTO=1`; publisher-only opt-in, DHT required, unpinned public relays — use `--relay` + `--relay-cert-pin` for a pinned relay); never on consumers |
| keep a persistent community seedbox | Run a full remote Got daemon and submit a verified remote clone/pull; this is not `got-relay` |
| push a commit into the swarm | `got push origin main` (drives `git push` when Git is installed, built-in receive-pack client otherwise; the publisher's daemon holding the key runs canonical Git receive-pack) |
| share it with someone | send the stable `beacon got1…` line; use `packed gotp1:…` only for an immutable/offline pin |
| clone from a key, link, pointer, or torrent file | `got clone got1…` · `got clone gotp1:…` · `got clone --pointer p.json` · `got clone 'magnet:?xt=…'` · `got clone --torrent repo.torrent` (append a directory to override the inferred destination) |
| update a clone | `got pull` (in the clone; add `--merge` when it diverged, or `got rebase`) · `git pull` when git is installed |
| check what a locator would give you | `got resolve --pointer p.json` · `got resolve --packed gotp1:…` · `got resolve --torrent repo.torrent` |
| see what the cache holds, and bound it | `got cache info` · `got cache prune --keep 2` (add `--dry-run` first) |
| read the manual | `got help`, `got help commit` |

Notes that save an afternoon: flags are Go-style, so it is `got commit -a -m "msg"`, never
`-am`; `got merge` fast-forwards when it can, otherwise it makes a merge commit (whole files only
— a path changed on both sides is refused); there is no `reset`, `stash` or
`cherry-pick`; and running any command from a subdirectory applies it to the
repository that contains it, as git does.

## Where to go next

The README stops at "it works, here is how to drive it". Everything else has its own document:

| You want to… | Read |
| --- | --- |
| understand how it works before trusting it | [`docs/concepts.md`](docs/concepts.md) — snapshots, chunks, cache layout, verification order, security model |
| publish, re-seed, share and troubleshoot | [`docs/seeding.md`](docs/seeding.md) — the publisher guide, every command and error |
| choose v1 or hybrid BitTorrent publication | [`docs/bittorrent-v2.md`](docs/bittorrent-v2.md) — explicit selection, dual magnets, fallback, relay routes, seedboxes and evidence limits |
| keep a seed alive after you close the terminal | [`docs/seeding.md`](docs/seeding.md) — the daemon, its registry and jobs, remote daemons, authenticated push |
| run a stateless public exit or persistent remote seedbox | [`docs/relay.md`](docs/relay.md) — three availability roles, setup, federation, security and reachability limits |
| use the protocol with plain `git` | [`docs/git.md`](docs/git.md) — `git-remote-got`, `got::` URLs, `git clone/fetch/pull`, pushing through the daemon, env vars |
| know why there is no server and what that costs | [`docs/decentralization.md`](docs/decentralization.md) — identity, discovery, threat model, offline behaviour |
| run it on macOS, Linux or Windows | [`docs/platforms.md`](docs/platforms.md) — per-target test status and platform-specific code |
| judge whether it is ready for work you depend on | [`docs/production-readiness.md`](docs/production-readiness.md) — what holds today, and what is not proven |
| drive `got` from an AI agent | `skills/got/SKILL.md` — a ready-made agent skill |
| change the code | `AGENTS.md` + [`docs/decisions.md`](docs/decisions.md) — ground rules, normative decisions and their reasons |
| check the dependency licenses | [`docs/licensing.md`](docs/licensing.md) — audit of every compiled module |

## Status and limits

Pre-1.0 but honest: the whole vertical slice is implemented and tested end to end
against real `git`. These limits are deliberate scope, not bugs:

- **Read-only swarm; writes are keyed, not anonymous.** Peers without the signing key can only
  read. `got push`/`git push` into a `got::` remote publishes the next sequence through the daemon
  that holds the key (canonical Git 2.40+ always required on that daemon host; `git push` also needs
  Git 2.40+ on the client, whereas `got push` works without client Git via its built-in engine);
  with no daemon, it refuses with an explicit error.
- **SHA-1 repositories only.** SHA-256 repositories are refused at init and at publish.
- **Networking works, and the proof has widened.** `got` listens on every interface by default,
  advertises a routable address (a bound host, the host's outbound address, or the router's
  external address over UPnP, PCP, or NAT-PMP) and discovers peers through the DHT. Four things are
  now measured rather than asserted: a clone that crosses a real NAT through a forwarded port
  (`make e2e-nat`), a publisher behind a NAT becoming reachable through its own UPnP mapping with
  the consumer holding nothing but a share string (same target), a mainstream third-party
  BitTorrent client fetching a publication byte for byte (`make e2e-interop`), and three seeders
  serving two dozen concurrent consumers without exceeding their peer cap (`make e2e`). The NAT,
  UPnP, and interop proofs run in CI on every pull request and push to `main` in the
  `network proofs (docker)` job (`ubuntu-latest`), which runs `make e2e-nat` and `make e2e-interop`
  with container images defaulting to a public ECR Docker Hub mirror; the three-seeder swarm proof
  runs in the `e2e` jobs (`make e2e` on `ubuntu-latest` and `macos-latest`). What is still **not
  proven**: real internet scale, carrier-grade or symmetric NATs, and clients that speak only
  magnet/DHT. See [`docs/platforms.md`](docs/platforms.md) for the transcripts and the exact
  boundary.
- **Nothing is private.** Publishing exposes peer addresses; there is no access control.
- **Refused loudly, never half-published:** shallow or partial repositories, alternates, symlinks
  inside artifacts, committed Git LFS pointer blobs, oversized metainfo. LFS payloads live outside
  Git and are never transferred by `got`; by default `got publish` refuses repositories containing
  committed LFS pointer blobs (naming their paths) unless you explicitly pass
  `--allow-lfs-pointers`, which prints a warning on stderr and publishes pointer stubs only —
  clones then contain pointer files, not LFS payloads.

[`docs/production-readiness.md`](docs/production-readiness.md) states the support boundaries: what
holds today and what is not proven, so you can judge whether a deployment can depend on it.

## Platform support

`got` and `git-remote-got` build and run on **macOS 13+, Linux and Windows** (amd64 + arm64); `make
check` cross-compiles all six targets and the Windows job runs natively in CI. Details, including
the two behaviours behind build tags and the per-target test matrix:
[`docs/platforms.md`](docs/platforms.md).

## Contributing

Read `AGENTS.md` first, then:

```console
$ make tools    # pinned lint toolchain (staticcheck, gocognit, gocyclo, actionlint, buf, protoc plugins, Hugo)
$ make check    # vet + lint + license + test + release-tag-test + cross + terminals-check + site
$ make e2e      # clone/fetch/pull against real git over torrent
$ make site     # render every document and crawl the local GitHub Pages artifact
```

Both `make check` and `make e2e` must be green before a commit is proposed. `lint` inside `make check`
runs `loc` (file-size budget), `staticcheck` (default and `e2e` tags), `gocognit -over 15 -exact-recursion`,
`gocyclo -over 12`, and pinned `actionlint` (workflow syntax plus shellcheck on embedded shell).

CI (`.github/workflows/ci.yml`) runs those gates per platform, not identical `make` commands everywhere:

- `check (ubuntu-latest)` and `check (macos-latest)` run `make tools` and `make check`.
- `e2e (ubuntu-latest)` and `e2e (macos-latest)` run `make e2e`.
- `network proofs (docker)` on `ubuntu-latest` runs `make e2e-nat` and `make e2e-interop`.
- `windows (build, vet, staticcheck, unit tests)` on `windows-latest` does not use GNU make; it runs
  PowerShell `go build ./...`, `go vet` (default and `e2e` tags), pinned `staticcheck` (default and
  `e2e` tags), and `go test ./... -count=1` with short temp paths.

Complexity and file size are enforced, every Go file needs an SPDX header, and dependency changes
require updating [`docs/licensing.md`](docs/licensing.md) in the same commit.

## License

Copyright (C) 2026 Pierre Poissinger. `got` is free software under the
**GNU General Public License, version 3 or later** (`GPL-3.0-or-later`) — see [`LICENSE`](LICENSE)
and the dependency audit in [`docs/licensing.md`](docs/licensing.md). Distributed in the hope that
it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY
or FITNESS FOR A PARTICULAR PURPOSE.
