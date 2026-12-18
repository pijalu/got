# got-relay: optional reverse BitTorrent relay

Status: relay implementation and documentation are merged through PR #121 (`ed62ed56`), closing #115. Hybrid route registration and persistent seedbox evidence landed under #120 V5. Direct server-free publication remains supported and is the default. The checkboxes in §12 are the restart record: public deployment and fresh two-network acceptance remain unverified; loopback/private evidence is not public-network acceptance.

Transport revision: a relay now runs public by default (no publisher key; `-key-file` makes it private), and the publisher leg is always encrypted by a fresh TLS 1.3 handshake instead of a pre-shared key alone. §4.2 and §5 state the current contract; a build from another transport version is refused inside the handshake.

## 1. Problem and outcome

A new got swarm can contain only the publisher and one consumer. If neither can accept a usable inbound connection, tracker and DHT discovery can succeed while every data dial fails. UPnP, NAT-PMP, and PCP cannot fix an unsupported or disabled gateway service or provider-controlled CGNAT. BEP 55 needs a third, already-connected relay peer, which a fresh two-peer swarm does not have.

`got-relay` supplies an optional availability path:

1. An operator runs `got-relay` on a host with a public TCP listener.
2. The publisher makes an outbound encrypted connection to it; a private relay additionally requires the publisher key.
3. The publication's ordinary signed peer hints include the relay endpoint.
4. A consumer dials that endpoint as a normal BitTorrent peer, with no got-relay-specific configuration.
5. The relay joins the consumer to an outbound publisher stream for the same infohash.

The consumer command remains `got clone got1...`, with fresh state and no `--peer`, pointer file, manual address, tunnel, shared cache, or consumer credential.

A public TCP host is a real deployment prerequisite. Running the relay on another CGNAT-only host does not create public reachability.

### 1.1 Three distinct availability roles

The design has three roles. They may be operated by the publisher, by different community operators, or by any federation of independent operators; none becomes a signing, discovery, or repository authority.

| Role | Runs | Stores repository data? | Purpose |
| --- | --- | --- | --- |
| Direct peer | Ordinary local Got daemon or direct publisher | Yes, in its normal verified cache | Seeds directly when its binding is public or UPnP, PCP, or NAT-PMP supplies a usable mapping. This remains the default. |
| Stateless publisher exit | `got` daemon/publisher plus standalone `got-relay` on a reachable host | **The relay stores none.** The publisher retains its normal data. | Gives a publisher whose inbound route is blocked or NATed an outbound encrypted public packet path, key-authorized when the relay is private. The relay only joins sockets and relays live packets. |
| Remote seedbox | Full remote Got daemon on a well-connected host | **Yes, persistently:** verified mirrors, packs/chunks, metainfo, jobs, and cache state | Fetches and verifies a publication, then keeps serving its cached repository data after the original publisher goes away. |

`got-relay` is not a seedbox and must not grow a repository cache. A remote Got daemon is not a relay and does not need `got-relay` unless its own publisher connectivity also needs that exit. A deployment may use either, both, or neither. A community relay key authorizes registration only; it does not authenticate repository content. A community seedbox still verifies exactly the same signed snapshot, digest, refs, HEAD, and pack chain as any other consumer.

Independent operators improve availability, not truth. A shared relay key does not isolate mutually untrusted publishers from route or availability abuse; operators serving such groups should use separate service instances and keys. There is no project-operated mandatory relay, official seedbox, global registry, or consumer account.

The consumer-visible contract is identical in all three roles: begin with the beacon or another existing locator, use ordinary BitTorrent peers, and verify the repository. Consumers need neither relay credentials nor a `got-relay` installation.

## 2. Goals and boundaries

Goals:

- Small standalone executable for got's standard BitTorrent peer traffic.
- One outbound TCP connection per publisher process, multiplexing all of its artifacts.
- Multiple publishers and infohashes on one public relay listener.
- Direct IPv4/IPv6, proven router mappings, and private hints remain available alongside the relay hint.
- The publisher leg is encrypted by a handshaked key, and registration is replay-resistant; a private relay additionally authenticates publishers with a shared key.
- No consumer-side key, flag, account, or discovery-format change.
- Bounded setup work, idle streams, active sessions, and copy buffers.
- Reconnect after publisher/relay/network failure and clean shutdown on removal or exit.
- Preserve all existing piece-hash, snapshot-signature, sequence, HEAD, and content verification.

Non-goals:

- No Git repository, Git signing key, snapshot generation, torrent engine, DHT node, tracker, cache, or durable payload storage in `got-relay`.
- No SOCKS or HTTP proxy, VPN, arbitrary TCP forwarding, port scanner, or generic TURN service.
- No mandatory project-operated service and no change to direct server-free operation.
- No anonymity claim and no confidentiality claim about the relay itself. Repository content is public, and the relay observes the transport and can deny or alter it, but cannot forge content that passes got's verification. Encrypting the publisher leg keeps a passive observer on that hop from reading the relayed sessions; it is not a promise about the relay operator.
- No guarantee for UDP/uTP through the relay. Existing direct TCP/UDP IPv4/IPv6 listeners continue independently.

## 3. Component layout and dependency rule

- `cmd/got-relay`: flags, key-file loading, cross-platform detached-process lifecycle, append-only service logging, signal handling, and serving.
- `internal/gotrelay`: wire authentication, relay server, multiplexing, publisher listener, copying, and limits. It uses byte-level infohashes and must not import got's Git, snapshot, torrent, DHT, or daemon packages.
- `internal/torrentx`: installs the publisher listener with `anacrolix/torrent`'s public `Client.AddListener(torrent.Listener)` hook, registers held hashes, removes dropped hashes, and includes the relay peer hint.
- `internal/transfer`, `internal/seed`, and `internal/daemon`: pass explicit configuration and own lifecycle.
- `cmd/got`: expose publisher flags/environment without adding any consumer requirement.

Use `github.com/hashicorp/yamux` at a pinned release for the internal publisher/session stream multiplexer. It provides bidirectional streams, back-pressure, keepalive, half-close semantics, and server-side stream acceptance. This avoids both a hand-written security-sensitive multiplexer and one idle TCP connection per artifact. Its MPL-2.0 license and transitive dependencies enter the normal license audit. The standalone relay's dependency test must still exclude the torrent and Git engines.

## 4. Wire protocol v1

All integers and hashes below are fixed-size binary fields. There are no unbounded strings, gob values, or attacker-controlled allocations. Unknown versions, invalid lengths, malformed handshakes, and failed authentication close the connection or stream.

### 4.1 Connection classification

The relay reads one byte with the setup deadline:

- `19` starts a standard 68-byte BitTorrent v1 peer handshake. The relay reads the remaining 67 bytes and verifies the literal `BitTorrent protocol` string.
- The first byte of the eight-byte publisher magic `GOTPX\x00\x00\x01` starts publisher registration. Anything else is rejected.

Consumers and publishers use the same public TCP port. The relay never accepts a destination address from either side.

### 4.2 Encrypted publisher session

1. Publisher opens the TCP connection and starts a TLS 1.3 handshake. The relay's only alternative on that port is a consumer starting with the 19-byte BitTorrent protocol name length, so the first byte (a TLS handshake record) says which kind of peer arrived.
2. The relay presents an ephemeral self-signed certificate generated for this process, and both sides negotiate the `got-relay/2` application protocol. The publisher does not verify that certificate: an ephemeral relay certificate is not an identity, and claiming one would assert an authentication this design does not perform. Repository trust stays with the signed snapshot.
3. Inside the encrypted channel the publisher sends the eight-byte magic/version (`GOTPX\0\0\2`).
4. Relay reads 32 cryptographically random challenge bytes with `crypto/rand` and sends them.
5. Publisher sends `HMAC-SHA256(key, "got-proxy/publisher/v1\x00" || challenge)`, or 32 zero bytes when it holds no key. The domain string keeps its original spelling: renaming the component does not change the wire.
6. A private relay (one started with `-key-file`) computes the same value and compares with `hmac.Equal`; a public relay (the default, started with no key file) accepts any proof.
7. Relay sends one status byte: `1` for success; `0` followed by close for failure. A keyless publisher refused here reports that the relay is private and needs `--relay-key-file` rather than an opaque authentication failure.
8. Both sides construct a yamux session over that TLS connection.

In a private relay the key itself is never transmitted, and a fresh server challenge binds each proof to one registration attempt so a captured proof cannot be replayed later. In both modes the session key comes from the handshake: neither side reads it from a file, a passive observer on the publisher's path cannot read the relayed sessions, and an active attacker on that path still cannot forge a publication because verification stays with the repository signature.

After successful setup, TCP setup deadlines are cleared. Yamux keepalive and write/open timeouts detect dead sessions.

### 4.3 Infohash registration stream

For each currently held infohash, the publisher opens one yamux stream and sends exactly 21 bytes:

- one-byte registration version `1`;
- the 20-byte BitTorrent infohash.

The relay reads that fixed frame under the stream setup deadline, enforces idle-stream limits, records the stream under that hash, and replies with status `1`. Failure uses `0` and closes the stream.

For a hybrid artifact, "each currently held infohash" means both full identities adapted to routes: the legacy hash and the first 20 bytes of the full v2 hash. They share the same encrypted publisher TCP session and engine listener; full hashes remain in metainfo/cache/verification. Initial routes for one artifact are an acknowledged group. Partial failure closes only newly opened streams, existing routes/sessions stay live, and ambiguous 20-byte route ownership across held artifacts is refused. Two hybrid artifacts therefore expose four routes over one publisher session.

An acknowledged idle stream is readiness evidence for that route. The publisher must not advertise the relay as its only usable route before initial registration succeeds. Thereafter the publisher waits for a consumer handshake without starting a BitTorrent handshake timeout.

Only one replenishment worker per held hash may exist. When a stream is consumed, the publisher opens a replacement if the hash is still held. Removing a hash cancels its worker and closes its unused stream. Duplicate registration calls are idempotent.

### 4.4 Consumer match and transfer

1. Relay extracts bytes 28–47 of the consumer's standard handshake as the infohash.
2. It claims an idle stream for that hash, waiting only within the bounded consumer setup deadline if a consumed stream is being replenished.
3. The relay writes the complete original 68-byte consumer handshake to that stream and clears setup deadlines.
4. The publisher reads and validates the protocol string and exact registered infohash, then queues a buffered `net.Conn` to `torrent.Client.AddListener`'s accept loop. The consumed handshake bytes are replayed to the torrent engine, not stripped from its view.
5. Relay and torrent engine continue the normal BitTorrent exchange. The relay performs bounded-buffer full-duplex copying only.

A missing route, dead stream, mismatched handshake, or capacity refusal fails that dial. Ordinary BitTorrent retry remains responsible for another attempt. No error is promoted to an integrity failure.

## 5. Publisher keys and command line

The relay runs **public by default**: no key file, and any publisher may register a route. Generate a 32-byte key on the relay host without printing it only when the relay must be private:

- `got-relay -keygen /etc/got/relay.key`
- `got-relay -listen :7443` (public, the default)
- `got-relay -listen :7443 -key-file /etc/got/relay.key` (private: publishers need that key)

A normal service invocation detaches by default and returns after the child reports its bound listener. The parent prints the listener, child PID, and log path. Output is appended to `got-relay.log` in the caller's working directory; `-log-file PATH` selects another file. `-foreground` disables detachment, keeps stdout/stderr attached to the caller, and creates no service log. Unix children use a new session; Windows children use a detached process and a new process group. Startup errors remain nonzero and include the child diagnostic. This lifecycle adds no repository state or storage to the relay.

Key generation refuses to overwrite an existing file and creates it with mode `0600`. Loading requires exactly 32 bytes and rejects group/world-accessible files on platforms that expose the needed permission checks. The same file is provisioned to the publisher through an operator-chosen secure channel; got does not invent a key-distribution service. The key is a registration credential, not a consumer credential and not repository trust.

Publisher configuration, public relay:

`GOT_RELAY=relay.example:7443 got publish`

Publisher configuration, private relay:

`GOT_RELAY=relay.example:7443 GOT_RELAY_KEY_FILE=/private/path/relay.key got publish`

Equivalent publisher flags are `--relay` and the optional `--relay-key-file`. Secrets are never accepted as command-line arguments, written to daemon policy, included in status, or logged. The daemon persists only the relay endpoint and key-file path, and hands them to its child without exposing key contents. Changing either on a running daemon follows the existing explicit-policy conflict rules. On a stopped daemon, explicit `--relay=` clears both saved fields and restores direct-only operation; omission preserves them, and combining the empty endpoint with a key path is refused. A key path with no endpoint is refused for the same reason.

The relay endpoint is also the public peer hint. It must be the DNS name or IP and TCP port consumers can reach, not a wildcard bind or an unreachable private alias. `GOT_RELAY` and an incompatible explicit `GOT_ADVERTISE` are rejected rather than silently hiding the configured relay.

Encryption is not a mode an operator switches on: every publisher session is encrypted. `-key-file` only decides whether the publisher must also present a credential. `-listen`, connection limits, and timeouts are operator flags with safe defaults.

## 6. Advertisement and discovery

`GOT_RELAY` adds its host:port to `AdvertiseAddrs`; it does not replace the listener's dual-stack configuration. Address ordering remains:

1. explicit operator pin when no relay is configured;
2. directly bound or router-proven public addresses;
3. the registered relay endpoint;
4. private/local hints.

The existing signed pointer, magnet, packed locator, and `.torrent` paths already carry `x.pe` hints, so no new locator parameter or discovery authority is needed. The beacon's signed item carries those same hints for ID-only clone. Tracker and DHT announce wire formats are unchanged; the relay does not announce on the publisher's behalf.

Direct and relay dials are all hints. Source merging, caps, timeout behavior, and content verification remain unchanged. Status identifies configured/connected/degraded relay state without exposing the key or claiming that a relay proves direct router reachability.

## 7. Lifecycle and failure handling

- Opening a relay-enabled peer opens no session. The first held identity authenticates the publisher and acknowledges its complete initial route group before installing the custom listener or advertising relay readiness.
- Initial registration is bounded by the publish/seed context. A configured relay that cannot complete initial authentication returns a clear error; it is never advertised as though registration had succeeded.
- After initial readiness, network failure invalidates the shared session. All affected workers reconnect with bounded exponential backoff and re-register only hashes still held.
- A session-generation check prevents an old worker from closing or replacing a newer session.
- `Drop` cancels registration and replenishment for that hash. Active torrent connections remain owned by the torrent engine.
- `Peer.Close` stops accepting/replenishing relay streams, closes the shared session, closes the torrent client, and releases router mappings. It is idempotent and leaves no accept/read goroutine behind.
- Relay shutdown stops new accepts, closes publisher sessions and consumer connections, wakes route waiters, and waits for bounded handler teardown.
- Logs name endpoint, hash, session generation, and error class as useful, but never key material or HMAC proofs.

## 8. Resource limits

Safe defaults, independently testable and operator-configurable:

| Resource | Default |
| --- | ---: |
| Connection/stream setup deadline | 10s |
| Concurrent setting-up connections | 64 globally, 8 per remote IP |
| Idle registered streams | 1024 globally, 256 per publisher |
| In-progress registration setup | 1024 globally, 256 per publisher, separate from idle so stalled streams are also bounded |
| Active proxied consumer sessions | 128 |
| Copy buffer | 32 KiB per direction |
| Publisher reconnect backoff | 1s initially, 30s maximum |
| Yamux keepalive | 30s |

There is no total transfer-size or total transfer-duration limit; large repositories must complete. Back-pressure, not unbounded buffering, handles slow peers. A full session refuses new work instead of allocating without limit.

Both copy directions propagate half-close where available. Completion of one direction must not truncate the other. Once both finish, or the context/listener closes, both endpoints are closed and their limits released.

## 9. Test and acceptance gates

### 9.1 Protocol and adversarial tests

- Exact request/response encodings; short reads/writes; unknown magic/version; invalid BitTorrent protocol string; wrong hash; trailing registration garbage.
- Correct key, wrong key, modified challenge, zero-length/oversized key, replayed proof on a new challenge, and constant-time comparison usage.
- Slow publisher, slow consumer, stalled stream setup, missing route, idle/active limits, per-IP limits, and repeated cleanup.
- Full-duplex payloads larger than stream windows and copy buffers; half-close in both directions; no truncated final bytes.
- `go test -race` for registration/removal, concurrent consumers, reconnect, and shutdown.

### 9.2 Real transfer integration

- Real anacrolix publisher and consumer transfer through loopback `got-relay`, with only the relay hint supplied to the consumer.
- Two hashes and multiple concurrent consumers prove routing and replenishment. For #120, two hybrid artifacts must expose four routes on one publisher session, with legacy/extended consumers, atomic capacity failure, ambiguity refusal, drop/re-hold, reconnect/shutdown, and no relay payload/metainfo files.
- Publisher restart, relay restart, hash removal, and client close prove recovery and cleanup.
- A relay-enabled publication still produces the same verified HEAD and bytes as direct publication.
- Corrupted relay payload is rejected by the existing piece/signature checks; tests must not weaken those assertions.

### 9.3 Build and network acceptance

- Normal vet, lint, license/dependency, full tests, site build, e2e, and six-target cross-compilation include `cmd/got-relay`.
- A dependency test proves the standalone relay does not link Git, go-git, anacrolix/torrent, or DHT packages. Record binary size and stream/TCP counts as evidence rather than claiming efficiency without measurement.
- Linux network-namespace test: publisher inbound is blocked, outbound relay access is allowed, consumer reaches only the relay, and a fresh beacon-only clone completes.
- Final real-network gate: current merged `main` publishes on macOS through a deployed public `got-relay`; Segfault uses a fresh HOME/cache and only the beacon. Verify cloned HEAD and expected content hash. If no mutually reachable public TCP host is available, mark this gate unverified rather than substituting loopback evidence.

## 10. Documentation deliverables

Documentation ships with the corresponding implementation, not after public acceptance:

- `docs/relay.md`: operator setup, three-role/federation model, key provisioning, listener/firewall requirements, publisher flags/environment, reconnect/status behavior, security and non-storage boundary, community trust-isolation caveat, and consumer invisibility.
- `docs/seeding.md`: a `Remote daemon as a seedbox` section showing authenticated remote control, persistent verified storage, and reseeding; it must not describe the remote daemon as stateless or as part of `got-relay`.
- `docs/install.md`, `README.md`, release notes/workflow, and `docs/platforms.md`: optional third binary, supported targets, package contents, and measured rather than presumed size/reachability.
- `docs/decentralization.md`, `docs/plan.md`, and `docs/router-port-mapping.md`: direct operation remains the default; relay and remote seedbox are availability choices, never authorities.
- `docs/production-readiness.md`: explicit capacity, public-host, key-isolation, and unproven Internet-scale limits.
- `docs/licensing.md`: Yamux and the complete dependency inventory, with generated counts matching an actual audit.
- `skills/got/SKILL.md` and CLI help: publisher-only relay setup, status diagnostics, and remote-seedbox distinction; no consumer relay flag or credential instructions.

Site/link validation and command-help tests must cover every new link and example. Secrets in examples are paths or placeholders, never real keys.

## 11. Restartable rollout and commit keystones

Each keystone is committed only after its listed focused checks are green. A later full-suite failure blocks merge and is fixed in a new commit; it is not hidden by rewriting an earlier checkpoint. On restart, inspect `git status`, `git log`, this table, and the open PR checks, then resume at the first unchecked item. Never recreate worktrees or infer success from an old log.

| Keystone | Commit contents | Required evidence before commit | Restart state |
| --- | --- | --- | --- |
| P0 — specification | This plan, the three-role policy edits, navigation to the plan | Documentation formatting/link checks; no production behavior change | **Landed as `0decc67` and pushed.** Implementation remains unmerged. |
| P1 — stateless transport | `internal/gotrelay`, key files, protocol/adversarial/concurrency/reconnect tests | Focused package tests and race tests, including real half-close and restart cases | **Landed as `c27b5b0`; hardening as `067e034`.** Capacity tests/fixes cover setup-slot release, stalled registration bounds, slow consumers, and Unix key permissions. |
| P2 — torrent publisher listener | `internal/torrentx` relay configuration, lazy registration, hints, lifecycle, real transfer tests | Real anacrolix relay-only transfer; two hashes/reconnect/drop/close; race tests | **Landed as `8eff8db`.** Real-transfer, restart, and race evidence is green; not yet merged or publicly reachable. |
| P3 — Got lifecycle/control | publish/seed/transfer/daemon flags, persistence, protobuf status, CLI tests | Publisher-only CLI rejection matrix; daemon persistence/conflict/detach tests; direct `got seed` session accounting resolved | **Landed as `db7b6f1`.** Direct multi-cache seed was RED at two TCP sessions and is green at one session/two routes; daemon relay-only e2e independently measures one session/two routes. |
| P4 — standalone distribution | `cmd/got-relay`, Makefile, release packaging, dependency/license audit | Binary dependency/size evidence and six-target cross-build | **Landed as `5dca9d3`.** All six targets build; 95 module paths/94 dependencies reconcile, and the measured macOS arm64 binary is 3.82 MiB. |
| P5 — operator/user documentation | All §10 deliverables and plan status update | Site, navigation, help, and documentation tests | **Landed as `37bf7ea`; explicit relay-disable follow-up is included in the main-update merge.** README, seedbox, readiness, platforms, operator guide, CLI help, and skill updates pass site/help/documentation checks. |
| P6 — merge and public proof | Final plan status with commit/PR/check URLs and acceptance transcript identifiers | `make check`, `make e2e`, race, site, cross-build; green PR; fresh two-network beacon-only clone | **PR #121 reviewed/green and merged as `ed62ed56`; #115 closed.** Hybrid V5 adds four-route/one-session and persistent seedbox evidence. Public proof remains pending: Segfault `adm-HostSkull` has CGNAT IPv4/no IPv6, and macOS to its shared egress `193.138.7.201:18443` timed out with no accepted connection, so it cannot substitute for a public relay host. |

## 12. Completion checklist

- [x] Protocol authentication, fixed frames, routing, bounded buffers, half-close, and replay rejection specified.
- [x] Focused real anacrolix relay-only transfer and publisher reconnect exercised locally.
- [x] Existing remote-daemon persistent pull-and-serve behavior exercised by its real E2E test.
- [x] Latest complete lint, race, `make check`, `make e2e`, site, and cross-compilation gates green on the final relay tree; full E2E rerun passed at 269.207s after the unrelated daemon-restart readiness flake passed six focused reruns.
- [x] All §10 documentation delivered and all dependency counts reconciled.
- [x] One publisher TCP session and measured route counts recorded for daemon/direct v1 and hybrid paths (two hybrid torrents → four routes on one encrypted TCP session).
- [x] PR #121 reviewed, green across platforms, and merged as `ed62ed56`; issue #115 closed with evidence.
- [ ] `got-relay` deployed on a genuinely public TCP host.
- [ ] Fresh publication from merged current `main` on local macOS; fresh-HOME/cache Segfault clone using only its beacon; HEAD and content hash match.

Only the final two boxes establish public relay reachability. Local tests, a remote seedbox test, or a successful direct publication cannot substitute for them.

## 13. Merge sequence

1. **Done:** independent docsgen natural-exit fix #119 merged as `6e3e738` after all checks, including the original macOS E2E failure, passed.
2. **Done:** PCP PR #117 updated onto that result and merged as `90f5f5d` with all six checks green; #116 closed with protocol/physical-router evidence separated.
3. **Done:** relay PR #121 merged as `ed62ed56` with green cross-platform checks and closed #115. Hybrid follow-up remains in #120; no public relay route is inferred from that merge.
4. Implement BitTorrent v2 only from its separately committed specification, on a base containing merged relay support.
5. Run the final current-main public acceptance after the relevant changes are merged. If no mutually reachable public TCP host is available, leave the gate explicitly unverified.
