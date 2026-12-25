// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir_test

import (
	"net"
	"reflect"
	"slices"
	"testing"

	"github.com/pijalu/got/internal/relaydir"
)

func TestFilterPublicCandidatesRejectsNonPublic(t *testing.T) {
	bad := map[string][]string{
		"loopback": {
			"127.0.0.1:8080", "127.1.2.3:80", "127.255.255.254:443", "[::1]:8080",
		},
		"private IPv4": {
			"10.0.0.1:80", "10.255.255.255:443", "172.16.0.1:443", "172.31.255.254:443",
			"192.168.0.1:8080", "192.168.255.255:65535",
		},
		"private IPv6 ULA": {
			"[fc00::1]:80", "[fd12:3456:789a::1]:443", "[fdff::1]:65535",
		},
		"CGNAT": {
			"100.64.0.0:1", "100.64.0.1:80", "100.100.10.20:443", "100.127.255.255:8080",
		},
		"link-local": {
			"169.254.0.1:80", "169.254.169.254:80", "169.254.255.254:443",
			"[fe80::1]:80", "[fe80::abcd]:443",
		},
		"unspecified": {
			"0.0.0.0:80", "0.0.0.0:65535", "[::]:80", "[::]:443",
		},
		"multicast": {
			"224.0.0.0:80", "224.0.0.1:80", "239.255.255.255:443", "[ff00::1]:80",
			"[ff02::1]:80", "[ff05::1]:443", "224.0.0.251:5353", "[ff02::fb]:5353",
		},
		"DNS names and malformed strings": {
			"relay.example.com:443", "localhost:8080", "example.org:80", "dns.google:443",
			"", "garbage", "8.8.8.8", "[2001:4860:4860::8888]", ":80", "[::]:http",
			"[2001:4860:4860::8888]", "8.8.8.8:", "8.8.8.8:0", "8.8.8.8:-1",
			"8.8.8.8:65536", "8.8.8.8:99999", "8.8.8.8:http", "8.8.8.8: 80",
			"[2001:4860:4860::8888]:0", "[2001:4860:4860::8888]:65536",
			"999.999.999.999:80", "8.8.8.8:80:extra",
		},
		"IPv4-mapped IPv6 non-public": {
			"[::ffff:127.0.0.1]:80", "[::ffff:10.0.0.1]:80", "[::ffff:192.168.1.1]:80",
			"[::ffff:100.64.1.1]:80", "[::ffff:169.254.1.1]:80", "[::ffff:0.0.0.0]:80",
		},
	}
	for category, addrs := range bad {
		t.Run(category, func(t *testing.T) {
			got := relaydir.FilterPublicCandidates(addrs, nil)
			if got == nil {
				t.Fatalf("FilterPublicCandidates returned nil slice, want non-nil empty slice")
			}
			if len(got) != 0 {
				t.Fatalf("FilterPublicCandidates(%v) = %v, want empty", addrs, got)
			}
		})
	}
}

func TestFilterPublicCandidatesAcceptsPublicAndCanonicalizes(t *testing.T) {
	in := []string{
		"8.8.8.8:53",
		"1.1.1.1:443",
		"[2001:4860:4860::8888]:443",
		"[2606:4700:4700::1111]:53",
		// Boundaries just outside 100.64.0.0/10 are public global unicast.
		"100.63.255.255:80",
		"100.128.0.1:80",
		// Canonicalization of port, IPv6 spelling, and v4-mapped v6:
		"8.8.8.8:053",
		"[::ffff:1.1.1.1]:443",
		"[2001:4860:4860:0:0:0:0:8888]:443",
	}
	want := []string{
		"1.1.1.1:443",
		"100.128.0.1:80",
		"100.63.255.255:80",
		"8.8.8.8:53",
		"[2001:4860:4860::8888]:443",
		"[2606:4700:4700::1111]:53",
	}
	got := relaydir.FilterPublicCandidates(in, nil)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterPublicCandidates = %v, want %v", got, want)
	}
}

func TestFilterPublicCandidatesMixedAndDeterministic(t *testing.T) {
	mixed := []string{
		"127.0.0.1:80", "8.8.8.8:53", "10.1.1.1:443", "[2001:4860:4860::8888]:443",
		"100.64.0.1:443", "example.com:443", "9.9.9.9:53", "1.1.1.1:443",
		"8.8.8.8:53", "[2001:4860:4860::8888]:443", "169.254.169.254:80",
	}
	want := []string{
		"1.1.1.1:443", "8.8.8.8:53", "9.9.9.9:53", "[2001:4860:4860::8888]:443",
	}
	orders := [][]string{
		mixed,
		slices.Clone(mixed),
		slices.Clone(mixed[5:]),
	}
	slices.Reverse(orders[1])
	orders[2] = append(orders[2], mixed[:5]...)
	for i, order := range orders {
		if got := relaydir.FilterPublicCandidates(order, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("permutation %d: got %v, want %v", i, got, want)
		}
	}
	if got := relaydir.FilterPublicCandidates(nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("FilterPublicCandidates(nil) = %#v, want non-nil empty", got)
	}
}

func TestFilterPublicCandidatesHonorsBlockedCallback(t *testing.T) {
	in := []string{"8.8.8.8:53", "1.1.1.1:443", "9.9.9.9:53", "127.0.0.1:53", "10.0.0.1:53"}
	var seenIPs []net.IP
	blocked := func(ip net.IP) bool {
		seenIPs = append(seenIPs, append(net.IP(nil), ip...))
		for _, b := range []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("10.0.0.1")} {
			if ip.Equal(b) {
				t.Errorf("blocked callback called with non-public IP %v", ip)
			}
		}
		return ip.Equal(net.ParseIP("1.1.1.1")) || ip.Equal(net.ParseIP("9.9.9.9"))
	}
	want := []string{"8.8.8.8:53"}
	if got := relaydir.FilterPublicCandidates(in, blocked); !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterPublicCandidates with blocklist = %v, want %v", got, want)
	}
	if len(seenIPs) != 3 {
		t.Fatalf("blocked called %d times, want 3 (public candidates only)", len(seenIPs))
	}

	// Verify IPv4 is passed as 4-byte slice from ip.AsSlice().
	called := false
	relaydir.FilterPublicCandidates([]string{"8.8.8.8:53"}, func(ip net.IP) bool {
		called = true
		if len(ip) != net.IPv4len || !ip.Equal(net.ParseIP("8.8.8.8")) {
			t.Errorf("blocked got ip %v len %d, want 4-byte 8.8.8.8", ip, len(ip))
		}
		return false
	})
	if !called {
		t.Fatal("blocked callback was not invoked for surviving public candidate")
	}

	// nil blocked keeps all public candidates.
	if got := relaydir.FilterPublicCandidates(in, nil); !reflect.DeepEqual(got, []string{"1.1.1.1:443", "8.8.8.8:53", "9.9.9.9:53"}) {
		t.Fatalf("nil blocked: got %v", got)
	}
}
