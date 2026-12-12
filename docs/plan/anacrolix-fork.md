# anacrolix/torrent fork policy

Status: proposed. This document fixes how `got` consumes the BitTorrent data plane
and when it may carry a local patch instead of waiting for upstream. It does not
change the verification order ( [`../plan.md`](../plan.md) §3.1 ) or any shipped
gate. **MUST**, **MUST NOT**, **SHOULD**, **MAY** keep their RFC 2119 meanings.

## 1. The decision

`got` stays a consumer of `github.com/anacrolix/torrent`, at the newest released
tag, and carries a minimal fork only for changes upstream does not have. The fork
lives at `~/dev/anacrolix-torrent`, branch `got/v1.66.1-patches`, based on upstream
`v1.66.1` (`5432438`); it documents its own carrier set in `GOT-PATCHES.md` and
keeps `upstream` as a remote so every release can be rebased onto.

The reason is measured, not stylistic: on 2026-12-12 the v1.63.0 → v1.66.1 upgrade
compiled `got` unchanged and passed `internal/torrentx`, `internal/fetch`, and
`internal/artifact` test suites with no source edit, while gaining super-seeding,
holepunch counter access, and four webseed correctness fixes. A fork that had
carried those patches itself would have had to delete them all. The upgrade commit
lives on `dep/torrent-1661` (`16e5350`, `go.mod`+`go.sum` only); merging it is a
separate review.

Non-goals:

- Forking for features upstream already ships. Super-seeding (BEP 16) is upstream
  since `v1.66.0` (`eb594bc`, `superseed.go:21`); LSD/BEP 14, BEP 55, and smart ban
  predate `v1.63.0`. None of them MAY be re-implemented in the fork.
- Vendoring `research/sources/torrent`. That tree is a read-only reading copy at an
  older commit (`5548cc3`); it is research input, never a build input.
- Absorbing got policy. Rate limits, announce ladders, seeding policy, and address
  advertising stay in `internal/torrentx`; the fork carries transport mechanics only.

## 2. Version contract

1. `go.mod` pins a released tag while the grep of fork patches in use is empty. That
   is the state today: the fork exists, carries P1, and no `replace` consumes it.
2. The fork is consumed through a `replace` directive pinned to a fork commit:
   `replace github.com/anacrolix/torrent => github.com/pijalu/anacrolix-torrent <sha>`.
   The pin MUST be a commit, never a branch, and `go.sum` MUST be regenerated in the
   same commit that moves it. While the fork exists only on this machine (no pushed
   remote yet), the temporary form is a local path replace —
   `replace github.com/anacrolix/torrent => ../anacrolix-torrent` — which MUST NOT
   reach a released tag or a CI build that lacks that directory; both forms carry the
   same commit subject so the intent stays legible.
3. An upgrade is its own commit, and its message MUST carry the evidence: build
   result plus the package list whose tests ran. Upgrade order: upstream tag first,
   fork pin only when a carrier patch is required by a shipped gate.
4. Every carrier patch MUST have a default-off knob or be a strict bug fix, a
   fork-local test, an entry in `GOT-PATCHES.md`, and an upstream PR link once
   opened. A patch upstream has absorbed MUST be deleted from the fork.

## 3. Patch inventory

| Patch | Purpose | State | Consumer in got | Fallback if the fork is dropped |
| --- | --- | --- | --- | --- |
| P1 rendezvous eligibility | let a hint/tracker/DHT-fed swarm use a connected relay that never saw the target through PEX | **landed, necessity unproven** — do not consume until U1 shows `no eligible relays` with a connected relay (`d977251`: `config.go` knob + `torrent.go holepunchRelayEligible`, test `got-holepunch-relay-policy_test.go`) | [udp-seeding.md](udp-seeding.md) §3 U2 | stock upstream: relay must have advertised the target over PEX |
| P2 holepunch reason counters | say *why* a punch was skipped | open | `got status` diagnostics | address-level `ClientStats` counters only |
| P3 rendezvous retry budget | only if P2 proves exhaustion | deferred | — | absent |

### Upstream capabilities now reachable but unwired

The v1.66.1 pin makes these available; wiring them is separate work, and none blocks
a gate today:

- `Torrent.SetSuperSeeding(bool)` (`superseed.go:21`) — gained by the bump; got's
  `Seeder`/`Peer` never calls it. A publisher flag (`--super-seed`) would be a few
  lines in `internal/torrentx`, but the win is multiplexing efficiency for a
  single-seeder swarm, so measure publisher upload from `got status` first.
- `ClientConfig.LocalServiceDiscovery *LocalServiceDiscoveryConfig` (`config.go:305`)
  — BEP 14; enables LAN peer discovery without tracker, DHT, or hint. `PublicConfig`
  leaves it nil, so LSD is off. Non-private torrents only, which got's are.
- `ClientStats.NumPeersSuccessfullyHolepunched` and friends (`client-stats.go:23`) —
  the counters U1 in [udp-seeding.md](udp-seeding.md) exposes.

## 4. Rollback

The fork is one `replace` line, so rollback is mechanical:

1. Delete the `replace` directive and reset `go.mod`/`go.sum` to the last unpatched
   tag commit.
2. `go build ./...` and run the package tests named in the upgrade commit.
3. No data or state migration is involved: the fork changes dialing policy, never
   on-disk format, metainfo, or piece layout.

A published artifact MUST NOT depend on a fork-only API. Anything got advertises to
other clients MUST behave identically under plain upstream, or the interop gate in
[`../plan.md`](../plan.md) is violated.

## 5. Acceptance gates

| Gate | Check | Pass condition |
| --- | --- | --- |
| G1 upgrade neutrality | `go get` a newer tag, `go build ./...`, run `internal/torrentx`, `internal/fetch`, `internal/artifact` | no source change needed, all packages pass |
| G2 patch isolation | build with and without the `replace` line | every shipped gate passes unpatched; patched build adds capability only |
| G3 fork hygiene | `git log upstream/v1.66.1..HEAD --oneline` in the fork | only documented carrier commits |
