// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file owns source recovery (docs/archive/plan/daemon.md §3, steps 3–6): turning one
// registered source into the verified metainfos the transfer engine can seed.
// A candidate is only what its own directory describes: the metainfo must
// parse, and the bytes it names must exist beside it. Anything else is
// skipped — never seeded merely because a filename looks complete.

package daemon

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// maxCandidates bounds one source's recovery scan so a directory full of
// garbage cannot make recovery unbounded.
const maxCandidates = 4096

// PublisherTorrents lists the verified metainfos of one publisher git
// directory. Publisher content is seeded in place from the existing
// <git-dir>/got/data directory (§1.1): it is never copied into a daemon cache
// merely to make it seedable.
func PublisherTorrents(gitDir string) ([][]byte, error) {
	dataDir := publish.DataDir(state.PublisherDir(gitDir))
	return dataDirTorrents(dataDir)
}

type seedCandidate struct {
	root     string
	metainfo []byte
}

// CacheTorrents lists every verified metainfo in the cache. Seeding uses
// cacheSeedCandidates directly because snapshots and chunks have different roots.
func CacheTorrents(cacheRoot string) ([][]byte, error) {
	candidates, err := cacheSeedCandidates(cacheRoot)
	if err != nil {
		return nil, err
	}
	metainfos := make([][]byte, 0, len(candidates))
	for _, candidate := range candidates {
		metainfos = append(metainfos, candidate.metainfo)
	}
	return metainfos, nil
}

func cacheSeedCandidates(cacheRoot string) ([]seedCandidate, error) {
	chunkRoot := fetch.ChunkDir(cacheRoot)
	chunks, err := dataDirTorrents(chunkRoot)
	if err != nil {
		return nil, err
	}
	candidates := seedCandidatesAtRoot(chunkRoot, chunks)
	snapshotRoots, err := snapshotCacheRoots(cacheRoot)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		seen[identityKey(candidate.metainfo)] = struct{}{}
	}
	for _, root := range snapshotRoots {
		metainfos, err := dataDirTorrents(root)
		if err != nil {
			return nil, err
		}
		for _, metainfo := range metainfos {
			key := identityKey(metainfo)
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			candidates = append(candidates, seedCandidate{root: root, metainfo: metainfo})
		}
	}
	return candidates, nil
}

func seedCandidatesAtRoot(root string, metainfos [][]byte) []seedCandidate {
	candidates := make([]seedCandidate, 0, len(metainfos))
	for _, metainfo := range metainfos {
		candidates = append(candidates, seedCandidate{root: root, metainfo: metainfo})
	}
	return candidates
}

func identityKey(metainfo []byte) string {
	info, err := artifact.ParseAuthored(metainfo)
	if err != nil {
		return string(metainfo)
	}
	return info.InfoHash
}

func snapshotCacheRoots(cacheRoot string) ([]string, error) {
	entries, err := os.ReadDir(magnet.CacheDir(cacheRoot))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			roots = append(roots, filepath.Join(magnet.CacheDir(cacheRoot), entry.Name()))
		}
		if len(roots) == maxCandidates {
			break
		}
	}
	return roots, nil
}

// dataDirTorrents reads every *.torrent beside its payload in one seeding
// directory: a publisher data directory or a cache chunk directory, which
// share the <name> + <name>.torrent layout.
func dataDirTorrents(dir string) ([][]byte, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		// A source with no data yet — an init-only registration, or a cache
		// root before the first pull — has nothing to seed, which is valid.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".torrent") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) > maxCandidates {
		names = names[:maxCandidates]
	}
	metainfos := make([][]byte, 0, len(names))
	for _, name := range names {
		miBytes, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		info, err := artifact.ParseAuthored(miBytes)
		if err != nil {
			// Unparseable candidates are skipped: recovery reports what it
			// kept rather than failing the whole source.
			continue
		}
		// The payload must exist beside the metainfo. Existence here is the
		// cheap gate; full verification happens when the engine seeds.
		if fi, err := os.Stat(filepath.Join(dir, info.Name)); err != nil || fi.IsDir() {
			continue
		}
		metainfos = append(metainfos, miBytes)
	}
	return metainfos, nil
}
