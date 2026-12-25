# Share through a relay

A home connection, a mobile link, or an office firewall cannot accept inbound peers. When
your machine cannot be dialled, a relay gives the publication a public address: `got-relay`
is a small addon on any host with a public TCP port that forwards peer sessions over an
outbound connection your daemon opens. It stores no repository data, needs no key to be
public, and is never configured on the consumer side — the beacon still works unchanged.

You need one host the swarm can dial: a VPS, a rented box, or a relay run by someone you
already trust. Everything else happens on the machine that holds the repository.

## 1 · Start the relay on the public host

```console
$ got-relay -listen :7443
listening on [::]:7443
pid=90659
log file got-relay.log
```

The command returns once the listener is bound and leaves the relay running in the
background; it prints the bound address, its process ID, and the log it appends to. Open
the TCP port on that host — nothing else is needed there: no UDP listener, tracker, DHT
node, Git installation, repository checkout, or Got identity. The single UDP exception is
opt-in [directory announcement with `-announce`](../relay.md#directory-announcement-with--announce-optional-public-relays-only),
which advertises a public relay in Got's DHT relay directory; without `-announce`, `got-relay`
opens no UDP socket.

`-foreground` keeps the relay on stdout and stderr for a service manager, and
`-log-file PATH` writes the detached log elsewhere. To stop a detached relay, terminate the
process ID it printed.

## 2 · Point your publisher at it

```console
$ got daemon start --relay relay.example:7443
daemon started: pid 91019, version v0.1.145, protocol 1, state /home/jon/.local/state/got
```

The endpoint is saved with the daemon, so later `got daemon start` commands keep it. A
daemon already running with another network policy refuses to change policy under you:
`got daemon stop` first, then start it with the relay. A private relay additionally needs
its key, installed at a separate owner-only path:

```console
$ got daemon start --relay relay.example:7443 --relay-key-file /secure/publisher.key
```

## 3 · Publish

```console
$ got publish
beacon got1vrv72asf3knn7zqsuyn4nvro4v5uhwe6jrwsuuy3ysvpa2babozqkkwtsmtfgqyzo2sbtomurcr7jnrdmze3nhiw65iwlmrzu6gq2pt2qq6kvrvb4dqobxt6bkuzzipy
sequence 1
chunks 1 (new 1, already staged 0)
publication ready
daemon is seeding repository; publish complete
```

The beacon is the same string a direct publisher prints, and it is what you send. The
signed pointer inside the publication carries the relay address next to any direct peer
hints, so nothing about the reader's install changes.

## 4 · Confirm the exit is live

```console
$ got daemon status
daemon running: pid 91019, version v0.1.145, protocol 1, uptime 32s
got-relay: relay.example:7443; connected true; registered routes 2
```

`registered routes` counts the 20-byte routing identities currently held ACKed and idle
ready for claim on this publisher's session (not workers backing off and not streams already
claimed by consumers); a hybrid artifact counts twice once both routes are held ready, and
one repository's first publication is commonly 2 to 4 routes. Before anything is published
the same line reads `connected false; registered routes 0` (or `connected true; registered
routes 0` if the session is up while its routes are in retry backoff).

## 5 · Consumers

```console
$ got clone 'got1…'
```

No relay flag, no key, no set-up. The consumer tries ordinary peers and may also reseed the
verified bytes. A private relay's key authorizes publisher registration on the relay; it is
not a consumer credential, and the repository's ML-DSA-87 signature remains the trust
anchor.

## Optional: automatic public relay discovery

Instead of naming a relay you already know, a publisher can explicitly opt in to public,
keyless `got-relay` exits that operators have announced to Got's DHT relay directory:

```console
$ got daemon start --relay-auto
```

It is off by default, works only on the publisher (consumers reject it), and requires the
internet profile, the DHT, and peer announcing (never combine it with `--offline`,
`--no-announce`, or `--advertise`). It also refuses `--relay`, `--relay-key-file`, and
`--relay-cert-pin`: auto-discovered relays cannot be pinned or pre-authenticated. The
publisher opens one auto session only while it holds at least one torrent identity and
has no public-routable direct address, and closes it when public direct reachability
appears. Auto relays are **unpinned** (self-signed TLS certificate accepted without a pin),
so prefer `--relay HOST:PORT --relay-cert-pin HEX` when you know and trust a relay. Full
flag/environment precedence, limits, and security boundary:
[Discover public relays automatically with `--relay-auto`](../relay.md#discover-public-relays-automatically-with---relay-auto-publisher-opt-in).

## Return to direct operation

```console
$ got daemon start --relay=
```

The explicitly empty endpoint clears the saved relay endpoint, key-file path, certificate
pin, and saved relay auto (`relayAuto`) and restores direct-only seeding. An omitted `--relay`
flag leaves saved settings alone. To disable only a saved relay auto policy, run
`got daemon start --relay-auto=false` on a stopped daemon (do not combine `--relay=` with
`--relay-auto=true`). To remove only a saved certificate pin while keeping the relay, use
`got daemon start --relay-cert-pin=` instead.

## Private relay

```console
$ got-relay -keygen /etc/got-relay/publisher.key
created private publisher key at /etc/got-relay/publisher.key (never commit or print it)
$ got-relay -listen :7443 -key-file /etc/got-relay/publisher.key
listening on [::]:7443
pid=54353
log file got-relay.log
```

The keygen command writes a new 32-byte random key with mode `0600`, refuses to overwrite
an existing file, and never prints the key. Give that key only to publishers allowed to
register routes on this relay, through a secret channel. Use separate relay instances or
keys for publisher groups that do not trust each other.

## Limits

A relay sees connection metadata, info-hashes, and the public bytes it relays, and it can
delay, drop, or refuse traffic; it cannot produce a valid signed publication or alter a
verified chunk without detection. Direct hints and other seeders keep working, so a relay
failure is an availability problem, never a reason to relax signature or hash checks.

A public relay accepts any publisher: that openness is the point. To keep a stranger from
co-registering an infohash you already serve, routes are owned exclusively by one publisher
session at a time by default and released when its last stream closes; capacity bounds and
per-source-IP quotas limit sessions, idle routes, and active consumers. Operators who want
several publisher sessions sharing one infohash pass `-allow-shared-routes` to `got-relay`.
Operators who need to know who registers routes run it private. Publishers can also pass
`--relay-cert-pin` (`GOT_RELAY_CERT_PIN`) to pin the SHA-256 of the relay's TLS certificate so an
active man-in-the-middle on the publisher leg is rejected during the TLS handshake; because the
default `got-relay` mints a fresh ephemeral certificate on each start, the pin must be updated
after a relay restart. [Relay exits and remote seedboxes](../relay.md) documents the operator
side: ownership, bounds, the control protocol, certificate pinning, and the failure model.

## One host can run both roles

A dedicated host often serves as the public exit for its own publications and as your
protected seedbox at the same time — two processes, two ports, no shared credentials.
[Advanced quick start: a daemon on a dedicated host](remote-daemon.md) sets both up.
