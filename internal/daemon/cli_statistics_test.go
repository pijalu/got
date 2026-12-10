// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/chunk"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

func TestCLIRepositoryStatisticsTextAndJSON(t *testing.T) {
	bin := buildGot(t)
	root := serveForTest(t)
	client := dialForTest(t, root)
	empty, err := client.Statistics(context.Background())
	if err != nil || len(empty.ServedRepositories) != 0 || empty.Serving != 0 {
		t.Fatalf("zero-source statistics = %+v, err %v", empty, err)
	}
	gitDir := publisherFixture(t, root, "stats", "stats-id")
	dataDir := publish.DataDir(state.PublisherDir(gitDir))
	ingestArtifact(t, dataDir, magnet.SnapshotName("stats-id", 1), 32)
	ingestArtifact(t, dataDir, chunk.Name(strings.Repeat("b", 64)), 64)
	addSource(t, client, gitDir)
	awaitTorrents(t, client, 2)

	text, err := runGot(t, bin, root, "daemon", "statistics")
	if err != nil {
		t.Fatalf("daemon statistics: %v\n%s", err, text)
	}
	for _, want := range []string{"repositories 1 registered, 1 serving", "mounted 2", "snapshots 1", "chunks 1", "DHT announcements", "tracker announcements", "stats-id"} {
		if !strings.Contains(text, want) {
			t.Errorf("statistics text missing %q:\n%s", want, text)
		}
	}
	jsonText, err := runGot(t, bin, root, "daemon", "statistics", "--json")
	if err != nil {
		t.Fatalf("daemon statistics --json: %v\n%s", err, jsonText)
	}
	assertLocalRepositoryStatisticsJSON(t, jsonText, gitDir)
}

type localRepositoryStatisticsJSON struct {
	RepositoryID    string `json:"repository_id"`
	Repository      string `json:"repository"`
	URI             string `json:"uri"`
	Source          string `json:"source"`
	Kind            string `json:"kind"`
	Enabled         bool   `json:"enabled"`
	Degraded        bool   `json:"degraded"`
	Mounted         int32  `json:"mounted_torrents"`
	Snapshots       int32  `json:"snapshot_torrents"`
	Chunks          int32  `json:"chunk_torrents"`
	Other           int32  `json:"other_torrents"`
	BytesDownloaded int64  `json:"verified_bytes_downloaded"`
	BytesUploaded   int64  `json:"verified_bytes_uploaded"`
}

type localStatisticsDocument struct {
	Serving            int32                           `json:"serving"`
	ServedRepositories []localRepositoryStatisticsJSON `json:"served_repositories"`
}

func assertLocalRepositoryStatisticsJSON(t *testing.T, jsonText, gitDir string) {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal([]byte(jsonText), &raw); err != nil {
		t.Fatalf("statistics JSON: %v\n%s", err, jsonText)
	}
	assertLocalStatisticsAggregateKeys(t, raw)
	var decoded localStatisticsDocument
	if err := json.Unmarshal([]byte(jsonText), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Serving != 1 || len(decoded.ServedRepositories) != 1 {
		t.Fatalf("decoded repository statistics = %+v", decoded)
	}
	got := decoded.ServedRepositories[0]
	assertStatisticsSourcePath(t, got.Source, gitDir)
	if got.RepositoryID == "" || got.URI == "" {
		t.Fatalf("statistics omitted repository identity: %+v", got)
	}
	if got.BytesDownloaded < 0 || got.BytesUploaded < 0 {
		t.Fatalf("statistics contain negative byte counters: %+v", got)
	}
	got.RepositoryID, got.URI, got.Source = "<dynamic>", "<dynamic>", "<resolved>"
	got.BytesDownloaded, got.BytesUploaded = 0, 0
	want := localRepositoryStatisticsJSON{
		RepositoryID: "<dynamic>", Repository: "stats-id", URI: "<dynamic>", Source: "<resolved>",
		Kind: "publisher", Enabled: true, Mounted: 2, Snapshots: 1, Chunks: 1,
	}
	if got != want {
		t.Fatalf("decoded served repository = %+v, want %+v", got, want)
	}
}

func assertStatisticsSourcePath(t *testing.T, source, gitDir string) {
	t.Helper()
	sourcePath, sourceErr := filepath.EvalSymlinks(source)
	wantPath, wantErr := filepath.EvalSymlinks(gitDir)
	if sourceErr != nil || wantErr != nil {
		t.Fatalf("resolve statistics source paths: %v, %v", sourceErr, wantErr)
	}
	if sourcePath != wantPath {
		t.Fatalf("statistics source = %q, want %q", sourcePath, wantPath)
	}
}

func assertLocalStatisticsAggregateKeys(t *testing.T, raw map[string]any) {
	t.Helper()
	// Local JSON historically used the exported LocalStats field names. Keep
	// those keys while adding protocol-shaped repository detail.
	for _, key := range []string{"VerifiedBytesDownloaded", "VerifiedBytesUploaded", "Repositories", "Torrents", "ActivePeers", "Announces", "AnnouncesLive", "TrackerAnnouncing", "CacheBytes", "JobsSucceeded", "JobsFailed", "RestartRecoveryFailures", "serving", "served_repositories"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("statistics JSON missing %q: %v", key, raw)
		}
	}
}
