// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"github.com/jackpal/gateway"
	"github.com/pijalu/got/internal/logx"
)

const (
	pcpVersion       = 2
	pcpMapOpcode     = 1
	pcpServerPort    = 5351
	pcpMapPacketSize = 60
	pcpLeaseSeconds  = 3600
)

// pcpMapping is the exact state needed to renew or delete one RFC 6887 MAP
// forwarding. The nonce belongs to the protocol/internal-port mapping and must
// survive renewals; external preferences are reused only for renewals, never
// deletion.
type pcpMapping struct {
	protocol     byte
	internalPort int
	externalPort int
	externalIP   net.IP
	lifetime     uint32
	nonce        [12]byte
}

type pcpMappingKey struct {
	protocol     byte
	internalPort int
}

type pcpClient interface {
	Map(protocol byte, internalPort int) (pcpMapping, error)
	Delete(mapping pcpMapping) error
}

// pcpUDPClient implements the fixed-size MAP subset needed by got. It sends
// no options and accepts only fixed-size, matching, successful responses. One
// connected UDP socket per request supplies the client IP required in the PCP
// common header and imposes a hard deadline on both write and read.
type pcpUDPClient struct {
	server   *net.UDPAddr
	timeout  time.Duration
	mappings map[pcpMappingKey]pcpMapping
}

func newPCPUDPClient(server *net.UDPAddr, timeout time.Duration) *pcpUDPClient {
	return &pcpUDPClient{server: server, timeout: timeout, mappings: make(map[pcpMappingKey]pcpMapping)}
}

func (c *pcpUDPClient) Map(protocol byte, internalPort int) (pcpMapping, error) {
	if protocol != 6 && protocol != 17 {
		return pcpMapping{}, fmt.Errorf("PCP MAP unsupported protocol %d", protocol)
	}
	if internalPort <= 0 || internalPort > 65535 {
		return pcpMapping{}, fmt.Errorf("PCP MAP invalid internal port %d", internalPort)
	}
	key := pcpMappingKey{protocol: protocol, internalPort: internalPort}
	mapping, renewing := c.mappings[key]
	if !renewing {
		mapping.protocol = protocol
		mapping.internalPort = internalPort
		if _, err := rand.Read(mapping.nonce[:]); err != nil {
			return pcpMapping{}, fmt.Errorf("PCP MAP nonce: %w", err)
		}
	}
	proved, err := c.roundTrip(mapping, pcpLeaseSeconds, renewing)
	if err != nil {
		return pcpMapping{}, err
	}
	c.mappings[key] = proved
	return proved, nil
}

func (c *pcpUDPClient) Delete(mapping pcpMapping) error {
	_, err := c.roundTrip(mapping, 0, false)
	if err != nil {
		return err
	}
	delete(c.mappings, pcpMappingKey{protocol: mapping.protocol, internalPort: mapping.internalPort})
	return nil
}

func (c *pcpUDPClient) roundTrip(mapping pcpMapping, lifetime uint32, suggestExternal bool) (pcpMapping, error) {
	if c.server == nil || c.timeout <= 0 {
		return pcpMapping{}, fmt.Errorf("PCP MAP client has no bounded server configuration")
	}
	conn, err := net.DialUDP("udp", nil, c.server)
	if err != nil {
		return pcpMapping{}, fmt.Errorf("PCP MAP dial: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		return pcpMapping{}, fmt.Errorf("PCP MAP deadline: %w", err)
	}
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || local.IP.To16() == nil {
		return pcpMapping{}, fmt.Errorf("PCP MAP cannot encode client IP %v", conn.LocalAddr())
	}
	clientIP := local.IP.To16()

	request := make([]byte, pcpMapPacketSize)
	request[0] = pcpVersion
	request[1] = pcpMapOpcode
	binary.BigEndian.PutUint32(request[4:8], lifetime)
	copy(request[8:24], clientIP)
	copy(request[24:36], mapping.nonce[:])
	request[36] = mapping.protocol
	binary.BigEndian.PutUint16(request[40:42], uint16(mapping.internalPort))
	if suggestExternal {
		binary.BigEndian.PutUint16(request[42:44], uint16(mapping.externalPort))
		if ip := mapping.externalIP.To16(); ip != nil {
			copy(request[44:60], ip)
		}
	}
	if _, err := conn.Write(request); err != nil {
		return pcpMapping{}, fmt.Errorf("PCP MAP write: %w", err)
	}
	response := make([]byte, 1100)
	n, err := conn.Read(response)
	if err != nil {
		return pcpMapping{}, fmt.Errorf("PCP MAP read: %w", err)
	}
	return parsePCPMapResponse(response[:n], mapping, lifetime)
}

func parsePCPMapResponse(response []byte, request pcpMapping, requestedLifetime uint32) (pcpMapping, error) {
	if err := validatePCPResponseEnvelope(response, request); err != nil {
		return pcpMapping{}, err
	}
	if response[3] != 0 {
		return pcpMapping{}, fmt.Errorf("PCP MAP gateway result code %d", response[3])
	}
	proved := pcpMapping{
		protocol: request.protocol, internalPort: request.internalPort,
		externalPort: int(binary.BigEndian.Uint16(response[42:44])),
		externalIP:   append(net.IP(nil), response[44:60]...),
		lifetime:     binary.BigEndian.Uint32(response[4:8]), nonce: request.nonce,
	}
	if requestedLifetime == 0 {
		return proved, validatePCPDeleteResponse(proved)
	}
	return proved, validatePCPMapProof(proved)
}

func validatePCPResponseEnvelope(response []byte, request pcpMapping) error {
	if len(response) != pcpMapPacketSize {
		return fmt.Errorf("PCP MAP response length %d, want %d", len(response), pcpMapPacketSize)
	}
	if response[0] != pcpVersion || response[1] != 0x80|pcpMapOpcode {
		return fmt.Errorf("PCP MAP response version/opcode mismatch")
	}
	if string(response[24:36]) != string(request.nonce[:]) || response[36] != request.protocol ||
		binary.BigEndian.Uint16(response[40:42]) != uint16(request.internalPort) {
		return fmt.Errorf("PCP MAP response does not match request")
	}
	return nil
}

func validatePCPDeleteResponse(mapping pcpMapping) error {
	if mapping.lifetime != 0 || mapping.externalPort != 0 || !mapping.externalIP.IsUnspecified() {
		return fmt.Errorf("PCP MAP delete returned mapping state")
	}
	return nil
}

func validatePCPMapProof(mapping pcpMapping) error {
	if mapping.lifetime == 0 || mapping.externalPort == 0 {
		return fmt.Errorf("PCP MAP response has zero lifetime or external port")
	}
	if !publicRoutableHost(mapping.externalIP.String()) {
		return fmt.Errorf("PCP MAP response has non-public external IP %s", mapping.externalIP)
	}
	return nil
}

func (m *upnpMapper) newPCPClient() (pcpClient, error) {
	discoverGateway := m.pmpGateway
	if discoverGateway == nil {
		discoverGateway = gateway.DiscoverGateway
	}
	gatewayIP, err := discoverGateway()
	if err != nil {
		return nil, err
	}
	newClient := m.pcpNew
	if newClient == nil {
		newClient = func(gateway net.IP, timeout time.Duration) pcpClient {
			return newPCPUDPClient(&net.UDPAddr{IP: gateway, Port: pcpServerPort}, timeout)
		}
	}
	return newClient(gatewayIP, natPMPTimeout), nil
}

func (m *upnpMapper) discoverPCP(internalPort int) {
	client, err := m.newPCPClient()
	if err != nil {
		logx.Debugf("PCP gateway discovery failed: %v", err)
		return
	}
	m.mapPCP(client, internalPort)
}

func (m *upnpMapper) renewPCP(internalPort int) bool {
	if m.pcpClient == nil || m.pcpTCP == nil || m.port != internalPort {
		return false
	}
	if !m.mapPCP(m.pcpClient, internalPort) {
		return false
	}
	m.provenAt = time.Now()
	return true
}

func (m *upnpMapper) mapPCP(client pcpClient, internalPort int) bool {
	tcp, err := client.Map(6, internalPort)
	if err != nil || !validPCPMapping(tcp, 6, internalPort) {
		logx.Debugf("PCP TCP mapping for port %d failed: %v", internalPort, err)
		return false
	}
	udp, udpErr := client.Map(17, internalPort)
	if udpErr != nil || !validPCPMapping(udp, 17, internalPort) {
		logx.Debugf("PCP UDP mapping for port %d failed: %v", internalPort, udpErr)
	} else {
		m.pcpUDP = &udp
	}
	m.pcpClient = client
	m.pcpTCP = &tcp
	m.port = internalPort
	m.edgeIP = tcp.externalIP.String()
	m.extPort = tcp.externalPort
	m.provenAt = time.Now()
	return true
}

func validPCPMapping(mapping pcpMapping, protocol byte, internalPort int) bool {
	return mapping.protocol == protocol && mapping.internalPort == internalPort &&
		mapping.externalPort > 0 && mapping.externalPort <= 65535 && mapping.lifetime > 0 &&
		publicRoutableHost(mapping.externalIP.String())
}

func (m *upnpMapper) releasePCP() {
	if m.pcpClient == nil {
		return
	}
	if m.pcpUDP != nil {
		_ = m.pcpClient.Delete(*m.pcpUDP)
	}
	if m.pcpTCP != nil {
		if err := m.pcpClient.Delete(*m.pcpTCP); err != nil {
			logx.Debugf("release PCP TCP mapping for port %d: %v", m.port, err)
		}
	}
	m.pcpClient = nil
	m.pcpTCP = nil
	m.pcpUDP = nil
}
