// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/torrentx"
)

// txDeps carries the commit operations a publication depends on so tests can
// inject a failure at a specific rename or observe seeder closure without any
// package-level mutable state. Built fresh by newTxDeps for every publish.
type txDeps struct {
	rename      func(oldpath, newpath string) error
	closeSeeder func(seeder *torrentx.Seeder)
}

func newTxDeps() txDeps {
	return txDeps{
		rename:      os.Rename,
		closeSeeder: func(seeder *torrentx.Seeder) { seeder.Close() },
	}
}

// outputTarget is one file committed by a publication transaction.
type outputTarget struct {
	label string
	path  string
	perm  os.FileMode
	data  []byte
}

// stagedOutput pairs a target with its fsynced temporary file and prior backup.
type stagedOutput struct {
	target outputTarget
	tmp    string
	prior  priorBackup
}

// priorBackup captures what a target held before any rename in this transaction.
type priorBackup struct {
	existed bool
	data    []byte
	perm    os.FileMode
}

// buildOutputTargets returns the ordered commit list: .torrent (when configured),
// then pointer, then publisher state.json LAST.
func buildOutputTargets(pointerFile, torrentFile, stateDir string, torrentData, pointerData, stateData []byte) []outputTarget {
	targets := make([]outputTarget, 0, 3)
	if torrentFile != "" {
		targets = append(targets, outputTarget{label: "torrent", path: torrentFile, perm: 0o644, data: torrentData})
	}
	targets = append(targets,
		outputTarget{label: "pointer", path: pointerFile, perm: 0o644, data: pointerData},
		outputTarget{label: "publisher state", path: filepath.Join(stateDir, state.PublisherFile), perm: 0o600, data: stateData},
	)
	return targets
}

// preflightPublishOptions resolves pointer/torrent targets and validates them
// before chunk staging or seeder startup.
func preflightPublishOptions(opts Options, stateDir string) (string, string, error) {
	pointerFile, err := pointerPath(opts, stateDir)
	if err != nil {
		return "", "", err
	}
	torrentFile, err := resolveTorrentPath(opts.TorrentPath)
	if err != nil {
		return "", "", err
	}
	targets := buildOutputTargets(pointerFile, torrentFile, stateDir, nil, nil, nil)
	if err := preflightOutputTargets(targets); err != nil {
		return "", "", err
	}
	return pointerFile, torrentFile, nil
}

// preflightOutputTargets verifies every target path can be committed by atomic
// rename from its own directory before staging or committing anything.
func preflightOutputTargets(targets []outputTarget) error {
	for _, target := range targets {
		if target.path == "" {
			continue
		}
		if err := preflightOutputTarget(target); err != nil {
			return err
		}
	}
	return nil
}

func preflightOutputTarget(target outputTarget) error {
	info, err := os.Stat(target.path)
	switch {
	case err == nil && info.IsDir():
		return fmt.Errorf("%s output target %s is a directory; pass a file path (and check --pointer/--torrent)", target.label, target.path)
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("inspect %s output target %s: %w", target.label, target.path, err)
	}
	dir := filepath.Dir(target.path)
	// Preserve existing behavior: missing parent directories are created.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s output directory %s: %w", target.label, dir, err)
	}
	return probeWritableDir(dir, target.label)
}

func probeWritableDir(dir, label string) error {
	f, err := os.CreateTemp(dir, ".got-publish-preflight-*")
	if err != nil {
		return fmt.Errorf("preflight %s output directory %s: %w", label, dir, err)
	}
	name := f.Name()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	if closeErr != nil {
		return fmt.Errorf("close preflight temp file in %s: %w", dir, closeErr)
	}
	if removeErr != nil {
		return fmt.Errorf("remove preflight temp file in %s: %w", dir, removeErr)
	}
	return nil
}

// commitOutputs stages all target bytes into temporary files in each target's own
// directory, fsyncs and closes them, backs up prior target bytes in memory, and
// only then renames them in order (with state.json last). If any rename fails,
// every target already renamed by this commit is rolled back in reverse order.
func commitOutputs(ctx context.Context, deps txDeps, targets []outputTarget) error {
	if err := preflightOutputTargets(targets); err != nil {
		return err
	}
	staged, err := stageOutputs(targets)
	if err != nil {
		return err
	}
	// Once renamed, each s.tmp no longer exists, so this cleanup is a no-op for
	// committed files and removes any uncommitted leftovers on failure.
	defer removeStagedTemps(staged)

	if err := backupTargets(staged); err != nil {
		return err
	}
	// Keep the exact progress line pinned by terminal recordings.
	progress.Report(ctx, "writing signed pointer", "")
	return commitStaged(deps, staged)
}

func stageOutputs(targets []outputTarget) ([]stagedOutput, error) {
	staged := make([]stagedOutput, 0, len(targets))
	for _, target := range targets {
		if target.path == "" {
			continue
		}
		tmp, err := writeTempFile(filepath.Dir(target.path), ".got-publish-stage-*", target.data, target.perm)
		if err != nil {
			removeStagedTemps(staged)
			return nil, fmt.Errorf("stage %s output: %w", target.label, err)
		}
		staged = append(staged, stagedOutput{target: target, tmp: tmp})
	}
	return staged, nil
}

func removeStagedTemps(staged []stagedOutput) {
	for _, s := range staged {
		_ = os.Remove(s.tmp)
	}
}

func writeTempFile(dir, pattern string, data []byte, perm os.FileMode) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", fmt.Errorf("create temporary file in %s: %w", dir, err)
	}
	name := f.Name()
	if err := writeSyncCloseTemp(f, data, perm); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func writeSyncCloseTemp(f *os.File, data []byte, perm os.FileMode) error {
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s: %w", f.Name(), err)
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return fmt.Errorf("chmod %s: %w", f.Name(), err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("sync %s: %w", f.Name(), err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", f.Name(), err)
	}
	return nil
}

func backupTargets(staged []stagedOutput) error {
	for i := range staged {
		prior, err := readPriorBackup(staged[i].target)
		if err != nil {
			return err
		}
		staged[i].prior = prior
	}
	return nil
}

func readPriorBackup(target outputTarget) (priorBackup, error) {
	info, err := os.Stat(target.path)
	if errors.Is(err, os.ErrNotExist) {
		return priorBackup{existed: false, perm: target.perm}, nil
	}
	if err != nil {
		return priorBackup{}, fmt.Errorf("stat existing %s target %s before commit: %w", target.label, target.path, err)
	}
	if info.IsDir() {
		return priorBackup{}, fmt.Errorf("%s target %s is a directory", target.label, target.path)
	}
	data, err := os.ReadFile(target.path)
	if err != nil {
		return priorBackup{}, fmt.Errorf("back up existing %s target %s: %w", target.label, target.path, err)
	}
	return priorBackup{existed: true, data: data, perm: info.Mode().Perm()}, nil
}

func commitStaged(deps txDeps, staged []stagedOutput) error {
	for i, s := range staged {
		if err := deps.rename(s.tmp, s.target.path); err != nil {
			cause := fmt.Errorf("commit %s output to %s: %w", s.target.label, s.target.path, err)
			return rollbackCommitted(deps, staged[:i], cause)
		}
	}
	for _, s := range staged {
		syncDir(filepath.Dir(s.target.path))
	}
	return nil
}

func rollbackCommitted(deps txDeps, done []stagedOutput, cause error) error {
	var rollbackErrs []error
	var failedPaths []string
	for i := len(done) - 1; i >= 0; i-- {
		if err := restorePriorTarget(deps, done[i]); err != nil {
			rollbackErrs = append(rollbackErrs, err)
			failedPaths = append(failedPaths, done[i].target.path)
		}
	}
	if len(rollbackErrs) == 0 {
		return cause
	}
	divergeErr := fmt.Errorf("rollback incomplete; publisher state and outputs may diverge (restore prior files at %s before publishing again): %w",
		strings.Join(failedPaths, ", "), errors.Join(rollbackErrs...))
	return errors.Join(cause, divergeErr)
}

func restorePriorTarget(deps txDeps, s stagedOutput) error {
	dir := filepath.Dir(s.target.path)
	if !s.prior.existed {
		if err := os.Remove(s.target.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove newly created %s target %s during rollback: %w", s.target.label, s.target.path, err)
		}
		syncDir(dir)
		return nil
	}
	tmp, err := writeTempFile(dir, ".got-publish-rollback-*", s.prior.data, s.prior.perm)
	if err != nil {
		return fmt.Errorf("stage rollback copy for %s target %s: %w", s.target.label, s.target.path, err)
	}
	if err := deps.rename(tmp, s.target.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("restore previous %s output %s during rollback: %w", s.target.label, s.target.path, err)
	}
	syncDir(dir)
	return nil
}

// nextPublishSequence computes the next monotonic sequence from publisher state
// and any existing pointer for the same repository. If power loss separated the
// pointer rename from the state.json rename, the pointer can sit one sequence
// ahead of state.json; starting above both avoids reusing that sequence number.
func nextPublishSequence(pointerFile string, prev *state.Publisher, repoID string) int64 {
	next := int64(1)
	if prev != nil && prev.Sequence >= next {
		next = prev.Sequence + 1
	}
	if ptrSeq, ok := readPointerSequence(pointerFile, repoID); ok && ptrSeq >= next {
		next = ptrSeq + 1
	}
	return next
}

func readPointerSequence(pointerFile, repoID string) (int64, bool) {
	data, err := os.ReadFile(pointerFile)
	if err != nil {
		return 0, false
	}
	var head struct {
		Repository string `json:"repository"`
		Sequence   int64  `json:"sequence"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return 0, false
	}
	if head.Repository != repoID || head.Sequence < 1 {
		return 0, false
	}
	return head.Sequence, true
}
