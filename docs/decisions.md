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

**Chunks are deltas, not whole snapshots.** Publishing diffs against the previous snapshot and
describes each change as a git pack, so update cost tracks what changed and a fork costs only what
differs. Chunks are thin packs that reference nothing outside themselves — index-pack refusal of a
thin pack is what keeps a chunk self-verifying, so it can be cached, served, and exchanged by hash
with no ordering or context.

**A chunk's name is its content address.** Third-party BitTorrent clients holding the same bytes
seed the exact torrent another repository needs, and a consumer that verified a chunk can serve it
immediately. Content-addressing is what makes sharing free and safe at the same time.

**Beacon and packed locator answer different questions.** A beacon follows the newest signed
publication under a stable key; a packed locator pins one exact snapshot. Publishing a pin cannot be
rewritten later, and following a beacon can only move to something the holder of the key signed.

**The wire format stays standard BitTorrent.** Artifacts are ordinary v1 or hybrid v2 torrents with a
strict magnet parameter set, so no `got` peer is ever required to leech and a `.torrent` copied out
of the data directory is valid on its own. Update semantics — turning a beacon into the newest signed
snapshot — are the part BitTorrent does not provide.

## Boundaries with Git

**Canonical `git` owns object storage and packs.** `got` shells out for `pack-objects`, `index-pack`,
`fsck`, and `upload-pack`, because pack interchange, hashing, and object graph validation are git's
contract and a second implementation would be a second source of truth. The go-git backend is used
only for local read-only conveniences and never for the half that decides what a repository contains.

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
a silent wrong action. There is no password flag; a password belongs in the environment or a prompt,
not in a process listing.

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

**DHT first, trackers opt-in.** Discovery works through the public DHT, and a publisher-chosen tracker
is an addition it can decline (`--no-announce`). A tracker that a consumer cannot avoid would be
mandatory infrastructure, and mandatory infrastructure makes the decentralised claim false.

**Webseeds are an optional verified fallback.** An HTTPS mirror is fetched like any other source and
must pass the same chunk verification, so it can improve availability without becoming a trust
anchor or an assumption.

**The listen port is proven before the library binds it.** One port serves TCP and UDP, and an OS can
reserve a range for one protocol, so the port is demonstrated bindable on every network the client
will open before it is handed over. Relying on a library retry loop walks consecutively allocated
ports, and a reserved block is longer than any such loop. An operator-pinned port is honoured as
given, because pinning is a statement about the deployment.

## Dependencies and maintenance

**The BitTorrent library is pinned exactly.** Upgrades land with measured evidence and a recorded way
back, and a local patch stays minimal and upstreamable, because swarm behaviour is the one part of
this design that other implementations also have to agree with.

**User documentation describes behaviour; this page records reasons.** Plans, milestone tables, and
status narration are archived under `docs/archive/` and stay out of the published manual: they age
into statements that contradict the code, while a decision and its reason can be re-argued.
Contributor ground rules still bind the repository, and nothing here removes them.
