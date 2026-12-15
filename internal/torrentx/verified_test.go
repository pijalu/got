// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/torrent"

	"github.com/pijalu/got/internal/artifact"
)

// heldReads counts the bytes and the piece checks a Hold performs, so a test can
// state what a restart reads instead of trusting that it reads nothing.
type heldReads struct {
	digestBytes atomic.Int64
	pieceChecks atomic.Int64
}

// countHeldReads instruments both whole-file reads a Hold can perform and resets
// the counters to zero.
func countHeldReads(t *testing.T) *heldReads {
	t.Helper()
	reads := &heldReads{}
	previousHash, previousVerify := hashFile, verifyHeldPieces
	hashFile = func(path string) (string, int64, error) {
		digest, size, err := previousHash(path)
		reads.digestBytes.Add(size)
		return digest, size, err
	}
	verifyHeldPieces = func(ctx context.Context, tr *torrent.Torrent) error {
		reads.pieceChecks.Add(1)
		return previousVerify(ctx, tr)
	}
	t.Cleanup(func() { hashFile, verifyHeldPieces = previousHash, previousVerify })
	return reads
}

// reset forgets the first Hold's reads, leaving only the second Hold counted.
func (r *heldReads) reset() {
	r.digestBytes.Store(0)
	r.pieceChecks.Store(0)
}

// verifiedFixture stages one artifact and returns its descriptor plus the
// directory that holds the bytes and the metainfo beside them.
func verifiedFixture(t *testing.T, size int) (artifact.Descriptor, string) {
	t.Helper()
	root := t.TempDir()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i * 7) % 251)
	}
	source := filepath.Join(root, "source.bundle")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatalf("write source bundle: %v", err)
	}
	staging, err := artifact.NewDir(filepath.Join(root, "stage"))
	if err != nil {
		t.Fatalf("NewDir: %v", err)
	}
	desc, err := staging.Ingest(source, "got-1.bundle")
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	return desc, staging.Path()
}

// verifiedPeer opens the seeder that owns dir, so HoldIn verifies the bytes the
// torrent's storage actually reads.
func verifiedPeer(t *testing.T, dir string) *Peer {
	t.Helper()
	peer, err := OpenPeer(PeerConfig{DataDir: dir, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("OpenPeer(%s): %v", dir, err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	return peer
}

// holdOnce restarts the seeder over dir: no process state survives — the store
// the hold installs is dropped first, so everything the second Hold knows has to
// come back from the directory's index — a fresh peer holds the artifact, then
// stops. It is the restart the issue is about.
func holdOnce(t *testing.T, dir string, desc artifact.Descriptor) {
	t.Helper()
	verifiedStores.Delete(cleanVerifiedDir(dir))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	peer := verifiedPeer(t, dir)
	if _, err := peer.HoldIn(ctx, dir, desc.Metainfo); err != nil {
		t.Fatalf("HoldIn: %v", err)
	}
	held := peer.torrentFor(desc.InfoHash)
	if held == nil {
		t.Fatal("Hold registered no torrent")
	}
	if got := held.BytesCompleted(); got != desc.Size {
		t.Fatalf("seed is %d of %d bytes complete: the bytes were not verified", got, desc.Size)
	}
	if err := peer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// The seeder's index is the only thing left for the next start.
	verifiedStores.Delete(cleanVerifiedDir(dir))
}

// TestSecondHoldOfUnchangedArtifactReadsNothing is the issue's own test: a
// seeder that restarts must not read an unchanged artifact twice over before
// serving a byte. The first Hold reads every byte — it is what has to verify —
// and the second must read neither the digest nor a piece.
func TestSecondHoldOfUnchangedArtifactReadsNothing(t *testing.T) {
	desc, dir := verifiedFixture(t, artifact.PieceLengthFloor+512)
	reads := countHeldReads(t)

	holdOnce(t, dir, desc)
	if reads.digestBytes.Load() == 0 {
		t.Fatal("the first Hold read no bytes: nothing was verified")
	}
	if reads.pieceChecks.Load() == 0 {
		t.Fatal("the first Hold checked no pieces: nothing was verified")
	}

	reads.reset()
	holdOnce(t, dir, desc)
	if got := reads.digestBytes.Load(); got != 0 {
		t.Errorf("the second Hold re-read %d bytes of an unchanged artifact, want 0", got)
	}
	if got := reads.pieceChecks.Load(); got != 0 {
		t.Errorf("the second Hold re-checked %d pieces of an unchanged artifact, want 0", got)
	}
}

// TestVerifiedIndexRecordsWhatWasVerified pins the persisted record itself: the
// digest, size, mtime and piece completion a verification establishes, in the
// data directory, with no temporary file left behind. The reuse the restart test
// proves is only sound if the record says what it claims.
func TestVerifiedIndexRecordsWhatWasVerified(t *testing.T) {
	desc, dir := verifiedFixture(t, artifact.PieceLengthFloor+512)
	holdOnce(t, dir, desc)

	state := readVerifiedState(filepath.Join(dir, verifiedFile))
	entry, ok := state.Artifacts[desc.InfoHash]
	if !ok {
		t.Fatalf("no verified entry for %s in %v", desc.InfoHash, state.Artifacts)
	}
	if entry.Name != desc.Name {
		t.Errorf("name is %q, want %q", entry.Name, desc.Name)
	}
	if entry.SHA256 != desc.SHA256 {
		t.Errorf("digest is %q, want %q", entry.SHA256, desc.SHA256)
	}
	if entry.Size != desc.Size {
		t.Errorf("size is %d, want %d", entry.Size, desc.Size)
	}
	st, err := os.Stat(filepath.Join(dir, desc.Name))
	if err != nil {
		t.Fatalf("stat artifact: %v", err)
	}
	if entry.MtimeUnixNano != st.ModTime().UnixNano() {
		t.Errorf("mtime is %d, want %d", entry.MtimeUnixNano, st.ModTime().UnixNano())
	}
	pieces := int((desc.Size + artifact.PieceLengthFloor - 1) / artifact.PieceLengthFloor)
	if pieces < 2 {
		t.Fatalf("the fixture holds %d piece(s): one piece proves nothing about a set", pieces)
	}
	for index := 0; index < pieces; index++ {
		if !pieceComplete(entry.Pieces, index) {
			t.Errorf("piece %d is not recorded complete in %q", index, entry.Pieces)
		}
	}
	if pieceComplete(entry.Pieces, pieces) {
		t.Errorf("piece %d is recorded complete but the artifact has %d pieces", pieces, pieces)
	}
	assertNoAtomicLeftovers(t, dir)
}

// assertNoAtomicLeftovers fails when an atomic write left its temporary file in
// dir: an index that a reader can see half-written is not an atomic write.
func assertNoAtomicLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("atomic write left %s behind in %s", entry.Name(), dir)
		}
	}
}

// TestHoldReverifiesChangedBytes is the other half of the gate: reuse is only
// allowed for the exact bytes that were verified. Rewritten bytes must be read
// again and must fail verification, because what the file now holds is not what
// the metainfo names.
func TestHoldReverifiesChangedBytes(t *testing.T) {
	desc, dir := verifiedFixture(t, artifact.PieceLengthFloor+512)
	reads := countHeldReads(t)

	holdOnce(t, dir, desc)

	// Rewrite the artifact with bytes that are not the published ones, same
	// length, and move the mtime as any real rewrite does.
	corrupt := make([]byte, desc.Size)
	for i := range corrupt {
		corrupt[i] = byte((i * 7) % 251)
	}
	corrupt[len(corrupt)/2] ^= 0xff
	path := filepath.Join(dir, desc.Name)
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatalf("rewrite artifact: %v", err)
	}
	moved := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, moved, moved); err != nil {
		t.Fatalf("touch artifact: %v", err)
	}

	reads.reset()
	verifiedStores.Delete(cleanVerifiedDir(dir))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	peer := verifiedPeer(t, dir)
	if _, err := peer.HoldIn(ctx, dir, desc.Metainfo); err != nil {
		t.Fatalf("HoldIn: %v", err)
	}
	held := peer.torrentFor(desc.InfoHash)
	if held == nil {
		t.Fatal("Hold registered no torrent")
	}
	if got := reads.digestBytes.Load(); got != desc.Size {
		t.Errorf("the Hold of rewritten bytes read %d bytes, want the whole %d", got, desc.Size)
	}
	if got := reads.pieceChecks.Load(); got == 0 {
		t.Error("the Hold of rewritten bytes checked no pieces: the stale state was reused")
	}
	if got := held.BytesCompleted(); got == desc.Size {
		t.Errorf("corrupt bytes are seeded as %d of %d bytes complete", got, desc.Size)
	}
}
