# UDP seeding and hole punching plan

Status: proposed. Extends [`../plan.md`](../plan.md),
[`proxy.md`](proxy.md), and [`../router-port-mapping.md`](../router-port-mapping.md).
**MUST**, **MUST NOT**, **SHOULD**, **MAY** keep their RFC 2119 meanings.

## 1. What already exists

Nothing in this plan needs a new transport, and nothing may be re-implemented:

| Piece | Where it lives today |
| --- | --- |
| uTP listener | on in `PublicConfig` ( `DisableUTP` untouched, `internal/torrentx/torrentx.go:107` ), off in `LoopbackConfig` (`torrentx.go:80`) |
| UDP router mapping, same port as TCP | best effort, `internal/torrentx/nat.go:160` |
| BEP 55 `ut_holepunch` extension | advertised and handled by the library; `torrent.go:3953 trySendHolepunchRendezvous` |
| Punch statistics | `Client.Stats()` → `NumPeersUndialableWithoutHolepunch`, `NumPeersDialableOnlyAfterHolepunch`, `NumPeersSuccessfullyHolepunched` (`client-stats.go:23`) |
| Rendezvous budget | `MaxSentRendezvous = 64` per relay (`internal/peer-wire/holepunch.go:12`) |

So the gap is not capability; it is that got never observes, and rarely satisfies,
the library's relay-selection rule.

## 2. Why a got punch currently fails

`trySendHolepunchRendezvous` (`torrent.go:3953`) walks the torrent's connections and
skips any relay that supports PEX but does not already hold the target in
`wireState.PeerPexLiveConn(addrPort)`. got feeds addresses to the client through
`Torrent.AddPeers` (`internal/torrentx/discovery.go:116`, `:145`) from DHT, tracker,
and locator hints, with the client's own DHT off (`torrentx.go:127`). The relay is
usually connected to both ends and still has no PEX record of the target, so the
punch resolves to `no eligible relays` and the dial is reported as failed.

Three consequences worth stating plainly:

1. Hole punching is **uTP-only**; a TCP-only pair cannot be punched this way.
2. Both ends need a UDP path the relay can describe; the punched address is the
   address the relay sees, which for a NAT'd seeder is its mapped port — the reason
   §4 asks for a proven UDP mapping before seeding claims punchability.
3. A punch is never a substitute for a working introducer: a two-peer swarm has no
   relay and MUST fall back to the proxy path in [`proxy.md`](proxy.md).

## 3. Work, in order

### U1 — observe before changing (got only)

Expose the three `ClientStats` punch counters through the status surface that already
reports `ActivePeers` (`internal/torrentx/peer.go:403`), naming them as counters, not
booleans: `holepunched`, `undialable-without-punch`, `dialable-only-after-punch`. A
`--json` status field is enough; no new RPC.

Gate: a three-peer loopback test shows non-zero `undialable-without-punch` for a
deliberately unreachable address, proving the counters reach got.

### U2 — widen relay eligibility (fork P1)

Carry `ClientConfig.HolepunchRendezvousAllRelays` in the fork
([anacrolix-fork.md](anacrolix-fork.md) §3) and set it in `PublicConfig`. Every other
guard stays: extension support, `MaxSentRendezvous`, half-open limits, address-scope
check on `Connect`. got enables the knob only for public peers; loopback peers keep
upstream defaults.

Gate: a paired test — knob off reproduces `no eligible relays`, knob on delivers a
`Connect` to both ends — plus a got e2e with one relay and two NAT'd-ish peers.

### U3 — make the advertised port the punchable port (got only)

A seeder SHOULD advertise an address whose UDP port is the mapped port, because the
relay describes the address it observes. Order of preference in the announce ladder:
proven PCP/UPnP/NAT-PMP UDP mapping, then operator `--advertise` / `GOT_ADVERTISE`,
then explicitly labeled private hints. Advertising a UDP port that was never mapped
MUST stay out of the public slot — the existing rule in
[`../router-port-mapping.md`](../router-port-mapping.md) already says this for TCP and
applies verbatim to UDP.

Gate: with mapping refused by the gateway (the recorded publisher gateway behavior),
`got status` reports punchability as unknown rather than claiming it; with a fake
mapper test the advertised UDP and TCP ports are equal.

### U4 — UDP-first seeding policy (got only, opt-in)

`--seed-utp-only` MAY exist for publishers whose TCP ingress is blocked but whose
UDP mapping works: it keeps the uTP socket listening and stops advertising the TCP
rows of the ladder. Default off; the TCP path stays primary because a TCP-only
consumer cannot use a uTP-only seed, which is the ordinary case.

Gate: consumer with `DisableUTP` set and a uTP-only publisher MUST fail with
`ErrNoPeers` and a message naming the mismatch rather than hanging.

### U5 — do not patch the rendezvous budget yet

`SentRendezvous` entries never expire and cap at 64 per relay for the connection's
lifetime. A churny swarm could exhaust it; U1 tells us whether it does. No fork patch
until a measurement shows exhaustion (fork P3, deferred).

## 4. Non-goals

- TCP simultaneous open: the library has it (`TestTcpSimultaneousOpen`); got does
  not select it and this plan does not add a knob for it.
- UPnP/PCP/NAT-PMP behaviour changes: [`../router-port-mapping.md`](../router-port-mapping.md)
  owns that decision.
- Claiming punchability from a successful outbound connection alone: an observed
  address is not an inbound path, the same rule that already forbids advertising an
  unproven edge.

## 5. Acceptance summary

| Gate | Check | Pass condition |
| --- | --- | --- |
| H1 counters | three-peer loopback status | counters non-zero and named |
| H2 relay eligibility | fork test, knob off/on | off: `no eligible relays`; on: `Connect` both ends |
| H3 real punch | relay + two peers, one behind a refusing gateway | either a punched connection with `NumPeersSuccessfullyHolepunched > 0`, or an honest `no eligible relays`/`NoSupport` reason |
| H4 no punch in a two-peer swarm | publisher + consumer, no third peer | fails fast via proxy fallback, never blocks on a punch |
| H5 UDP port honesty | fake mapper test | advertised TCP and UDP ports agree when mapped, unknown when refused |
