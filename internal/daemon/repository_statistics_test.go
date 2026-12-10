// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/chunk"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestStatisticsExposePerRepositoryServingDetail(t *testing.T) {
	root := serveForTest(t)
	client := dialForTest(t, root)
	empty := publisherFixture(t, root, "empty", "empty-id")
	published := publisherFixture(t, root, "published", "publisher-id")
	dataDir := publish.DataDir(state.PublisherDir(published))
	ingestArtifact(t, dataDir, magnet.SnapshotName("publisher-id", 1), 32)
	ingestArtifact(t, dataDir, chunk.Name(strings.Repeat("a", 64)), 64)
	addSource(t, client, empty)
	addSource(t, client, published)
	awaitTorrents(t, client, 2)
	stats, err := client.Statistics(context.Background())
	if err != nil {
		t.Fatalf("Statistics: %v", err)
	}
	if stats.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name("served_repositories")) == nil {
		t.Fatal("StatisticsReply has no per-repository serving detail")
	}
	if len(stats.ServedRepositories) != 2 {
		t.Fatalf("served repositories = %d, want publisher plus registered-only source", len(stats.ServedRepositories))
	}
	emptyStats := repositoryStatisticsByName(stats, "empty-id")
	publishedStats := repositoryStatisticsByName(stats, "publisher-id")
	if emptyStats == nil || publishedStats == nil {
		t.Fatalf("repository identities missing from %+v", stats.ServedRepositories)
	}
	if emptyStats.MountedTorrents != 0 {
		t.Fatalf("registered-only stats = %+v", emptyStats)
	}
	assertPublisherArtifactCounts(t, publishedStats)
	if stats.Repositories != 2 || stats.Serving != 1 || stats.Torrents != 2 {
		t.Fatalf("aggregate stats = %+v, want 2 registered, 1 serving, 2 torrents", stats)
	}
}

func assertPublisherArtifactCounts(t *testing.T, stats *gotdv1.ServedRepositoryStatistics) {
	t.Helper()
	if stats.MountedTorrents != 2 || stats.SnapshotTorrents != 1 || stats.ChunkTorrents != 1 || !stats.Enabled {
		t.Fatalf("publisher stats = %+v, want one mounted snapshot and one chunk", stats)
	}
}

func repositoryStatisticsByName(stats *gotdv1.StatisticsReply, repository string) *gotdv1.ServedRepositoryStatistics {
	for _, detail := range stats.ServedRepositories {
		if detail.Repository == repository {
			return detail
		}
	}
	return nil
}

func TestStatisticsRetainDisabledAndDegradedSources(t *testing.T) {
	root := t.TempDir()
	prepareDisabledAndDegradedSources(t, root)
	serveForTestAt(t, root)
	client := dialForTest(t, root)
	stats, err := client.Statistics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	assertDisabledAndDegradedStatistics(t, stats)
}

func prepareDisabledAndDegradedSources(t *testing.T, root string) {
	t.Helper()
	disabledPath := publisherFixture(t, root, "disabled", "disabled-id")
	degradedPath := publisherFixture(t, root, "degraded", "degraded-id")
	reg, err := OpenRegistry(NewLayout(root).Registry)
	if err != nil {
		t.Fatal(err)
	}
	disabled, err := reg.AddPath(disabledPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SetEnabled(disabled.ID, false); err != nil {
		t.Fatal(err)
	}
	degraded, err := reg.AddPath(degradedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.MarkResult(degraded.ID, errors.New("deliberate degraded source")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(degradedPath); err != nil {
		t.Fatal(err)
	}
}

func assertDisabledAndDegradedStatistics(t *testing.T, stats *gotdv1.StatisticsReply) {
	t.Helper()
	var sawDisabled, sawDegraded bool
	for _, detail := range stats.ServedRepositories {
		switch detail.Repository {
		case "disabled-id":
			sawDisabled = true
			if detail.Enabled || detail.MountedTorrents != 0 {
				t.Errorf("disabled source statistics = %+v", detail)
			}
		case "degraded-id":
			sawDegraded = true
			if !detail.Degraded || detail.LastError == "" {
				t.Errorf("degraded source statistics = %+v", detail)
			}
		}
	}
	if !sawDisabled || !sawDegraded {
		t.Fatalf("disabled/degraded sources disappeared: %+v", stats.ServedRepositories)
	}
	if stats.Repositories != 2 || stats.Serving != 0 {
		t.Fatalf("disabled/degraded aggregate = %+v, want 2 registered and none serving", stats)
	}
}

func TestStatisticsCountMountsPerSourceNotAnotherSourcesSeed(t *testing.T) {
	root := t.TempDir()
	prepareSharedArtifactSources(t, root)
	serveForTestAt(t, root)
	stats, err := dialForTest(t, root).Statistics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	assertSharedArtifactSourceCounts(t, stats)
}

func prepareSharedArtifactSources(t *testing.T, root string) {
	t.Helper()
	enabledPath := publisherFixture(t, root, "enabled", "enabled-id")
	disabledPath := publisherFixture(t, root, "shared-disabled", "disabled-id")
	name := chunk.Name(strings.Repeat("c", 64))
	enabledArtifact := ingestArtifact(t, publish.DataDir(state.PublisherDir(enabledPath)), name, 64)
	disabledArtifact := ingestArtifact(t, publish.DataDir(state.PublisherDir(disabledPath)), name, 64)
	enabledInfo, err := artifact.Parse(enabledArtifact.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	disabledInfo, err := artifact.Parse(disabledArtifact.Metainfo)
	if err != nil {
		t.Fatal(err)
	}
	if enabledInfo.InfoHash != disabledInfo.InfoHash {
		t.Fatalf("test artifacts do not share an infohash: %s != %s", enabledInfo.InfoHash, disabledInfo.InfoHash)
	}
	reg, err := OpenRegistry(NewLayout(root).Registry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.AddPath(enabledPath); err != nil {
		t.Fatal(err)
	}
	disabled, err := reg.AddPath(disabledPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SetEnabled(disabled.ID, false); err != nil {
		t.Fatal(err)
	}
}

func assertSharedArtifactSourceCounts(t *testing.T, stats *gotdv1.StatisticsReply) {
	t.Helper()
	for _, detail := range stats.ServedRepositories {
		switch detail.Repository {
		case "enabled-id":
			if detail.MountedTorrents != 1 {
				t.Errorf("enabled source mount count = %d, want 1", detail.MountedTorrents)
			}
		case "disabled-id":
			if detail.MountedTorrents != 0 {
				t.Errorf("disabled source claimed another source's mount: %+v", detail)
			}
		}
	}
	if stats.Serving != 1 {
		t.Fatalf("serving = %d, want only the enabled source", stats.Serving)
	}
}
