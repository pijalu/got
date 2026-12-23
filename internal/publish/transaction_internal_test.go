// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/torrentx"
)

var (
	errInjectedState = errors.New("injected state.json rename failure")
	errInjectedRoll  = errors.New("injected rollback rename failure")
)

func txIntContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func txIntRepo(t *testing.T) (repoDir, gitDir string) {
	t.Helper()
	repoDir = filepath.Join(t.TempDir(), "repo")
	gittest.InitWorktree(t, repoDir, "main")
	gittest.Commit(t, repoDir, "a.txt", "a\n", "commit a")
	gitDir = strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := Init(gitDir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return repoDir, gitDir
}

func txIntOpts(repoDir string) Options {
	return Options{
		RepoPath:   repoDir,
		ListenAddr: "127.0.0.1:0",
		NoTrackers: true,
		NoAnnounce: true,
		Now:        func() time.Time { return time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC) },
	}
}

func txWrite(t *testing.T, path string, content string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func txRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func txRequireContent(t *testing.T, path, want string) {
	t.Helper()
	if got := txRead(t, path); got != want {
		t.Fatalf("%s content = %q, want %q", path, got, want)
	}
}

func txRequireAbsent(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s to be absent, stat err = %v", p, err)
		}
	}
}

func txRequireNoTemps(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("readdir %s: %v", dir, err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".got-publish") {
				t.Fatalf("leftover temp file %s", filepath.Join(dir, e.Name()))
			}
		}
	}
}

// txRenameLogger wraps os.Rename recording commit, fail and rollback events.
type txRenameLogger struct {
	events     []string
	statePath  string
	failState  bool
	stateSeen  int
	failPtrRol bool
	ptrSeen    int
}

func (l *txRenameLogger) rename(oldp, newp string) error {
	if newp == l.statePath {
		l.stateSeen++
		if l.failState && l.stateSeen == 1 {
			l.events = append(l.events, "fail:state.json")
			return errInjectedState
		}
	}
	if l.failPtrRol && filepath.Base(newp) == "pointer.json" {
		l.ptrSeen++
		// First rename of pointer is the forward commit; second is rollback.
		if l.ptrSeen == 2 {
			l.events = append(l.events, "fail-rollback:pointer.json")
			return errInjectedRoll
		}
	}
	if err := os.Rename(oldp, newp); err != nil {
		return err
	}
	base := filepath.Base(newp)
	switch {
	case strings.HasPrefix(filepath.Base(oldp), ".got-publish-stage-"):
		l.events = append(l.events, "commit:"+base)
	case strings.HasPrefix(filepath.Base(oldp), ".got-publish-rollback-"):
		l.events = append(l.events, "rollback:"+base)
	}
	return nil
}

func txTargets(tor, ptr, st string) []outputTarget {
	return []outputTarget{
		{label: "torrent", path: tor, perm: 0o644, data: []byte("new-torrent")},
		{label: "pointer", path: ptr, perm: 0o644, data: []byte("new-pointer")},
		{label: "publisher state", path: st, perm: 0o600, data: []byte("new-state")},
	}
}

func TestCommitOutputsRollsBackPartialFailure(t *testing.T) {
	t.Run("restores prior external files when final state rename fails", commitRollbackRestoresPrior)
	t.Run("removes newly created files when final state rename fails", commitRollbackRemovesNew)
	t.Run("commits in torrent pointer state order", commitHappyOrder)
	t.Run("joins rollback errors without masking commit error", commitRollbackJoinsErrors)
	t.Run("preflight rejects bad targets before any rename", commitPreflightBeforeRename)
}

func commitRollbackRestoresPrior(t *testing.T) {
	ctx := context.Background()
	torDir, ptrDir, stDir := t.TempDir(), t.TempDir(), t.TempDir()
	tor, ptr, st := filepath.Join(torDir, "pub.torrent"), filepath.Join(ptrDir, "pointer.json"), filepath.Join(stDir, "state.json")
	txWrite(t, tor, "old-torrent", 0o644)
	txWrite(t, ptr, "old-pointer", 0o644)
	txWrite(t, st, "old-state", 0o600)

	logger := &txRenameLogger{statePath: st, failState: true}
	deps := newTxDeps()
	deps.rename = logger.rename

	err := commitOutputs(ctx, deps, txTargets(tor, ptr, st))
	if !errors.Is(err, errInjectedState) {
		t.Fatalf("commitOutputs err = %v, want wrapped injected state failure", err)
	}
	wantEvents := []string{"commit:pub.torrent", "commit:pointer.json", "fail:state.json", "rollback:pointer.json", "rollback:pub.torrent"}
	if !reflect.DeepEqual(logger.events, wantEvents) {
		t.Fatalf("events = %v, want %v", logger.events, wantEvents)
	}
	txRequireContent(t, tor, "old-torrent")
	txRequireContent(t, ptr, "old-pointer")
	txRequireContent(t, st, "old-state")
	if runtime.GOOS != "windows" {
		for path, perm := range map[string]os.FileMode{tor: 0o644, ptr: 0o644, st: 0o600} {
			if info, serr := os.Stat(path); serr != nil || info.Mode().Perm() != perm {
				t.Fatalf("perm of %s wrong after rollback: info=%v err=%v", path, info, serr)
			}
		}
	}
	txRequireNoTemps(t, torDir, ptrDir, stDir)
}

func commitRollbackRemovesNew(t *testing.T) {
	ctx := context.Background()
	torDir, ptrDir, stDir := t.TempDir(), t.TempDir(), t.TempDir()
	tor, ptr, st := filepath.Join(torDir, "pub.torrent"), filepath.Join(ptrDir, "pointer.json"), filepath.Join(stDir, "state.json")

	logger := &txRenameLogger{statePath: st, failState: true}
	deps := newTxDeps()
	deps.rename = logger.rename

	err := commitOutputs(ctx, deps, txTargets(tor, ptr, st))
	if !errors.Is(err, errInjectedState) {
		t.Fatalf("commitOutputs err = %v, want wrapped injected state failure", err)
	}
	txRequireAbsent(t, tor, ptr, st)
	txRequireNoTemps(t, torDir, ptrDir, stDir)
}

func commitHappyOrder(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	tor, ptr, st := filepath.Join(dir, "pub.torrent"), filepath.Join(dir, "pointer.json"), filepath.Join(dir, "state.json")

	logger := &txRenameLogger{statePath: st}
	deps := newTxDeps()
	deps.rename = logger.rename

	if err := commitOutputs(ctx, deps, txTargets(tor, ptr, st)); err != nil {
		t.Fatalf("commitOutputs: %v", err)
	}
	wantEvents := []string{"commit:pub.torrent", "commit:pointer.json", "commit:state.json"}
	if !reflect.DeepEqual(logger.events, wantEvents) {
		t.Fatalf("events = %v, want %v", logger.events, wantEvents)
	}
	txRequireContent(t, tor, "new-torrent")
	txRequireContent(t, ptr, "new-pointer")
	txRequireContent(t, st, "new-state")
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(st); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("staged state.json mode = %v err %v, want 0600", info, err)
		}
	}
	txRequireNoTemps(t, dir)
}

func commitRollbackJoinsErrors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	tor, ptr, st := filepath.Join(dir, "pub.torrent"), filepath.Join(dir, "pointer.json"), filepath.Join(dir, "state.json")
	txWrite(t, tor, "old-torrent", 0o644)
	txWrite(t, ptr, "old-pointer", 0o644)
	txWrite(t, st, "old-state", 0o600)

	logger := &txRenameLogger{statePath: st, failState: true, failPtrRol: true}
	deps := newTxDeps()
	deps.rename = logger.rename

	err := commitOutputs(ctx, deps, txTargets(tor, ptr, st))
	if err == nil {
		t.Fatal("commitOutputs returned nil error on failed commit and failed rollback")
	}
	if !errors.Is(err, errInjectedState) || !errors.Is(err, errInjectedRoll) {
		t.Fatalf("joined error lost causes: %v (want both %v and %v)", err, errInjectedState, errInjectedRoll)
	}
	if !strings.Contains(err.Error(), "may diverge") || !strings.Contains(err.Error(), ptr) || !strings.Contains(err.Error(), st) {
		t.Fatalf("divergence message lacks paths/explanation: %v", err)
	}
	// Best-effort rollback continued after pointer restore failed: torrent restored.
	txRequireContent(t, tor, "old-torrent")
	txRequireContent(t, st, "old-state")
	txRequireContent(t, ptr, "new-pointer")
	txRequireNoTemps(t, dir)
}

func commitPreflightBeforeRename(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	torDir := t.TempDir()
	tor, ptr, st := filepath.Join(dir, "pub.torrent"), torDir, filepath.Join(dir, "state.json") // ptr target is an existing directory
	renames := 0
	deps := newTxDeps()
	deps.rename = func(oldp, newp string) error {
		renames++
		return os.Rename(oldp, newp)
	}
	if err := commitOutputs(ctx, deps, txTargets(tor, ptr, st)); err == nil {
		t.Fatal("commitOutputs accepted a directory as pointer target")
	}
	if renames != 0 {
		t.Fatalf("commitOutputs renamed files during failed preflight (%d renames)", renames)
	}
	txRequireAbsent(t, tor, st)
	txRequireNoTemps(t, dir, torDir)
}

func TestPublishSeederClosedOnlyAfterRollback(t *testing.T) {
	t.Run("internal seeder closed after rollback", internalSeederClosedAfterRollback)
	t.Run("caller seeder never closed on failure or success", callerSeederNeverClosed)
}

func requireSeederListening(t *testing.T, s *torrentx.Seeder) {
	t.Helper()
	port, err := s.Port()
	if err != nil {
		t.Fatalf("seeder port: %v", err)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 2*time.Second)
	if err != nil {
		t.Fatalf("expected seeder on port %d to still listen: %v", port, err)
	}
	_ = conn.Close()
}

func requireSeederClosed(t *testing.T, s *torrentx.Seeder) {
	t.Helper()
	port, err := s.Port()
	if err != nil {
		t.Fatalf("seeder port: %v", err)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		t.Fatalf("internally created seeder on port %d is still listening after failed publish", port)
	}
}

func internalSeederClosedAfterRollback(t *testing.T) {
	ctx := txIntContext(t)
	repoDir, gitDir := txIntRepo(t)
	stateDir := state.PublisherDir(gitDir)
	torPath := filepath.Join(t.TempDir(), "pub.torrent")

	firstOpts := txIntOpts(repoDir)
	firstOpts.TorrentPath = torPath
	first, err := Publish(ctx, firstOpts)
	if err != nil {
		t.Fatalf("initial publish: %v", err)
	}
	first.Seeder.Close()

	stateBefore := txRead(t, filepath.Join(stateDir, state.PublisherFile))
	ptrBefore := txRead(t, filepath.Join(stateDir, "pointer.json"))
	torBefore := txRead(t, torPath)
	gittest.Commit(t, repoDir, "b.txt", "b\n", "commit b")

	logger := &txRenameLogger{statePath: filepath.Join(stateDir, state.PublisherFile), failState: true}
	closeCount := 0
	var closedSeeder *torrentx.Seeder
	deps := newTxDeps()
	deps.rename = logger.rename
	deps.closeSeeder = func(s *torrentx.Seeder) {
		closeCount++
		closedSeeder = s
		logger.events = append(logger.events, "close-seeder")
		s.Close()
	}

	opts := txIntOpts(repoDir)
	opts.TorrentPath = torPath
	res, _, err := publishWithDeps(ctx, opts, false, deps)
	if !errors.Is(err, errInjectedState) || res != nil {
		t.Fatalf("publishWithDeps = (%v, %v), want (nil, injected state error)", res, err)
	}
	if closeCount != 1 || closedSeeder == nil {
		t.Fatalf("internal seeder close count = %d (seeder %p), want exactly 1 close", closeCount, closedSeeder)
	}
	torBase := filepath.Base(torPath)
	wantEvents := []string{"commit:" + torBase, "commit:pointer.json", "fail:state.json",
		"rollback:pointer.json", "rollback:" + torBase, "close-seeder"}
	if !reflect.DeepEqual(logger.events, wantEvents) {
		t.Fatalf("lifecycle events = %v, want %v (close must come after all rollback renames)", logger.events, wantEvents)
	}
	txRequireContent(t, filepath.Join(stateDir, state.PublisherFile), stateBefore)
	txRequireContent(t, filepath.Join(stateDir, "pointer.json"), ptrBefore)
	txRequireContent(t, torPath, torBefore)
	txRequireNoTemps(t, stateDir, filepath.Dir(torPath))
	requireSeederClosed(t, closedSeeder)
}

type sharedSeederFixture struct {
	repoDir     string
	stateDir    string
	torPath     string
	stateBefore string
	ptrBefore   string
	torBefore   string
	shared      *torrentx.Seeder
}

func setupSharedSeeder(t *testing.T) sharedSeederFixture {
	t.Helper()
	ctx := txIntContext(t)
	repoDir, gitDir := txIntRepo(t)
	stateDir := state.PublisherDir(gitDir)
	torPath := filepath.Join(t.TempDir(), "pub.torrent")
	firstOpts := txIntOpts(repoDir)
	firstOpts.TorrentPath = torPath
	first, err := Publish(ctx, firstOpts)
	if err != nil {
		t.Fatalf("initial publish: %v", err)
	}
	t.Cleanup(first.Seeder.Close)
	return sharedSeederFixture{
		repoDir: repoDir, stateDir: stateDir, torPath: torPath,
		stateBefore: txRead(t, filepath.Join(stateDir, state.PublisherFile)),
		ptrBefore:   txRead(t, filepath.Join(stateDir, "pointer.json")),
		torBefore:   txRead(t, torPath),
		shared:      first.Seeder,
	}
}

func (f sharedSeederFixture) requireSeqOneBytes(t *testing.T) {
	t.Helper()
	txRequireContent(t, filepath.Join(f.stateDir, state.PublisherFile), f.stateBefore)
	txRequireContent(t, filepath.Join(f.stateDir, "pointer.json"), f.ptrBefore)
	txRequireContent(t, f.torPath, f.torBefore)
}

func callerSeederNeverClosed(t *testing.T) {
	t.Run("on failure after rollback", callerSeederNotClosedOnFailure)
	t.Run("on success", callerSeederNotClosedOnSuccess)
}

func callerSeederNotClosedOnFailure(t *testing.T) {
	ctx := txIntContext(t)
	f := setupSharedSeeder(t)
	gittest.Commit(t, f.repoDir, "c.txt", "c\n", "commit c")
	logger := &txRenameLogger{statePath: filepath.Join(f.stateDir, state.PublisherFile), failState: true}
	closeCalls := 0
	deps := newTxDeps()
	deps.rename = logger.rename
	deps.closeSeeder = func(s *torrentx.Seeder) {
		closeCalls++
		s.Close()
	}
	opts := txIntOpts(f.repoDir)
	opts.TorrentPath = f.torPath
	opts.Seeder = f.shared
	res, _, err := publishWithDeps(ctx, opts, false, deps)
	if !errors.Is(err, errInjectedState) || res != nil {
		t.Fatalf("publishWithDeps = (%v, %v), want injected failure", res, err)
	}
	if closeCalls != 0 {
		t.Fatalf("publish closed caller-supplied seeder %d times on failure", closeCalls)
	}
	requireSeederListening(t, f.shared)
	f.requireSeqOneBytes(t)
}

func callerSeederNotClosedOnSuccess(t *testing.T) {
	ctx := txIntContext(t)
	f := setupSharedSeeder(t)
	closeCalls := 0
	deps := newTxDeps()
	deps.closeSeeder = func(s *torrentx.Seeder) {
		closeCalls++
		s.Close()
	}
	opts := txIntOpts(f.repoDir)
	opts.TorrentPath = f.torPath
	opts.Seeder = f.shared
	res, _, err := publishWithDeps(ctx, opts, false, deps)
	if err != nil || res == nil {
		t.Fatalf("publishWithDeps with shared seeder failed: res=%v err=%v", res, err)
	}
	if res.Seeder != f.shared {
		t.Fatal("result seeder is not the caller-supplied seeder")
	}
	if closeCalls != 0 {
		t.Fatalf("publish closed caller-supplied seeder %d times on success", closeCalls)
	}
	requireSeederListening(t, f.shared)
	if rec, lerr := state.LoadPublisher(f.stateDir); lerr != nil || rec.Sequence != 2 {
		t.Fatalf("state after successful publish = %+v err %v, want sequence 2", rec, lerr)
	}
	ptr, perr := pointer.ReadFile(filepath.Join(f.stateDir, "pointer.json"))
	if perr != nil || ptr.Sequence != 2 {
		t.Fatalf("pointer after successful publish = %+v err %v, want sequence 2", ptr, perr)
	}
}
