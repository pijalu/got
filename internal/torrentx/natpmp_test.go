// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/anacrolix/upnp"
	natpmp "github.com/jackpal/go-nat-pmp"
)

type fakePMPCall struct {
	protocol string
	internal int
	external int
	lifetime int
}

type fakePMP struct {
	external     [4]byte
	externalErr  error
	nilExternal  bool
	mapErr       error
	externalPort int
	zeroLifetime bool
	timeout      time.Duration
	calls        []fakePMPCall
}

func (f *fakePMP) GetExternalAddress() (*natpmp.GetExternalAddressResult, error) {
	if f.externalErr != nil {
		return nil, f.externalErr
	}
	if f.nilExternal {
		return nil, nil
	}
	return &natpmp.GetExternalAddressResult{ExternalIPAddress: f.external}, nil
}

func (f *fakePMP) AddPortMapping(protocol string, internal, external, lifetime int) (*natpmp.AddPortMappingResult, error) {
	f.calls = append(f.calls, fakePMPCall{protocol: protocol, internal: internal, external: external, lifetime: lifetime})
	if f.mapErr != nil {
		return nil, f.mapErr
	}
	if lifetime == 0 {
		return &natpmp.AddPortMappingResult{InternalPort: uint16(internal)}, nil
	}
	if external == 0 {
		external = f.externalPort
	}
	lease := lifetime
	if f.zeroLifetime {
		lease = 0
	}
	return &natpmp.AddPortMappingResult{
		InternalPort: uint16(internal), MappedExternalPort: uint16(external), PortMappingLifetimeInSeconds: uint32(lease),
	}, nil
}

func testPMPMapper(client *fakePMP) *upnpMapper {
	return &upnpMapper{
		pmpGateway: func() (net.IP, error) { return net.ParseIP("192.168.0.1"), nil },
		pmpNew: func(_ net.IP, timeout time.Duration) natPMPClient {
			client.timeout = timeout
			return client
		},
		// Keep the NAT-PMP fixture hermetic when testing the full ladder.
		pcpNew: func(net.IP, time.Duration) pcpClient {
			return &fakePCP{mapErr: errors.New("PCP disabled in NAT-PMP fixture")}
		},
	}
}

func TestNATPMPProvesExternalAddressAndPortTogether(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "203.0.113.9" || mapper.extPort != 4040 {
		t.Fatalf("NAT-PMP proof = %q:%d, want 203.0.113.9:4040", mapper.edgeIP, mapper.extPort)
	}
	if mapper.pmpClient != client {
		t.Fatal("successful NAT-PMP client was not retained for release")
	}
	if len(client.calls) != 2 || client.calls[0].protocol != "tcp" || client.calls[1].protocol != "udp" {
		t.Fatalf("NAT-PMP mappings = %+v, want TCP then best-effort UDP", client.calls)
	}
	if client.timeout <= 0 || client.timeout > 2*time.Second {
		t.Fatalf("NAT-PMP timeout = %s, want a positive bound no greater than 2s", client.timeout)
	}
}

func TestNATPMPAddressWithoutMappingIsNotAReachabilityProof(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, mapErr: errors.New("mapping refused")}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "" || mapper.extPort != 0 {
		t.Fatalf("refused NAT-PMP mapping advertised %q:%d", mapper.edgeIP, mapper.extPort)
	}
}

func TestNATPMPZeroLifetimeMappingIsNotAReachabilityProof(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040, zeroLifetime: true}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "" || mapper.pmpClient != nil {
		t.Fatalf("zero-lifetime mapping became an advertisement: %+v", mapper)
	}
}

func TestNATPMPRejectsCarrierGradeNATBeforeMapping(t *testing.T) {
	client := &fakePMP{external: [4]byte{100, 64, 0, 9}, externalPort: 4040}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "" || len(client.calls) != 0 {
		t.Fatalf("CGNAT edge was treated as public: edge %q, calls %+v", mapper.edgeIP, client.calls)
	}
}

func TestNATPMPExternalAddressFailureIsBoundedAndPrivate(t *testing.T) {
	client := &fakePMP{externalErr: errors.New("probe timed out")}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "" || len(client.calls) != 0 {
		t.Fatalf("failed external-address probe produced mapping state: %+v", mapper)
	}
}

func TestNATPMPEmptyExternalResponseDoesNotPanicOrAdvertise(t *testing.T) {
	client := &fakePMP{nilExternal: true}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	if mapper.edgeIP != "" || len(client.calls) != 0 {
		t.Fatalf("empty external response produced an advertisement: %+v", mapper)
	}
}

func TestMapFallsBackToNATPMPAndCachesTheProof(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040}
	mapper := testPMPMapper(client)
	mapper.upnpDiscover = func() []upnp.Device { return nil }
	edge, port, ok := mapper.Map(4040)
	if !ok || edge != "203.0.113.9" || port != 4040 {
		t.Fatalf("Map fallback = %q:%d, %v", edge, port, ok)
	}
	calls := len(client.calls)
	cachedEdge, cachedPort, cachedOK := mapper.TryMap(4040)
	if !cachedOK || cachedEdge != edge || cachedPort != port || len(client.calls) != calls {
		t.Fatalf("TryMap repeated router traffic or lost proof: %q:%d, %v, calls %d -> %d", cachedEdge, cachedPort, cachedOK, calls, len(client.calls))
	}
}

func TestMapFailedReprobeDoesNotReuseStalePublicProof(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040}
	mapper := testPMPMapper(client)
	mapper.upnpDiscover = func() []upnp.Device { return nil }
	if _, _, ok := mapper.Map(4040); !ok {
		t.Fatal("initial NAT-PMP proof failed")
	}
	// Use an unambiguously expired proof: Windows clock granularity can keep an
	// exactly-at-TTL timestamp inside the fresh window.
	mapper.provenAt = time.Now().Add(-2 * natVerifyTTL)
	client.externalErr = errors.New("gateway no longer answers")
	if edge, port, ok := mapper.Map(4040); ok || edge != "" || port != 0 {
		t.Fatalf("failed re-probe reused stale public edge %q:%d, %v", edge, port, ok)
	}
	if _, _, ok := mapper.TryMap(4040); ok {
		t.Fatal("cached status still claimed public reachability after a failed re-probe")
	}
}

func TestNATPMPReleaseDeletesOnlyTheOwnedMapping(t *testing.T) {
	client := &fakePMP{external: [4]byte{203, 0, 113, 9}, externalPort: 4040}
	mapper := testPMPMapper(client)
	mapper.discoverNATPMP(4040)
	mapper.Release()
	if len(client.calls) != 4 || client.calls[2].protocol != "udp" || client.calls[2].lifetime != 0 {
		t.Fatalf("NAT-PMP release did not delete UDP: %+v", client.calls)
	}
	last := client.calls[len(client.calls)-1]
	if last.protocol != "tcp" || last.internal != 4040 || last.external != 0 || last.lifetime != 0 {
		t.Fatalf("NAT-PMP release = %+v, want TCP deletion for internal port 4040", last)
	}
	if mapper.pmpClient != nil || mapper.edgeIP != "" || mapper.extPort != 0 {
		t.Fatalf("NAT-PMP release left advertised state: %+v", mapper)
	}
}
