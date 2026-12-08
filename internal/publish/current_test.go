// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

func TestPublishCurrentSkipsQuietSourceAndReusesSeeder(t *testing.T) {
	f := newFixture(t)
	first := f.publish(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	unchanged, changed, err := publish.PublishCurrent(ctx, publish.Options{RepoPath: f.repoDir})
	if err != nil || changed || unchanged != nil {
		t.Fatalf("quiet source = (%v, %v, %v), want (nil, false, nil)", unchanged, changed, err)
	}

	head := gittest.Commit(t, f.repoDir, "current.txt", "current\n", "current commit")
	second := requireCurrentPublication(t, ctx, publish.Options{RepoPath: f.repoDir, Seeder: first.Seeder})
	if second.Sequence != 2 || second.Snapshot.Head.OID != head {
		t.Fatalf("second publication = sequence %d head %s, want 2 / %s", second.Sequence, second.Snapshot.Head.OID, head)
	}
	if second.Seeder != first.Seeder {
		t.Fatal("automatic publication opened a second seeder instead of reusing the first")
	}
	if !reflect.DeepEqual(second.Seeder.Addrs(), first.Seeder.Addrs()) {
		t.Fatalf("seeder address changed: first %v, second %v", first.Seeder.Addrs(), second.Seeder.Addrs())
	}

	gittest.Git(t, f.repoDir, "branch", "feature")
	gittest.Git(t, f.repoDir, "tag", "-a", "v1", "-m", "release one")
	third := requireCurrentPublication(t, ctx, publish.Options{RepoPath: f.repoDir, Seeder: first.Seeder})
	if third.Sequence != 3 {
		t.Fatalf("ref-only publication sequence = %d, want 3", third.Sequence)
	}
	if third.Snapshot.Refs["refs/heads/feature"] != head {
		t.Fatalf("ref-only publication omitted feature: %v", third.Snapshot.Refs)
	}
	if third.Snapshot.Refs["refs/tags/v1"] == "" {
		t.Fatalf("ref-only publication omitted v1: %v", third.Snapshot.Refs)
	}
}

func requireCurrentPublication(t *testing.T, ctx context.Context, opts publish.Options) *publish.Result {
	t.Helper()
	result, changed, err := publish.PublishCurrent(ctx, opts)
	if err != nil {
		t.Fatalf("PublishCurrent: %v", err)
	}
	if !changed || result == nil {
		t.Fatalf("PublishCurrent changed = %v, result = %v; want a new publication", changed, result)
	}
	return result
}
