// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/torrentx"
)

const snapshotV2 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func TestV2ItemVectorTargetAndLegacyIsolation(t *testing.T) {
	item := Item{Sequence: 7, InfoHash: snapshotHash, InfoHashV2: snapshotV2}
	value, err := EncodeV2Item(item)
	if err != nil {
		t.Fatal(err)
	}
	if string(value) != "v2|"+snapshotHash+"|"+snapshotV2 || len(value) > 1000 {
		t.Fatalf("EncodeV2Item = %q (%d bytes)", value, len(value))
	}
	decoded, err := DecodeV2Item(value)
	decoded.Sequence = item.Sequence
	if err != nil || decoded != item {
		t.Fatalf("DecodeV2Item = %+v, %v", decoded, err)
	}
	if _, err := DecodeItem(value); err == nil {
		t.Fatal("legacy decoder accepted a v2 record")
	}
	if _, err := EncodeItem(item); err == nil {
		t.Fatal("legacy encoder silently discarded full v2 identity")
	}
	key := newKey(t)
	if Target(key.Public()) == TargetV2(key.Public()) {
		t.Fatal("got/v1 and got/v2 rendezvous targets collide")
	}
	signature := SignV2Item(key, item.Sequence, value)
	if !verifyItemAtSalt(key.Public(), V2Salt, item.Sequence, value, signature) || VerifyItem(key.Public(), item.Sequence, value, signature) {
		t.Fatal("v2 signature was not isolated to got/v2 salt")
	}
}

func TestDecodeV2ItemRejectsMalformedShapes(t *testing.T) {
	for _, value := range []string{
		"v1|" + snapshotHash,
		"v2|" + snapshotHash,
		"v2|" + snapshotHash + "|" + snapshotV2[:40],
		"v2|" + snapshotHash + "|" + strings.ToUpper(snapshotV2),
		"v2|" + snapshotHash + "|" + snapshotV2 + "|extra",
		"v2|" + snapshotHash + "|" + strings.Repeat("g", 64),
	} {
		if _, err := DecodeV2Item([]byte(value)); err == nil {
			t.Errorf("DecodeV2Item accepted %q", value)
		}
	}
}

func TestSelectLatestDualRecords(t *testing.T) {
	legacy := Item{Sequence: 7, InfoHash: snapshotHash}
	hybrid := legacy
	hybrid.InfoHashV2 = snapshotV2
	selected, err := selectLatestItems(hybrid, nil, legacy, nil)
	if err != nil || selected != hybrid {
		t.Fatalf("matching pair selected %+v, %v", selected, err)
	}
	conflict := legacy
	conflict.InfoHash = snapshotHash2
	if _, err := selectLatestItems(hybrid, nil, conflict, nil); !errors.Is(err, ErrEquivocation) {
		t.Fatalf("equal-sequence v1 conflict = %v, want ErrEquivocation", err)
	}
	legacy.Sequence = 8
	selected, err = selectLatestItems(hybrid, nil, legacy, nil)
	if err != nil || selected != legacy {
		t.Fatalf("propagation skew selected %+v, %v, want newer legacy", selected, err)
	}
	selected, err = selectLatestItems(Item{}, ErrNoItem, legacy, nil)
	if err != nil || selected != legacy {
		t.Fatalf("legacy fallback selected %+v, %v", selected, err)
	}
	if _, err := selectLatestItems(Item{}, ErrUnsigned, legacy, nil); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("bad signed v2 record downgraded to legacy: %v", err)
	}
}

func TestSelectLatestDualRecordLookupDeadline(t *testing.T) {
	legacy := Item{Sequence: 7, InfoHash: snapshotHash}
	hybrid := legacy
	hybrid.InfoHashV2 = snapshotV2
	selected, err := selectLatestItems(Item{}, context.DeadlineExceeded, legacy, nil)
	if err != nil || selected != legacy {
		t.Fatalf("legacy fallback after v2 lookup deadline selected %+v, %v", selected, err)
	}
	selected, err = selectLatestItems(hybrid, nil, Item{}, context.DeadlineExceeded)
	if err != nil || selected != hybrid {
		t.Fatalf("hybrid selection after v1 lookup deadline selected %+v, %v", selected, err)
	}
	if _, err := selectLatestItems(Item{}, context.Canceled, legacy, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation downgraded to legacy: %v", err)
	}
}

func TestPutHybridPublishesBothRealRecords(t *testing.T) {
	_, client := nodePair(t)
	key := newKey(t)
	item := Item{Sequence: 3, InfoHash: snapshotHash, InfoHashV2: snapshotV2}
	if err := client.Put(testContext(t), key, item); err != nil {
		t.Fatal(err)
	}
	legacy, err := client.Item(testContext(t), key.ID())
	if err != nil || legacy.InfoHash != item.InfoHash || legacy.InfoHashV2 != "" {
		t.Fatalf("legacy record = %+v, %v", legacy, err)
	}
	dual, err := client.ItemV2(testContext(t), key.ID())
	if err != nil || dual != item {
		t.Fatalf("dual record = %+v, %v", dual, err)
	}
	selected, err := client.Latest(testContext(t), key.ID())
	if err != nil || selected != item {
		t.Fatalf("Latest = %+v, %v", selected, err)
	}
}

func TestV2WireRouteUsesOnlyTruncatedPeerHash(t *testing.T) {
	route, err := torrentx.ParseRouteInfoHash(snapshotV2)
	if err != nil || route.HexString() != snapshotV2[:40] {
		t.Fatalf("full-v2 wire route = %s, %v", route.HexString(), err)
	}
}
