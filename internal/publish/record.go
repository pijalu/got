// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fsx"
	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/state"
)

// previousPublication is everything `got serve` needs to re-advertise the last
// publication: the state record plus the descriptor views of its artifacts.
type previousPublication struct {
	record        *state.Publisher
	chunks        []artifact.Descriptor
	snapshot      artifact.Descriptor
	snapshotDoc   *snapshot.Snapshot
	snapshotBytes []byte
}

// loadPrevious reads and cross-checks the recorded publication against the loaded
// key and the staged bytes.
func loadPrevious(gitDir, stateDir string, key *identity.Key) (*previousPublication, error) {
	record, err := state.LoadPublisher(stateDir)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("nothing published in %s yet; run `got publish` first", gitDir)
	}
	if record.Repository != key.ID() {
		return nil, fmt.Errorf("published state belongs to %s, but the signing key is %s", record.Repository, key.ID())
	}
	chunks, err := loadChunkDescriptors(stateDir, record)
	if err != nil {
		return nil, err
	}
	snapDesc, err := loadSnapshotDescriptor(stateDir, record)
	if err != nil {
		return nil, err
	}
	snap, snapshotBytes, err := loadVerifiedSnapshot(stateDir, record, key, chunks)
	if err != nil {
		return nil, err
	}
	return &previousPublication{
		record:        record,
		chunks:        chunks,
		snapshot:      snapDesc,
		snapshotDoc:   snap,
		snapshotBytes: snapshotBytes,
	}, nil
}

func loadVerifiedSnapshot(stateDir string, record *state.Publisher, key *identity.Key, chunks []artifact.Descriptor) (*snapshot.Snapshot, []byte, error) {
	data, err := os.ReadFile(filepath.Join(stateDir, record.Snapshot))
	if err != nil {
		return nil, nil, fmt.Errorf("read stored snapshot: %w", err)
	}
	snap, err := snapshot.Decode(data)
	if err != nil {
		return nil, nil, err
	}
	if err := snap.ValidateForRepository(); err != nil {
		return nil, nil, fmt.Errorf("verify stored snapshot: %w", err)
	}
	if snap.Repository != key.ID() || snap.Sequence != record.Sequence {
		return nil, nil, fmt.Errorf("stored snapshot does not match publisher sequence/key")
	}
	for _, desc := range chunks {
		if err := snap.MatchArtifactHashes(desc.InfoHash, desc.InfoHashV2); err != nil {
			return nil, nil, fmt.Errorf("match stored metainfo to signed snapshot: %w", err)
		}
	}
	return snap, data, nil
}

// loadChunkDescriptors rebuilds every recorded chunk descriptor from its stored
// metainfo, checking it against the record so a damaged state file cannot make the
// publisher advertise the wrong bytes.
func loadChunkDescriptors(stateDir string, record *state.Publisher) ([]artifact.Descriptor, error) {
	if len(record.Artifacts) == 0 {
		return nil, fmt.Errorf("publication %d records no artifacts; run `got publish` again", record.Sequence)
	}
	descs := make([]artifact.Descriptor, 0, len(record.Artifacts))
	for _, rec := range record.Artifacts {
		desc, err := loadRecordedDescriptor(stateDir, rec)
		if err != nil {
			return nil, err
		}
		descs = append(descs, desc)
	}
	return descs, nil
}

// loadRecordedDescriptor validates one artifact record against its stored torrent.
func loadRecordedDescriptor(stateDir string, rec state.ArtifactRecord) (artifact.Descriptor, error) {
	miBytes, err := os.ReadFile(filepath.Join(stateDir, rec.Torrent))
	if err != nil {
		return artifact.Descriptor{}, fmt.Errorf("read stored metainfo %s: %w", rec.Torrent, err)
	}
	info, err := artifact.ParseAuthored(miBytes)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	if info.InfoHash != rec.InfoHash || info.Length != rec.Size {
		return artifact.Descriptor{}, fmt.Errorf("stored metainfo for %s does not match the publisher record", rec.InfoHash)
	}
	payloadPath := filepath.Join(stateDir, dataRel(info.Name))
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		return artifact.Descriptor{}, fmt.Errorf("read recorded artifact %s: %w", rec.InfoHash, err)
	}
	if err := artifact.VerifyData(payload, miBytes); err != nil {
		return artifact.Descriptor{}, fmt.Errorf("verify recorded artifact %s: %w", rec.InfoHash, err)
	}
	return artifact.Descriptor{
		Name:       info.Name,
		Path:       payloadPath,
		SHA256:     rec.SHA256,
		Size:       rec.Size,
		InfoHash:   rec.InfoHash,
		InfoHashV2: info.InfoHashV2,
		Metainfo:   miBytes,
	}, nil
}

// loadSnapshotDescriptor rebuilds the snapshot torrent descriptor from state.
func loadSnapshotDescriptor(stateDir string, record *state.Publisher) (artifact.Descriptor, error) {
	miBytes, err := loadSnapshotTorrent(stateDir, record)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	desc := artifact.Descriptor{
		Name:     record.SnapshotName,
		Path:     filepath.Join(stateDir, dataRel(record.SnapshotName)),
		InfoHash: record.SnapshotInfoHash,
		Metainfo: miBytes,
	}
	_, size, err := fsx.HashFile(desc.Path)
	if err != nil {
		return artifact.Descriptor{}, fmt.Errorf("stat staged snapshot: %w", err)
	}
	desc.Size = size
	info, err := artifact.ParseAuthored(miBytes)
	if err != nil {
		return artifact.Descriptor{}, err
	}
	desc.InfoHashV2 = info.InfoHashV2
	payload, err := os.ReadFile(desc.Path)
	if err != nil {
		return artifact.Descriptor{}, fmt.Errorf("read staged snapshot: %w", err)
	}
	if err := artifact.VerifyData(payload, miBytes); err != nil {
		return artifact.Descriptor{}, fmt.Errorf("verify staged snapshot: %w", err)
	}
	return desc, nil
}

// loadSnapshotTorrent reads the snapshot torrent's stored metainfo.
func loadSnapshotTorrent(stateDir string, record *state.Publisher) ([]byte, error) {
	if record.SnapshotTorrent == "" || record.SnapshotInfoHash == "" {
		return nil, fmt.Errorf("publication %d predates magnet links; run `got publish` to publish a shareable link",
			record.Sequence)
	}
	miBytes, err := os.ReadFile(filepath.Join(stateDir, record.SnapshotTorrent))
	if err != nil {
		return nil, fmt.Errorf("read stored snapshot metainfo: %w", err)
	}
	info, err := artifact.ParseAuthored(miBytes)
	if err != nil {
		return nil, err
	}
	if info.InfoHash != record.SnapshotInfoHash {
		return nil, fmt.Errorf("stored snapshot metainfo is %s, publisher record says %s",
			info.InfoHash, record.SnapshotInfoHash)
	}
	return miBytes, nil
}

// buildSnapshot assembles and signs the snapshot record for this publication. The
// chunk list is signed in plan order; the snapshot names no digest it has not
// already staged and verified.
func buildSnapshot(opts Options, key *identity.Key, refs *gitops.RefSet, prev *state.Publisher,
	sequence int64, name string, chunks []artifact.Descriptor,
) (*snapshot.Snapshot, error) {
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	snap := &snapshot.Snapshot{
		Format:       snapshot.Format,
		Repository:   key.ID(),
		Name:         name,
		Sequence:     sequence,
		ObjectFormat: snapshot.ObjectFormatSHA1,
		Head:         snapshot.Head{Ref: refs.Head, OID: refs.OID},
		Refs:         refs.Refs,
		Artifacts:    artifactEntries(chunks, sequence),
		PublishedAt:  now().UTC().Truncate(time.Second).Format(time.RFC3339),
		Extensions:   map[string]json.RawMessage{},
	}
	if prev != nil && prev.SnapshotDigest != "" {
		previous := prev.SnapshotDigest
		snap.Previous = &previous
	}
	if err := bindSnapshotHashPairs(snap, chunks, hybridMode(opts.TorrentVersion)); err != nil {
		return nil, err
	}
	if err := snap.Sign(key); err != nil {
		return nil, err
	}
	if err := snap.ValidateForRepository(); err != nil {
		return nil, fmt.Errorf("self-check of the signed snapshot failed: %w", err)
	}
	return snap, nil
}

// sourceRepositoryName is the checkout's directory basename, not its got1
// identity. Bare repositories follow Git's convention of dropping a .git suffix.
func sourceRepositoryName(repo gitops.Repo) string {
	name := filepath.Base(filepath.Clean(repo.Root()))
	if repo.Bare() {
		name = strings.TrimSuffix(name, ".git")
	}
	return name
}

// previousRepositoryName carries the publisher's chosen name through daemon
// pushes, whose temporary candidate mirror has no meaningful directory name.
func previousRepositoryName(stateDir string, prev *state.Publisher) (string, error) {
	if prev == nil {
		return "", nil
	}
	data, err := os.ReadFile(filepath.Join(stateDir, prev.Snapshot))
	if err != nil {
		return "", fmt.Errorf("read previous snapshot name: %w", err)
	}
	snap, err := snapshot.Decode(data)
	if err != nil {
		return "", err
	}
	if err := snapshot.ValidateRepositoryName(snap.Name); err != nil {
		return "", err
	}
	return snap.Name, nil
}

// artifactEntries turns staged chunks into the signed artifact list.
func artifactEntries(chunks []artifact.Descriptor, sequence int64) []snapshot.Artifact {
	entries := make([]snapshot.Artifact, 0, len(chunks))
	for _, desc := range chunks {
		entries = append(entries, snapshot.Artifact{
			Kind:          snapshot.KindGitPack,
			Role:          snapshot.RoleBase,
			InfoHash:      desc.InfoHash,
			SHA256:        desc.SHA256,
			Size:          desc.Size,
			CreationToken: sequence,
		})
	}
	return entries
}

// savePublisherState records the publication, including every chunk and the
// snapshot torrent so `got serve` can re-advertise the same magnet link after a
// restart. The record this publication supersedes is archived first, so the
// restart re-seeds every pinned publication, not only the newest.
func savePublisherState(stateDir string, key *identity.Key, snap *snapshot.Snapshot,
	digest string, chunks []artifact.Descriptor, snapDesc artifact.Descriptor, pointerPath string,
) error {
	superseded, err := state.LoadPublisher(stateDir)
	if err != nil {
		return err
	}
	if err := state.ArchivePublisher(stateDir, superseded); err != nil {
		return err
	}
	return buildPublisherRecord(key, snap, digest, chunks, snapDesc, pointerPath).Save(stateDir)
}

// buildPublisherRecord assembles the state.json record without writing it.
func buildPublisherRecord(key *identity.Key, snap *snapshot.Snapshot,
	digest string, chunks []artifact.Descriptor, snapDesc artifact.Descriptor, pointerPath string,
) *state.Publisher {
	records := make([]state.ArtifactRecord, 0, len(chunks))
	for _, desc := range chunks {
		records = append(records, state.ArtifactRecord{
			InfoHash: desc.InfoHash,
			SHA256:   desc.SHA256,
			Size:     desc.Size,
			Role:     snapshot.RoleBase,
			Name:     desc.Name,
			Torrent:  dataRel(filepath.Base(descriptorTorrentPath(desc))),
		})
	}
	return &state.Publisher{
		Repository:       key.ID(),
		Sequence:         snap.Sequence,
		SnapshotDigest:   digest,
		Snapshot:         snapshotRel(snap.Sequence),
		SnapshotName:     snapDesc.Name,
		SnapshotInfoHash: snapDesc.InfoHash,
		SnapshotTorrent:  dataRel(filepath.Base(descriptorTorrentPath(snapDesc))),
		HeadRef:          snap.Head.Ref,
		HeadOID:          snap.Head.OID,
		Refs:             snap.Refs,
		Artifacts:        records,
		PointerPath:      pointerPath,
	}
}

// snapshotRel is the state-relative path of a snapshot document.
func snapshotRel(sequence int64) string {
	return filepath.Join("snapshots", fmt.Sprintf("%d.json", sequence))
}
