// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	infohash_v2 "github.com/anacrolix/torrent/types/infohash-v2"

	"github.com/pijalu/got/internal/artifact"
)

func hybridSeedFixture(t *testing.T) (artifact.Descriptor, *Seeder) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "got-hybrid.bin")
	data := make([]byte, 2*artifact.PieceLengthFloor+123)
	for i := range data {
		data[i] = byte(i*11 + 7)
	}
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := artifact.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := artifacts.IngestHybrid(source, "got-hybrid.bin")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	seeder, err := Seed(ctx, dir, "127.0.0.1:0", desc.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(seeder.Close)
	return desc, seeder
}

func TestHybridRealTransferV1DualAndV2OnlyPeers(t *testing.T) {
	desc, seeder := hybridSeedFixture(t)
	v1, err := ParseInfoHash(desc.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := ParseFullInfoHashV2(desc.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name          string
		opts          torrent.AddTorrentOpts
		requireLayers bool
	}{
		{name: "v1-only identity", opts: torrent.AddTorrentOpts{InfoHash: v1}},
		{name: "dual identity", opts: torrent.AddTorrentOpts{InfoHash: v1, InfoHashV2: g.Some(v2)}},
		{name: "v2-only identity", opts: torrent.AddTorrentOpts{InfoHashV2: g.Some(v2)}, requireLayers: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			runRawHybridFetch(t, desc, seeder.Addrs(), test.opts, test.requireLayers)
		})
	}
}

func runRawHybridFetch(t *testing.T, desc artifact.Descriptor, addrs []string, opts torrent.AddTorrentOpts, requireLayers bool) {
	t.Helper()
	dir := t.TempDir()
	client, err := torrent.NewClient(LoopbackConfig(dir, "127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	transfer, _, err := client.AddTorrentSpec(&torrent.TorrentSpec{AddTorrentOpts: opts})
	if err != nil {
		t.Fatal(err)
	}
	peers, err := peerInfos(addrs)
	if err != nil {
		t.Fatal(err)
	}
	transfer.AddPeers(peers)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	select {
	case <-transfer.GotInfo():
	case <-ctx.Done():
		t.Fatalf("hybrid metadata did not arrive: %v", ctx.Err())
	}
	transfer.DownloadAll()
	select {
	case <-transfer.Complete().On():
	case <-ctx.Done():
		t.Fatalf("real hybrid transfer incomplete: %v; stats %+v", ctx.Err(), transfer.Stats())
	}
	assertRawHybridResult(t, dir, desc, transfer, requireLayers)
}

func assertRawHybridResult(t *testing.T, dir string, desc artifact.Descriptor, transfer *torrent.Torrent, requireLayers bool) {
	t.Helper()
	assertRawHybridPayload(t, dir, desc)
	assertRawHybridMetadata(t, desc, transfer, requireLayers)
}

func assertRawHybridPayload(t *testing.T, dir string, desc artifact.Descriptor) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, desc.Name))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("real hybrid payload differs from publisher payload")
	}
}

func assertRawHybridMetadata(t *testing.T, desc artifact.Descriptor, transfer *torrent.Torrent, requireLayers bool) {
	t.Helper()
	mi := transfer.Metainfo()
	var original metainfo.MetaInfo
	if err := bencode.Unmarshal(desc.Metainfo, &original); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mi.InfoBytes, original.InfoBytes) {
		t.Fatal("BEP-9 changed exact hybrid info bytes")
	}
	v2Hash := infohash_v2.HashBytes(mi.InfoBytes)
	if original.HashInfoBytes().HexString() != desc.InfoHash || v2Hash.HexString() != desc.InfoHashV2 {
		t.Fatal("transferred exact info bytes do not match both publisher hashes")
	}
	// The engine intentionally skips piece-layer requests on its v1-first path.
	// Exact info bytes and both hashes still bind that path; v2-only must carry
	// and validate the complete outer layer document as well.
	if requireLayers || len(mi.PieceLayers) != 0 {
		var encoded bytes.Buffer
		if err := mi.Write(&encoded); err != nil {
			t.Fatal(err)
		}
		parsed, err := artifact.Parse(encoded.Bytes())
		if err != nil || parsed.InfoHash != desc.InfoHash || parsed.InfoHashV2 != desc.InfoHashV2 {
			t.Fatalf("transferred metadata pair = %+v, %v", parsed, err)
		}
	}
}

func TestPeerFetchByFullV2Hash(t *testing.T) {
	desc, seeder := hybridSeedFixture(t)
	peer, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	identity, err := NewIdentity(desc.InfoHashV2)
	if err != nil {
		t.Fatal(err)
	}
	info, metainfoBytes, path, err := peer.FetchByInfoHash(ctx, FetchSpec{
		Identity: identity, Peers: seeder.Addrs(), WantSHA256: desc.SHA256, Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("FetchByInfoHash full v2: %v", err)
	}
	if info.InfoHash != desc.InfoHash || info.InfoHashV2 != desc.InfoHashV2 {
		t.Fatalf("full-v2 fetch pair = %+v", info)
	}
	parsed, err := artifact.Parse(metainfoBytes)
	if err != nil || parsed != info {
		t.Fatalf("returned metadata = %+v, %v; info %+v", parsed, err, info)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(desc.Path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("full-v2 payload mismatch: %v", err)
	}
	assertWrongIdentityRefused(t, desc)
}

func assertWrongIdentityRefused(t *testing.T, desc artifact.Descriptor) {
	t.Helper()
	wrong, err := NewIdentity(strings.Repeat("1", 64))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSpecMetainfo(FetchSpec{Metainfo: desc.Metainfo, Identity: wrong}); err == nil {
		t.Fatal("metainfo with a mismatched full v2 spec hash was accepted")
	}
}

func TestHybridDropByEitherFullHash(t *testing.T) {
	desc, _ := hybridSeedFixture(t)
	peer, err := OpenPeer(PeerConfig{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	if _, err := peer.HoldIn(context.Background(), filepath.Dir(desc.Path), desc.Metainfo); err != nil {
		t.Fatal(err)
	}
	if !peer.Drop(desc.InfoHashV2) {
		t.Fatal("Drop(full v2) did not find the hybrid mount")
	}
	if hashes := peer.Hashes(); len(hashes) != 0 {
		t.Fatalf("dropping by v2 left v1 registration: %v", hashes)
	}
	if peer.Drop(desc.InfoHash) {
		t.Fatal("v1 alias remained after full-v2 drop")
	}
}

func TestParseFullInfoHashV2RejectsTruncationAndUppercase(t *testing.T) {
	desc, _ := hybridSeedFixture(t)
	hash, err := ParseFullInfoHashV2(desc.InfoHashV2)
	if err != nil || hash.HexString() != desc.InfoHashV2 {
		t.Fatalf("ParseFullInfoHashV2 = %s, %v", hash.HexString(), err)
	}
	for _, value := range []string{desc.InfoHashV2[:40], strings.ToUpper(desc.InfoHashV2), strings.Repeat("0", 64)} {
		if _, err := ParseFullInfoHashV2(value); err == nil {
			t.Fatalf("accepted invalid full v2 hash %q", value)
		}
	}
}
