// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/chunk"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/progress"
)

// DataDir is the publisher's seeding directory: every file it serves lives here
// under the exact name its torrent describes, which is what lets one seeder serve
// a chunk set and a snapshot from a single data directory.
//
// Chunk names are content addresses, so re-publishing a fork that shares objects
// with its upstream writes nothing for the shared chunks and derives the identical
// info-hashes for them: that reuse is the point of the layout, and it is why the
// directory is not per-sequence.
func DataDir(stateDir string) string { return filepath.Join(stateDir, "data") }

// stagedPublication is what staging a publication produced.
type stagedPublication struct {
	// Chunks are the staged chunk artifacts, in plan order.
	Chunks []artifact.Descriptor
	// Snapshot is the staged snapshot-document artifact whose info-hash is the
	// magnet locator (docs/archive/plan.md §3.2c).
	Snapshot artifact.Descriptor
	// Reused counts the chunks that were already staged, so a publisher can
	// report how much of a publication was deduplicated.
	Reused int
}

// stageChunks plans, builds, verifies and stages the publication's chunks. It runs
// before the snapshot is signed: nothing may be signed that does not already
// reconstruct the ref state being published.
func stageChunks(ctx context.Context, runner gitops.Ops, repo gitops.Repo, refSet *gitops.RefSet,
	stateDir string, sequence int64, opts Options,
) (*stagedPublication, error) {
	// Refuse Git LFS pointer blobs before packing, staging, seeding or the G7
	// commit point: shared by Publish/PublishCurrent and PrepareCandidate, so
	// CLI publish, daemon refresh and keyed push all fail closed by default.
	if err := checkLFSPointers(ctx, runner, repo.GitDir(), refSet.Refs, opts); err != nil {
		return nil, err
	}
	dataDir := DataDir(stateDir)
	scratch := filepath.Join(stateDir, "scratch", strconv.FormatInt(sequence, 10))
	defer func() { _ = os.RemoveAll(scratch) }()

	progress.Report(ctx, "packing repository", "")
	packs, err := chunk.PlanRepository(ctx, runner, repo, refSet.Refs, scratch,
		chunk.Options{TargetBytes: opts.ChunkBytes})
	if err != nil {
		return nil, err
	}
	progress.Report(ctx, "verifying staged chunks", "")
	if err := chunk.Verify(ctx, runner, scratch, packs, refSet.Head, refSet.Refs); err != nil {
		return nil, err
	}
	hybrid := hybridMode(opts.TorrentVersion)
	staged := &stagedPublication{Chunks: make([]artifact.Descriptor, 0, len(packs))}
	for _, pack := range packs {
		desc, reused, err := stageChunk(dataDir, pack, opts.Trackers, hybrid, opts.WebseedBase)
		if err != nil {
			return nil, err
		}
		if reused {
			staged.Reused++
		}
		staged.Chunks = append(staged.Chunks, desc)
	}
	return staged, nil
}

// stageChunk puts one chunk into the data directory unless it is already there.
// The name is the content address, so an existing file with its metainfo is the
// same artifact this build would have written.
func stageChunk(dataDir string, pack chunk.Pack, trackers [][]string, hybrid bool, webseedBase string) (artifact.Descriptor, bool, error) {
	target := filepath.Join(dataDir, pack.Name)
	if desc, ok := loadStagedChunk(target, pack, hybrid); ok {
		sourced, err := restageCarriers(desc, trackers, webseedBase)
		if err != nil {
			return artifact.Descriptor{}, false, err
		}
		return sourced, true, nil
	}
	dir, err := artifact.NewDir(dataDir)
	if err != nil {
		return artifact.Descriptor{}, false, err
	}
	var desc artifact.Descriptor
	if hybrid {
		desc, err = dir.IngestHybridWithTrackerTiers(pack.Path, pack.Name, trackers)
	} else {
		desc, err = dir.IngestWithTrackerTiers(pack.Path, pack.Name, trackers)
	}
	if err != nil {
		return artifact.Descriptor{}, false, err
	}
	if desc.SHA256 != pack.SHA256 {
		return artifact.Descriptor{}, false, fmt.Errorf("staged chunk %s hashes to %s, Git produced %s",
			pack.Name, desc.SHA256, pack.SHA256)
	}
	sourced, err := withWebseeds(desc, webseedBase)
	if err != nil {
		return artifact.Descriptor{}, false, err
	}
	if err := writeMetainfo(sourced); err != nil {
		return artifact.Descriptor{}, false, err
	}
	return sourced, false, nil
}

// restageCarriers reconciles a re-used chunk's carriers with this publication:
// the announce tiers, then the webseed origin. A re-used chunk is normally left
// untouched, so a byte-identical rewrite is skipped and the sidecar is written
// only when a carrier actually changed.
func restageCarriers(desc artifact.Descriptor, trackers [][]string, webseedBase string) (artifact.Descriptor, error) {
	upgraded, err := reannounce(desc, trackers)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	sourced, err := withWebseeds(upgraded, webseedBase)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	if !bytes.Equal(sourced.Metainfo, desc.Metainfo) {
		if err := writeMetainfo(sourced); err != nil {
			return artifact.Descriptor{}, err
		}
	}
	return sourced, nil
}

// loadStagedChunk rebuilds a descriptor for an already staged chunk, reusing its
// stored metainfo so a re-publication produces byte-identical torrents.
func loadStagedChunk(target string, pack chunk.Pack, hybrid bool) (artifact.Descriptor, bool) {
	if _, err := os.Stat(target); err != nil {
		return artifact.Descriptor{}, false
	}
	miBytes, err := os.ReadFile(stagedTorrentPath(target, hybrid))
	if err != nil {
		return artifact.Descriptor{}, false
	}
	info, err := artifact.ParseAuthored(miBytes)
	if err != nil || info.InfoHash == "" || info.Length != pack.Size {
		return artifact.Descriptor{}, false
	}
	payload, err := os.ReadFile(target)
	if err != nil || artifact.VerifyData(payload, miBytes) != nil {
		return artifact.Descriptor{}, false
	}
	digest, size, err := fsx.HashFile(target)
	if err != nil || digest != pack.SHA256 || size != pack.Size {
		return artifact.Descriptor{}, false
	}
	return artifact.Descriptor{
		Name:       pack.Name,
		Path:       target,
		SHA256:     digest,
		Size:       size,
		InfoHash:   info.InfoHash,
		InfoHashV2: info.InfoHashV2,
		Metainfo:   miBytes,
	}, true
}

// writeMetainfo stores a descriptor's torrent next to its data, so a restarted
// publisher re-seeds without re-deriving anything.
func writeMetainfo(desc artifact.Descriptor) error {
	if err := fsx.WriteFileAtomic(descriptorTorrentPath(desc), desc.Metainfo, 0o600); err != nil {
		return fmt.Errorf("write metainfo for %s: %w", desc.Name, err)
	}
	return nil
}

// reannounce upgrades an already staged torrent's stored metainfo with the
// configured trackers when the stored copy predates them, so a re-used chunk
// announces like a freshly staged one. The announce keys sit outside the info
// dict, so the info-hash and the signed snapshot digest are unchanged. An empty
// set strips old carriers, making a trackerless re-publication consistent.
func reannounce(desc artifact.Descriptor, trackers [][]string) (artifact.Descriptor, error) {
	miBytes, err := artifact.ReAnnounceTiers(desc.Metainfo, trackers)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	if bytes.Equal(miBytes, desc.Metainfo) {
		return desc, nil
	}
	desc.Metainfo = miBytes
	return desc, writeMetainfo(desc)
}

// stageSnapshot doc publishes the signed snapshot document as its own single-file
// torrent, whose info-hash is the magnet's locator.
func stageSnapshotDoc(stateDir, repository string, sequence int64, snapshotBytes []byte, trackers [][]string, hybrid bool, webseedBase string) (artifact.Descriptor, error) {
	name := magnet.SnapshotName(repository, sequence)
	dir, err := artifact.NewDir(DataDir(stateDir))
	if err != nil {
		return artifact.Descriptor{}, err
	}
	src := filepath.Join(stateDir, "snapshots", strconv.FormatInt(sequence, 10)+".json")
	if err := fsx.WriteFileAtomic(src, snapshotBytes, 0o600); err != nil {
		return artifact.Descriptor{}, fmt.Errorf("write snapshot: %w", err)
	}
	var desc artifact.Descriptor
	if hybrid {
		desc, err = dir.IngestHybridWithTrackerTiers(src, name, trackers)
	} else {
		desc, err = dir.IngestWithTrackerTiers(src, name, trackers)
	}
	if err != nil {
		return artifact.Descriptor{}, err
	}
	sourced, err := withWebseeds(desc, webseedBase)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	return sourced, writeMetainfo(sourced)
}

// withWebseeds rewrites one descriptor's stored metainfo so its url-list names
// this publisher's own origin for that artifact, or so it names nothing at all.
// The base is the operator's opt-in and the URL is the route that origin
// serves, so the document never advertises an address nothing listens on. The
// list sits outside the info dict, so the artifact's info-hash — and with it
// every chunk name and signed digest — is unchanged.
func withWebseeds(desc artifact.Descriptor, base string) (artifact.Descriptor, error) {
	var origins []string
	if base != "" {
		origins = []string{artifact.WebseedURLFor(base, desc.InfoHash)}
	}
	miBytes, err := artifact.WithWebseeds(desc.Metainfo, origins)
	if err != nil {
		return artifact.Descriptor{}, fmt.Errorf("set url-list for %s: %w", desc.Name, err)
	}
	desc.Metainfo = miBytes
	return desc, nil
}

// SetWebseeds points every given staged artifact's metainfo at base — the
// publisher's own webseed origin — and returns the updated documents in order.
// An empty base removes the list, so turning the origin off cannot leave a stale
// promise behind. It exists because the origin is a property of the serving
// daemon, not of whichever process staged the bytes: a publication staged by
// `got publish` and served by a daemon with the origin on must still advertise
// it, and the same publication must stop advertising it when the origin goes
// away. Only the top-level url-list changes, so no info-hash, size or signed
// digest moves and neither the registry nor the pointer needs rewriting.
func SetWebseeds(metainfos [][]byte, base string) ([][]byte, error) {
	updated := make([][]byte, 0, len(metainfos))
	for _, miBytes := range metainfos {
		info, err := artifact.ParseAuthored(miBytes)
		if err != nil {
			return nil, err
		}
		desc := artifact.Descriptor{
			Name:       info.Name,
			InfoHash:   info.InfoHash,
			InfoHashV2: info.InfoHashV2,
			Metainfo:   miBytes,
		}
		sourced, err := withWebseeds(desc, base)
		if err != nil {
			return nil, err
		}
		updated = append(updated, sourced.Metainfo)
	}
	return updated, nil
}

// ReconcileWebseeds is SetWebseeds with the stored sidecars updated to match, so
// a .torrent handed out from the staging directory names the origin the daemon
// actually serves and a restart keeps the same answer. A document whose bytes do
// not change is not rewritten.
func ReconcileWebseeds(stateDir string, metainfos [][]byte, base string) ([][]byte, error) {
	updated, err := SetWebseeds(metainfos, base)
	if err != nil {
		return nil, err
	}
	dataDir := DataDir(stateDir)
	for i, miBytes := range updated {
		if bytes.Equal(miBytes, metainfos[i]) {
			continue
		}
		info, err := artifact.ParseAuthored(miBytes)
		if err != nil {
			return nil, err
		}
		path := stagedTorrentPath(filepath.Join(dataDir, info.Name), info.InfoHashV2 != "")
		if err := fsx.WriteFileAtomic(path, miBytes, 0o600); err != nil {
			return nil, fmt.Errorf("write metainfo for %s: %w", info.Name, err)
		}
	}
	return updated, nil
}

// flattenTiers collapses announce tiers for a magnet's tr parameters, whose
// v1 shape is flat. Metainfo and pointers retain the original BEP-12 tiers.
func flattenTiers(tiers [][]string) []string {
	seen := make(map[string]bool)
	flat := make([]string, 0, len(tiers))
	for _, tier := range tiers {
		for _, url := range tier {
			if !seen[url] {
				seen[url] = true
				flat = append(flat, url)
			}
		}
	}
	return flat
}

// descriptorTorrentPath keeps v1 and hybrid sidecars for one payload separate,
// so switching modes never overwrites an older signed generation's metainfo.
func descriptorTorrentPath(desc artifact.Descriptor) string {
	return stagedTorrentPath(desc.Path, desc.InfoHashV2 != "")
}

func stagedTorrentPath(dataPath string, hybrid bool) string {
	if hybrid {
		return dataPath + ".hybrid.torrent"
	}
	return dataPath + ".torrent"
}

// dataRel is the state-relative path of a file inside the seeding directory.
func dataRel(name string) string { return filepath.Join("data", name) }
