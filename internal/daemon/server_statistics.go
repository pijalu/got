// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

// The statistics reply, in its own file: it is the one RPC that reads every
// subsystem at once (repositories, engine gauges, counters, punch counters) and
// it accumulates a field at a time, which is enough to push server.go past the
// repository's line cap without saying anything about the daemon's lifecycle.

import (
	"context"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

func (s *server) Statistics(ctx context.Context, req *gotdv1.StatisticsRequest) (*gotdv1.StatisticsReply, error) {
	reply := &gotdv1.StatisticsReply{}
	if s.reg != nil {
		details, registered, serving := s.repositoryStatistics(callerIsRemote(ctx))
		reply.Repositories = int32(registered)
		reply.Serving = int32(serving)
		reply.ServedRepositories = details
	}
	// Torrent and peer gauges come from the engine; byte counters are
	// cumulative across restarts: the counters.json base plus the engine's
	// live deltas since this process started (M24).
	up, down := s.engineTotals()
	s.mu.Lock()
	up += s.countersUp
	down += s.countersDown
	s.mu.Unlock()
	for _, hash := range s.engine.Hashes() {
		reply.Torrents++
		reply.ActivePeers += int32(s.engine.ActivePeers(hash))
	}
	reply.VerifiedBytesUploaded = up
	reply.VerifiedBytesDownloaded = down
	// The announce gauges are the engine's desired set and its live subset
	// (item 8): a torrent mid-retry is wanted, and the gap between the two
	// is the retry backlog. len(Hashes()) would have counted mounted
	// torrents the engine never tries to advertise.
	reply.Announces = s.engine.Announces()
	reply.AnnouncesLive = s.engine.AnnouncesLive()
	// The tracker gauge answers "is tracker announcing live here": mounted
	// torrents that carry announce URLs. The announce schedule itself is the
	// client library's (docs/archive/plan/tracker.md §6).
	reply.TrackerAnnouncing = s.engine.TrackerAnnouncing()
	// The holepunch counters are the library's own, read live from the client:
	// they are client-wide gauges, so one set answers for the whole process.
	// Printing them (rather than a boolean "holepunching: yes") is deliberate:
	// a nonzero peers_dialable_only_after_holepunch is the only honest proof a
	// punch reached a peer, and zero is evidence nobody needed one.
	punch := s.engine.PunchStats()
	reply.PeersUndialableWithoutHolepunch = int32(punch.UndialableWithoutHolepunch)
	reply.PeersUndialableDialedAfterHolepunchConnect = int32(punch.UndialableDialedAfterHolepunchConnect)
	reply.PeersDialableOnlyAfterHolepunch = int32(punch.DialableOnlyAfterHolepunch)
	reply.PeersDialedAfterHolepunchConnect = int32(punch.DialedAfterHolepunchConnect)
	reply.PeersConnectedDueToHolepunch = int32(punch.ConnectedDueToHolepunch)
	reply.BannedPeerIps = s.engine.BannedPeerIPs()
	// Piece progress, process-wide: the gauge that answers "is this seeder
	// making progress" when a byte counter alone cannot, because a piece only
	// counts once its hash verified.
	pieces := s.engine.PieceCounters()
	reply.PiecesComplete = int32(pieces.Complete)
	reply.PiecesTotal = int32(pieces.Total)
	return reply, nil
}
