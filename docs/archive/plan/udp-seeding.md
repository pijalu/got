# UDP seeding and hole punching plan

Status: proposed. Extends [`../plan.md`](../plan.md),
[`relay.md`](relay.md), and [`../../router-port-mapping.md`](../../router-port-mapping.md).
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

So the gap is not capability; it is that got never observes whether the library's
punch machinery fires at all, and has never measured which of its preconditions a
real pair misses.

## 2. Why a got punch can fail

`trySendHolepunchRendezvous` (`torrent.go:3953`) walks the torrent's connections and
skips any relay that supports PEX but does not already hold the target in
`wireState.PeerPexLiveConn(addrPort)`. The earlier reading of this plan — that hints
from DHT, trackers, and locators leave that set empty — does not survive inspection:
a relay queues a conn into its PEX state when the conn is added
(`torrent.go:2775`) and again at extended-handshake completion
(`peerconn.go:1438`), so a relay connected to the target advertises it to us, and a
relay that is *not* connected to the target cannot relay at all
(`peerConnsWithDialAddrPort`). What remains, and is worth measuring rather than
assuming:

1. **Timing.** The first PEX message carries the target, but PEX is rate-limited
   (`PexSendInterval = 1 minute`, `internal/peer-wire/pex.go:156`) while the first
   dial of a hint-supplied address fails in milliseconds. A punch attempted in that
   window reports `no eligible relays` and is not obviously retried later.
2. **Caps.** `pexMaxDelta = 50` and `MaxPexAddedPerMessage = 100` per family
   (`pex.go:19-20`, `internal/peer-wire/pex.go:19`) mean large swarms can omit the
   target from the message we received.
3. **Suppressed PEX.** A peer that advertises the extension id but never sends PEX
   (private torrent, or PEX disabled after handshake) looks eligible upstream and is
   then skipped. got's torrents are not private, so this is not its case today.

Three consequences worth stating plainly:

1. Hole punching is **uTP-only**; a TCP-only pair cannot be punched this way.
2. Both ends need a UDP path the relay can describe; the punched address is the
   address the relay sees, which for a NAT'd seeder is its mapped port — the reason
   §4 asks for a proven UDP mapping before seeding claims punchability.
3. A punch is never a substitute for a working introducer: a two-peer swarm has no
   relay and MUST fall back to the relay path in [`relay.md`](relay.md).

## 3. Work, in order

### U1 — observe before changing (got only)

Expose the three `ClientStats` punch counters through the status surface that already
reports `ActivePeers` (`internal/torrentx/peer.go:403`), naming them as counters, not
booleans: `holepunched`, `undialable-without-punch`, `dialable-only-after-punch`. A
`--json` status field is enough; no new RPC.

Gate: a three-peer loopback test shows non-zero `undialable-without-punch` for a
deliberately unreachable address, proving the counters reach got.

### U2 — widen relay eligibility — archived patch, conditional on U1

The patch exists as `research/patches/anacrolix-holepunch-relay-eligibility.patch`
(upstream `v1.66.1`): it adds `ClientConfig.HolepunchRendezvousAllRelays` and one
eligibility helper, leaving extension support, `MaxSentRendezvous`, half-open limits,
and the `Connect`-side address-scope check untouched. **got does not carry it**: no
fork, no `replace` — see [anacrolix-pin.md](anacrolix-pin.md) §3.

Why it stays archived: P1 was written on the assumption that hint-fed swarms leave the
PEX set empty, and inspection contradicted that (§2). A relay that can carry a
rendezvous has already advertised the target. U1 MUST first show `no eligible relays`
while a relay is connected to the target; otherwise the patch buys a timing window and
nothing else. Milestone expectation: the misses are timing, so the honest fix is
retrying a rendezvous after the relay's first PEX message, which needs no patch at all.

Gate (only if U1 justifies it): apply the archived patch to a scratch checkout, then a
paired test — knob off reproduces `no eligible relays`, knob on delivers a `Connect` to
both ends.

**Status: measurement closed the question, patch stays archived.** The refused
rendezvous is not counted anywhere a status read can see: `trySendHolepunchRendezvous`
returns `no eligible relays` (`torrent.go:3953`) and its only caller drops the value
(`client.go:936`), so U1's counters cannot show the class even when it happens. Checked
by `TestPunchGaugesCoverLibraryOnly` and `TestPunchNoRendezvousEligibilityGauge`
(`internal/torrentx/punch_test.go`). See
[reachability-implementation.md](reachability-implementation.md) §7 for the full
evidence and the condition that reopens it.

### U3 — make the advertised port the punchable port (got only)

A seeder SHOULD advertise an address whose UDP port is the mapped port, because the
relay describes the address it observes. Order of preference in the announce ladder:
proven PCP/UPnP/NAT-PMP UDP mapping, then operator `--advertise` / `GOT_ADVERTISE`,
then explicitly labeled private hints. Advertising a UDP port that was never mapped
MUST stay out of the public slot — the existing rule in
[`../../router-port-mapping.md`](../../router-port-mapping.md) already says this for TCP and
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
lifetime. A churny swarm could exhaust it; U1 tells us whether it does. No patch until
a measurement shows exhaustion.

## 4. Non-goals

- TCP simultaneous open: the library has it (`TestTcpSimultaneousOpen`); got does
  not select it and this plan does not add a knob for it.
- UPnP/PCP/NAT-PMP behaviour changes: [`../../router-port-mapping.md`](../../router-port-mapping.md)
  owns that decision.
- Claiming punchability from a successful outbound connection alone: an observed
  address is not an inbound path, the same rule that already forbids advertising an
  unproven edge.

## 5. Acceptance summary

| Gate | Check | Pass condition |
| --- | --- | --- |
| H1 counters | three-peer loopback status | counters non-zero and named |
| H2 relay eligibility | archived patch only, knob off/on, after U1 justifies it | off: `no eligible relays`; on: `Connect` both ends |
| H3 real punch | relay + two peers, one behind a refusing gateway | either a punched connection with `NumPeersSuccessfullyHolepunched > 0`, or an honest `no eligible relays`/`NoSupport` reason |
| H4 no punch in a two-peer swarm | publisher + consumer, no third peer | fails fast via relay fallback, never blocks on a punch |
| H5 UDP port honesty | fake mapper test | advertised TCP and UDP ports agree when mapped, unknown when refused |
