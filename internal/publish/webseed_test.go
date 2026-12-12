// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// publishWithOrigin publishes the fixture once, naming origin as the webseed
// base (empty means "no origin"), and returns the staged chunks' sidecars.
func publishWithOrigin(t *testing.T, f *fixture, origin string) []artifact.Descriptor {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := publish.Publish(ctx, publish.Options{
		RepoPath:    f.repoDir,
		WebseedBase: origin,
		Now:         func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Publish with origin %q: %v", origin, err)
	}
	t.Cleanup(result.Seeder.Close)
	return []artifact.Descriptor{result.SnapshotArtifact}
}

// storedMetainfo reads the sidecar staging wrote for one staged payload.
func storedMetainfo(t *testing.T, gitDir, dataDir, name string) []byte {
	t.Helper()
	_ = gitDir
	for _, suffix := range []string{".torrent", ".hybrid.torrent"} {
		data, err := os.ReadFile(filepath.Join(dataDir, name+suffix))
		if err == nil {
			return data
		}
	}
	t.Fatalf("no staged metainfo sidecar for %s in %s", name, dataDir)
	return nil
}

// TestWebseedUrlListOnlyWhenOptedIn is the publication half of P5 step 4: a
// staged artifact's url-list names the operator's origin only when the operator
// opted into serving one, and the entry it names is the route that origin
// actually serves.
func TestWebseedUrlListOnlyWhenOptedIn(t *testing.T) {
	t.Run("off writes no url-list", func(t *testing.T) {
		f := newFixture(t)
		snapshot := publishWithOrigin(t, f, "")[0]
		dataDir := publish.DataDir(state.PublisherDir(f.gitDir))
		stored := storedMetainfo(t, f.gitDir, dataDir, snapshot.Name)
		info, err := artifact.ParseAuthored(stored)
		if err != nil {
			t.Fatalf("parse staged metainfo: %v", err)
		}
		if info.InfoHash != snapshot.InfoHash {
			t.Fatalf("staged metainfo info-hash = %s, want %s", info.InfoHash, snapshot.InfoHash)
		}
		if origins := urlListOf(t, stored); len(origins) != 0 {
			t.Fatalf("url-list = %v with no origin opted in, want none", origins)
		}
	})

	t.Run("opt-in writes this artifact's route", func(t *testing.T) {
		f := newFixture(t)
		base := "http://203.0.113.5:8080"
		snapshot := publishWithOrigin(t, f, base)[0]
		dataDir := publish.DataDir(state.PublisherDir(f.gitDir))
		stored := storedMetainfo(t, f.gitDir, dataDir, snapshot.Name)
		origins := urlListOf(t, stored)
		want := artifact.WebseedURLFor(base, snapshot.InfoHash)
		if len(origins) != 1 || origins[0] != want {
			t.Fatalf("url-list = %v, want exactly %q", origins, want)
		}
		// The list is outside the info dict, so the artifact is unchanged.
		if _, err := artifact.Parse(stored); err == nil {
			t.Fatalf("untrusted provenance parsed a url-list document")
		}
		info, err := artifact.ParseAuthored(stored)
		if err != nil {
			t.Fatalf("parse staged metainfo: %v", err)
		}
		if info.InfoHash != snapshot.InfoHash {
			t.Fatalf("url-list changed the info-hash: %s != %s", info.InfoHash, snapshot.InfoHash)
		}
	})
}

// urlListOf reads the top-level url-list from a stored metainfo document.
func urlListOf(t *testing.T, data []byte) []string {
	t.Helper()
	// ParseAuthored validates the list but returns no origins, so the list is
	// read from the document directly: this test is about what was written.
	var doc struct {
		UrlList []string `bencode:"url-list"`
	}
	if err := bencode.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode staged metainfo: %v", err)
	}
	return doc.UrlList
}

// TestReconcileWebseedsFollowsTheOrigin is the lifecycle half: the url-list
// belongs to the serving origin, not to the process that staged the bytes, so it
// is added when the operator turns the origin on, removed when they turn it off,
// and the stored sidecar tracks it either way.
func TestReconcileWebseedsFollowsTheOrigin(t *testing.T) {
	f := newFixture(t)
	snapshot := publishWithOrigin(t, f, "")[0]
	stateDir := state.PublisherDir(f.gitDir)
	dataDir := publish.DataDir(stateDir)
	sidecar := filepath.Join(dataDir, snapshot.Name+".torrent")

	stored := readFile(t, sidecar, "staged sidecar")
	assertURLList(t, stored, "with no origin")

	base := "http://203.0.113.5:8080"
	added := reconcile(t, stateDir, [][]byte{stored}, base, "on")
	onDisk := readFile(t, sidecar, "sidecar after enabling the origin")
	if !bytes.Equal(onDisk, added[0]) {
		t.Fatalf("reconciled document was not written to the sidecar")
	}
	assertURLList(t, onDisk, "with the origin on", artifact.WebseedURLFor(base, snapshot.InfoHash))

	removed := reconcile(t, stateDir, [][]byte{onDisk}, "", "off")
	assertURLList(t, removed[0], "after turning the origin off")
	if info, err := artifact.ParseAuthored(removed[0]); err != nil || info.InfoHash != snapshot.InfoHash {
		t.Fatalf("off rewrite changed the artifact: %v", err)
	}
	// Reconciling an already-correct document writes nothing and needs no disk.
	if again := reconcile(t, stateDir, removed, "", "idempotent"); !bytes.Equal(again[0], removed[0]) {
		t.Fatalf("idempotent reconcile changed the document")
	}
}

// reconcile publishes the documents through the origin switch, failing the test
// with the caller's label when the reconcile itself errors.
func reconcile(t *testing.T, stateDir string, docs [][]byte, base, label string) [][]byte {
	t.Helper()
	out, err := publish.ReconcileWebseeds(stateDir, docs, base)
	if err != nil {
		t.Fatalf("ReconcileWebseeds(%s): %v", label, err)
	}
	return out
}

// readFile reads a sidecar the test just wrote, failing with the caller's label.
func readFile(t *testing.T, path, label string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", label, err)
	}
	return data
}

// assertURLList pins the url-list of one document: empty when want is empty, else
// exactly that single origin.
func assertURLList(t *testing.T, doc []byte, when string, want ...string) {
	t.Helper()
	origins := urlListOf(t, doc)
	if len(origins) != len(want) {
		t.Fatalf("url-list = %v %s, want %v", origins, when, want)
	}
	for i, origin := range want {
		if origins[i] != origin {
			t.Fatalf("url-list = %v %s, want %v", origins, when, want)
		}
	}
}
