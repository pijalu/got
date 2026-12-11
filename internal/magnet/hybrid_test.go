// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package magnet_test

import (
	"strings"
	"testing"

	"github.com/pijalu/got/internal/magnet"
)

const hybridV2 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func TestDualMagnetRoundTrip(t *testing.T) {
	name := magnet.SnapshotName(repoID(t), 7)
	dual, err := magnet.NewHybrid(infoHash, hybridV2, name, 4096, []string{"127.0.0.1:6881"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	text := dual.String()
	if !strings.Contains(text, "xt=urn:btih:"+infoHash) || !strings.Contains(text, "&xt=urn:btmh:1220"+hybridV2) {
		t.Fatalf("dual magnet lacks both exact topics: %s", text)
	}
	parsed, err := magnet.Parse(text)
	if err != nil || parsed.SnapshotInfoHash != infoHash || parsed.SnapshotInfoHashV2 != hybridV2 || parsed.ShortSnapshotInfoHashV2() != hybridV2[:40] {
		t.Fatalf("dual round trip = %+v, %v", parsed, err)
	}
	if parsed.String() != text {
		t.Fatalf("canonical dual link changed:\n%s\n%s", parsed.String(), text)
	}
	upper, err := magnet.Parse(strings.ReplaceAll(strings.ReplaceAll(text, infoHash, strings.ToUpper(infoHash)), hybridV2, strings.ToUpper(hybridV2)))
	if err != nil || upper.SnapshotInfoHash != infoHash || upper.SnapshotInfoHashV2 != hybridV2 {
		t.Fatalf("uppercase hash normalization = %+v, %v", upper, err)
	}
}

func TestV2OnlyMagnetRoundTrip(t *testing.T) {
	name := magnet.SnapshotName(repoID(t), 7)
	v2Only, err := magnet.NewV2(hybridV2, name, 4096, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := magnet.Parse(v2Only.String())
	if err != nil || parsed.SnapshotInfoHash != "" || parsed.SnapshotInfoHashV2 != hybridV2 {
		t.Fatalf("v2-only round trip = %+v, %v", parsed, err)
	}
}

func TestMagnetRejectsMalformedExactTopicSets(t *testing.T) {
	cases := []string{
		"magnet:?xt=urn:btih:" + infoHash + "&xt=urn:btih:" + infoHash,
		"magnet:?xt=urn:btmh:1220" + hybridV2 + "&xt=urn:btmh:1220" + hybridV2,
		"magnet:?xt=urn:btih:" + infoHash + "&xt=urn:btmh:1220" + hybridV2 + "&xt=urn:btih:" + infoHash,
		"magnet:?xt=urn:btmh:1221" + hybridV2,
		"magnet:?xt=urn:btmh:1220" + hybridV2[:40],
		"magnet:?xt=urn:btmh:1220" + strings.Repeat("g", 64),
		"magnet:?xt=urn:btmh:1220",
		"magnet:?xt=urn:btih:" + infoHash + "&xt=urn:sha1:" + infoHash,
	}
	for _, uri := range cases {
		if _, err := magnet.Parse(uri); err == nil {
			t.Errorf("Parse accepted malformed topics: %s", uri)
		}
	}
}

func TestGotp1RemainsV1Only(t *testing.T) {
	uri := "gotp1:" + strings.Repeat("1", 40)
	if _, err := magnet.Parse(uri); err == nil {
		t.Fatal("magnet parser treated the separate gotp1 protocol as a magnet")
	}
}
