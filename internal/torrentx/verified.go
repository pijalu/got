// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fsx"
)

// The verified index is the per-directory record of what got has already read in
// full (issue #127). One entry per artifact, keyed by its info-hash, holds the
// digest, size, mtime and completed-piece set a verification established, so a
// seeder that restarts serves its artifacts instead of reading each of them
// twice over before the first byte leaves.
//
// It is written into the data directory it describes, because that directory is
// the only one a DirStorage or a HoldIn is given: the publisher's
// <git-dir>/got/data, the shared chunk store, or a cache's artifact directory.
// Every write is atomic (temporary file plus rename) under one exclusive lock
// per directory, because a live publisher and the daemon that takes its seed
// over can hold the same directory (docs/archive/plan/daemon.md §4).
const (
	// verifiedFile is the index name inside a data directory. The leading dot
	// keeps it out of the artifact namespace: got's own scans read <name> and
	// <name>.torrent, and the torrent library reserves .torrent.db.
	verifiedFile = ".got-verified.json"
	// verifiedLock is the per-directory lock guarding read-modify-write cycles
	// on the index.
	verifiedLock = ".got-verified.lock"
	// verifiedFormat is the on-disk schema version.
	verifiedFormat = 1
	// verifiedMaxBytes bounds an index read from disk. An index over the bound
	// is treated as empty: re-reading an artifact is only slower, never wrong.
	verifiedMaxBytes = 8 << 20
)

// verifiedEntry is one artifact's persisted verification state. Name, SHA256,
// Size and MtimeUnixNano describe the bytes a verification read, and a mismatch
// on any of them discards the entry. Pieces is the completed-piece set as hex,
// least significant bit of the first byte being piece 0.
type verifiedEntry struct {
	Name          string `json:"name,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	Size          int64  `json:"size,omitempty"`
	MtimeUnixNano int64  `json:"mtimeUnixNano,omitempty"`
	Pieces        string `json:"pieces,omitempty"`
}

// verifiedState is the whole index: one format version and one entry per
// info-hash.
type verifiedState struct {
	Format    int                       `json:"format"`
	Artifacts map[string]*verifiedEntry `json:"artifacts"`
}

// verifiedStore is the process-wide owner of one data directory's index. It is
// both the library's piece completion for that directory and the state HoldIn
// reads and writes, so the completion a verification records and the completion
// the client consults are the same bytes on disk.
type verifiedStore struct {
	dir  string
	path string
	lock string

	mu     sync.Mutex
	state  verifiedState
	loaded bool
	// dirty holds the entries changed since the last write; a nil value means
	// the entry is forgotten rather than written.
	dirty map[string]*verifiedEntry
}

var (
	// verifiedStores holds one store per cleaned directory, so a Peer's storage
	// and a HoldIn over the same directory share one in-memory view.
	verifiedStores sync.Map
	// _ pins the interfaces the torrent library detects on this store: a
	// persistent completion, and the batched checkpoint an open torrent calls
	// after it has flushed the data those pieces were marked complete for.
	_ interface {
		storage.PieceCompletion
		storage.PieceCompletionPersistenter
		storage.PieceCompletionCheckpointer
	} = (*verifiedStore)(nil)
)

// verifiedFor returns the store owning dir, creating it on first use. dir is
// cleaned the way storage bindings compare roots, so one directory reached by
// two spellings is one store.
func verifiedFor(dir string) *verifiedStore {
	key := cleanVerifiedDir(dir)
	if existing, ok := verifiedStores.Load(key); ok {
		return existing.(*verifiedStore)
	}
	store := &verifiedStore{
		dir:   key,
		path:  filepath.Join(key, verifiedFile),
		lock:  filepath.Join(key, verifiedLock),
		dirty: make(map[string]*verifiedEntry),
	}
	actual, _ := verifiedStores.LoadOrStore(key, store)
	return actual.(*verifiedStore)
}

// cleanVerifiedDir resolves a directory the way storage bindings compare roots:
// absolute, with symlinks resolved so that /var and /private/var (or an 8.3
// short name on Windows) name one directory. A directory that cannot be resolved
// keeps its clean absolute spelling.
func cleanVerifiedDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(abs); resolveErr == nil {
		abs = resolved
	}
	return filepath.Clean(abs)
}

// Get reports what the index knows about one piece. An artifact the index has
// never recorded is unknown, which is what the library turns into a hash of the
// bytes it finds; a recorded artifact answers exactly, so a completed piece is
// never hashed again.
func (s *verifiedStore) Get(key metainfo.PieceKey) (storage.Completion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	entry, ok := s.state.Artifacts[key.InfoHash.HexString()]
	if !ok {
		return storage.Completion{}, nil
	}
	return storage.Completion{Ok: true, Complete: pieceComplete(entry.Pieces, key.Index)}, nil
}

// Set records one piece's completion in process memory and marks the entry for
// the next write. The write itself is batched: an open torrent checkpoints its
// pieces through Checkpoint once it has flushed the data they cover.
func (s *verifiedStore) Set(key metainfo.PieceKey, complete g.Option[bool]) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	hash := key.InfoHash.HexString()
	entry := s.state.Artifacts[hash]
	if entry == nil {
		if !complete.Ok || !complete.Value {
			// Nothing recorded and nothing completed: no entry to create.
			return nil
		}
		entry = &verifiedEntry{}
		s.state.Artifacts[hash] = entry
	}
	entry.Pieces = setPieceComplete(entry.Pieces, key.Index, complete.Ok && complete.Value)
	s.dirty[hash] = entry
	return nil
}

// Checkpoint persists the pieces an open torrent has completed since the last
// write. The library calls it after flushing the data those pieces cover, so a
// crash can lose a completion record but never turn unwritten bytes into a
// completed piece.
func (s *verifiedStore) Checkpoint([]metainfo.PieceKey) error { return s.persist() }

// Persistent reports that completion outlives the process: the library then
// flushes an artifact's data before a completion record names it, rather than
// assuming a later re-read will establish it again.
func (s *verifiedStore) Persistent() bool { return true }

// Close writes whatever is still pending. It is safe to call more than once, and
// it leaves the store usable: two peers in one process can share a directory,
// and closing the first must not discard what the second recorded.
func (s *verifiedStore) Close() error { return s.persist() }

// verifiedReuse reports whether the index already describes the artifact's
// current bytes, so a Hold can skip both full reads. Anything that does not match
// — no entry, a rewritten file, a size or mtime change — forgets the entry and
// answers false, which sends the Hold through the whole verification.
func (s *verifiedStore) verifiedReuse(info artifact.Info) bool {
	entry, ok := readVerifiedState(s.path).Artifacts[info.InfoHash]
	if !ok {
		return false
	}
	if entryMatchesArtifact(entry, info, s.dir) {
		return true
	}
	s.forget(info.InfoHash)
	return false
}

// entryMatchesArtifact compares a recorded verification against the bytes on
// disk: the same name, the length the metainfo names, the size and the mtime a
// full read saw, and a digest, which is what proves a verification happened.
func entryMatchesArtifact(entry *verifiedEntry, info artifact.Info, dir string) bool {
	if entry == nil || entry.SHA256 == "" || entry.Name != info.Name || entry.Size != info.Length {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, info.Name))
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	return st.Size() == entry.Size && st.ModTime().UnixNano() == entry.MtimeUnixNano
}

// forget drops an artifact's persisted state, so no later Hold trusts a
// completion that no longer describes the bytes in the directory.
func (s *verifiedStore) forget(hash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	delete(s.state.Artifacts, hash)
	s.dirty[hash] = nil
	if err := s.persistLocked(); err != nil {
		log.Printf("torrentx: forget verified state for %s: %v", hash, err)
	}
}

// recordVerified records that the artifact's bytes were verified in full: the
// digest, size and mtime of what was read, next to the piece completion the
// verification and the transfer marked. Recording is an optimization, so a
// caller logs a failure and seeds anyway.
func (s *verifiedStore) recordVerified(info artifact.Info, digest string) error {
	st, err := os.Stat(filepath.Join(s.dir, info.Name))
	if err != nil {
		return fmt.Errorf("stat %s: %w", info.Name, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	entry := s.state.Artifacts[info.InfoHash]
	if entry == nil {
		entry = &verifiedEntry{}
		s.state.Artifacts[info.InfoHash] = entry
	}
	entry.Name = info.Name
	entry.SHA256 = digest
	entry.Size = st.Size()
	entry.MtimeUnixNano = st.ModTime().UnixNano()
	s.dirty[info.InfoHash] = entry
	return s.persistLocked()
}

// ensureLoadedLocked reads the index once, the first time the store is used.
func (s *verifiedStore) ensureLoadedLocked() {
	if s.loaded {
		return
	}
	s.state = readVerifiedState(s.path)
	s.loaded = true
}

// persist writes the entries changed since the last write.
func (s *verifiedStore) persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistLocked()
}

// persistLocked merges the dirty entries into the index on disk under the
// directory's exclusive lock and publishes the result in memory. Merging rather
// than overwriting is what keeps a second process's entries: only the artifacts
// this process changed are replaced.
func (s *verifiedStore) persistLocked() error {
	if len(s.dirty) == 0 {
		return nil
	}
	release, err := fsx.LockExclusive(s.lock)
	if err != nil {
		return fmt.Errorf("lock verified state for %s: %w", s.dir, err)
	}
	defer release()
	merged := readVerifiedState(s.path)
	for hash, entry := range s.dirty {
		if entry == nil {
			delete(merged.Artifacts, hash)
			continue
		}
		snapshot := *entry
		merged.Artifacts[hash] = &snapshot
	}
	merged.Format = verifiedFormat
	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return fmt.Errorf("encode verified state for %s: %w", s.dir, err)
	}
	if err := fsx.WriteFileAtomic(s.path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write verified state for %s: %w", s.dir, err)
	}
	s.state = merged
	s.loaded = true
	s.dirty = make(map[string]*verifiedEntry)
	return nil
}

// readVerifiedState reads the index at path. A missing, unreadable, oversized or
// foreign-format file is an empty index: the artifacts are verified again rather
// than served on state got cannot read.
func readVerifiedState(path string) verifiedState {
	empty := verifiedState{Format: verifiedFormat, Artifacts: map[string]*verifiedEntry{}}
	st, err := os.Stat(path)
	if err != nil || st.Size() > verifiedMaxBytes {
		return empty
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var state verifiedState
	if err := json.Unmarshal(data, &state); err != nil || state.Format != verifiedFormat {
		return empty
	}
	if state.Artifacts == nil {
		state.Artifacts = map[string]*verifiedEntry{}
	}
	return state
}

// verifyHeld finishes a Hold: the persisted state stands in for both full reads
// when it still describes the bytes on disk and the torrent is complete from it,
// and every other case re-reads. digest is the artifact digest this Hold already
// computed, or "" when it has not read the bytes yet.
func verifyHeld(ctx context.Context, s *verifiedStore, t *torrent.Torrent,
	info artifact.Info, digest string, reused bool,
) error {
	if reused && t.BytesCompleted() >= info.Length {
		return nil
	}
	if err := verifyHeldPieces(ctx, t); err != nil {
		return fmt.Errorf("verify held data for %s: %w", info.Name, err)
	}
	if digest == "" {
		computed, _, err := hashFile(filepath.Join(s.dir, info.Name))
		if err != nil {
			return fmt.Errorf("hold data for %s: %w", info.Name, err)
		}
		digest = computed
	}
	if err := s.recordVerified(info, digest); err != nil {
		log.Printf("torrentx: record verified state for %s: %v", info.Name, err)
	}
	return nil
}

// recordVerifiedState records a verified artifact in dir's index. It is the
// fetch side's half of the same state a seeding Hold reuses, and a failure is
// only a slower next start, so it is logged and never returned.
func recordVerifiedState(dir string, info artifact.Info, digest string) {
	if err := verifiedFor(dir).recordVerified(info, digest); err != nil {
		log.Printf("torrentx: record verified state for %s: %v", info.Name, err)
	}
}

// The two whole-file reads a Hold performs are the artifact digest and the
// library's per-piece hash check. Both go through these variables so a test can
// count what a Hold reads: that count is how "the second Hold of unchanged bytes
// reads nothing" is proven rather than asserted.
var (
	hashFile         = fsx.HashFile
	verifyHeldPieces = func(ctx context.Context, t *torrent.Torrent) error {
		return t.VerifyDataContext(ctx)
	}
)

// pieceComplete reports whether one piece is in a hex-encoded completion set.
func pieceComplete(pieces string, index int) bool {
	if index < 0 {
		return false
	}
	bits, err := hex.DecodeString(pieces)
	if err != nil || index/8 >= len(bits) {
		return false
	}
	return bits[index/8]&(1<<uint(index%8)) != 0
}

// setPieceComplete returns the hex completion set with one piece's bit set or
// cleared. A malformed set is treated as empty, so it is rebuilt from the pieces
// the library reports.
func setPieceComplete(pieces string, index int, complete bool) string {
	if index < 0 {
		return pieces
	}
	bits, err := hex.DecodeString(pieces)
	if err != nil {
		bits = nil
	}
	byteIndex := index / 8
	for len(bits) <= byteIndex {
		bits = append(bits, 0)
	}
	mask := byte(1 << uint(index%8))
	if complete {
		bits[byteIndex] |= mask
	} else {
		bits[byteIndex] &^= mask
	}
	return hex.EncodeToString(bits)
}
