// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"net"
	"sync"
	"time"

	"github.com/anacrolix/upnp"
	"github.com/pijalu/got/internal/logx"
)

// NATMapper is the seam between the announce ladder and the router
// (bugs.md §8.3). A publication announces the address peers must dial; behind
// a home NAT that is the router's public edge — but only once the router
// actually forwards the swarm port there. Advertising a queried edge address
// without a proven mapping is the same lie as advertising a LAN address for a
// loopback-bound socket: the peer dials it and gets connection refused.
//
// Production tries UPnP, PCP, then NAT-PMP; tests inject fakes to pin the
// ladder's ordering without touching a network.
type NATMapper interface {
	// Map forwards internalPort on the gateway and returns the public edge
	// address plus the external port callers must advertise. ok=false means
	// no mapping could be proven; the caller then advertises no public
	// address rather than an unreachable one. Map may knock on the router
	// (bounded discovery and SOAP rounds); call it where a wait is honest —
	// building a pointer, announcing a torrent — never inside an RPC that
	// must answer within the control dial timeout.
	Map(internalPort int) (edgeIP string, externalPort int, ok bool)

	// TryMap is Map's cached sibling: it replays the last proven answer and
	// never touches the network. It backs status views, which must answer
	// immediately with what is known instead of blocking the control plane
	// on a router round-trip.
	TryMap(internalPort int) (edgeIP string, externalPort int, ok bool)

	// Release removes the mapping Map created. It is idempotent and best
	// effort: a crashed process can leave a mapping behind, which is the
	// same residue the library-managed forwarding left.
	Release()
}

// upnpMapper is the production NATMapper. It tries one UPnP, PCP, or NAT-PMP
// TCP mapping — the carrier peers dial — plus a best-effort UDP
// mapping for uTP, which shares the same port. The result, including failure,
// is cached for a verify TTL: a router that refuses once is not asked again
// on every status poll, and a mapping that went stale — a gateway rebooted,
// an edge address changed — is re-proved before the next publication trusts
// it.
type upnpMapper struct {
	mu           sync.Mutex
	proven       bool
	provenAt     time.Time
	edgeIP       string
	extPort      int
	device       upnp.Device
	released     bool
	verifyTTL    time.Duration
	port         int
	pmpGateway   func() (net.IP, error)
	pmpNew       func(net.IP, time.Duration) natPMPClient
	pcpNew       func(net.IP, time.Duration) pcpClient
	upnpDiscover func() []upnp.Device
	pmpClient    natPMPClient
	pcpClient    pcpClient
	pcpTCP       *pcpMapping
	pcpUDP       *pcpMapping
}

// NewUPNPNATMapper returns the production mapper. It discovers lazily: the
// first Map call pays the multicast round, so a peer that never advertises
// never knocks on the router.
func NewUPNPNATMapper() NATMapper { return &upnpMapper{} }

// Map proves the mapping — the first call, and again whenever the last
// attempt is older than the verify TTL, whether it succeeded (a gateway
// reboots, remaps, or changes its edge address without telling anyone) or
// failed (a router that was down comes back). Between attempts the cached
// answer is replayed, so a status poll never knocks on the router.
func (m *upnpMapper) Map(internalPort int) (string, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.released {
		return "", 0, false
	}
	if m.provenAt.IsZero() || time.Since(m.provenAt) > m.ttl() {
		if !m.renewPCP(internalPort) {
			m.releasePCP()
			m.releaseNATPMP()
			m.releaseUPnP()
			m.proven = false
			m.edgeIP = ""
			m.extPort = 0
			m.port = internalPort
			// The timestamp moves even on failure: a refused mapping is retried
			// at the same cadence as a proven one, not on every poll.
			m.provenAt = time.Now()
			m.discover(internalPort)
		}
	}
	if !m.proven {
		return "", 0, false
	}
	return m.edgeIP, m.extPort, true
}

// ttl is the age at which a proven mapping must be re-proved. Twenty minutes
// sits well inside every UPnP lease a home gateway hands out and well under
// the announce refresh cadence, so a long-running daemon re-checks the
// gateway before it publishes a stale edge again — the same wake-at-renew-
// time discipline transmission's port forwarder keeps.
func (m *upnpMapper) ttl() time.Duration {
	if m.verifyTTL > 0 {
		return m.verifyTTL
	}
	return natVerifyTTL
}

// natVerifyTTL bounds how long a proven mapping is trusted.
const natVerifyTTL = 20 * time.Minute

// TryMap replays the cached answer without touching the network: a status
// poll must answer inside the control dial timeout, not wait on a router.
// Until the first Map proves the mapping, TryMap honestly reports nothing.
func (m *upnpMapper) TryMap(internalPort int) (string, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.released || !m.proven {
		return "", 0, false
	}
	return m.edgeIP, m.extPort, true
}

// discover asks every UPnP gateway on the link for an external address and a
// port mapping, and stops at the first that proves both. A gateway that
// answers the address question but refuses the mapping contributes nothing:
// the address alone was never dialable.
func (m *upnpMapper) discover(internalPort int) {
	discoverUPnP := m.upnpDiscover
	if discoverUPnP == nil {
		discoverUPnP = func() []upnp.Device {
			return upnp.Discover(0, upnpDiscoverTimeout, logx.Logger())
		}
	}
	for _, device := range discoverUPnP() {
		ip, err := device.GetExternalIPAddress()
		if err != nil || ip == nil || ip.IsUnspecified() {
			continue
		}
		external, err := device.AddPortMapping(upnp.TCP, internalPort, internalPort, "got", 0)
		if err != nil {
			logx.Debugf("upnp mapping for port %d refused: %v", internalPort, err)
			continue
		}
		// uTP rides the same port over UDP; a refusal there does not undo
		// the TCP mapping, which is what remote peers dial first.
		if _, err := device.AddPortMapping(upnp.UDP, internalPort, internalPort, "got", 0); err != nil {
			logx.Debugf("upnp udp mapping for port %d refused: %v", internalPort, err)
		}
		m.device = device
		m.edgeIP = ip.String()
		m.extPort = external
		m.proven = true
		m.provenAt = time.Now()
		return
	}
	m.discoverPCP(internalPort)
	if m.pcpClient != nil {
		m.proven = true
		m.provenAt = time.Now()
		return
	}
	m.discoverNATPMP(internalPort)
	if m.pmpClient != nil {
		m.proven = true
		m.provenAt = time.Now()
	}
}

// Release deletes the TCP and UDP mappings and stops the mapper advertising
// the edge. Called from Peer.Close, so a daemon that stops does not leave a
// hole punched in the user's router.
func (m *upnpMapper) Release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.released = true
	m.releasePCP()
	m.releaseNATPMP()
	m.releaseUPnP()
	m.proven = false
	m.edgeIP = ""
	m.extPort = 0
}

func (m *upnpMapper) releaseUPnP() {
	if m.proven && m.device != nil {
		if err := m.device.DeletePortMapping(upnp.TCP, m.extPort); err != nil {
			logx.Debugf("upnp delete tcp %d: %v", m.extPort, err)
		}
		// The UDP mapping rides the same external port; delete is best effort
		// either way.
		_ = m.device.DeletePortMapping(upnp.UDP, m.extPort)
	}
	m.device = nil
}

// upnpDiscoverTimeout bounds the gateway search. Discovery is a multicast
// round on each interface, so it is measured in seconds and only ever runs
// once per mapper.
const upnpDiscoverTimeout = 2 * time.Second
