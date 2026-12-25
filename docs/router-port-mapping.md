# Router port mapping and normal-PC seeding

Research updated 2026-12-10. This document separates what current router software can do from what a particular router, ISP, and swarm actually prove. It is operational guidance, not a claim that every router supports every protocol.

## Short answer

- **UPnP IGD, NAT-PMP, and PCP are still implementable and available in current router software.** MiniUPnPd supports all three, and OpenWrt currently packages it with UPnP IGD and PCP/NAT-PMP controls.
- **Availability is not enablement.** OpenWrt's shipped configuration has the overall service disabled (`enabled 0`) until an administrator starts it. Consumer-router defaults and administrative policies vary.
- **No local mapping protocol overrides upstream CGNAT or double NAT.** A router needs a usable public WAN edge for ordinary inbound forwarding. A mapping can succeed at a home router while traffic remains blocked by another NAT upstream.
- **PCP is the standards-track successor to NAT-PMP.** Adding PCP gives compatible gateways a modern atomic mapping request and explicit acknowledgement; it does not make a nonresponsive gateway compatible.
- **STUN is not port forwarding.** It can observe an outbound mapping but does not ask a router to permit unsolicited inbound traffic.
- **BEP 55 is coordinated uTP hole punching, not a magic two-peer solution.** It needs an already-connected relay peer shared by the initiator and target.
- **When neither endpoint has usable inbound reachability and no third peer can introduce them, an outbound relay such as optional `got-relay` is the dependable fallback.** See [`relay.md`](relay.md) for its scope and authentication model.

## Protocols on current routers

| Mechanism | What it does | Current support evidence | got direction |
| --- | --- | --- | --- |
| UPnP IGD | Discovers a LAN gateway and requests temporary port mappings through SSDP/SOAP | MiniUPnPd implements it; OpenWrt exposes a UPnP IGD service; consumer-router support and defaults vary | Existing UPnP support remains; never advertise an unacknowledged mapping |
| NAT-PMP | Requests IPv4 mappings and an external address over UDP 5351 | Implemented by MiniUPnPd and existing client software; RFC 6886 says PCP superseded it | Existing bounded fallback remains |
| PCP v2 | Atomically creates/deletes mappings with authenticated-by-LAN request/response semantics; supports residential NAT, CGN, IPv6, and firewall-control use cases | RFC 6887; MiniUPnPd implements it; OpenWrt labels its package `UPnP IGD & PCP/NAT-PMP daemon` | Shipped bounded PCP MAP with validated TCP proof, renewal/deletion, and best-effort UDP |
| STUN | Discovers server-reflexive address/port from outbound traffic | Useful for diagnostics and some NAT behavior, but not a mapping permission API | Never treat an observed address alone as public reachability proof |
| BEP 55 | A mutually connected peer relays endpoint information so two peers attempt simultaneous uTP opens | Available in some BitTorrent implementations; not a router feature and requires a third connected peer | Optional future optimization; not the isolated-swarm fallback |
| got-relay | Publisher connects outbound; relay joins standard consumer BitTorrent sessions by infohash | Requires one host with public TCP ingress, not router administration on either peer | Optional direct fallback under issue #115; see the dedicated plan |

### MiniUPnPd and OpenWrt evidence

The current MiniUPnP source describes MiniUPnPd as a UPnP IGD implementation with NAT-PMP and PCP support. Its README records PCP support in addition to UPnP IGD and NAT-PMP:

- <https://github.com/miniupnp/miniupnp>
- <https://github.com/miniupnp/miniupnp/blob/master/miniupnpd/README>

OpenWrt's package feed currently builds MiniUPnPd 2.3.11 and titles it `Lightweight UPnP IGD & PCP/NAT-PMP daemon`. The LuCI application exposes separate `Enable UPnP IGD protocol` and `Enable PCP/NAT-PMP protocols` controls:

- <https://github.com/openwrt/packages/blob/master/net/miniupnpd/Makefile>
- <https://github.com/openwrt/luci/blob/master/applications/luci-app-upnp/htdocs/luci-static/resources/view/upnp/upnp.js>

The shipped OpenWrt configuration is important evidence against assuming that installed means enabled:

- `enabled 0` — service not started by default;
- `enable_upnp 1` and `enable_natpmp 1` — protocol defaults once the service is enabled;
- `secure_mode 1` — mappings restricted to the requesting address;
- high-port allow rule followed by default deny.

Source: <https://github.com/openwrt/packages/blob/master/net/miniupnpd/files/upnpd.config>

This proves current deployability, not market share or behavior of an unexamined consumer router. Router model, firmware, ISP settings, and administrator ACLs still decide the result.

### Consumer-router and ISP boundary

ASUS's current port-forwarding guidance states that the router needs a public WAN IP and specifically warns that private WAN addressing and `100.64.0.0/10` CGNAT prevent ordinary forwarding from working as expected. That boundary applies equally to automatic and manual rules:

- <https://www.asus.com/support/faq/1037906/>

Therefore a successful SSDP discovery or a positive mapping response is only one piece of evidence. got must also reject private, shared/CGNAT, ULA, loopback, link-local, multicast, and unspecified advertised addresses. On double NAT, every NAT layer must permit the inbound path; controlling only the innermost router is insufficient.

UPnP/PCP/NAT-PMP are LAN administration mechanisms, not services that should be exposed to the Internet. Secure mode, restrictive ACLs, current firmware, and no WAN-side administration exposure remain operator responsibilities.

## What the current test gateway proved

Tests against the publisher's current gateway found no usable automatic IPv4 mapping:

- UPnP discovery received no response.
- NAT-PMP external-address probing was refused.
- RFC 6887 PCP ANNOUNCE and actual TCP/UDP MAP requests to UDP 5351 timed out.

These are observations for that gateway only. They do not justify removing support from routers where these protocols work. They do justify keeping bounded fallback and providing a relay path instead of repeatedly retrying an unsupported service.

The local publisher host also has direct global IPv6, but the tested external consumer host on the second network has no IPv6 route, so there is no end-to-end IPv6 path between that publisher-consumer pair. An IPv6 connection needs both endpoints to have IPv6 reachability, so IPv6 cannot carry a clone for that pair while the consumer has no IPv6 route. Dual-stack support remains required wherever both peers can use it.

## How Transmission seeds on a normal PC

Inspection used Transmission source at `cd66f8d00258ef08df5de691e29c64c4a53b672b`:

<https://github.com/transmission/transmission/tree/cd66f8d00258ef08df5de691e29c64c4a53b672b>

Its normal-PC reachability comes from several ordinary mechanisms working together:

1. **A stable peer port.** `DefaultPeerPort` is 51413. A fixed high port is easier to forward and maintain than an unnamed ephemeral service.
2. **Automatic router mapping enabled by default.** `port_forwarding_enabled = true`. Transmission's port-forwarding owner drives NAT-PMP and UPnP; its UPnP path requests TCP and UDP mappings for the same peer port.
3. **TCP and uTP.** The peer listener accepts TCP and UDP on that port. uTP is the transport used by BEP 55 simultaneous-open hole punching.
4. **Several peer-discovery paths.** Trackers, DHT, PEX, and local peer discovery can produce addresses. got keeps BEP 14 local peer discovery off unless the operator passes `--local-discovery` (`GOT_LSD=1`), because it is the only carrier that broadcasts to the LAN. A peer with no usable inbound mapping can still make outbound connections to reachable peers and upload over those established connections.
5. **A larger swarm supplies reachable peers and introducers.** Public torrents often have many peers, so a new seeder can usually find at least one outbound route or another peer able to relay BEP 55 coordination.

Sources:

- Defaults: <https://github.com/transmission/transmission/blob/cd66f8d00258ef08df5de691e29c64c4a53b672b/libtransmission/session-settings.h>
- Default port: <https://github.com/transmission/transmission/blob/cd66f8d00258ef08df5de691e29c64c4a53b672b/libtransmission/constants.h>
- Mapping lifecycle: <https://github.com/transmission/transmission/blob/cd66f8d00258ef08df5de691e29c64c4a53b672b/libtransmission/port-forwarding.cc>
- TCP/UDP UPnP mapping: <https://github.com/transmission/transmission/blob/cd66f8d00258ef08df5de691e29c64c4a53b672b/libtransmission/port-forwarding-upnp.cc>

This does **not** mean Transmission guarantees connectivity between any two PCs. If two isolated peers cannot dial each other, there is no established connection on which either can seed to the other. Router mapping or one reachable endpoint solves it; otherwise they need a third party for coordination or relay.

### Transmission's BEP 55 implementation

Transmission PR #8884 added BEP 55 `ut_holepunch` to current development source. The implementation description is explicit: it is for public torrents with PEX and uTP, and an initiator sends rendezvous through a **mutually connected relay**. Transmission conservatively selects relays that introduced the target through PEX. Hole punching is uTP-only and failure returns to normal retry/backoff.

- PR and validation evidence: <https://github.com/transmission/transmission/pull/8884>
- Protocol: <https://www.bittorrent.org/beps/bep_0055.html>

At the inspected revision the BEP 55 commit is contained in the `nightly` tag and `main`, not the stable release tags present in the local clone. It should not be presented as a feature of every installed Transmission version.

For got, BEP 55 would work only after publisher and consumer share a connected introducer. The failed two-peer publication had no such peer. Trackers and DHT nodes do not automatically become BEP 55 relay peers. A got-specific relay instead provides a real transport path without requiring a third swarm member.

## got's practical reachability ladder

1. Listen for direct IPv4 and IPv6 TCP/UDP where available; advertise direct public addresses that actually bind the peer.
2. Request and verify router mappings: UPnP, then bounded PCP with NAT-PMP compatibility fallback. Never advertise merely queried or observed addresses as proven edges.
3. Keep private addresses only as secondary hints for same-LAN peers.
4. When explicitly configured, maintain authenticated outbound `got-relay` sessions and include the relay as an additional signed peer hint.
5. As an explicit publisher-only opt-in, `--relay-auto` (or `GOT_RELAY_AUTO`) discovers public keyless `got-relay` operators that announced themselves to Got's DHT relay directory (`got-relay -announce`) and engages one only while the publisher holds at least one identity and has no proven public direct address, withdrawing the session and removing auto hints from subsequent live getter results once direct public reachability appears or the last identity is dropped (already-published DHT peer-hint items refresh on their put cadence; see [known open limitations](relay.md#known-limitations-tracked-in-open-issues)). It never runs on consumers and requires the DHT, the internet profile, and peer announcing. Limit: directory entries and auto-relay TLS certificates are unpinned (`InsecureSkipVerify` skips PKI chains), so a chosen relay or active network man-in-the-middle can observe route infohashes and connection metadata or refuse/stall relayed traffic (it still cannot forge chunk or signature bytes, and loopback/private/link-local/metadata/CGNAT/port-0/DNS candidates are filtered out before any dial). Remedy: use `--relay HOST:PORT --relay-cert-pin HEX` (and `--relay-key-file` for a private relay) for a pinned named relay instead, or disable auto-relay on a stopped daemon with `--relay=` (which clears saved `relayAuto` too) or `--relay-auto=false` (`GOT_RELAY_AUTO=0` on foreground commands). See [Discover public relays automatically with `--relay-auto`](relay.md#discover-public-relays-automatically-with---relay-auto-publisher-opt-in).
6. Preserve DHT/tracker discovery and ordinary retries. Availability failure never changes signature or content acceptance.

Open UPnP caveat ([#198](https://github.com/pijalu/got/issues/198)): rung 3's UPnP mapper reports
`ok=true` once `AddPortMapping` succeeds without requiring a public `GetExternalIPAddress()`, and
`collectEdgeAddrs` appends `mappedHost:mappedPort` unconditionally after the `publicRoutableHost(edgeIP)`
guard on the primary public entry. Behind double NAT or CGNAT, `Map` `ok` proves gateway mapping
acknowledgement, not public inbound reachability, and secondary `mappedHost` hints and
`AdvertisedPort()` can carry a private/CGNAT WAN address or port. Step 5's auto-relay engage check
(`hasPublicDirectAddr`, which tests `PublicRoutableAddr` on `announceAddrs` output) rejects those
private/CGNAT addresses, so they neither suppress auto-relay nor prove public reachability.

This gives normal machines the same useful router/swarm behavior as a conventional client while covering the fresh two-peer case that larger public swarms often mask.

## Standards and protocol references

- RFC 6887, Port Control Protocol: <https://www.rfc-editor.org/rfc/rfc6887.html>
- RFC 6886, NAT-PMP and its PCP transition guidance: <https://www.rfc-editor.org/rfc/rfc6886.html>
- RFC 8489, STUN: <https://www.rfc-editor.org/rfc/rfc8489.html>
- BEP 55, Holepunch extension: <https://www.bittorrent.org/beps/bep_0055.html>

Research limitations: this is a standards/source-backed comparison, not a statistically representative survey of router shipments. No universal UPnP/NAT-PMP/PCP support percentage is claimed. Real acceptance must measure the actual gateways, endpoints, and public relay host.
