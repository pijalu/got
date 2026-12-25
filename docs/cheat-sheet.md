<p class="cheat-sheet-brand"><img src="../assets/raven.svg" width="72" height="63" alt="got raven mascot"> <strong>got</strong> — Git Over Torrent · the cheat sheet</p>

The essential `got` commands on one page. Publish **public repositories only** — torrents expose
peer addresses and have no access control. Print this page (Ctrl/Cmd+P) for a paper copy.

## Install and check

| Command | What it does |
| --- | --- |
| `go install github.com/pijalu/got/cmd/got@latest` | Install `got` without a checkout. |
| `make build && make install` | From a checkout: build and install `got` **and** `git-remote-got`. |
| `got version` | Print the build version. |
| `got help` / `got help COMMAND` | Every command, or one command with all flags. |

Git ≥ 2.40 is needed for plain-git interop and on the publisher daemon host receiving pushes; `got push` itself runs without Git on the client via its built-in engine.

## Create and publish

| Command | What it does |
| --- | --- |
| `got init --user "You <you@example.com>"` | Create the repository, its signing keys, and the stable `got1…` beacon. |
| `got init` | Add got to an **existing** Git checkout without touching its history. |
| `got add .` | Stage changes. |
| `got commit -m "message"` | Commit (`--amend`, `-a`, `--author "N <E>"` work too). |
| `got status` | What differs from HEAD. |
| `got publish` | Sign and seed the next snapshot; prints the `beacon got1…` line to send. |
| `got publish --torrent repo.torrent` | Also write a `.torrent` file for file-based sharing. |
| `got publish --allow-lfs-pointers` | Publish Git LFS pointer stubs explicitly (default refuses them); warns on stderr, clones get pointer files not LFS payloads. |

Keep `<git-dir>/got/keys/` private and backed up. Losing it makes the project a different repository.

## Share

| Send | When |
| --- | --- |
| the `beacon got1…` line | The normal handoff — clones the newest publication and follows updates. |
| the `packed gotp1:…` line | Pin one exact sequence, or hand off offline with peer hints. |
| the `magnet:` line | A link BitTorrent-minded readers recognise. |
| the pointer file | CI, scripts, or the same machine (paths are machine-local). |
| the `.torrent` file | A file travels where a message cannot. |

## Clone and update

| Command | What it does |
| --- | --- |
| `got clone 'got1…'` | Clone from the beacon; destination name inferred. |
| `got clone 'got1…' my-dir` | Clone with an explicit destination. |
| `got pull` | Update to the newest snapshot (`Already up to date.` = nothing new). |
| `got pull --merge` | Reconcile divergence with a merge commit. |
| `got rebase` | Replay your commits onto the snapshot's tip. |
| `got pull --follow` | Follow the newest publication from a pinned locator once. |

## Forks and named sources

| Command | What it does |
| --- | --- |
| `got init` *(in a read-only clone)* | Create your own beacon — an independent fork. |
| `got publish` *(there)* | Publish the fork under its new beacon. |
| `got remote add NAME got::got1…` | Retain another beacon as a named source. |
| `got pull NAME` | Integrate that source into your branch. |
| `got remote set-url NAME got::got1…` | Replace a retained locator. |
| `got remote remove NAME` | Forget a retained source. |

## Daemon and seeding

| Command | What it does |
| --- | --- |
| `got daemon status` | Is the background seeder running, and where is it listening? |
| `got daemon statistics` | What each repository is serving: snapshot/chunk mounts, health, peers, verified totals, and discovery gauges. |
| `got daemon repo add /path/.git` | Register a repository (or cache root) for permanent seeding. |
| `got daemon repo list` / `rescan` | What is registered / re-check it. |
| `got daemon jobs list` | Work in flight. |
| `got daemon limits` | Show the bandwidth caps in force; add `--max-upload RATE` (or any cap flag) to change them on a running daemon, or `--repository BEACON` to cap one repository alone. |
| `got daemon start --max-upload 500k --alt-speed-start 22:00 --alt-speed-end 06:00 --alt-speed-upload 64k` | Cap the daemon's seeding, with the caps reduced overnight. |
| `got daemon start --foreground` | Run under a service manager or in a terminal. |
| `got daemon stop` | Stop it. |
| `got serve --pointer .git/got/pointer.json` | Re-seed every recorded publication in the foreground. |
| `got seed --cache ~/.cache/got` | Serve and announce everything a client cache holds. |
| `got daemon start --super-seed` | Upload each piece about once instead of once per consumer (BEP 16; off by default, slower in a small swarm). |
| `got daemon start --webseed-listen 203.0.113.5:8080` | Serve staged artifacts over HTTP so a consumer needs only the origin, not the swarm (off by default; explicit host required, reads obey `GOT_MAX_UPLOAD`). |
| `got daemon start --metrics-listen 9719` | Serve a Prometheus text-format scrape endpoint at `/metrics` with the seeding and transfer counters and per-torrent piece progress (off by default; a bare port binds loopback, wildcards refused). |
| `got daemon start --blocklist /etc/got/blocklist.txt` | Refuse to dial or accept any address in the file: one per line as an address, a CIDR range, or a PeerGuardian `label:first-last` line (off by default; a malformed file refuses the start). |
| `got daemon start --relay HOST:PORT` / `got daemon start --relay-auto` | Route publisher traffic through a named `got-relay` (add `--relay-cert-pin HEX` to pin its TLS certificate, `--relay-key-file PATH` for a private relay), or opt in to unpinned public keyless relays from the DHT relay directory while no public direct edge is proven (`--relay-auto` is off by default, requires the DHT, publisher-only, and mutually exclusive with `--relay`). |

Closing the terminal does not stop daemon seeding; `got publish` returns after the verified daemon handoff.

## Cache and inspection

| Command | What it does |
| --- | --- |
| `got cache info` | What the verified cache holds. |
| `got cache prune --keep 2` | Keep the newest N snapshots (stop the daemon first; see below). |
| `got cache prune --dry-run` | Show what would go. |
| `got resolve --pointer .git/got/pointer.json` | Verify and print a publication exactly as a consumer sees it. |
| `got info --pointer .git/got/pointer.json` | The beacon report: what it is (head, refs, artifacts) and whether it is alive (seeders/leechers). |
| `got log --oneline` / `got diff` / `got show` | Inspect history — all without Git installed. |

## Push (advanced)

| Command | What it does |
| --- | --- |
| `git remote set-url origin 'got::<pointer>.json'` | Point the push remote at the publisher's pointer (once). |
| `got push origin main` | Commit through the daemon: it verifies, signs the next sequence, seeds. |

Needs the daemon holding the signing key and Git ≥ 2.40 on that daemon host; `got push` runs without client Git via its built-in engine (plain `git push` to `got::` needs Git ≥ 2.40 and `git-remote-got` on the client). Refusals and remedies:
[push guide](quickstart/push.md).

## Environment variables

| Variable | Effect |
| --- | --- |
| `GOT_CACHE` | Cache directory (default `~/.cache/got`). |
| `GOT_NO_GIT=1` | Forbid canonical Git subprocesses; force the built-in engine and clone/push paths. |
| `GOT_NO_DAEMON=1` | Run one command without starting or contacting the daemon. |
| `GOT_DAEMON_STATE_DIR` | Isolate a second daemon profile. |
| `GOT_DHT=off` / `--offline` | Disable discovery (hints and trackers still work). |
| `GOT_DHT_BOOTSTRAP` | Use a private DHT bootstrap node. |
| `GOT_RELAY` / `GOT_RELAY_KEY_FILE` / `GOT_RELAY_CERT_PIN` | Named publisher relay endpoint, private-relay key path, and optional TLS certificate pin (publisher-only). |
| `GOT_RELAY_AUTO` | Publisher-only opt-in (`1`/`true`/`yes`/`on`) to unpinned DHT-directory public relays while no public direct edge is proven; unset/off. On foreground runs set `GOT_RELAY_AUTO=0` to override a truthy value. |
| `GOT_TRACKERS` / `GOT_TRACKER_LIST` / `GOT_NO_TRACKER` | Replace or disable the default public tracker list. |
| `GOT_CHUNK_BYTES` | Chunk target size (default 512k) — smaller updates vs. more torrents. |
| `GOT_MAX_UPLOAD` / `GOT_MAX_PEERS` / `GOT_MAX_TOTAL_PEERS` | Cap a seeder's bandwidth, its per-torrent peer slots, and the peer slots of the whole process. |
| `GOT_PEERS` | Default peer hints for fetches. |
| `GOT_WEBSEED` | HTTP(S) origins to fetch verified pieces from as well (`--webseed`); the swarm stays the other path, and a metainfo's own `url-list` is never dialled. |
| `GOT_SUPER_SEED=1` | Make `daemon start` a BEP 16 initial seeder: each piece uploaded about once; a one-seeder-swarm optimization, slower with few peers. |
| `GOT_BLOCKLIST` | Address/range file `daemon start` refuses to dial or accept (`--blocklist`); unset, and an empty value clears a saved blocklist. |
| `GOT_METRICS_LISTEN` | Bind the Prometheus text-format scrape endpoint (`--metrics-listen`): a port or `:port` binds loopback and a wildcard is refused; unset leaves it off, and an empty value clears a saved endpoint. |
| `GOT_ENCRYPTION` | Header obfuscation posture (`--encryption`): `prefer` (default), `require`, or `disable`, for `publish`, `serve`, `seed`, `clone`, `pull` and the daemon. |
| `GOT_DEBUG=1` | Verbose output, including the torrent libraries. |

## If something fails

| Symptom | Fix |
| --- | --- |
| `Repository is not initialised for publishing; initializing automatically.` | Normal first publish/serve in an existing Git repository; no prompt or action is needed. |
| `unsupported git object format: "sha256"` | SHA-256 repositories are out of scope; use SHA-1. |
| `publish refused: repository contains Git LFS pointer blobs` | Fetch LFS outside got, or run `got publish --allow-lfs-pointers` to publish pointer stubs explicitly (stderr warning; clones get pointer files). |
| Only your own machine can clone | NAT: pass `--peer <public-host>:<port>` or forward the port. |
| `dht discovery is disabled …` | Set `GOT_DHT=on`, pass `--peer`, or use the `packed` line. |
| `remote is read-only …` | Push through the daemon that holds the signing key. |
| `git push needs a running daemon …` | `got daemon start` + `got daemon repo add <git-dir>`. |

Everything else: [Troubleshooting](troubleshooting.md) · publisher details:
[publishing guide](seeding.md) · consumer details: [clone and update](quickstart/consumer.md).
