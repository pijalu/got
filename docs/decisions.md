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

**Verification order is fixed and fail-closed.** Format 1 and the requested repository first, then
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

## Formats and costs

**Snapshot bytes are canonical JSON.** Signing needs deterministic bytes, so the encoding is fixed
and unknown fields are refused. A tolerant decoder would let two implementations disagree about what
was signed.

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
which the suite checks both ways. The one operation that stays canonical-only is `upload-pack`:
serving `git clone got://…` means answering Git itself, and that client is not a `got` dependency.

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

**Ordinary clients may submit work; only administrators change the node.** Pull and job submission are
what a remote client exists to do, so they are allowed for any authenticated client. Adding or
removing repositories, stopping, and pruning change the operator's node and require the admin role.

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
the conflicted route count and `Peer.relayAddr` omits the relay endpoint from peer hints whenever any
route on the session is conflicted, preventing consumer diversion to the other holder's streams. For
`got publish` handing off to a local daemon, the foreground seeder omits relay registration so only the
daemon's single publisher session claims the routes; on handoff failure it reattaches its relay
listener via `Seeder.AttachRelay` before continuing as the foreground server.

## Dependencies and maintenance

**The BitTorrent library is pinned exactly.** Upgrades land with measured evidence and a recorded way
back, and a local patch stays minimal and upstreamable, because swarm behaviour is the one part of
this design that other implementations also have to agree with.

**User documentation describes behaviour; this page records reasons.** Plans, milestone tables, and
status narration are archived under `docs/archive/` and stay out of the published manual: they age
into statements that contradict the code, while a decision and its reason can be re-argued.
Contributor ground rules still bind the repository, and nothing here removes them.
