// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"net"
	"time"

	"github.com/jackpal/gateway"
	natpmp "github.com/jackpal/go-nat-pmp"

	"github.com/pijalu/got/internal/logx"
)

const (
	natPMPTimeout      = 750 * time.Millisecond
	natPMPLeaseSeconds = 3600
)

// natPMPClient is the bounded subset of the RFC 6886 client got uses. The
// concrete library client has per-call retry bounds supplied by pmpNew.
type natPMPClient interface {
	GetExternalAddress() (*natpmp.GetExternalAddressResult, error)
	AddPortMapping(protocol string, internalPort, requestedExternalPort, lifetime int) (*natpmp.AddPortMappingResult, error)
}

func (m *upnpMapper) newNATPMPClient() (natPMPClient, error) {
	discoverGateway := m.pmpGateway
	if discoverGateway == nil {
		discoverGateway = gateway.DiscoverGateway
	}
	gatewayIP, err := discoverGateway()
	if err != nil {
		return nil, err
	}
	newClient := m.pmpNew
	if newClient == nil {
		newClient = func(gateway net.IP, timeout time.Duration) natPMPClient {
			return natpmp.NewClientWithTimeout(gateway, timeout)
		}
	}
	return newClient(gatewayIP, natPMPTimeout), nil
}

// discoverNATPMP is the fallback after UPnP found no usable gateway. An
// external-address answer alone is never a reachability proof: a publicly
// routable edge and an acknowledged TCP mapping must arrive together.
func (m *upnpMapper) discoverNATPMP(internalPort int) {
	client, err := m.newNATPMPClient()
	if err != nil {
		logx.Debugf("NAT-PMP gateway discovery failed: %v", err)
		return
	}
	external, err := client.GetExternalAddress()
	if err != nil {
		logx.Debugf("NAT-PMP external-address probe failed: %v", err)
		return
	}
	if external == nil {
		logx.Debugf("NAT-PMP external-address probe returned no response")
		return
	}
	edgeIP := net.IP(external.ExternalIPAddress[:]).String()
	if !publicRoutableHost(edgeIP) {
		logx.Debugf("NAT-PMP gateway reported non-public edge %s; not advertising it", edgeIP)
		return
	}
	mapping, err := client.AddPortMapping("tcp", internalPort, internalPort, natPMPLeaseSeconds)
	if err != nil || mapping == nil || int(mapping.InternalPort) != internalPort ||
		mapping.MappedExternalPort == 0 || mapping.PortMappingLifetimeInSeconds == 0 {
		logx.Debugf("NAT-PMP TCP mapping for port %d failed: %v", internalPort, err)
		if mapping != nil {
			_, _ = client.AddPortMapping("tcp", internalPort, 0, 0)
		}
		return
	}
	if _, err := client.AddPortMapping("udp", internalPort, int(mapping.MappedExternalPort), natPMPLeaseSeconds); err != nil {
		// uTP is optional. Losing it must not undo the proven TCP socket.
		logx.Debugf("NAT-PMP UDP mapping for port %d failed: %v", internalPort, err)
	}
	m.pmpClient = client
	m.port = internalPort
	m.edgeIP = edgeIP
	m.extPort = int(mapping.MappedExternalPort)
}

func (m *upnpMapper) releaseNATPMP() {
	if m.pmpClient == nil || m.port <= 0 {
		return
	}
	_, _ = m.pmpClient.AddPortMapping("udp", m.port, 0, 0)
	if _, err := m.pmpClient.AddPortMapping("tcp", m.port, 0, 0); err != nil {
		logx.Debugf("release NAT-PMP TCP mapping for port %d: %v", m.port, err)
	}
	m.pmpClient = nil
}
