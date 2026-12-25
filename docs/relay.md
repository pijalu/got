# `got-relay`: an optional public exit endpoint

`got-relay` is a small, standalone addon for a publisher that cannot accept inbound connections.
It is the public **middleman/exit endpoint** for that publisher: the publisher makes an encrypted
outbound connection, advertises the relay's `host:port`, and the relay forwards ordinary BitTorrent
peer sessions back to the publisher. It does not become the repository's host or a discovery/trust
authority.

A relay is **public by default**: it needs no key file, and any publisher may use it. Give it a key
file and it becomes **private**: only publishers holding that key may register routes. Encryption is
not a switch — every publisher session is encrypted by a fresh handshake, so a passive observer
between the publisher and the relay cannot read the relayed sessions. By default the publisher does
not verify the relay's self-signed certificate (an active man-in-the-middle on that leg is still
possible); `--relay-cert-pin` optionally pins the relay certificate's SHA-256 to close that gap.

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
required by a consumer or silently enabled. A publisher that wants a named relay passes
`--relay HOST:PORT`; a publisher that explicitly opts in to public keyless relays discovered from
the DHT relay directory passes `--relay-auto` / `GOT_RELAY_AUTO` (see
[Discover public relays automatically with `--relay-auto`](#discover-public-relays-automatically-with---relay-auto-publisher-opt-in)).
A remote daemon is a full Got seedbox, not a `got-relay`:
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

Any publisher that names this endpoint may register routes. Open the selected public TCP port. By
default no UDP listener, tracker, DHT node, Git installation, repository checkout, or Got identity is
needed on the relay host. The one optional exception is `-announce` directory advertisement for
public relays, which opens a single UDP DHT socket inside the same `got-relay` process (see
[Directory announcement with `-announce`](#directory-announcement-with--announce-optional-public-relays-only)).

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
binary is ~11.0 MB (11544418 bytes measured with `go build -o <tmp>/got-relay ./cmd/got-relay` on Go 1.27
darwin/arm64; exact size varies by Go toolchain, OS/arch, and ldflags): the TLS publisher leg and the
`anacrolix/dht/v2` DHT library linked for the optional `-announce` mode account for that. It never links
Git or torrent client implementations, tracker clients, or Got's repository engines. Successful and
in-progress registrations each have bounded global and per-source-IP slots; slow setup also has a
hard deadline.

The control protocol is deliberately Got-specific, not a SOCKS or HTTP proxy, a VPN, or arbitrary TCP
forwarding. The publisher leg is a TLS 1.3 session (ALPN `got-relay/2`) whose session key comes from
the handshake, not from a file: by default the relay presents a fresh ephemeral self-signed
certificate for its own process, and the publisher accepts any relay certificate without PKI chain
verification because an ephemeral certificate has no certificate authority to chain to. That buys
confidentiality and forward secrecy against a passive observer on the leg that crosses whatever
blocks the publisher, but without a pin it is still open to an **active man-in-the-middle** able to
intercept and impersonate the relay to the publisher. Even then it makes no promise about
the relay operator, who still sees the sessions it relays, and it never relaxes content verification:
consumers verify every chunk's SHA-256 digest and the ML-DSA-87 snapshot signature. Registrations select only 20-byte routing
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

### Directory announcement with `-announce` (optional, public relays only)

By default `got-relay` is a TCP-only server: it opens no UDP or DHT socket and links no DHT code into
its serving path. A relay operator with a **public** relay (no `-key-file`) can opt in to advertising
that relay in Got's DHT relay directory by passing `-announce`. The announcer runs **inside the same
`got-relay` server process** (in-process `anacrolix/dht/v2` via `internal/relaydir`) — never as a
sidecar, subcommand, or child process — and `got-relay` never links a BitTorrent client, tracker
client, or Git implementation. It opens one UDP DHT socket alongside the TCP relay listener.
For example, `got-relay -listen :7443 -announce` runs a public relay on TCP port 7443 that also
advertises `7443` on the directory infohash.

Directory entries are advertised on BEP-5 infohash `2722a3a61433495108c8ff5264564404adbd7f35`, the
SHA-1 of `"got-relay-directory/v1"` (`relaydir.DirectoryInfoHash`). `announce_peer` records the UDP
source IP of the announcer's DHT socket and the explicitly announced TCP relay port (`ImpliedPort`
is false, so remote nodes never substitute the UDP DHT port). Because BEP-5 binds the recorded IP to
the UDP source address, an operator can only advertise a relay whose public IP matches where this
process's DHT traffic originates.

**Flags and defaults** (single-dash Go flags on `got-relay`):

| Flag | Default | Meaning |
| --- | --- | --- |
| `-announce` | `false` | Opt in to announcing this relay in the DHT relay directory |
| `-announce-port` | `0` | TCP port to announce; `0` uses the bound TCP listen port from the listener's `server.Addr()` |
| `-announce-bootstrap` | `""` (unset) | Comma/ASCII-whitespace-separated DHT bootstrap `host:port` list; when the flag is not explicitly passed it falls back to `GOT_DHT_BOOTSTRAP`, and an empty list uses public DHT routers (`GlobalBootstrap: true`) |
| `-announce-listen` | `""` | UDP listen address for the DHT announcer; `""` means `:0` (ephemeral wildcard UDP port) |
| `-announce-interval` | `20m` (`relaydir.DefaultAnnounceInterval`) | Re-announce period; must be `> 0` |

**Bootstrap resolution rules.** Presence of `-announce-bootstrap` on the command line is tracked
with `flags.Visit`:

- If `-announce-bootstrap` was not explicitly passed, `os.Getenv("GOT_DHT_BOOTSTRAP")` is read.
- If `-announce-bootstrap` was explicitly passed, its flag value wins even when empty: passing
  `-announce-bootstrap=` explicitly selects public routers and ignores a non-empty
  `GOT_DHT_BOOTSTRAP`.
- Non-empty bootstrap text is split on commas and ASCII whitespace (`','`, `' '`, `'\t'`, `'\n'`).
  A non-empty resulting list sets `Bootstrap` to that list and `GlobalBootstrap: false` (an explicit
  list never falls back to public routers). An empty resulting list sets `Bootstrap: nil` and
  `GlobalBootstrap: true` (public routers).
- Each entry must be `host:port` with a non-empty host, a decimal port in `1..65535`, and a
  resolvable UDP address (`net.ResolveUDPAddr("udp", entry)`).

**Validation and exact refusals.** Validation runs synchronously inside `run` right after positional
argument checking (`flags.NArg()`) and **before** the `-keygen` early return, **before**
`startDetachedRelay`, and **before** `gotrelay.Listen` or key loading. Invalid combinations fail
immediately in both foreground and detached invocations and never fork a child for a bad flag
combination. Refusal messages carry no trailing period and contain these exact substrings, checked
in this order:

1. When `-announce` is false, explicit sub-flag use is refused first, in this fixed order:

   | Sub-flag use without `-announce` | Error contains |
   | --- | --- |
   | `-announce-port` non-zero | `-announce-port requires -announce` |
   | `-announce-bootstrap` explicitly set to a non-empty flag value | `-announce-bootstrap requires -announce` |
   | `-announce-listen` non-empty | `-announce-listen requires -announce` |
   | `-announce-interval` explicitly passed (any value, even `20m` or `0`) | `-announce-interval requires -announce` |

   Ignored without `-announce` (never refusals): `-announce-port=0`, `-announce-bootstrap=` (explicit
   empty), `-announce-listen=`, and a non-empty `GOT_DHT_BOOTSTRAP` environment variable by itself —
   ambient deployment bootstrap settings must not break plain `got-relay`.

2. `-announce` with non-empty `-keygen` fails with `-announce cannot be combined with -keygen`.
3. When `-announce` is true, in this order:

   | Invalid combination or value | Error contains |
   | --- | --- |
   | Non-empty `-key-file` (directory relays must be public) | `-announce cannot be combined with -key-file: directory relays must be public` |
   | Loopback-only `-listen` | `-announce cannot announce a loopback-only -listen address` |
   | `-announce-port < 0` or `-announce-port > 65535` (`0` is allowed and means the bound TCP port) | `-announce-port must be between 1 and 65535` |
   | `-announce-interval <= 0` | `-announce-interval must be positive` |
   | Invalid `-announce-bootstrap` entry after splitting (also from `GOT_DHT_BOOTSTRAP` when flag unset) | `-announce-bootstrap entries must be host:port` |
   | Invalid non-empty `-announce-listen` (missing port or `net.ResolveUDPAddr("udp", listen)` failure) | `-announce-listen must be a valid UDP host:port` |

**Loopback `-listen` rule.** The host is taken from `net.SplitHostPort(listen)` (or raw `listen` if
unsplittable), brackets stripped. A loopback IP literal (`127.0.0.0/8` or `::1`) or the
case-insensitive name `localhost` is refused. Wildcard hosts (`""` from `:7443`, `0.0.0.0`, `::`) and
non-loopback IP literals are allowed. `-listen` governs inbound TCP advertising eligibility, not
the DHT socket's peer addresses — so tests can run `-listen 0.0.0.0:0` with `-announce-bootstrap
127.0.0.1:<dhtport>` against a private loopback DHT bootstrap node.

**Serving, non-fatal DHT failures, and shutdown lifecycle.**

- `gotrelay.Listen` binds TCP first; `run` prints `listening on <addr>` to stdout **before** starting
  any DHT work, so `startDetachedRelay`'s `listening on ` log scanner never waits on DHT bootstrap
  or announce latency. When `-announce-port` is `0`, the announced port is extracted from
  `server.Addr()` (the bound TCP port).
- The announcer runs in its own goroutine under a child context `context.WithCancel(ctx)` tracked by
  a `sync.WaitGroup`, using `relaydir.RunAnnounce` with `Passive: false` (non-`ro` `announce_peer`,
  answers incoming `get_peers`, IPv4 and IPv6 `DefaultWant`) and `RoundTimeout` defaulting to `2m`.
  It announces immediately and then once per `-announce-interval` on a timer, draining `ann.Peers`
  concurrently and joining each round so rounds never overlap.
- `Logf` logs `got-relay: announce: <message>` via `log.Printf`, and a startup exit of `RunAnnounce`
  logs `got-relay: announce stopped: <error>`. Announcer log lines never contain `"listening on "`.
  DHT UDP bind, bootstrap, and announce round errors (including round timeouts) are warnings only:
  they never cancel the serve context, never stop `server.Serve`, and never make `run` return an
  error. TCP relay serving continues unaffected.
- When `server.Serve(ctx)` returns (on `ctx` cancellation or a serve error), `run` calls
  `cancelAnn()`, waits on `wg.Wait()` for `RunAnnounce` to close its DHT server and UDP socket and
  return, and only then returns `server.Serve`'s own result. No goroutine or UDP socket is leaked
  past process shutdown, and `internal/gotrelay` itself is untouched.
- Detached mode inherits every `-announce*` flag with no extra forwarding code because
  `startDetachedRelay` re-executes the same binary with `args...` plus `-foreground`. Ambient
  `GOT_DHT_BOOTSTRAP` is inherited through the child environment.

**Trust boundary.** Directory entries are untrusted availability hints only, never a trust anchor
and never repository swarm peers. An announcer cannot prove public reachability to the DHT, and a
hostile DHT node can fabricate `get_peers` replies; callers that look up the directory must apply
`relaydir.FilterPublicCandidates` (IP literals only, no DNS resolution, global unicast only, no
private/loopback/CGNAT/link-local addresses, optional blocklist) before dialling, and publishers and
consumers still verify ML-DSA-87 snapshot signatures and SHA-256 chunk hashes as always. Advertising
a relay with `-announce` is an operator choice; a publisher uses discovered relays only when it
separately opts in on the publisher side with `--relay-auto` / `GOT_RELAY_AUTO` (see
[Discover public relays automatically with `--relay-auto`](#discover-public-relays-automatically-with---relay-auto-publisher-opt-in)).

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
call and leave existing routes untouched. After initial registration, any single registration stream
failure (write, status read, dropped stream, timeout) closes **only that stream** and backs off on the
same shared session; `openRegistration` invalidates and reconnects the shared session only when
`session.IsClosed()` is true, so one flaky route never disconnects healthy sibling routes.

Conflict retries — whether from an initial conflicted registration or a lost idle stream — back off
exponentially from 1s up to 30s with context cancellation (never a zero-delay retry loop). Once the
other publisher session closes its last stream for that infohash or disconnects, the retrying
publisher reclaims the route automatically and clears its conflict entry without manual intervention.

In `torrentx` (`Peer` and the daemon's shared transfer engine), an exclusive route conflict is
**non-fatal to verified data**: `Hold`/`Engine.Seed` and fetch completion (`track`) still mount, verify,
serve, and download the torrent over direct, tracker, and DHT paths. The conflict is surfaced in
`got daemon status` as `relayRouteConflicts` and text warning. Session-wide unscoped relay hints
(`Peer.relayAddr`, `AdvertiseAddrs`, multi-hash pointer files) are withheld while disconnected,
while `RouteConflicts() > 0`, or when no route is held ready (`ReadyRoutes() == 0`). Per-infohash
hints follow `RouteReady(hash)` for that specific infohash (see hint lifecycle under
[Let a blocked publisher use the exit](#let-a-blocked-publisher-use-the-exit)). Local cross-identity
ambiguity (`ambiguous got-relay route ...`), bad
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

## Pin the relay certificate (optional)

TLS alone stops passive eavesdropping on the publisher leg, but a publisher that accepts any
self-signed relay certificate can be intercepted by an **active man-in-the-middle** that terminates
TLS with its own certificate and relays onward. `--relay-cert-pin` (environment `GOT_RELAY_CERT_PIN`)
pins the SHA-256 digest of the relay's leaf certificate DER so an impersonating relay is refused.

Format (publisher-only, never a consumer flag):

- One 64-character hexadecimal SHA-256 digest, with or without a `sha256:` prefix (case-insensitive
  prefix and upper- or lowercase hex digits).
- A comma-separated list of pins for certificate rotation: any listed pin is accepted and compared in
  constant time (`subtle.ConstantTimeCompare` across every configured pin, no early exit). Whitespace
  around each pin is trimmed. Malformed pins (wrong length, non-hex, or an empty entry in a list such
  as a trailing comma) are refused **before any TCP connection is opened**.

How it is enforced: TLS 1.3 and ALPN `got-relay/2` are unchanged, and `InsecureSkipVerify` still skips
PKI chain building only because relay certificates are self-signed. With pins configured, a TLS
`VerifyConnection` hook computes SHA-256 of the presented leaf certificate DER and compares it
against every configured pin **during the TLS handshake**. A mismatch fails with
`relay certificate pin mismatch` before the publisher runs its HMAC proof or opens any registration
stream, so a man-in-the-middle never receives a private relay's key proof. With no pin configured,
behavior is unchanged.

Compute the pin on a machine that can reach the relay's public TCP listener (verified against a real
`got-relay` listener; all three forms yield the same 64-hex digest):

- Live listener: `openssl s_client -connect relay.example:7443 -alpn got-relay/2 </dev/null 2>/dev/null | openssl x509 -outform DER | shasum -a 256` — take the first whitespace-separated field (the 64 hex characters before `-`).
- Same live fingerprint via OpenSSL's built-in digest: `openssl s_client -connect relay.example:7443 -alpn got-relay/2 </dev/null 2>/dev/null | openssl x509 -noout -sha256 -fingerprint` — take the hex after `=` with colons removed and lowercased.
- Certificate PEM file already on disk: `openssl x509 -in relay-cert.pem -outform DER | shasum -a 256`.

Pass the pin to a publisher daemon (stop a running daemon first if its saved policy differs) with
`got daemon start --relay relay.example:7443 --relay-cert-pin <hex>`, or to a foreground publisher with
`got publish --relay relay.example:7443 --relay-cert-pin <hex>` (likewise `got serve` and `got seed`).
Consumers never set it: consumers speak ordinary unencrypted-to-relay BitTorrent TCP to the relay
endpoint, never the TLS publisher listener, and verify signed content on their own.

**Lifetime limit — default relay certificates are ephemeral.** `got-relay` generates a brand-new
self-signed certificate on every process start (it is never saved to disk and expires after 24 hours).
A pin therefore **stops matching after any `got-relay` restart**: publisher dials then fail with
`relay certificate pin mismatch` and routes stay unregistered until you recompute the new relay's pin
and update `GOT_RELAY_CERT_PIN` or `--relay-cert-pin` and restart the publisher daemon with the new
policy. Pinning fits automated setups that pin immediately after each relay launch; for a static
`got-relay` service left unpinned, TLS still provides passive-observer encryption and content
integrity still comes from chunk hashes and snapshot signatures. A pin is a public fingerprint, not
a secret: the daemon persists it in `daemon.json` (`network.relayCertPin`) and includes it in policy
conflict messages, while key contents still never enter status, logs, or arguments.

## Let a blocked publisher use the exit

On the publisher, name the relay and run:

```console
$ got daemon start --relay relay.example:7443
```

A private relay additionally needs its key, installed at a separate owner-only path:

```console
$ got daemon start --relay relay.example:7443 --relay-key-file /secure/publisher.key
```

The equivalent environment is `GOT_RELAY=relay.example:7443`, for a private relay
`GOT_RELAY_KEY_FILE=/secure/publisher.key`, and optionally `GOT_RELAY_CERT_PIN=<64-hex>` for pinning.
`got publish`, `got serve`, and `got seed` accept the same publisher flags (`--relay`,
`--relay-key-file`, `--relay-cert-pin` and their environment forms) when running their foreground
seeder. Consumer commands accept none of them.

The daemon persists the relay endpoint, key-file path, and public certificate pin, never key
contents. If the running daemon has a different network policy, stop it and start it again with the
new policy rather than silently switching routes. `--advertise`/`GOT_ADVERTISE` conflicts with relay
configuration: do not assert a separate public identity for the same publisher. Direct public
addresses remain in peer hints. Relay hints follow route readiness, not just session liveness —
and route readiness gates **live address getters and newly written carriers**, never retroactive
rewrites of carriers already published or copied out of the process:

- **Per-infohash live getters** (`Peer.AdvertiseAddrsFor`, `Seeder.AddrsFor`) return the relay
  endpoint for infohash `H` only while the publisher session is `Connected()` and holds a live,
  server-acknowledged idle route for `H` (`RouteReady(H)` true). Once `H` is retired from the peer's
  relay route set (`Peer.dropRelay` calls `publisher.Drop` synchronously) or `H` leaves held-idle
  state (claimed by a consumer before its replacement is ACKed, lost stream, capacity refusal, or
  backoff retry), `H`'s relay entry is absent from **subsequent** `AdvertiseAddrsFor`/`AddrsFor`
  calls until a replacement registration is ACKed and held. A conflict on an unrelated hash does
  not withhold `H`'s hint while `H` itself is ready and owned by this session. Snapshot magnet and
  `packed` links built by `internal/publish` at publish time (`seeder.AddrsFor`) use this per-hash
  getter at the moment that publication is written; a magnet or `packed` link already printed or
  shared keeps whatever `x.pe` entries it was written with.
- **DHT peer-hint items (`got/v1/peers` mutable records)** are point-in-time snapshots, not live
  subscriptions:
  - **Daemon:** `namePublisher` (`internal/daemon/nameitem.go`) puts peer-hint items only when the
    DHT node exists and `NoAnnounce` is false, reading live `Engine.AdvertiseAddrsFor(infoHash)` at
    each put. Puts happen on sequence/infohash change, on the failure retry ladder, and on the
    refresh ticker (`GOT_DHT_ITEM_REFRESH` when set to a positive Go duration, else `45m`, the
    default `defaultItemRefresh`). Computed peer lists that are empty are skipped (and
    `dhtx.EncodePeerHints` refuses empty peer lists), so **an already-published peer-hint item is
    never overwritten with an empty set**: a stale relay address remains in that DHT record until
    a later non-empty put replaces it or the BEP-44 item expires (about two hours).
  - **Foreground `got publish` and `got serve`:** `startDiscovery` (`cmd/got/dht.go`, active whenever
    `publish` stays in foreground and for `serve`'s foreground process) snapshots unscoped
    `result.Seeder.Addrs()` at startup and on each new publication sequence, and republishes that
    cached `d.peers` list every `45m` (`itemRepublishInterval`) while announcing is enabled. It
    does not re-evaluate `AddrsFor` on republication ticks (known open issue #197 — see
    [Known limitations tracked in open issues](#known-limitations-tracked-in-open-issues)).
- **Session-wide unscoped relay hints** (`Peer.relayAddr` and `Peer.autoRelayAddr` used by
  `AdvertiseAddrs` and announce rungs, multi-hash signed pointer files and `.torrent` files written
  via `seeder.Addrs()`, and unscoped `Seeder.Addrs()`, which refreshes its explicit and auto relay
  entries over cached non-relay addresses on every call) include a relay endpoint only while that
  session is `Connected()`, `ReadyRoutes() > 0`, and `RouteConflicts() == 0`, so unscoped snapshots
  taken for new pointers never direct consumers toward a session that is down, conflicted, or
  holding zero ready routes. Pointer files and `.torrent` files already written on disk are
  likewise snapshots and are replaced only on a later write.

To return a stopped daemon to direct-only operation, run `got daemon start --relay=`. The explicitly empty
endpoint clears all persisted relay fields (endpoint, key-file path, pin, and saved `relayAuto`); an omitted `--relay`
flag leaves them unchanged. To clear only a saved pin while keeping the relay endpoint and key path, run
`got daemon start --relay-cert-pin=` (or set `GOT_RELAY_CERT_PIN` explicitly empty for an environment
override). Combining `--relay=` with a nonempty `--relay-key-file` or `--relay-cert-pin` is rejected,
combining `--relay-cert-pin=` with a nonempty `--relay-cert-pin` is rejected, and a key path or pin with
no endpoint is rejected. Foreground direct commands need `GOT_RELAY` and `GOT_RELAY_KEY_FILE` unset or
empty and no `--relay-cert-pin` value (leave `GOT_RELAY_CERT_PIN` unset or empty).

`got daemon status` reports `relayEndpoint`, `relayConnected`, and `relayRegisteredHashes` with `--json`,
and prints the same state in text. The number is a **ready-route count**, not a physical-torrent count; the
text calls it `registered routes`. One hybrid
artifact counts twice once both wire routes are held ready. Status never reports the key. There is no outbound relay session for an idle
daemon with no held hashes. Once registered, one shared session replenishes routes and reconnects
with bounded exponential backoff; daemon status and discovery do not wait for that reconnection.
`relayConnected` reports whether the shared yamux session is connected and `relayRegisteredHashes`
counts the routes this session currently holds ACKed and idle/ready for claim on it
(`Publisher.Registered()` equals `ReadyRoutes()`). A route stops counting as soon as its idle stream
is claimed by a consumer or fails, and counts again only once its replacement registration is ACKed
and held. A session whose routes are all in backoff retry loops therefore reports `relayConnected`
true with `relayRegisteredHashes` `0` (`registered routes 0`), never a stale count. When another publisher session holds one of the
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

## Discover public relays automatically with `--relay-auto` (publisher opt-in)

Direct seeding and an explicitly named `--relay` remain the defaults. `--relay-auto` (environment
`GOT_RELAY_AUTO`) is a **publisher-only, explicit opt-in** to public **keyless** relays discovered
from Got's DHT relay directory (BEP-5 infohash `2722a3a61433495108c8ff5264564404adbd7f35`). A relay
appears in that directory only when its operator started `got-relay` with the explicit `-announce`
flag (see [Directory announcement with `-announce`](#directory-announcement-with--announce-optional-public-relays-only)).
It is off by default, never enabled silently, and never a consumer setting: `got clone`, `got pull`,
and `got resolve` reject `--relay-auto`, and consumers need no relay flag or environment variable.

### Commands, environment, and bootstrap list

| Surface | `--relay-auto` behavior |
| --- | --- |
| `got daemon start` | `--relay-auto` sets `NetworkPolicy.RelayAuto` true and persists `"relayAuto": true` in `daemon.json` (`network.relayAuto`). Detached starts pass the explicit choice as `--relay-auto=true` or `--relay-auto=false` on the child command line. |
| `got daemon start --relay-auto=false` | Explicit `false` override: disables a saved `relayAuto` policy (and overrides first-start `GOT_RELAY_AUTO=true` on a fresh state root). |
| `GOT_RELAY_AUTO` on `got daemon start` | On the **first** start of a state root (no `daemon.json` yet), `1`, `true`, `yes`, or `on` (case-insensitive, trimmed) enable relay auto; any other value (including `0`, `false`, empty) leaves it off. On a **later** start of a stopped daemon, omitting `--relay-auto` reloads the saved `daemon.json` value — a changed `GOT_RELAY_AUTO` does not reshape a policy already saved. |
| `got publish`, `got serve`, `got seed` | Accept `--relay-auto` and `GOT_RELAY_AUTO` for their publisher peer (`--relay-auto` with `--no-announce` or `--announce=false` is refused before staging). If the `--relay-auto` flag is true, it wins over `GOT_RELAY_AUTO`; otherwise `GOT_RELAY_AUTO` decides using the same truthy set (`1`, `true`, `yes`, `on`, case-insensitive). Limit and remedy: on foreground commands `--relay-auto=false` does not mask a truthy `GOT_RELAY_AUTO`, so to turn auto-relay off for one foreground run set `GOT_RELAY_AUTO=0` (or unset it). |

Relay directory lookups share the publisher's DHT bootstrap list so private deployments never leak
relay lookups to public routers behind the operator's back:

- **Daemon:** `network.Bootstrap` (resolved from `--bootstrap` on first start, `GOT_DHT_BOOTSTRAP`, or
  saved `daemon.json`) is passed verbatim as `RelayBootstrap`. Empty uses the public DHT routers; a
  non-empty list never falls back to public routers. Limit and remedy: relay auto requires the DHT
  on the internet profile, so a private DHT directory requires `--bootstrap` (or `GOT_DHT_BOOTSTRAP`)
  pointing at that DHT's bootstrap nodes and `got-relay -announce-bootstrap` pointing at the same DHT.
- **Foreground `publish`/`serve`/`seed`:** `RelayBootstrap` is `swarm.SplitList` of `--bootstrap` if
  non-empty, otherwise `GOT_DHT_BOOTSTRAP` — the exact list the command's own DHT node uses. Empty
  uses public routers; non-empty `GOT_DHT_BOOTSTRAP` never falls back to public routers.

### When a session engages, rotates, and withdraws

One auto-relay controller runs on a background goroutine per peer and maintains at most one active
auto session:

- **Engage condition:** auto-relay is enabled, at least one torrent identity is currently held, and
  the pure direct announce addresses contain no public-routable edge (`PublicRoutableAddr` on direct
  addresses — excludes loopback, RFC1918/ULA private, link-local, multicast, unspecified, DNS names,
  and CGNAT `100.64.0.0/10`). UPnP private/CGNAT external answers do not count as public. Re-checks
  run on a 30-second interval and immediately when identities are held or dropped.
- **Idle peers never touch a relay:** a peer holding zero torrents never looks up, dials, or
  registers anything on a relay and advertises no auto relay hint.
- **Withdraw on direct reachability or idle:** when direct public reachability appears on a re-check
  (for example a router mapping or forward appears) or the last held identity is dropped, the
  controller closes the auto session (pump and `Publisher`) and withdraws auto relay hints. Direct
  non-relay hints (LAN and other direct addresses) are never removed by auto mode.
- **Lookup and candidate filtering (SSRF defense before any socket dial):** each directory `get_peers`
  lookup is bounded by a 15-second timeout (`relaydir.DefaultLookupTimeout`). Lookup results feed
  **only** relay candidate selection — never repository swarm peer lists or BitTorrent peer
  candidates. Before any TCP dial, candidates pass public-address filtering (`relaydir.FilterPublicCandidates`):
  IP literals only (no DNS resolution, IPv4-mapped IPv6 unmapped), global unicast only — loopback,
  RFC1918/ULA private, unspecified, link-local (which covers link-local metadata IPs such as
  `169.254.169.254`), link-local multicast, CGNAT `100.64.0.0/10`, multicast, ports outside
  `1`–`65535`, and DNS names are dropped, and surviving `host:port` endpoints are deduplicated
  and sorted. On the daemon, the configured `--blocklist` / `GOT_BLOCKLIST` ranger (`PeerConfig.IPBlocklist`)
  also filters candidates before dialing. Limit and remedy: `publish.Options` adds no foreground
  blocklist field, so foreground publishers rely on the built-in public-address filter alone; use
  daemon `--blocklist` if blocklist filtering of relay candidates is required.
- **Failures never break seeding:** dial failures (15-second dial and registration timeouts),
  capacity refusals, and non-conflict registration errors never fail publishing, holding, or
  seeding. The controller logs a warning at most once per failure/backoff step, rotates to the next
  candidate, and backs off exponentially from 2s up to 2m when candidates are exhausted or lookups
  fail (reset after a healthy attached session). A lookup returning zero filtered candidates sleeps
  the 30-second lookup retry interval before looking again.
- **Route conflicts and reconnects:** exclusive route conflicts (`got-relay route conflict`) are
  non-fatal: conflicted hashes are handled by `gotrelay.Publisher`'s built-in conflict-retry workers
  (1s–30s backoff) while healthy routes on the same session stay up; non-conflict failures on initial
  registration rotate candidates and apply backoff. `Publisher` reconnects brief session drops
  internally; the controller rotates to a different candidate when `Connected()` stays false
  continuously beyond the 30-second disconnect grace (checked on re-check ticks) or when the session
  pump exits.

### Peer hints and daemon status reporting

Auto hints follow the same route-readiness gating as explicit relay hints, and explicit relay state
stays untouched in auto mode:

- **Per-infohash live getters** (`AdvertiseAddrsFor`, `Seeder.AddrsFor`, and therefore single-hash
  magnet/`packed` links built at publish time from `Seeder.AddrsFor`) include the auto endpoint for
  infohash `H` only while `RouteReady(H)` holds on the auto session (`Connected()` and an ACKed idle
  route held for `H`). Dropping `H` or losing its ACKed idle route removes the auto endpoint from
  `H`'s subsequent live getter results; unrelated hashes are unaffected. Auto endpoints are tracked
  separately from `p.relayEndpoint`, so explicit `--relay` state is never overwritten by auto mode.
- **DHT peer-hint items and unscoped hints** follow the publish-time/put-time rules described under
  [Let a blocked publisher use the exit](#let-a-blocked-publisher-use-the-exit): daemon DHT peer-hint
  items re-read `Engine.AdvertiseAddrsFor(infoHash)` on each non-empty put (sequence change, retry
  ladder, or `GOT_DHT_ITEM_REFRESH` / 45-minute cadence), while foreground `publish`/`serve` DHT
  peer-hint items reuse the cached unscoped `Seeder.Addrs()` snapshot taken at startup or new
  publication (issue #197). Unscoped getters (`AdvertiseAddrs`, announce rungs, `Seeder.Addrs()`)
  and unscoped multi-hash pointer or `.torrent` files built from them include the auto endpoint
  only while the auto session is connected, holds at least one ready route (`ReadyRoutes() > 0`),
  and has zero route conflicts (`RouteConflicts() == 0`). Live getter calls strip stale auto
  endpoints whenever the selected endpoint changes or the session withdraws, but already-published
  DHT items, already-shared links, and files already written keep their recorded hints until
  refreshed, replaced, or expired.
- **Status fields — no new protocol or JSON fields:** auto state flows through `RelayState()` and
  `RelayRouteConflicts()` into `got daemon status` under the existing fields:
  - `relayEndpoint`: the selected auto endpoint `host:port`, or `""` before any candidate session is
    attached and after the session withdraws.
  - `relayConnected`: whether the active auto publisher session is connected (`false` when none).
  - `relayRegisteredHashes`: ready held idle routes on the active auto session (the same count as
    `Publisher.Registered()`, `0` when no session is attached — claimed routes and routes in backoff
    do not count).
  - `relayRouteConflicts`: active conflicted hash routes on the auto session (`0` when none).
  - In `got daemon status --json`, `relayEndpoint`, `relayConnected`, `relayRegisteredHashes`, and
    `relayRouteConflicts` use `omitempty`, so an empty endpoint, `false`, or `0` omits that JSON key.
    In text status, the `got-relay: <endpoint>; connected <true|false>; registered routes <n>` line
    prints only once `relayEndpoint` is non-empty (a candidate endpoint is attached), and the
    `got-relay route conflict: ...` line prints while `relayRouteConflicts > 0`. To verify policy
    configuration even before any relay attaches, read `"relayAuto"` under `"network"` in
    `daemon.json`; policy descriptions also include `relay auto` while enabled.

### Local daemon handoff

- When `got publish` hands seeding to a local daemon, the foreground publisher strips its `RelayAuto`
  option (the same rule as `RelayEndpoint`) so the foreground process never opens a competing auto
  session for the same infohashes. Handoff overrides carry `RelayAuto` (`--relay-auto` flag true, or
  `GOT_RELAY_AUTO` from the environment) to the daemon so it starts with, or matches, that policy —
  an explicit conflict with an already-running daemon's policy is refused with the mismatch text
  above and foreground seeding continues.
- If local daemon handoff fails after staging, the foreground seeder reattaches auto-relay with
  `AttachRelayAuto` (idempotent; updates bootstrap if already attached; a failure is warned on
  stderr and never drops verified foreground seeding).
- `got serve` and `got seed` keep their foreground seeder after registering with the daemon. Limit and
  remedy: two local processes holding the same infohash can compete for exclusive routes on one
  relay (the loser reports `relayRouteConflicts` and serves over direct paths until routes free);
  pass `--no-daemon` to run only the foreground publisher without daemon registration.

### Refusals and exact substrings

Invalid combinations fail validation before staging or opening peer sockets on foreground commands
and before starting a daemon engine on daemon starts. Every daemon policy refusal wraps
`ErrBadNetworkPolicy` (`invalid daemon network policy`); messages contain these exact substrings:

| Combination | Error substring | Remedy |
| --- | --- | --- |
| `RelayAuto` with `--relay`, `--relay-key-file`, or `--relay-cert-pin` (any one of them; `GOT_RELAY*` equivalents) | `relay-auto cannot be combined with --relay, --relay-key-file, or --relay-cert-pin` | Drop `--relay-auto`, or drop the explicit `--relay*` settings to use auto-discovered public relays. |
| `RelayAuto` with `--advertise` / `GOT_ADVERTISE` | `relay-auto cannot be combined with --advertise` | Remove the advertise pin, or use `--relay` / direct seeding instead of `--relay-auto`. |
| `RelayAuto` with `ProfileLoopback` (`--profile loopback`, checked before the offline check) | `relay-auto cannot be used with the loopback profile` | Use the default internet profile (`--profile internet` or omit `--profile`). |
| `RelayAuto` with DHT off (`--offline` or `GOT_DHT=off`, or `DHT: off` in daemon policy) | `relay-auto requires the DHT (incompatible with --offline)` | Remove `--offline`, unset or set `GOT_DHT=on`, or drop `--relay-auto`. |
| `RelayAuto` with `--no-announce` (or `--announce=false`) | `relay-auto cannot be combined with --no-announce` | Remove `--no-announce` / `--announce=false`, or drop `--relay-auto`. Auto-advertising through a relay conflicts with suppressing peer announces. |
| Non-public `torrentx.PeerConfig` (`Public: false`) with `RelayAuto` (library `OpenPeer` check) | `relay-auto requires a public listener` | Use a `Public: true` peer config, or leave `RelayAuto` false. |
| `--relay=` (`ClearRelay`) together with explicit `--relay-auto=true` | `explicit relay disable cannot be combined with --relay-auto` | Choose one: `--relay=` alone already disables saved `RelayAuto` and restores direct-only; pass `--relay-auto=false` without `--relay=` to disable only relay auto. |

On a **running** daemon, `CheckNetworkPolicyMatches` / `policyConflicts` refuse a start or handoff
whose explicit `PolicyOverrides` disagree with the saved policy. The returned error has the form
`running daemon uses ...; <conflict>; stop it with 'got daemon stop' and start it again` with one of
these conflict substrings:

| Explicit request vs saved policy | Conflict substring |
| --- | --- |
| `ov.RelayAuto` true against saved `RelayAuto: false` | `relay auto is off but this request enables it` |
| `ov.RelayAuto` false against saved `RelayAuto: true` | `relay auto is on but this request disables it` |
| Explicit non-empty `--relay` with `--relay-auto` omitted against saved `RelayAuto: true` | `relay auto is on but this request names a relay endpoint` (alongside the `relay endpoint` mismatch) |
| `--relay=` (`ov.ClearRelay`) against saved `RelayAuto: true` (or saved explicit relay fields) | `relay is configured but this request names --relay=` |

Remedy for any running-daemon mismatch: run `got daemon stop` first, then `got daemon start` with the
new policy — a running daemon never silently switches policy. Resolution precedence when a daemon
is **not** running (or resolving a fresh policy):

- `ResolveNetworkPolicy` applies `ClearRelay` by clearing endpoint, key file, pin, and `RelayAuto`
  (`false`); `ov.RelayAuto = false` with `ClearRelay` is accepted and consistent.
- Without `ClearRelay`, a non-empty `ov.RelayEndpoint` with `ov.RelayAuto == nil` also sets
  `policy.RelayAuto = false` so naming a `--relay` on a stopped daemon cleanly replaces a saved auto
  policy. Passing both `ov.RelayEndpoint` and `ov.RelayAuto = true` is refused by `Validate`.

### Security boundary of auto-discovered public relays

Auto-discovered public relays are **unpinned** and **unauthenticated by the directory**:

- **No certificate pin and no operator identity proof.** Default public `got-relay` presents an
  ephemeral self-signed certificate; auto mode dials with `DialPublisher` without `CertPin` using
  TLS 1.3 with `InsecureSkipVerify` and ALPN `got-relay/2`. Neither a BEP-5 `announce_peer` entry nor
  a DHT lookup proves who operates a relay IP. Limit and remedy: if you need to pin a relay's
  certificate or authenticate to a known relay operator, do not use `--relay-auto` — name the relay
  explicitly with `--relay HOST:PORT --relay-cert-pin HEX` (and `--relay-key-file` for a private
  relay, or run your own `got-relay` with a stable certificate and pin it).
- **What a relay or active network attacker can see and do.** An active network man-in-the-middle
  between publisher and relay, or a malicious relay operator, can observe the publisher's source IP,
  the route infohashes registered on that relay, consumer source IPs connecting through the relay,
  and timing/volume metadata. It can also refuse service, stall connections, or blackhole relayed
  traffic (availability loss only). Remedy: the controller rotates candidates with bounded backoff
  and withdraws unready hints automatically; direct hints remain present whenever available, and
  you can pin/name a trusted relay with `--relay`.
- **What a relay or MITM can never do.** Because consumers verify every SHA-256 chunk hash and
  ML-DSA-87 snapshot signature, a relay or MITM can never forge content, snapshots, refs, or
  repository identity. Unrelayed direct hints (LAN or direct addresses when present) remain
  advertised alongside relay hints, so consumers can still try direct seeders.
- **Hostile DHT replies are filtered, not trusted.** Honest BEP-5 nodes bind recorded IPs to UDP
  source IPs, but a hostile DHT node can fabricate `get_peers` `values` strings. Public-address
  filtering (plus daemon blocklist filtering) therefore runs on every candidate before any socket
  is dialed, so loopback, private, link-local, cloud-metadata, CGNAT, and port-0 addresses from a
  poisoned directory are never dialed. Directory entries are availability hints only — never swarm
  peers, never a trust anchor.

### Known limitations tracked in open issues

Issues filed during #195 review are deliberately left open and are **not** fixed by `--relay-auto`
or `got-relay -announce` (see [docs/decisions.md](decisions.md), "Related defects filed during review"):

- **BEP-5 torrent announces do not carry a relay's public IP ([#196](https://github.com/pijalu/got/issues/196)).**
  `announce_peer` for a torrent infohash pairs the DHT UDP source IP with a TCP port. Behind NAT or
  CGNAT with no proven direct mapping, BEP-5 `get_peers` for the torrent infohash can return
  (NAT external IP, local or relay TCP port) — an undialable peer entry — and in the foreground
  `seederPort` can take the relay port from `Seeder.Addrs()[0]` and pair it with the publisher's NAT
  UDP IP. Relay endpoints reach consumers through signed BEP-44 peer-hint items (`got1` resolution,
  proven end to end by `TestE2EDaemonRelayIDOnlyDHTPeerHintsClone`), pointer/magnet/packed `x.pe`
  hints, and explicit peer hints — not by `get_peers` on the directory infohash (directory
  candidates are used only for auto-relay discovery, never returned as torrent swarm peers).
- **Foreground DHT peer-hint items cache their peer list ([#197](https://github.com/pijalu/got/issues/197)).**
  Foreground `got publish` and `got serve` republish `d.peers` captured at startup or the last new
  publication sequence instead of live `AddrsFor`, and keep `d.port` from startup. Between
  publications, a dropped or unready foreground relay route can remain in foreground DHT peer-hint
  items until a later publication updates `d.peers` or the BEP-44 record expires. Live getters and
  newly written magnet/`packed` links still apply `RouteReady(H)`, and daemon DHT peer-hint items
  refresh from `Engine.AdvertiseAddrsFor` on the daemon cadence (non-empty puts only). Remedy: prefer
  daemon seeding or fresh pointer/magnet locators, or restart foreground publishing after a relay
  change when consumers rely on foreground DHT peer hints.
- **UPnP `Map` success behind CGNAT or double NAT ([#198](https://github.com/pijalu/got/issues/198)).**
  `upnpMapper` sets `ok=true` once `AddPortMapping` succeeds without requiring a public
  `GetExternalIPAddress()`, and `collectEdgeAddrs` also appends `mappedHost`/`mappedPort`
  unconditionally after adding public `edgeIP`. `Map` `ok` therefore proves gateway mapping
  acknowledgement, not public inbound reachability, and `AdvertisedPort()` or secondary `mappedHost`
  hints can carry a private/CGNAT WAN port or IP. `--relay-auto` does **not** treat that as public
  direct reachability: `hasPublicDirectAddr` checks `PublicRoutableAddr` on `announceAddrs` output,
  which rejects private and CGNAT addresses.
- **Library `Seeder.AttachRelay` re-targeting ([#199](https://github.com/pijalu/got/issues/199)).**
  Re-calling `Seeder.AttachRelay` on a live `Seeder` with a **different** endpoint, key file, or pin
  updates `p.relayEndpoint` fields without replacing an existing `p.relay` session, so new routes
  can still register on the old relay while hints name the new endpoint (and `p.relayEndpoint` has
  unsynchronised reads under concurrent calls). `AttachRelay` is safe for its documented idempotent
  same-endpoint case when no different live session exists (as in foreground handoff-failure
  recovery). Auto-relay never calls `AttachRelay` or `setRelayTarget` — it uses its own controller,
  listener, and `Publisher` session. Library callers must not re-target a live `Seeder` with
  `AttachRelay` until #199 is fixed.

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
claim. Public-cloud reachability, fresh beacon-only clone acceptance from an external test host once a mutually reachable public route exists, and Internet-scale behavior
must still be measured for the chosen deployment.
