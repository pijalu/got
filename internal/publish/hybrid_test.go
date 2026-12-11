// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

func hybridOptions(repo, version string) publish.Options {
	return publish.Options{
		RepoPath: repo, ListenAddr: "127.0.0.1:0", NoTrackers: true, NoAnnounce: true,
		TorrentVersion: version,
		Now:            func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) },
	}
}

func publishVersion(t *testing.T, ctx context.Context, repo, version string) *publish.Result {
	t.Helper()
	result, err := publish.Publish(ctx, hybridOptions(repo, version))
	if err != nil {
		t.Fatalf("Publish %s: %v", version, err)
	}
	t.Cleanup(result.Seeder.Close)
	return result
}

func resumeVersion(t *testing.T, ctx context.Context, repo string) *publish.Result {
	t.Helper()
	result, err := publish.Resume(ctx, hybridOptions(repo, publish.TorrentVersionV1))
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	t.Cleanup(result.Seeder.Close)
	return result
}

func requireHybridDescriptors(t *testing.T, result *publish.Result) {
	t.Helper()
	if err := result.Snapshot.ValidateForRepository(); err != nil {
		t.Fatal(err)
	}
	pairs, present, err := result.Snapshot.V2InfoHashes()
	if err != nil || !present || len(pairs) != len(result.Chunks) {
		t.Fatalf("signed pairs = %v, %t, %v", pairs, present, err)
	}
	for _, desc := range append(append([]artifact.Descriptor{}, result.Chunks...), result.SnapshotArtifact) {
		if len(desc.InfoHash) != 40 || len(desc.InfoHashV2) != 64 {
			t.Fatalf("descriptor hash pair = %q/%q", desc.InfoHash, desc.InfoHashV2)
		}
		data, err := os.ReadFile(desc.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err := artifact.VerifyData(data, desc.Metainfo); err != nil {
			t.Fatalf("published hybrid data: %v", err)
		}
	}
	for _, desc := range result.Chunks {
		if err := result.Snapshot.MatchArtifactHashes(desc.InfoHash, desc.InfoHashV2); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublishHybridSignsVerifiesAndReopensHashPairs(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	result := publishVersion(t, ctx, f.repoDir, publish.TorrentVersionHybrid)
	requireHybridDescriptors(t, result)

	resumed := resumeVersion(t, ctx, f.repoDir)
	if resumed.Sequence != result.Sequence || resumed.Digest != result.Digest || resumed.SnapshotArtifact.InfoHashV2 != result.SnapshotArtifact.InfoHashV2 {
		t.Fatalf("resumed publication changed identity: %+v", resumed)
	}
	if len(resumed.Chunks) != len(result.Chunks) {
		t.Fatalf("resumed chunks = %d, want %d", len(resumed.Chunks), len(result.Chunks))
	}
	for i, desc := range resumed.Chunks {
		if desc.InfoHash != result.Chunks[i].InfoHash || desc.InfoHashV2 != result.Chunks[i].InfoHashV2 {
			t.Fatalf("reopened pair = %s/%s, want %s/%s", desc.InfoHash, desc.InfoHashV2, result.Chunks[i].InfoHash, result.Chunks[i].InfoHashV2)
		}
	}
}

func requireVersionSwitchDescriptors(t *testing.T, first, second *publish.Result) {
	t.Helper()
	if len(first.Chunks) != 1 || len(second.Chunks) != 1 {
		t.Fatalf("test fixture produced %d/%d chunks, want one", len(first.Chunks), len(second.Chunks))
	}
	if first.Chunks[0].SHA256 != second.Chunks[0].SHA256 || first.Chunks[0].InfoHash == second.Chunks[0].InfoHash || second.Chunks[0].InfoHashV2 == "" {
		t.Fatalf("v1→hybrid descriptors = %+v then %+v", first.Chunks[0], second.Chunks[0])
	}
	if !publish.StagedBytesPresent(first.Chunks[0]) || !publish.StagedBytesPresent(second.Chunks[0]) {
		t.Fatal("v1 and hybrid sidecars do not coexist for the shared payload")
	}
}

func TestPublishVersionSwitchKeepsBothSignedGenerations(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	first := publishVersion(t, ctx, f.repoDir, publish.TorrentVersionV1)
	firstBytes := append([]byte(nil), first.SnapshotBytes...)

	second := publishVersion(t, ctx, f.repoDir, publish.TorrentVersionHybrid)
	requireVersionSwitchDescriptors(t, first, second)
	storedFirst, err := os.ReadFile(first.SnapshotPath)
	if err != nil || !bytes.Equal(storedFirst, firstBytes) {
		t.Fatalf("old signed snapshot changed: %v", err)
	}

	third := publishVersion(t, ctx, f.repoDir, publish.TorrentVersionV1)
	if third.Chunks[0].InfoHash != first.Chunks[0].InfoHash || third.Chunks[0].InfoHashV2 != "" {
		t.Fatalf("hybrid→v1 did not restore exact legacy descriptor: %+v", third.Chunks[0])
	}
	if _, present, err := third.Snapshot.V2InfoHashes(); err != nil || present {
		t.Fatalf("new v1 snapshot retained hybrid extension: %t, %v", present, err)
	}

	resumed := resumeVersion(t, ctx, f.repoDir)
	if !reflect.DeepEqual(resumed.Seeded, []int64{1, 2, 3}) {
		t.Fatalf("mixed archive seeded sequences = %v, want [1 2 3]", resumed.Seeded)
	}
}

func TestPublishRejectsUnknownTorrentVersionBeforeAdvancingState(t *testing.T) {
	f := newFixture(t)
	_, err := publish.Publish(context.Background(), hybridOptions(f.repoDir, "v2"))
	if err == nil {
		t.Fatal("Publish accepted v2-only publication mode")
	}
	record, loadErr := state.LoadPublisher(state.PublisherDir(f.gitDir))
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if record != nil {
		t.Fatalf("invalid mode advanced publisher state to sequence %d", record.Sequence)
	}
}
