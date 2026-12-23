# Advanced quick start: a daemon on a dedicated host

One always-on machine — a VPS, a spare box, a server you already rent — can hold your
publications and seed them for everyone while you keep working on any number of other
computers. Every machine you own drives that one daemon through an authenticated control
endpoint: TLS 1.3 with an ML-DSA-87 certificate, plus one Basic credential. Nothing is
exposed until you provision the material and name the listener.

The daemon on that host is a full verified peer. It resolves a publication, fetches the
torrents, verifies the signed snapshot, chunk digests, Git objects, refs, and HEAD, and then
keeps seeding that mirror after the command that submitted the work exits. It does not hold
your repository signing key, so it cannot publish as you.

On this page the dedicated machine is the **host** and the computer you sit at is **your
machine**.

## 1 · Install on the host

```console
$ curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh | bash
```

Run that on the host; it installs `got`, `git-remote-got`, and `got-relay` for the user and
prints the PATH guidance for that shell. [Install](../install.md) covers pinned versions,
destinations, and Windows.

## 2 · Provision the endpoint (on the host)

Two commands write the material the remote listener needs. Neither contacts a daemon. `cert` refuses
to overwrite an existing certificate or key; `user` defaults to `add`, which refuses an existing user:

```console
$ got daemon remote cert --cert /etc/got/remote.crt --key /etc/got/remote.key \
    --host seedbox.example --host 203.0.113.7
wrote ML-DSA-87 certificate /etc/got/remote.crt (hosts: seedbox.example, 203.0.113.7, valid 365 days)
wrote owner-only private key /etc/got/remote.key
serve it with --remote-tls-cert /etc/got/remote.crt --remote-tls-key /etc/got/remote.key
client trust: --remote-ca-file /etc/got/remote.crt (or GOT_REMOTE_CA)

$ got daemon remote user --file /etc/got/credentials.json --user mirror --admin
Password for mirror:
Repeat password for mirror:
added mirror (admin) to /etc/got/credentials.json
serve it with --remote-basic-file /etc/got/credentials.json
a running daemon using --remote-basic-file /etc/got/credentials.json reloads changes automatically (no restart needed)
```

- `--host` is every name and address a client dials: repeat it, or comma-separate several.
  A certificate issued for a DNS name does not verify a connection made to an address, so
  add the IP if your machines dial one. `--days N` changes the one-year lifetime.
- The certificate is self-signed and is its own trust anchor, so the clients pin that same
  PEM; there is no public CA in the path.
- `--user` reads the password without echo from a terminal, or as one stdin line when a
  protected file or secret store supplies it
  (`printf '%s\n' "$PW" | got daemon remote user --file /etc/got/credentials.json --user mirror`).
  There is no password flag, because flags are visible in the process table. The file keeps
  salted scrypt authenticators, never the password.
- `--admin` makes an administrator, who may register repositories, submit pull and publish
  jobs, change limits, and push. Without it, the record is an ordinary client: it may read
  status, statistics, limits, and the repository list, and list, show, cancel, and watch only
  jobs that exact account owns (another owner's job and an unknown job both report the same
  `no such job` refusal). An ordinary client cannot submit jobs or change node settings.

### Rotate, revoke, and re-enable users (no restart)

Run these on the host against the credential file the daemon serves. Each writes a fresh 0600 temp
file in the same directory, fsyncs it, and atomically renames it over the file (tightening an existing
0644 file to 0600, so concurrent readers never see partial JSON). A running daemon using that file as
`--remote-basic-file` reloads it on the next login automatically:

```console
$ got daemon remote user rotate --file /etc/got/credentials.json --user mirror
rotated password for mirror in /etc/got/credentials.json (enabled)
a running daemon using --remote-basic-file /etc/got/credentials.json reloads changes automatically (no restart needed)
$ got daemon remote user revoke --file /etc/got/credentials.json --user mirror
revoked mirror in /etc/got/credentials.json (disabled)
a running daemon using --remote-basic-file /etc/got/credentials.json reloads changes automatically (no restart needed)
$ got daemon remote user enable --file /etc/got/credentials.json --user mirror
enabled mirror in /etc/got/credentials.json
a running daemon using --remote-basic-file /etc/got/credentials.json reloads changes automatically (no restart needed)
```

- `add` (or no subcommand at all, as in step 2) adds a new user and refuses an existing name; `--admin`
  is accepted only with `add`. The name is `--user NAME` or positional `NAME` after the flags (for
  example `got daemon remote user rotate --file /etc/got/credentials.json mirror`).
- `rotate` reads the new password from the terminal or one stdin line (like `add`, never a flag),
  replaces the salted scrypt hash, re-enables the account (`enabled=true`), and keeps the user's
  existing admin role. It refuses a missing user or empty password and leaves the file unchanged.
- `revoke` sets `enabled=false` without deleting the record or changing its hash, so you can audit and
  later re-enable it; `enable` sets `enabled=true` with the existing password. Neither prompts for a
  password or accepts `--admin`.
- You never need `got daemon stop` or a restart after `add`, `rotate`, `revoke`, or `enable`. An
  invalid or missing file at startup still fails startup. After startup, if the file is deleted,
  unreadable, corrupt JSON, or has invalid scrypt parameters, the daemon fails **closed**: all remote
  logins with that file are refused (never falling back to previously cached credentials), an error
  is logged server-side once per broken file state without secrets, and the daemon and local IPC
  keep running until a valid file is restored.
- Keep the credential file and its directory writable only by the operator account. Scrypt parameters
  are validated on every load (`N` power of two in `[16384, 1048576]`, `R` in `[8, 32]`, `P` in
  `[1, 16]`, bounded salt and hash lengths) and KDF errors never panic; choosing malformed KDF
  parameters requires local write access to the credential file.

## 3 · Start the protected daemon (on the host)

```console
$ got daemon start --remote-listen 0.0.0.0:7073 \
    --remote-tls-cert /etc/got/remote.crt --remote-tls-key /etc/got/remote.key \
    --remote-basic-file /etc/got/credentials.json --remote-source-roots /srv \
    --remote-public
daemon started: pid 41416, version v0.1.145, protocol 1, state /home/jon/.local/state/got
```

A default daemon has no TCP control listener at all, so provisioning exposes nothing until
this command names the listener and every artifact. `--remote-source-roots` bounds where
repositories may be registered from, and `--remote-public` is the explicit confirmation for
a bind beyond loopback: a wildcard address without it is refused. Open TCP 7073 on the
host's firewall for the machines that administer it. `--foreground` keeps the daemon in the
terminal when a service manager owns it.

## 4 · Reach it from your machine

```console
$ export GOT_DAEMON_ENDPOINT=seedbox.example:7073
$ export GOT_REMOTE_CA=remote.crt GOT_REMOTE_USER=mirror
$ got daemon status
Remote daemon password for mirror:
remote daemon at seedbox.example:7073: pid 41416, version v0.1.145, protocol 1, uptime 3s
listening on [::]:7073
```

`remote.crt` is the PEM you copied from the host — the trust anchor pinned as
`GOT_REMOTE_CA` (or `--remote-ca-file`). The user comes from `GOT_REMOTE_USER` (or
`--remote-basic-user`), and the password from the echo-free prompt above, or from
`GOT_DAEMON_PASSWORD` for automation. Every client command — `status`, `statistics`,
`repo`, `jobs` — uses that endpoint while the variables are set.

TLS 1.3 with X25519MLKEM768 hybrid key exchange and an ML-DSA-87 chain is required;
classical chains are refused with no fallback. A wrong password, an unknown user, or a
missing credential gets one generic authentication refusal, and none of them reveals the
password or the credential file. An unreachable endpoint is a plain connection error.

The listener bounds its exposure with fixed defaults: at most 64 simultaneous TCP connections
(connections beyond the cap are closed immediately), TLS handshakes running concurrently per
connection under a 10-second deadline that is cleared once the handshake completes (so an idle
or slow-trickle socket cannot stall other clients' handshakes, and long-lived jobs and pushes are
never cut off by that timer), at most 64 concurrent RPC streams per connection, inbound gRPC
messages up to 1 MiB (push pack data streams in 64 KiB frames), and replies or events up to
16 MiB. An internal error or panic in a handler returns a generic internal error instead of
crashing the daemon. If you administer many operations, reuse one connection's concurrent
streams rather than opening many TCP connections, and keep request metadata such as idempotency
keys small.

Authentication itself is bounded and constant-work per attempt: an unknown user, a disabled user
(`enabled=false`), and a wrong password each run one scrypt derivation and return the same generic
refusal, so timing and throttling do not reveal which usernames exist. Repeated failures are limited
to 5 per minute per (user, source IP) and 50 per minute per source IP across all usernames (so one IP
cycling invented usernames cannot exhaust CPU or memory). Each budget window expires after one minute
— the per-IP aggregate decays on its own even while attempts continue, so shared-NAT users recover,
while a user's own failures clear on their next successful login — and at most 8 scrypt derivations
run concurrently (at most ~256 MiB in flight at the default 32 MiB per derivation). Throttle tables
are fixed-size 4096-entry rings with O(1) eviction; attempts over budget are refused before any
scrypt work starts.

## 5 · Ask it to seed a publication

```console
$ got daemon jobs submit pull got1vrv72asf3knn7zqsuyn4nvro4v5uhwe6jrwsuuy3ysvpa2babozqkkwtsmtfgqyzo2sbtomurcr7jnrdmze3nhiw65iwlmrzu6gq2pt2qq6kvrvb4dqobxt6bkuzzipy
submitted pull job job-00000001 (queued)
  follow: got daemon jobs watch job-00000001
$ got daemon jobs watch job-00000001
[1] resolving: resolving locator
[2] materializing: registering verified cache
[3] done
$ got daemon jobs show job-00000001
job job-00000001
  state:   done
  code:    ERROR_CODE_OK
```

The job runs on the host and survives the command that submitted it, so you can close the
terminal. Submitting `jobs submit pull` over the remote endpoint requires an administrator
credential — use the `mirror` admin account from step 2 (`GOT_REMOTE_USER=mirror` and its
password); an ordinary client gets `PermissionDenied` naming the administrator credential.
`got daemon jobs submit pull LOCATOR` accepts what the host can resolve: a
beacon, a magnet, a `gotp1` link, or a pointer path that exists on that host — a pointer
path on your laptop names nothing there. The host stores the verified bare mirror,
packs/chunks, metainfo, and ordinary cache state, and reseeds it after a restart rather
than discarding it.

`got daemon jobs submit publish REPOSITORY` re-stages a repository the host already holds and
also needs an administrator credential remotely; the next section registers one. `got daemon
jobs list` shows work in flight (only your own jobs for a non-admin credential, all jobs for
an administrator) with `--json` available for service wrappers. Retry keys are bound to the
exact caller and request payload: reusing one with a different locator is refused with
`InvalidArgument`, and failed submissions are not cached by replay.

## 6 · Hold a repository on the host (administrator)

```console
$ got daemon repo add /srv/notes/.git
registered got1csyk6p4zutfejh4tegtojreoo5xue66tlerk67b2u7qhr4en6nnq3p5wdovraskpd5cnzzjwaqpngnal6mlin7ybkfavjtnyt6eqqrksgsal3nooo7vfo2kolzowchzk (publisher, enabled):
$ got daemon jobs submit publish got1csyk6p4zutfejh4tegtojreoo5xue66tlerk67b2u7qhr4en6nnq3p5wdovraskpd5cnzzjwaqpngnal6mlin7ybkfavjtnyt6eqqrksgsal3nooo7vfo2kolzowchzk
submitted publish job job-00000002 (queued)
  follow: got daemon jobs watch job-00000002
$ got daemon jobs watch job-00000002
[1] verifying: checking source refs
[2] verifying: verifying recorded seeds
[3] done
```

`repo add` takes a path on the host, so the repository must exist there, inside
`--remote-source-roots`, and `repo add`/`repo remove`/`repo rescan` all require an
administrator credential over the remote endpoint. `repo list` and `repo show` inspect what
the host serves and are open to any credential (server-local source paths stay hidden). With
the signing key on your own machine, the write path stays
`got push`: an administrator checkout pushes through the same endpoint, and the host
validates the pack, commits the pushed refs, signs the next sequence, and seeds it. See
[pushing through the daemon](../seeding.md#advanced-pushing-through-the-daemon) for the
refusals and their remedies.

## 7 · Give that host a public exit

If the host itself cannot accept inbound peers, or you want its publications reachable on
one well-known port, run a relay beside the daemon — two processes, two ports, no shared
credentials:

```console
$ got-relay -listen :7443
listening on [::]:7443
pid=90659
log file got-relay.log
$ got daemon start --remote-listen 0.0.0.0:7073 … --relay 127.0.0.1:7443
```

The relay has no repository store and no credential file, so the public exit widens nothing
about the control endpoint. `got daemon status` then reports both roles separately:

```console
remote control: listening on [::]:7073
got-relay: 127.0.0.1:7443; connected true; registered routes 32
```

`connected false; registered routes 0` appears until the daemon has something to route, and
the route count is what the relay holds for this publisher. From your own machine the same
status output shows the relay line too, since it is the daemon's state. Step 2 of
[Share through a relay](relay.md) has the publisher-side flags, including the key for a
private relay.

## 8 · Operate it

- `got daemon stop` and `got daemon start` administer the machine they run on. They refuse
  a remote endpoint, so start or stop the host's daemon over SSH on the host itself;
  nothing about a remote failure ever starts a local daemon instead.
- Credential maintenance (`got daemon remote user add|rotate|revoke|enable`) edits the local
  credential file on the host atomically and never contacts a daemon; the running remote listener
  hot-reloads it on the next login without restart. See [step 2](#rotate-revoke-and-re-enable-users-no-restart).
- `got daemon statistics`, `got daemon repo list`, and `got daemon jobs list` work over the
  endpoint from any of your machines and print JSON with `--json`. A non-admin credential
  sees only its own jobs in `jobs list` (administrators see all) and gets `no such job` for
  other owners' job IDs just as for unknown ones.
- A consumer never authenticates: they clone the ordinary beacon and verify the ordinary
  signature. The TLS login authorizes control of your daemon, not publication of your
  repository.

## What the host does not change

A seedbox operator — you on another machine, or a community mirror — cannot forge a
snapshot, assign a repository identity, rewrite refs, or make other consumers accept bytes
they would reject; the repository's ML-DSA-87 signature stays the trust anchor. Their
refusal or shutdown can reduce availability, and no seedbox account or relay credential
enters the BitTorrent data path.

For the operator side — bounds, credentials, and the failure model — see
[Relay exits and remote seedboxes](../relay.md), and for publication, retention, and
recovery see [Publishing and seeding](../seeding.md).
