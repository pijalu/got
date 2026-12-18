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
client disconnects. See [Remote daemon as a seedbox](seeding.md#remote-daemon-as-a-seedbox).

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
key. A shared community key cannot isolate a malicious publisher from route/availability abuse, so use
separate service instances/keys for mutually untrusted publisher groups. Moderation on a public relay
is bounded by the same connection, registration, and per-peer limits a private one uses.

Keep the service's default bounds or set `-setup-timeout`, `-max-setup`, `-max-setup-per-ip`,
`-max-idle`, `-max-idle-per-publisher`, and `-max-active`. `got-relay -help` prints the current
defaults. The measured macOS arm64 development build is 7,424,690 bytes (7.08 MiB): the TLS
publisher leg costs about 3.4 MiB over the 3.82 MiB a plaintext relay used to be. It does not
link Got's repository engines or the anacrolix torrent client. Successful and in-progress
registrations each have bounded global/per-publisher slots; slow setup also has a hard deadline.

The control protocol is deliberately Got-specific, not a SOCKS or HTTP proxy, a VPN, or arbitrary TCP
forwarding. The publisher leg is a TLS 1.3 session whose key comes from the handshake, not from a
file: the relay presents a fresh ephemeral certificate for its own process, and the publisher does
not verify it, because an ephemeral relay certificate is not an identity. That buys confidentiality
and forward secrecy on the leg that crosses whatever blocks the publisher; it makes no promise about
the relay operator, who still sees the sessions it relays. Registrations select only 20-byte routing
identities. For hybrid metadata, the v2 value is the first 20 bytes of the full identity; full-hash
verification never uses that truncation. A consumer must start with an ordinary BitTorrent handshake;
there is no destination field a client can use to dial an arbitrary host. Multiplexing carries many
registrations and active peers over the publisher's one outbound TCP session. Initial routes for one
artifact are acknowledged as a group, partial new registrations roll back, and ambiguous routes are
refused.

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
the relay hint appears only after its first infohash registration succeeds.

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
pid=47516
log file /var/lib/got/got-relay.log
$ got daemon start --remote-listen 0.0.0.0:7073 \
    --remote-tls-cert /etc/got/remote.crt --remote-tls-key /etc/got/remote.key \
    --remote-basic-file /etc/got/credentials.json --remote-source-roots /srv \
    --remote-public --relay 127.0.0.1:7443
```

`got daemon status` then reports the two roles separately: `remote control: listening on 0.0.0.0:7073`
for the control plane, and `got-relay: 127.0.0.1:7443; connected true; registered routes 4` once the
daemon has publications to route (`connected false; registered routes 0` until then). The protected
seedbox side — provisioning the certificate and credential file, and using it from another machine —
is in [Remote daemon as a seedbox](seeding.md#remote-daemon-as-a-seedbox).

## Failure and abuse boundary

A relay can observe connection metadata, infohashes, and the public repository bytes it relays, delay or
drop traffic, or disappear. It cannot produce a valid signed publication or alter a verified chunk
without detection. A failed relay is an availability failure, never an integrity success or a reason to
relax signature/hash checks. Direct hints and other seeders remain useful, and a remote Got daemon can
provide an independent copy.

A public relay accepts publishers it has no way to vet: the reachability it provides is open by
design, and its only defence is the connection, registration, and capacity bounds above. Operators who
need to know who registers routes run it private with a key file.

The public listener accepts only bounded publisher sessions (TLS, optional key proof) and standard
BitTorrent sessions with a registered infohash. It does not expose repository storage, signing keys,
relay credentials to consumers, arbitrary file access, remote administration, or general-purpose
network egress.

Current coverage includes real loopback BitTorrent, relay-only publication and daemon clones with
matching HEAD/content, concurrent legacy/extended-route consumers, slow consumers, large half-closed
transfers, public relay with no key at all, private relay refusal of a wrong or missing key, a
captured publisher leg that leaks neither the infohash nor the relayed handshake, key-permission
refusal, setup/idle/pending/active resource bounds, restart/reconnect, drop/re-hold, ambiguous-route
refusal, and clean shutdown. Two hybrid artifacts hold **four routes on one publisher TCP session**;
relay tests also assert that no repository payload or metainfo files appear in the relay home. The
remote-daemon seedbox E2E covers v1 and hybrid, persists exact snapshot/chunk metainfo, and clones
after the original publisher stops. These are precise local measurements, not an Internet capacity
claim. Public-cloud reachability, fresh beacon-only Segfault acceptance, and Internet-scale behavior
must still be measured for the chosen deployment.
