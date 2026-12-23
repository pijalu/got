// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/state"
)

func txPublishOptions(repo string) publish.Options {
	return publish.Options{
		RepoPath:   repo,
		ListenAddr: "127.0.0.1:0",
		NoTrackers: true,
		NoAnnounce: true,
		Now:        func() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) },
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func requireFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got := readTestFile(t, path)
	if !bytes.Equal(got, want) {
		t.Fatalf("%s changed after failed publish (%d bytes before -> %d bytes after)", path, len(want), len(got))
	}
}

func requireDirectoryUnchanged(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("target %s is no longer an intact directory: info=%v err=%v", dir, info, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read directory %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("directory target %s gained entries: %v", dir, entries)
	}
}

func requireNoStagedTemps(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read directory %s: %v", dir, err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".got-publish") {
				t.Fatalf("leftover temporary publish file %s", filepath.Join(dir, entry.Name()))
			}
		}
	}
}

func publisherStateFile(gitDir string) string {
	return filepath.Join(state.PublisherDir(gitDir), state.PublisherFile)
}

func publishExpectOK(t *testing.T, ctx context.Context, opts publish.Options) *publish.Result {
	t.Helper()
	res, err := publish.Publish(ctx, opts)
	if err != nil || res == nil {
		t.Fatalf("Publish: res=%v err=%v", res, err)
	}
	t.Cleanup(res.Seeder.Close)
	return res
}

func publishExpectError(t *testing.T, ctx context.Context, opts publish.Options) {
	t.Helper()
	res, err := publish.Publish(ctx, opts)
	if err == nil {
		if res != nil && res.Seeder != nil {
			res.Seeder.Close()
		}
		t.Fatalf("Publish succeeded unexpectedly (result %+v)", res)
	}
	if res != nil {
		if res.Seeder != nil {
			res.Seeder.Close()
		}
		t.Fatalf("Publish returned non-nil result on failure: sequence %d", res.Sequence)
	}
}

func assertSeqOnePublicationStillServes(t *testing.T, ptrPath string, first *publish.Result) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resolved, err := pointer.FileResolver{Path: ptrPath}.Resolve(ctx)
	if err != nil {
		t.Fatalf("resolve sequence 1 pointer after failed publish: %v", err)
	}
	snap, err := snapshot.Decode(resolved.Bytes)
	if err != nil {
		t.Fatalf("decode resolved snapshot: %v", err)
	}
	if err := snap.ValidateForRepository(); err != nil {
		t.Fatalf("resolved snapshot fails validation: %v", err)
	}
	if snap.Sequence != first.Sequence || snap.Repository != first.Repository {
		t.Fatalf("resolved snapshot = sequence %d repo %s, want %d / %s",
			snap.Sequence, snap.Repository, first.Sequence, first.Repository)
	}
	digest, err := snap.Digest()
	if err != nil || digest != first.Digest {
		t.Fatalf("resolved snapshot digest = %s (%v), want %s", digest, err, first.Digest)
	}
	miBytes, err := pointer.ReadArtifactMetainfo(ptrPath, first.Chunks[0].InfoHash)
	if err != nil {
		t.Fatalf("read sequence 1 artifact metainfo: %v", err)
	}
	info, err := artifact.Parse(miBytes)
	if err != nil || info.InfoHash != first.Chunks[0].InfoHash {
		t.Fatalf("sequence 1 artifact metainfo mismatch: info=%+v err=%v", info, err)
	}
}

func TestFailedPointerWriteDoesNotAdvanceState(t *testing.T) {
	f := newFixture(t)
	first := f.publish(t)
	stateFile := publisherStateFile(f.gitDir)
	stateBefore := readTestFile(t, stateFile)
	ptrBefore := readTestFile(t, first.PointerPath)

	badPtrDir := filepath.Join(t.TempDir(), "existing-pointer-dir")
	if err := os.MkdirAll(badPtrDir, 0o700); err != nil {
		t.Fatalf("mkdir bad pointer target: %v", err)
	}
	badPtrParent := filepath.Dir(badPtrDir)
	uncommittedTorrent := filepath.Join(t.TempDir(), "must-not-appear.torrent")
	gittest.Commit(t, f.repoDir, "second.txt", "second\n", "second commit")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opts := txPublishOptions(f.repoDir)
	opts.PointerPath = badPtrDir
	opts.TorrentPath = uncommittedTorrent
	publishExpectError(t, ctx, opts)

	requireFileBytes(t, stateFile, stateBefore)
	requireFileBytes(t, first.PointerPath, ptrBefore)
	requireDirectoryUnchanged(t, badPtrDir)
	requireNoStagedTemps(t, badPtrParent, state.PublisherDir(f.gitDir), filepath.Dir(uncommittedTorrent))
	if _, statErr := os.Stat(uncommittedTorrent); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed publish wrote --torrent output %s (stat err %v)", uncommittedTorrent, statErr)
	}
	assertSeqOnePublicationStillServes(t, first.PointerPath, first)
}

func TestFailedTorrentWriteRollsBackOrNeverAdvancesStateAndPointer(t *testing.T) {
	f := newFixture(t)
	first := f.publish(t)
	stateDir := state.PublisherDir(f.gitDir)
	stateFile := publisherStateFile(f.gitDir)
	stateBefore := readTestFile(t, stateFile)
	ptrBefore := readTestFile(t, first.PointerPath)

	customPtr := filepath.Join(t.TempDir(), "custom-pointer.json")
	writeTestFile(t, customPtr, ptrBefore)
	customBefore := readTestFile(t, customPtr)

	blockerFile := filepath.Join(t.TempDir(), "regular-file-parent")
	writeTestFile(t, blockerFile, []byte("not a directory"))
	gittest.Commit(t, f.repoDir, "torrent-block.txt", "blocked torrent\n", "commit for torrent failure")

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	t.Run("regular file parent component", func(t *testing.T) {
		opts := txPublishOptions(f.repoDir)
		opts.TorrentPath = filepath.Join(blockerFile, "out.torrent")
		publishExpectError(t, ctx, opts)
		requireFileBytes(t, stateFile, stateBefore)
		requireFileBytes(t, first.PointerPath, ptrBefore)
	})

	t.Run("bad torrent with custom pointer keeps both pointers and state", func(t *testing.T) {
		opts := txPublishOptions(f.repoDir)
		opts.TorrentPath = filepath.Join(blockerFile, "custom.torrent")
		opts.PointerPath = customPtr
		publishExpectError(t, ctx, opts)
		requireFileBytes(t, stateFile, stateBefore)
		requireFileBytes(t, first.PointerPath, ptrBefore)
		requireFileBytes(t, customPtr, customBefore)
	})

	t.Run("existing directory torrent target", func(t *testing.T) {
		torDir := filepath.Join(t.TempDir(), "existing-torrent-dir")
		if err := os.MkdirAll(torDir, 0o700); err != nil {
			t.Fatalf("mkdir torrent dir target: %v", err)
		}
		opts := txPublishOptions(f.repoDir)
		opts.TorrentPath = torDir
		publishExpectError(t, ctx, opts)
		requireDirectoryUnchanged(t, torDir)
		requireFileBytes(t, stateFile, stateBefore)
		requireFileBytes(t, first.PointerPath, ptrBefore)
	})

	requireNoStagedTemps(t, stateDir, filepath.Dir(customPtr))

	next := publishExpectOK(t, ctx, txPublishOptions(f.repoDir))
	if next.Sequence != 2 {
		t.Fatalf("sequence after failed attempts = %d, want 2 (failures must not skip sequences)", next.Sequence)
	}
	if rec := mustLoadPublisher(t, f.gitDir); rec.Sequence != 2 {
		t.Fatalf("state.json sequence after recovery publish = %d, want 2", rec.Sequence)
	}
}

func assertPointerMatchesResult(t *testing.T, customPtr string, res *publish.Result, wantSeq int64) {
	t.Helper()
	ptr, err := pointer.ReadFile(customPtr)
	if err != nil {
		t.Fatalf("read custom pointer: %v", err)
	}
	if ptr.Sequence != wantSeq || ptr.SnapshotSHA256 != res.Digest || ptr.Repository != res.Repository {
		t.Fatalf("custom pointer mismatch: sequence %d digest %s repo %s, want %d / %s / %s",
			ptr.Sequence, ptr.SnapshotSHA256, ptr.Repository, wantSeq, res.Digest, res.Repository)
	}
	requireUnixPerm(t, customPtr, 0o644)
}

func requireUnixPerm(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // Windows reports 0666/0444 for mode; POSIX permissions are not modelled.
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if info.Mode().Perm() != perm {
		t.Fatalf("%s mode = %#o, want %#o", path, info.Mode().Perm(), perm)
	}
}

func assertStateMatchesResult(t *testing.T, gitDir string, res *publish.Result, customPtr string, wantSeq int64) {
	t.Helper()
	rec, err := state.LoadPublisher(state.PublisherDir(gitDir))
	if err != nil || rec == nil {
		t.Fatalf("load publisher state: %v", err)
	}
	if rec.Sequence != wantSeq || rec.PointerPath != customPtr {
		t.Fatalf("state.json = sequence %d pointerPath %q, want %d / %q", rec.Sequence, rec.PointerPath, wantSeq, customPtr)
	}
	requireUnixPerm(t, filepath.Join(state.PublisherDir(gitDir), state.PublisherFile), 0o600)
}

func assertTorrentMatchesResult(t *testing.T, ctx context.Context, customPtr, customTor string, res *publish.Result, prevTorHash string) string {
	t.Helper()
	torBytes := readTestFile(t, customTor)
	info, err := artifact.ParseAuthored(torBytes)
	if err != nil {
		t.Fatalf("parse .torrent output: %v", err)
	}
	if info.InfoHash != res.SnapshotArtifact.InfoHash {
		t.Fatalf(".torrent infohash = %s, want snapshot artifact %s", info.InfoHash, res.SnapshotArtifact.InfoHash)
	}
	if prevTorHash != "" && info.InfoHash == prevTorHash {
		t.Fatalf(".torrent infohash did not change across sequences: still %s", info.InfoHash)
	}
	if err := artifact.VerifyData(res.SnapshotBytes, torBytes); err != nil {
		t.Fatalf(".torrent does not describe snapshot bytes: %v", err)
	}
	resolved, err := pointer.FileResolver{Path: customPtr}.Resolve(ctx)
	if err != nil || !bytes.Equal(resolved.Bytes, res.SnapshotBytes) {
		t.Fatalf("custom pointer does not resolve to committed snapshot: equal=%t err=%v",
			bytes.Equal(resolved.Bytes, res.SnapshotBytes), err)
	}
	return info.InfoHash
}

func TestSuccessfulPublishCommitsPointerTorrentAndStateTogether(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	customPtr := filepath.Join(root, "ptr-sub", "nested", "custom-pointer.json")
	customTor := filepath.Join(root, "tor-sub", "deep", "publication.torrent")

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	publishAndCheck := func(wantSeq int64, prevTorHash string) string {
		t.Helper()
		opts := txPublishOptions(f.repoDir)
		opts.PointerPath = customPtr
		opts.TorrentPath = customTor
		res := publishExpectOK(t, ctx, opts)
		if res.Sequence != wantSeq {
			t.Fatalf("result sequence = %d, want %d", res.Sequence, wantSeq)
		}
		if res.PointerPath != customPtr || res.TorrentPath != customTor {
			t.Fatalf("result paths = (%s, %s), want (%s, %s)", res.PointerPath, res.TorrentPath, customPtr, customTor)
		}
		assertStateMatchesResult(t, f.gitDir, res, customPtr, wantSeq)
		assertPointerMatchesResult(t, customPtr, res, wantSeq)
		hash := assertTorrentMatchesResult(t, ctx, customPtr, customTor, res, prevTorHash)
		requireNoStagedTemps(t, filepath.Dir(customPtr), filepath.Dir(customTor), state.PublisherDir(f.gitDir))
		return hash
	}

	firstHash := publishAndCheck(1, "")
	gittest.Commit(t, f.repoDir, "third.txt", "third\n", "third commit")
	publishAndCheck(2, firstHash)
}

func TestPublishSequenceStaysAboveExistingPointer(t *testing.T) {
	t.Run("pointer ahead of state after simulated crash window", testPublishSequenceAboveCrashPointer)
	t.Run("pointer for another repository does not bump sequence", testPublishSequenceIgnoresForeignPointer)
}

func testPublishSequenceAboveCrashPointer(t *testing.T) {
	f := newFixture(t)
	first := f.publish(t)
	ptr, err := pointer.Parse(readTestFile(t, first.PointerPath))
	if err != nil {
		t.Fatalf("parse pointer: %v", err)
	}
	ptr.Sequence = 2
	ptrBytes, err := json.Marshal(ptr)
	if err != nil {
		t.Fatalf("marshal bumped pointer: %v", err)
	}
	writeTestFile(t, first.PointerPath, append(ptrBytes, '\n'))
	if rec := mustLoadPublisher(t, f.gitDir); rec.Sequence != 1 {
		t.Fatalf("precondition: state.json should still be sequence 1, got %d", rec.Sequence)
	}

	gittest.Commit(t, f.repoDir, "after-crash.txt", "after crash\n", "post-crash commit")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res := publishExpectOK(t, ctx, txPublishOptions(f.repoDir))
	if res.Sequence <= 2 {
		t.Fatalf("Publish reused sequence %d when pointer already carried sequence 2", res.Sequence)
	}
	if rec := mustLoadPublisher(t, f.gitDir); rec.Sequence != res.Sequence {
		t.Fatalf("state.json sequence %d != result sequence %d", rec.Sequence, res.Sequence)
	}
	gotPtr, err := pointer.ReadFile(first.PointerPath)
	if err != nil || gotPtr.Sequence != res.Sequence {
		t.Fatalf("pointer sequence = %+v (%v), want %d", gotPtr, err, res.Sequence)
	}
}

func testPublishSequenceIgnoresForeignPointer(t *testing.T) {
	f := newFixture(t)
	ptrPath := filepath.Join(state.PublisherDir(f.gitDir), "pointer.json")
	raw := map[string]any{
		"format": 1, "repository": "got1-other-repository", "sequence": 9,
		"snapshot": "snap.json", "snapshotSha256": strings.Repeat("a", 64),
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal foreign pointer: %v", err)
	}
	writeTestFile(t, ptrPath, data)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res := publishExpectOK(t, ctx, txPublishOptions(f.repoDir))
	if res.Sequence != 1 {
		t.Fatalf("sequence = %d, want 1 when existing pointer belongs to another repository", res.Sequence)
	}
}
