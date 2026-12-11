// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/anacrolix/upnp"
)

type fakePCP struct {
	external     net.IP
	externalPort int
	mapErr       error
	udpErr       error
	maps         []pcpMapping
	deletes      []pcpMapping
}

func (f *fakePCP) Map(protocol byte, internalPort int) (pcpMapping, error) {
	mapping := pcpMapping{
		protocol: protocol, internalPort: internalPort, externalPort: f.externalPort,
		externalIP: f.external, lifetime: 3600,
	}
	copy(mapping.nonce[:], []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, protocol})
	f.maps = append(f.maps, mapping)
	if protocol == 17 && f.udpErr != nil {
		return pcpMapping{}, f.udpErr
	}
	if f.mapErr != nil {
		return pcpMapping{}, f.mapErr
	}
	return mapping, nil
}

func (f *fakePCP) Delete(mapping pcpMapping) error {
	f.deletes = append(f.deletes, mapping)
	return nil
}

func testPCPMapper(client *fakePCP) *upnpMapper {
	return &upnpMapper{
		upnpDiscover: func() []upnp.Device { return nil },
		pmpGateway:   func() (net.IP, error) { return net.ParseIP("192.168.0.1"), nil },
		pcpNew: func(_ net.IP, _ time.Duration) pcpClient {
			return client
		},
	}
}

func requirePCPRelease(t *testing.T, mapper *upnpMapper, client *fakePCP) {
	t.Helper()
	mapper.Release()
	if len(client.deletes) != 2 || client.deletes[0].protocol != 17 || client.deletes[1].protocol != 6 {
		t.Fatalf("PCP release = %+v, want UDP then TCP deletion", client.deletes)
	}
	if mapper.pcpClient != nil || mapper.edgeIP != "" || mapper.extPort != 0 {
		t.Fatalf("PCP release left advertised state: %+v", mapper)
	}
}

func TestPCPIsPreferredAndReleaseDeletesBothMappings(t *testing.T) {
	client := &fakePCP{external: net.ParseIP("203.0.113.9"), externalPort: 4041}
	mapper := testPCPMapper(client)
	mapper.pmpNew = func(net.IP, time.Duration) natPMPClient {
		t.Fatal("NATPMP ran after a successful PCP mapping")
		return nil
	}
	edge, port, ok := mapper.Map(4040)
	if !ok || edge != "203.0.113.9" || port != 4041 {
		t.Fatalf("PCP Map = %q:%d, %v", edge, port, ok)
	}
	if len(client.maps) != 2 || client.maps[0].protocol != 6 || client.maps[1].protocol != 17 {
		t.Fatalf("PCP mappings = %+v, want TCP then UDP", client.maps)
	}
	requirePCPRelease(t, mapper, client)
}

func TestPCPFailureFallsBackToNATPMP(t *testing.T) {
	var order []string
	pmp := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040}
	mapper := testPMPMapper(pmp)
	mapper.upnpDiscover = func() []upnp.Device { return nil }
	mapper.pcpNew = func(net.IP, time.Duration) pcpClient {
		order = append(order, "pcp")
		return &fakePCP{mapErr: errors.New("PCP refused")}
	}
	originalPMPNew := mapper.pmpNew
	mapper.pmpNew = func(ip net.IP, timeout time.Duration) natPMPClient {
		order = append(order, "natpmp")
		return originalPMPNew(ip, timeout)
	}
	edge, port, ok := mapper.Map(4040)
	if !ok || edge != "203.0.113.9" || port != 4040 {
		t.Fatalf("NATPMP fallback = %q:%d, %v", edge, port, ok)
	}
	if len(order) != 2 || order[0] != "pcp" || order[1] != "natpmp" {
		t.Fatalf("mapping order = %v, want PCP then NATPMP", order)
	}
}

func TestPCPBestEffortUDPDoesNotDiscardTCPProof(t *testing.T) {
	client := &fakePCP{
		external: net.ParseIP("203.0.113.9"), externalPort: 4041,
		udpErr: errors.New("UDP refused"),
	}
	mapper := testPCPMapper(client)
	mapper.discoverPCP(4040)
	if mapper.pcpClient == nil || mapper.edgeIP != "203.0.113.9" || mapper.extPort != 4041 {
		t.Fatalf("UDP failure discarded TCP proof: %+v", mapper)
	}
	if mapper.pcpTCP == nil || mapper.pcpUDP != nil {
		t.Fatalf("retained mappings TCP=%v UDP=%v", mapper.pcpTCP, mapper.pcpUDP)
	}
	mapper.Release()
	if len(client.deletes) != 1 || client.deletes[0].protocol != 6 {
		t.Fatalf("release after UDP refusal = %+v, want only TCP deletion", client.deletes)
	}
}

func TestPCPExpiryRenewsWithoutDeletingOrRediscovering(t *testing.T) {
	client := &fakePCP{external: net.ParseIP("203.0.113.9"), externalPort: 4041}
	mapper := testPCPMapper(client)
	newCalls := 0
	mapper.pcpNew = func(net.IP, time.Duration) pcpClient {
		newCalls++
		return client
	}
	if _, _, ok := mapper.Map(4040); !ok {
		t.Fatal("initial PCP mapping failed")
	}
	mapper.provenAt = time.Now().Add(-2 * natVerifyTTL)
	if _, _, ok := mapper.Map(4040); !ok {
		t.Fatal("PCP renewal failed")
	}
	if newCalls != 1 || len(client.maps) != 4 || len(client.deletes) != 0 {
		t.Fatalf("renewal rediscovered or deleted: new=%d maps=%d deletes=%d", newCalls, len(client.maps), len(client.deletes))
	}
	if client.maps[2].nonce != client.maps[0].nonce || client.maps[3].nonce != client.maps[1].nonce {
		t.Fatal("renewal did not retain mapping nonces")
	}
}
