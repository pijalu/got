// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"encoding/binary"
	"fmt"
	"net"
	"testing"
	"time"
)

const pcpTestPacketSize = 60

type pcpTestServer struct {
	conn *net.UDPConn
	done chan error
}

func startPCPTestServer(t *testing.T, requests int, handle func([]byte) ([]byte, error)) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen PCP UDP: %v", err)
	}
	server := &pcpTestServer{conn: conn, done: make(chan error, 1)}
	go server.serve(requests, handle)
	t.Cleanup(func() {
		_ = conn.Close()
		if err := <-server.done; err != nil {
			t.Errorf("PCP test server: %v", err)
		}
	})
	return conn.LocalAddr().(*net.UDPAddr)
}

func (s *pcpTestServer) serve(requests int, handle func([]byte) ([]byte, error)) {
	defer close(s.done)
	if err := s.conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		s.done <- err
		return
	}
	for range requests {
		request := make([]byte, 1100)
		n, peer, err := s.conn.ReadFromUDP(request)
		if err != nil {
			s.done <- err
			return
		}
		response, err := handle(request[:n])
		if err != nil {
			s.done <- err
			return
		}
		if _, err := s.conn.WriteToUDP(response, peer); err != nil {
			s.done <- err
			return
		}
	}
	s.done <- nil
}

func pcpTestResponse(request []byte) []byte {
	response := make([]byte, pcpTestPacketSize)
	response[0] = 2
	response[1] = 0x80 | 1
	binary.BigEndian.PutUint32(response[4:8], 3600)
	copy(response[24:36], request[24:36])
	response[36] = request[36]
	binary.BigEndian.PutUint16(response[40:42], binary.BigEndian.Uint16(request[40:42]))
	binary.BigEndian.PutUint16(response[42:44], 4041)
	copy(response[44:56], []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff})
	copy(response[56:60], []byte{203, 0, 113, 9})
	return response
}

func checkPCPTestRequest(request []byte, nonce [12]byte, requestNumber int) error {
	if len(request) != pcpTestPacketSize {
		return fmt.Errorf("request length %d", len(request))
	}
	if request[0] != 2 || request[1] != 1 {
		return fmt.Errorf("request version/opcode = %d/%#x", request[0], request[1])
	}
	if request[36] != 6 || binary.BigEndian.Uint16(request[40:42]) != 4040 {
		return fmt.Errorf("wrong protocol/internal port")
	}
	if ip := net.IP(request[8:24]); ip.To4() == nil {
		return fmt.Errorf("client IP %q is not IPv4-mapped", ip)
	}
	switch requestNumber {
	case 1:
		return checkPCPInitialRequest(request)
	case 2:
		return checkPCPRenewalRequest(request, nonce)
	case 3:
		return checkPCPDeleteRequest(request, nonce)
	default:
		return fmt.Errorf("unexpected request number %d", requestNumber)
	}
}

func checkPCPInitialRequest(request []byte) error {
	if binary.BigEndian.Uint32(request[4:8]) != 3600 {
		return fmt.Errorf("initial lifetime %d", binary.BigEndian.Uint32(request[4:8]))
	}
	if binary.BigEndian.Uint16(request[42:44]) != 0 || !net.IP(request[44:60]).IsUnspecified() {
		return fmt.Errorf("initial mapping supplied external preferences")
	}
	return nil
}

func checkPCPRenewalRequest(request []byte, nonce [12]byte) error {
	if binary.BigEndian.Uint32(request[4:8]) != 3600 || string(request[24:36]) != string(nonce[:]) {
		return fmt.Errorf("renewal did not reuse nonce")
	}
	if binary.BigEndian.Uint16(request[42:44]) != 4041 || net.IP(request[44:60]).String() != "203.0.113.9" {
		return fmt.Errorf("renewal omitted assigned external mapping")
	}
	return nil
}

func checkPCPDeleteRequest(request []byte, nonce [12]byte) error {
	if binary.BigEndian.Uint32(request[4:8]) != 0 || string(request[24:36]) != string(nonce[:]) {
		return fmt.Errorf("delete did not reuse nonce with zero lifetime")
	}
	if binary.BigEndian.Uint16(request[42:44]) != 0 || !net.IP(request[44:60]).IsUnspecified() {
		return fmt.Errorf("delete supplied forbidden external preferences")
	}
	return nil
}

func TestPCPMapRenewAndDeleteUseValidatedWireMessages(t *testing.T) {
	var nonce [12]byte
	requestNumber := 0
	addr := startPCPTestServer(t, 3, func(request []byte) ([]byte, error) {
		requestNumber++
		if requestNumber == 1 {
			copy(nonce[:], request[24:36])
		}
		if err := checkPCPTestRequest(request, nonce, requestNumber); err != nil {
			return nil, err
		}
		response := pcpTestResponse(request)
		if requestNumber == 3 {
			binary.BigEndian.PutUint32(response[4:8], 0)
			binary.BigEndian.PutUint16(response[42:44], 0)
			clear(response[44:60])
		}
		return response, nil
	})
	client := newPCPUDPClient(addr, 2*time.Second)
	first, err := client.Map(6, 4040)
	if err != nil {
		t.Fatalf("initial MAP: %v", err)
	}
	if first.externalPort != 4041 || first.externalIP.String() != "203.0.113.9" || first.lifetime != 3600 {
		t.Fatalf("initial mapping = %+v", first)
	}
	renewed, err := client.Map(6, 4040)
	if err != nil {
		t.Fatalf("renew MAP: %v", err)
	}
	if renewed.nonce != first.nonce {
		t.Fatal("renewal changed nonce")
	}
	if err := client.Delete(renewed); err != nil {
		t.Fatalf("delete MAP: %v", err)
	}
}

func TestPCPRejectsMismatchedOrUnusableResponses(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{"version", func(r []byte) { r[0] = 1 }},
		{"response bit", func(r []byte) { r[1] = 1 }},
		{"opcode", func(r []byte) { r[1] = 0x80 | 2 }},
		{"nonce", func(r []byte) { r[24] ^= 1 }},
		{"protocol", func(r []byte) { r[36] = 17 }},
		{"internal port", func(r []byte) { binary.BigEndian.PutUint16(r[40:42], 4042) }},
		{"result", func(r []byte) { r[3] = 1 }},
		{"lifetime", func(r []byte) { clear(r[4:8]) }},
		{"external port", func(r []byte) { clear(r[42:44]) }},
		{"CGNAT address", func(r []byte) { copy(r[56:60], []byte{100, 64, 0, 9}) }},
		{"short packet", func(r []byte) { clear(r[0:1]) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			addr := startPCPTestServer(t, 1, func(request []byte) ([]byte, error) {
				response := pcpTestResponse(request)
				test.mutate(response)
				if test.name == "short packet" {
					response = response[:59]
				}
				return response, nil
			})
			client := newPCPUDPClient(addr, 2*time.Second)
			if mapping, err := client.Map(6, 4040); err == nil {
				t.Fatalf("accepted invalid mapping %+v", mapping)
			}
		})
	}
}
