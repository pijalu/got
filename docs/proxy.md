# `got-proxy`: an optional public exit endpoint

`got-proxy` is a small, standalone addon for a publisher that cannot accept inbound connections.
It is the public **middleman/exit endpoint** for that publisher: the publisher makes an authenticated
outbound connection, advertises the proxy's `host:port`, and the proxy relays ordinary BitTorrent peer
sessions back to the publisher. It does not become the repository's host or a discovery/trust authority.

A hybrid artifact has two 20-byte proxy routes (legacy and truncated v2), both on the publisher's same
authenticated TCP session. Consumers use the ordinary identities and need no proxy setup. See
[hybrid publications](bittorrent-v2.md).

## Three ways to keep a publication seeded

| Role | Where content lives | What provides public availability |
| --- | --- | --- |
| Direct Got daemon | The publisher's existing repository/cache | The publisher's direct public address or a UPnP/PCP/NAT-PMP mapping |
| Got daemon plus `got-proxy` | Still the publisher's repository/cache; the proxy has no repository store | The proxy's public TCP endpoint, reached through the publisher's outbound session |
| Remote Got daemon (seedbox) | The remote daemon's own verified mirror and persistent cache | A separate, well-connected machine that fetched and now serves the publication |

Direct seeding remains the default. The proxy is only a remedy for the second case; it is never
required by a consumer or silently enabled. A remote daemon is a full Got seedbox, not a `got-proxy`:
remote clone/pull verifies and stores content on that remote host and continues seeding after the
client disconnects. See [Remote daemon as a seedbox](seeding.md#remote-daemon-as-a-seedbox).

Independent operators can run either kind of availability service for a community or federation.
Neither role can sign a publication, assign its identity, rewrite its refs, or replace DHT/discovery.
Consumers still start with the same beacon and verify the same signed snapshot, chunks, and Git refs.
A proxy operator provides reachability only; a seedbox operator provides an additional verified copy.

## Run a dedicated proxy service

Install only the addon on the public host (Go 1.27 or newer), or copy `got-proxy` from the matching
release archive:

```console
$ go install github.com/pijalu/got/cmd/got-proxy@latest
```

1. Create a publisher key with `got-proxy -keygen /etc/got-proxy/publisher.key`. The command creates a
   new 32-byte random key with mode `0600`, refuses to overwrite an existing file, and never prints the
   key. The parent directory must already exist and be private to the service operator.
2. Give that key only to publishers authorized to use this service, through a secret channel. Possession
   of the key authorizes publisher registration; it is not a consumer credential or a repository signing
   key. A shared community key cannot isolate a malicious publisher from route/availability abuse, so use
   separate service instances/keys for mutually untrusted publisher groups.
3. Run `got-proxy -listen :7443 -key-file /etc/got-proxy/publisher.key` under the host's service manager.
   Open the selected public TCP port. No UDP listener, tracker, DHT node, Git installation, repository
   checkout, or Got identity is needed on the proxy host.
4. Keep the service's default bounds or set `-setup-timeout`, `-max-setup`, `-max-setup-per-ip`,
   `-max-idle`, `-max-idle-per-publisher`, and `-max-active`. `got-proxy -help` prints the current
   defaults. The measured macOS arm64 development build is 4,005,666 bytes (3.82 MiB) and does not
   link Got's repository engines or the anacrolix torrent client. Successful and in-progress
   registrations each have bounded global/per-publisher slots; slow setup also has a hard deadline.

The control protocol is deliberately Got-specific, not SOCKS, HTTP proxying, a VPN, or arbitrary TCP
forwarding. Publisher authentication uses a fresh challenge and HMAC-SHA-256. Registrations select only
20-byte routing identities. For hybrid metadata, the v2 value is the first 20 bytes of the full identity;
full-hash verification never uses that truncation. A consumer must start with an ordinary BitTorrent
handshake; there is no destination field a client can use to dial an arbitrary host. Multiplexing carries
many registrations and active peers over the publisher's one outbound TCP session. Initial routes for one
artifact are acknowledged as a group, partial new registrations roll back, and ambiguous routes are refused.

## Let a blocked publisher use the exit

On the publisher, install the key at a separate owner-only path, then run:

```console
$ got daemon start --proxy proxy.example:7443 --proxy-key-file /secure/publisher.key
```

The equivalent environment is `GOT_PROXY=proxy.example:7443` and
`GOT_PROXY_KEY_FILE=/secure/publisher.key`. `got publish`, `got serve`, and `got seed` accept the same
two publisher flags when running their foreground seeder. Consumer commands do not accept them.

The daemon persists only the proxy endpoint and key-file path, never key contents. If the running daemon
has a different network policy, stop it and start it again with the new policy rather than silently
switching routes. `--advertise`/`GOT_ADVERTISE` conflicts with proxy configuration: do not assert a
separate public identity for the same publisher. Direct public addresses remain in the peer hints, and
the proxy hint appears only after its first infohash registration succeeds.

To return a stopped daemon to direct-only operation, run `got daemon start --proxy=`. The explicitly empty
endpoint clears both persisted proxy fields; an omitted `--proxy` flag leaves them unchanged. Combining the
empty endpoint with a nonempty proxy key path is rejected. Foreground direct commands need both proxy
environment variables unset or empty.

`got daemon status` reports `proxyEndpoint`, `proxyConnected`, and `proxyRegisteredHashes` with `--json`,
and prints the same state in text. The JSON field name is retained for compatibility, but the number is
a **route count**, not a physical-torrent count; the text calls it `registered routes`. One hybrid
artifact counts twice. Status never reports the key. There is no outbound proxy session for an idle
daemon with no held hashes. Once registered, one shared session replenishes routes and reconnects
with bounded exponential backoff; daemon status and discovery do not wait for that reconnection.

The consumer needs no key, no proxy flag, and no special transport:

```console
$ got clone 'got1…'
```

The signed pointer includes the proxy address alongside any direct addresses. The consumer tries
ordinary peers and may also reseed the verified bytes. Proxy authentication proves publisher service
authorization, not repository authorship; the repository's ML-DSA-87 signature remains the trust anchor.

## Failure and abuse boundary

A proxy can observe connection metadata, infohashes, and the public repository bytes it relays, delay or
drop traffic, or disappear. It cannot produce a valid signed publication or alter a verified chunk
without detection. A failed proxy is an availability failure, never an integrity success or a reason to
relax signature/hash checks. Direct hints and other seeders remain useful, and a remote Got daemon can
provide an independent copy.

The public listener accepts only bounded publisher authentication and standard BitTorrent sessions with
a registered infohash. It does not expose repository storage, signing keys, proxy credentials to
consumers, arbitrary file access, remote administration, or general-purpose network egress.

Current coverage includes real loopback BitTorrent, proxy-only publication and daemon clones with
matching HEAD/content, concurrent legacy/extended-route consumers, slow consumers, large half-closed
transfers, authentication/key-permission refusal, setup/idle/pending/active resource bounds,
restart/reconnect, drop/re-hold, ambiguous-route refusal, and clean shutdown. Two hybrid artifacts hold
**four routes on one authenticated publisher TCP session**; proxy tests also assert that no repository
payload or metainfo files appear in the proxy home. The remote-daemon seedbox E2E covers v1 and hybrid,
persists exact snapshot/chunk metainfo, and clones after the original publisher stops. These are precise
local measurements, not an Internet capacity claim. Public-cloud reachability, fresh beacon-only
Segfault acceptance, and Internet-scale behavior must still be measured for the chosen deployment.
