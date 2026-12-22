# `got-relay`: an optional public exit endpoint

`got-relay` is a small, standalone addon for a publisher that cannot accept inbound connections.
It is the public **middleman/exit endpoint** for that publisher: the publisher makes an encrypted
outbound connection, advertises the relay's `host:port`, and the relay forwards ordinary BitTorrent
peer sessions back to the publisher. It does not become the repository's host or a discovery/trust
authority.

A relay is **public by default**: it needs no key file, and any publisher may use it. Give it a key
file and it becomes **private**: only publishers holding that key may register routes. Encryption is
not a switch — every publisher session is encrypted by a fresh handshake, so a passive observer
between the publisher and the relay cannot read the relayed sessions.

A hybrid artifact has two 20-byte relay routes (legacy and truncated v2), both on the publisher's same
encrypted TCP session. Consumers use the ordinary identities and need no relay setup. See
[hybrid publications](bittorrent-v2.md).

## Three ways to keep a publication seeded

| Role | Where content lives | What provides public availability |
| --- | --- | --- |
| Direct Got daemon | The publisher's existing repository/cache | The publisher's direct public address or a UPnP/PCP/NAT-PMP mapping |
| Got daemon plus `got-relay` | Still the publisher's repository/cache; the relay has no repository store | The relay's public TCP endpoint, reached through the publisher's outbound session |
| Remote Got daemon (seedbox) | The remote daemon's own verified mirror and persistent cache | A separate, well-connected machine that fetched and now serves the publication |

Direct seeding remains the default. The relay is only a remedy for the second case; it is never
required by a consumer or silently enabled. A remote daemon is a full Got seedbox, not a `got-relay`:
remote clone/pull verifies and stores content on that remote host and continues seeding after the
client disconnects. See [Remote daemon as a seedbox](quickstart/remote-daemon.md).

Independent operators can run either kind of availability service for a community or federation.
Neither role can sign a publication, assign its identity, rewrite its refs, or replace DHT/discovery.
Consumers still start with the same beacon and verify the same signed snapshot, chunks, and Git refs.
A relay operator provides reachability only; a seedbox operator provides an additional verified copy.

## Run a relay service

Install only the addon on the public host (Go 1.27 or newer), or copy `got-relay` from the matching
release archive:

```console
$ go install github.com/pijalu/got/cmd/got-relay@latest
```

**Public relay, the default.** No key file, no publisher provisioning:

```console
$ got-relay -listen :7443
```

The command returns after the listener is ready and leaves the relay running in the background. It
appends output to `got-relay.log` in the current working directory and prints the bound address,
process ID, and log path. Use `-log-file PATH` to select a different detached log; existing logs are
appended rather than truncated, and new files use owner-only permissions where the platform exposes
them.

Use `-foreground` when a service manager or supervised terminal owns the process. Foreground mode
keeps output on stdout/stderr and does not create a log file; `-log-file` applies only to detached
mode. Startup failure returns a nonzero status with the child log's diagnostic. Foreground Ctrl+C and
SIGTERM shut down cleanly. To stop a detached relay, send its reported process ID a termination
request through the host's service-management or process tools.

Any publisher that names this endpoint may register routes. Open the selected public TCP port. No
UDP listener, tracker, DHT node, Git installation, repository checkout, or Got identity is needed on
the relay host.

**Private relay.** Create a publisher key with `got-relay -keygen /etc/got-relay/publisher.key`. The
command creates a new 32-byte random key with mode `0600`, refuses to overwrite an existing file, and
never prints the key. The parent directory must already exist and be private to the service operator.

```console
$ got-relay -listen :7443 -key-file /etc/got-relay/publisher.key
```

Give that key only to publishers authorized to use this service, through a secret channel. Possession
of the key authorizes publisher registration; it is not a consumer credential or a repository signing
key. A shared community key cannot isolate a malicious publisher from availability or metadata abuse,
so use separate service instances/keys for mutually untrusted publisher groups. Both public and
private relays enforce exclusive infohash route ownership by default and the same per-source-IP and
global connection, session, idle, and active-relay bounds.

Keep the service's default bounds or set `-setup-timeout`, `-max-setup`, `-max-setup-per-ip`,
`-max-idle`, `-max-idle-per-publisher`, `-max-active`, `-max-active-per-ip`, `-max-publishers`,
`-max-publishers-per-ip`, `-consumer-idle-timeout`, and `-allow-shared-routes` (the exact defaults are
listed under Route ownership and quotas below). `got-relay -help` prints the current defaults. The
measured macOS arm64 development build is 7,424,690 bytes (7.08 MiB): the TLS publisher leg costs
about 3.4 MiB over the 3.82 MiB a plaintext relay used to be. It does not link Got's repository
engines or the anacrolix torrent client. Successful and in-progress registrations each have bounded
global and per-source-IP slots; slow setup also has a hard deadline.

The control protocol is deliberately Got-specific, not a SOCKS or HTTP proxy, a VPN, or arbitrary TCP
forwarding. The publisher leg is a TLS 1.3 session whose key comes from the handshake, not from a
file: the relay presents a fresh ephemeral certificate for its own process, and the publisher does
not verify it, because an ephemeral relay certificate is not an identity. That buys confidentiality
and forward secrecy on the leg that crosses whatever blocks the publisher; it makes no promise about
the relay operator, who still sees the sessions it relays. Registrations select only 20-byte routing
identities. For hybrid metadata, the v2 value is the first 20 bytes of the full identity; full-hash
verification never uses that truncation. A consumer must start with an ordinary BitTorrent handshake;
there is no destination field a client can use to dial an arbitrary host. Multiplexing carries many
registrations and active peers over the publisher's one outbound TCP session. Every route is
acknowledged on its own registration stream before that route becomes claimable. Refusals are either
local — the publisher's cross-identity ambiguity check before opening routes for an identity
(`ambiguous got-relay route ...`) or a bad key/endpoint/capacity failure — or server-side exclusive
route ownership (a registration status for route conflict, `got-relay route conflict`, when a
different publisher session already holds the infohash). Non-conflict initial failures roll back only
the new routes opened by that call; a route conflict refuses only the conflicting hashes while
non-conflicting routes from the same call stay registered and healthy.

## Route ownership and quotas

**Exclusive infohash ownership is the default on both public and private relays.** One outbound
publisher session (one TCP connection carrying a multiplexed session) owns an infohash on a relay
while it holds any idle or active claimed route stream for that infohash. That same session may open
or replace its idle stream for its own infohash — replacement is how a publisher refreshes a route —
while any registration for an already-held infohash from a *different* publisher session is refused
with an explicit route-conflict status, distinct from capacity or authentication refusal. Several
different hashes still share one publisher TCP session.

Ownership lasts only as long as live streams: it covers active claimed relays as well as idle streams
and ends as soon as the publisher's last stream for that infohash closes or its session disconnects
(cleanly or abruptly), with no timed squatting after disconnect. A reconnecting publisher therefore
regains its own routes once the relay has processed the old session's disconnect. The publisher keeps
the client-side cross-identity check `checkRelayRoutesLocked` unchanged: that check stops one local
`Peer` from mapping two different torrent identities onto the same route hash (`ambiguous got-relay
route ...`), whereas server-side exclusive ownership stops a remote stranger from co-registering your
route.

**`-allow-shared-routes` (default `false`) is the operator opt-in for shared routes.** Starting
`got-relay` with `-allow-shared-routes` restores multi-holder co-registration so several publisher
sessions can register the same infohash and consumers are distributed across them. Use it only for
community co-seeding among publishers you intend to share traffic. Even then, every holder can attract
a share of consumers and observe peer IPs and infohashes or drop/stall connections, but **cannot forge
chunk bytes or repository refs**: consumers verify every chunk's SHA-256 digest and the ML-DSA-87
snapshot signature.

**Conflict signaling and publisher behavior.** The wire registration status byte distinguishes
success (`1`), generic refusal (`0`), and route conflict (`2`); Go clients distinguish the last with
`gotrelay.IsRouteConflict(err)`, separate from generic capacity or authentication refusal. At the
`gotrelay.Publisher` level, `Register`/`RegisterRoutes` returns `errRouteConflict` when any requested
route is held by another session, **keeps the shared TCP session and non-conflicting routes from the
call alive**, and starts background retry workers for the conflicted hashes. Non-conflict failures
(capacity `errRefused`, key/auth failure, transport error) still close the new streams opened by that
call and leave existing routes untouched.

Conflict retries — whether from an initial conflicted registration or a lost idle stream — back off
exponentially from 1s up to 30s with context cancellation (never a zero-delay retry loop). Once the
other publisher session closes its last stream for that infohash or disconnects, the retrying
publisher reclaims the route automatically and clears its conflict entry without manual intervention.

In `torrentx` (`Peer` and the daemon's shared transfer engine), an exclusive route conflict is
**non-fatal to verified data**: `Hold`/`Engine.Seed` and fetch completion (`track`) still mount, verify,
serve, and download the torrent over direct, tracker, and DHT paths. The conflict is surfaced in
`got daemon status` as `relayRouteConflicts` and text warning, and the peer **withholds its relay
endpoint from advertised peer hints** while it is disconnected or has any active route conflict
(`RouteConflicts() > 0`), so a consumer for a conflicted infohash is never directed to a relay route
owned by another publisher. Local cross-identity ambiguity (`ambiguous got-relay route ...`), bad
relay keys, unreachable relay endpoints, and non-conflict capacity refusals still return errors.

**`got publish` local daemon handoff.** When `got publish` hands seeding to a local daemon, only the
daemon's publisher session registers the repository's relay routes; the foreground seeder seeds
without a relay session so foreground and daemon never compete for their own routes. On a failed
handoff, the foreground seeder reattaches its relay listener before serving in the foreground. Other
multi-process overlaps (for example `got seed` keeping a foreground seeder while the daemon also seeds,
or a peer reseeding a download with the same `GOT_RELAY`) are resolved by the same rule: one session
holds each route on the relay, the other reports `relayRouteConflicts` and serves over direct paths
until the holder releases it.

**Default server-enforced caps** (zero config values select these defaults; every CLI flag below is
also shown by `got-relay -help`):

| Resource | Default | Flag | Scope and release |
| --- | --- | --- | --- |
| Transport, auth, route setup timeout | `10s` | `-setup-timeout` | Deadline on initial handshake, key proof, registration ack, and unclaimed route waits |
| Concurrent setup handshakes | `64` global, `8` per source IP | `-max-setup`, `-max-setup-per-ip` | Held until publisher auth completes, and for consumers held across `claimRoute` until a route is claimed or setup fails/times out |
| Live established publisher sessions | `512` global, `16` per source IP | `-max-publishers`, `-max-publishers-per-ip` | Counted after TLS and key proof before the auth status byte; decremented on **every** exit path including clean close and abrupt TCP reset (`Stats.PublisherSessions` is this live gauge, not a cumulative counter) |
| Idle registered streams | `1024` global, `256` per source IP | `-max-idle`, `-max-idle-per-publisher` | `-max-idle-per-publisher` bounds combined idle streams from one source IP across **all** its sessions (and per session); counters decrement on claim, removal, and disconnect |
| Pending unacknowledged registrations | `1024` global, `256` per session | bounded by `-max-idle` and `-max-idle-per-publisher` | Slow/partial registration frames cannot pile up unbounded sockets |
| Active claimed consumer relays | `128` global, `32` per source IP | `-max-active`, `-max-active-per-ip` | Global and per-IP slots acquired atomically together and released by one `defer` on every return path; consumers for an infohash with no route fail fast without holding an active slot |
| Consumer idle timeout | `90s` | `-consumer-idle-timeout` | Closes both legs of a claimed relay when **no bytes flow in either direction** for this long; every read from and write to the consumer resets the shared activity clock, so active transfers of any length are never cut off |
| Shared routes across publisher sessions | off | `-allow-shared-routes` | Only when set (`true`) do distinct publisher sessions share one infohash route |

There is deliberately **no idle-registration TTL** that expires healthy publisher idle streams: a
publisher worker keeps its idle stream open until claimed, with yamux keepalives at the session level
(which do not reset per-stream deadlines). Idle squatting is bounded instead by `MaxIdle` globally and
per source IP together with `MaxPublishers` and `MaxPublishersPerIP`.

In a private relay, publisher authorization is a fresh challenge and an HMAC-SHA-256 proof with the
shared key; in a public one the same exchange runs and any proof is accepted. The relay publishes no
credential to consumers, and a build from another transport version is refused inside the handshake
rather than half-served.

## Let a blocked publisher use the exit

On the publisher, name the relay and run:

```console
$ got daemon start --relay relay.example:7443
```

A private relay additionally needs its key, installed at a separate owner-only path:

```console
$ got daemon start --relay relay.example:7443 --relay-key-file /secure/publisher.key
```

The equivalent environment is `GOT_RELAY=relay.example:7443` and, for a private relay,
`GOT_RELAY_KEY_FILE=/secure/publisher.key`. `got publish`, `got serve`, and `got seed` accept the same
publisher flags when running their foreground seeder. Consumer commands do not accept them.

The daemon persists only the relay endpoint and key-file path, never key contents. If the running daemon
has a different network policy, stop it and start it again with the new policy rather than silently
switching routes. `--advertise`/`GOT_ADVERTISE` conflicts with relay configuration: do not assert a
separate public identity for the same publisher. Direct public addresses remain in the peer hints, and
the relay hint appears only while the relay session is connected and has no active route conflicts
(withheld during any `RouteConflicts() > 0` state, even if some sibling routes are healthy).

To return a stopped daemon to direct-only operation, run `got daemon start --relay=`. The explicitly empty
endpoint clears both persisted relay fields; an omitted `--relay` flag leaves them unchanged. Combining the
empty endpoint with a nonempty relay key path is rejected, and so is a key path with no endpoint.
Foreground direct commands need both relay environment variables unset or empty.

`got daemon status` reports `relayEndpoint`, `relayConnected`, and `relayRegisteredHashes` with `--json`,
and prints the same state in text. The number is a **route count**, not a physical-torrent count; the
text calls it `registered routes`. One hybrid
artifact counts twice. Status never reports the key. There is no outbound relay session for an idle
daemon with no held hashes. Once registered, one shared session replenishes routes and reconnects
with bounded exponential backoff; daemon status and discovery do not wait for that reconnection.
`relayConnected` reports whether the shared relay session is connected and `relayRegisteredHashes`
counts the routes this session currently holds on it. When another publisher session holds one of the
daemon's hash routes, `got daemon status --json` also includes `relayRouteConflicts` (the count of
conflicted hash routes, omitted when zero) and text status prints a `got-relay route conflict: ...`
line alongside `got-relay: ...`. A route conflict does not fail `Hold`, daemon `Seed`, or `fetch`
completion: the daemon keeps serving verified bytes over direct paths, withholds the relay peer hint
while conflicts exist, and reclaims conflicted routes automatically (1s–30s backoff) once the other
publisher session releases them and `relayRouteConflicts` returns to zero.

The consumer needs no key, no relay flag, and no special transport:

```console
$ got clone 'got1…'
```

The signed pointer includes the relay address alongside any direct addresses. The consumer tries
ordinary peers and may also reseed the verified bytes. Relay authentication, where a private relay
asks for it, proves publisher service authorization, not repository authorship; the repository's
ML-DSA-87 signature remains the trust anchor.

## One host can run both roles

A well-connected seedbox often wants to do both jobs at once: stay protected behind a remote control
plane, and give the publications it owns a public exit. Run the relay and the daemon as two separate
processes on separate ports — the relay has no repository store and no credential file, so nothing
about the public exit widens the daemon's control endpoint:

```console
$ got-relay -listen :7443
listening on [::]:7443
pid=90659
log file got-relay.log
$ got daemon start --remote-listen 0.0.0.0:7073 … --relay 127.0.0.1:7443
```

`got daemon status` then reports the two roles separately: `remote control: listening on
[::]:7073` for the control plane and `got-relay: 127.0.0.1:7443; connected true; registered
routes 32` for the exit once the daemon has publications to route (`connected false;
registered routes 0` until then). [Advanced quick start: a daemon on a dedicated
host](quickstart/remote-daemon.md) provisions the certificate and credential file, starts
both, and drives them from another machine.

## Failure and abuse boundary

A relay can observe connection metadata, infohashes, and the public repository bytes it relays, delay or
drop traffic, or disappear. It cannot produce a valid signed publication or alter a verified chunk
without detection. A failed relay is an availability failure, never an integrity success or a reason to
relax signature/hash checks. Direct hints and other seeders remain useful, and a remote Got daemon can
provide an independent copy.

A public relay accepts publishers it has no way to vet: the reachability it provides is open by
design, and its only defence is the connection, registration, and capacity bounds above. Operators who
need to know who registers routes run it private with a key file.

The public listener accepts only bounded live publisher sessions (TLS, optional key proof, global and
per-source-IP session caps) and standard BitTorrent sessions with a registered infohash (global and
per-source-IP active caps plus a traffic-resetting idle timeout). Exclusive route ownership prevents
an unauthenticated stranger on a public relay from co-registering your infohash and capturing part of
its consumers, though a relay still relays whoever owns each route and cannot vet publisher identity
on a public instance. It does not expose repository storage, signing keys, relay credentials to
consumers, arbitrary file access, remote administration, or general-purpose network egress.

Current coverage includes real loopback BitTorrent, relay-only publication and daemon clones with
matching HEAD/content, concurrent legacy/extended-route consumers, slow consumers, large half-closed
transfers, public relay with no key at all, private relay refusal of a wrong or missing key, a
captured publisher leg that leaks neither the infohash nor the relayed handshake, key-permission
refusal, exclusive route ownership with route-conflict status, ownership release on disconnect,
`-allow-shared-routes` shared-holder opt-in, publisher conflict backoff and session preservation,
local cross-identity ambiguity refusal, global and per-IP setup/live-session/idle/active bounds,
consumer idle timeout releasing silent slots while active transfers continue, restart/reconnect,
drop/re-hold, and clean shutdown. Two hybrid artifacts hold **four routes on one publisher TCP session**;
relay tests also assert that no repository payload or metainfo files appear in the relay home. The
remote-daemon seedbox E2E covers v1 and hybrid, persists exact snapshot/chunk metainfo, and clones
after the original publisher stops. These are precise local measurements, not an Internet capacity
claim. Public-cloud reachability, fresh beacon-only Segfault acceptance, and Internet-scale behavior
must still be measured for the chosen deployment.
