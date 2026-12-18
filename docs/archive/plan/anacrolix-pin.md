# anacrolix/torrent pin and upgrade policy

Status: proposed. This document fixes how `got` consumes the BitTorrent data plane:
which version, how an upgrade is proven, and the bar a local patch must clear. It
does not change the verification order ( [`../plan.md`](../plan.md) §3.1 ) or any
shipped gate. **MUST**, **MUST NOT**, **SHOULD**, **MAY** keep their RFC 2119
meanings.

## 1. The decision

`got` consumes **stock upstream** `github.com/anacrolix/torrent`, at the newest
released tag, with no fork and no `replace` directive. Today that pin is `v1.66.1`
(`5432438`), carried by `dep/torrent-1661` (`16e5350`, `go.mod`+`go.sum` only).

The reason is measured, not stylistic: on 2026-12-12 the `v1.63.0` → `v1.66.1` upgrade
compiled `got` unchanged and passed `internal/fetch`, `internal/torrentx`, and
`internal/artifact`, while gaining super-seeding, holepunch counter access, and four
webseed correctness fixes.

A fork was created during this work and then removed. It carried one patch
(holepunch relay eligibility); inspecting the PEX path showed its premise did not hold
— a relay that can carry a rendezvous has already advertised the target to us — so it
bought a timing window, not a capability. The patch is archived, not carried:
`research/patches/anacrolix-holepunch-relay-eligibility.patch` (applies to `v1.66.1`).
Keeping a fork alive for a speculative tweak costs a rebase on every upstream release
and a pin nobody can reproduce; that trade was rejected.

Non-goals:

- Forking for features upstream already ships. Super-seeding (BEP 16) is upstream since
  `v1.66.0` (`eb594bc`, `superseed.go:21`); LSD/BEP 14, BEP 55 `ut_holepunch`, and
  smart ban on hash failure all predate `v1.63.0`. None MAY be re-implemented.
- Vendoring `research/sources/torrent`. That tree is a read-only reading copy at an
  older commit (`5548cc3`); research input, never a build input.
- Absorbing got policy into a dependency patch. Rate limits, announce ladders, seeding
  policy, and address advertising stay in `internal/torrentx`.

## 2. Version contract

1. `go.mod` pins a released tag. No `replace`, no pseudo-version, no branch.
2. An upgrade is its own commit whose message carries the evidence: build result plus
   the exact package list whose tests ran.
3. A dependency change MUST NOT arrive inside a behavior change. Upgrade first, verify,
   then change got's use of the new API in a second commit.
4. If a shipped gate is ever blocked by missing upstream behavior, the order is: open
   an upstream PR; if upstream declines, add a patch file under `research/patches/`
   with the reason and the gate it unblocks, and only then consider a `replace`. The
   bar is a failing gate, proven by a test, not a hunch about a code path.

## 3. Patch ledger

| Patch | Purpose | State | Consumer in got |
| --- | --- | --- | --- |
| P1 rendezvous eligibility | let a swarm use a connected relay that never advertised the target over PEX | archived, not carried — `research/patches/anacrolix-holepunch-relay-eligibility.patch`; necessary only if U1 in [udp-seeding.md](udp-seeding.md) shows `no eligible relays` while a relay is connected to the target | none |
| P2 holepunch reason counters | say *why* a punch was skipped | not needed: `Client.Stats()` already exposes address-level counters | — |

### Upstream capabilities reachable but unwired

Available at the current pin; wiring them is separate work, and none blocks a gate:

- `Torrent.SetSuperSeeding(bool)` (`superseed.go:21`) — got's `Seeder`/`Peer` never
  calls it. A publisher flag (`--super-seed`) is a few lines in `internal/torrentx`, but
  the win is multiplexing efficiency for a single-seeder swarm, so measure publisher
  upload from `got status` first.
- `ClientConfig.LocalServiceDiscovery *LocalServiceDiscoveryConfig` (`config.go:305`)
  — BEP 14; LAN peer discovery without tracker, DHT, or hint. `PublicConfig` leaves it
  nil, so LSD is off. Non-private torrents only, which got's are.
- `ClientStats.NumPeersUndialableWithoutHolepunch`,
  `NumPeersDialableOnlyAfterHolepunch`, `NumPeersSuccessfullyHolepunched`
  (`client-stats.go:23`) — the counters U1 in [udp-seeding.md](udp-seeding.md) exposes.

## 4. Rollback

An upgrade is one commit, so rollback is one revert:

1. `git revert` the upgrade commit (it touches only `go.mod`/`go.sum`), or restore both
   files from the previous commit.
2. `go build ./...` and run the packages named in the upgrade commit's message.
3. No data or state migration is involved: the pin changes transport mechanics, never
   on-disk format, metainfo, or piece layout.

## 5. Acceptance gates

| Gate | Check | Pass condition |
| --- | --- | --- |
| G1 upgrade neutrality | `go get` a newer tag, `go build ./...`, run `internal/torrentx`, `internal/fetch`, `internal/artifact` | no source change needed, all packages pass |
| G2 pin hygiene | `grep -n replace go.mod` | no `replace`; a released tag only |
| G3 patch discipline | `ls research/patches` | every file names the failing gate it unblocks, and none is consumed without that gate |
