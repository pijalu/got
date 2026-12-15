// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"strings"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// daemonStatisticsJSON preserves the two established wire shapes: local JSON
// used LocalStats' exported Go field names, while remote JSON used protobuf
// field names. Repository detail is additive and protocol-shaped in both.
func daemonStatisticsJSON(stats *gotdv1.StatisticsReply, local bool) map[string]any {
	if local {
		return map[string]any{
			"VerifiedBytesDownloaded": stats.VerifiedBytesDownloaded,
			"VerifiedBytesUploaded":   stats.VerifiedBytesUploaded,
			"Repositories":            stats.Repositories,
			"Torrents":                stats.Torrents,
			"ActivePeers":             stats.ActivePeers,
			"Announces":               stats.Announces,
			"AnnouncesLive":           stats.AnnouncesLive,
			"TrackerAnnouncing":       stats.TrackerAnnouncing,
			"CacheBytes":              stats.CacheBytes,
			"JobsSucceeded":           stats.JobsSucceeded,
			"JobsFailed":              stats.JobsFailed,
			"RestartRecoveryFailures": stats.RestartRecoveryFailures,
			"serving":                 stats.Serving,
			"pieces_complete":         stats.GetPiecesComplete(),
			"pieces_total":            stats.GetPiecesTotal(),
			"served_repositories":     stats.ServedRepositories,
			"punch":                   punchCountersJSON(stats),
			"banned_peer_ips":         stats.GetBannedPeerIps(),
		}
	}
	return map[string]any{
		"verified_bytes_downloaded": stats.VerifiedBytesDownloaded,
		"verified_bytes_uploaded":   stats.VerifiedBytesUploaded,
		"repositories":              stats.Repositories,
		"serving":                   stats.Serving,
		"pieces_complete":           stats.GetPiecesComplete(),
		"pieces_total":              stats.GetPiecesTotal(),
		"torrents":                  stats.Torrents,
		"active_peers":              stats.ActivePeers,
		"announces":                 stats.Announces,
		"announces_live":            stats.AnnouncesLive,
		"tracker_announcing":        stats.TrackerAnnouncing,
		"cache_bytes":               stats.CacheBytes,
		"jobs_succeeded":            stats.JobsSucceeded,
		"jobs_failed":               stats.JobsFailed,
		"restart_recovery_failures": stats.RestartRecoveryFailures,
		"served_repositories":       stats.ServedRepositories,
		"punch":                     punchCountersJSON(stats),
		"banned_peer_ips":           stats.GetBannedPeerIps(),
	}
}

// punchCountersJSON is the holepunch counter block. It is nested under one key
// in both wire shapes because the counters are one client-wide measurement, not
// per-torrent data: nesting keeps the aggregate keys a script already reads
// untouched, and it keeps the protocol names (snake_case) identical locally and
// remotely so a punch claim is read the same way in both.
func punchCountersJSON(stats *gotdv1.StatisticsReply) map[string]any {
	return map[string]any{
		"peers_undialable_without_holepunch":              stats.PeersUndialableWithoutHolepunch,
		"peers_undialable_dialed_after_holepunch_connect": stats.PeersUndialableDialedAfterHolepunchConnect,
		"peers_dialable_only_after_holepunch":             stats.PeersDialableOnlyAfterHolepunch,
		"peers_dialed_after_holepunch_connect":            stats.PeersDialedAfterHolepunchConnect,
		"peers_connected_due_to_holepunch":                stats.PeersConnectedDueToHolepunch,
	}
}

// punchCountersLine renders the holepunch counters, and reports whether there is
// anything to say. Ordinary runs print nothing: a swarm that never needed a
// punch must keep the status output it had, and only a nonzero counter is
// evidence worth a line.
func punchCountersLine(stats *gotdv1.StatisticsReply) (string, bool) {
	if stats.GetPeersUndialableWithoutHolepunch() == 0 &&
		stats.GetPeersUndialableDialedAfterHolepunchConnect() == 0 &&
		stats.GetPeersDialableOnlyAfterHolepunch() == 0 &&
		stats.GetPeersDialedAfterHolepunchConnect() == 0 &&
		stats.GetPeersConnectedDueToHolepunch() == 0 {
		return "", false
	}
	return fmt.Sprintf("holepunch: %d undialable, %d retried after a connect request, %d dialable only after a punch, %d dialed after a punch, %d connected due to a punch\n",
		stats.GetPeersUndialableWithoutHolepunch(),
		stats.GetPeersUndialableDialedAfterHolepunchConnect(),
		stats.GetPeersDialableOnlyAfterHolepunch(),
		stats.GetPeersDialedAfterHolepunchConnect(),
		stats.GetPeersConnectedDueToHolepunch()), true
}

func printDaemonStatistics(stats *gotdv1.StatisticsReply) {
	// Retain the original aggregate line for scripts and then explain each
	// counter and mounted artifact in operator terms below.
	fmt.Printf("verified downloaded %d B, uploaded %d B; repositories %d, torrents %d, peers %d, announces %d (live %d), tracker_announcing %d\n",
		stats.VerifiedBytesDownloaded, stats.VerifiedBytesUploaded,
		stats.Repositories, stats.Torrents, stats.ActivePeers, stats.Announces, stats.AnnouncesLive, stats.TrackerAnnouncing)
	var snapshots, chunks, other int32
	for _, repo := range stats.ServedRepositories {
		snapshots += repo.SnapshotTorrents
		chunks += repo.ChunkTorrents
		other += repo.OtherTorrents
	}
	fmt.Printf("repositories %d registered, %d serving; mounted %d (snapshots %d, chunks %d, other %d)\n",
		stats.Repositories, stats.Serving, stats.Torrents, snapshots, chunks, other)
	fmt.Printf("DHT announcements %d desired, %d live; tracker announcements: %d torrents\n",
		stats.Announces, stats.AnnouncesLive, stats.TrackerAnnouncing)
	if stats.GetPiecesTotal() > 0 {
		fmt.Printf("pieces %d/%d verified (a piece counts once its hash matched)\n",
			stats.GetPiecesComplete(), stats.GetPiecesTotal())
	}
	if line, ok := punchCountersLine(stats); ok {
		fmt.Print(line)
	}
	if banned := stats.GetBannedPeerIps(); len(banned) > 0 {
		fmt.Printf("banned peers %d: %s (served bytes that failed a piece hash; in memory, cleared on restart)\n",
			len(banned), strings.Join(banned, ", "))
	}
	for _, repo := range stats.ServedRepositories {
		printServedRepository(repo)
	}
}

func printServedRepository(repo *gotdv1.ServedRepositoryStatistics) {
	state := "registered only"
	if repo.MountedTorrents > 0 {
		state = "serving"
	}
	if !repo.Enabled {
		state += ", disabled"
	}
	if repo.Degraded {
		state += ", degraded"
	}
	fmt.Printf("repository %s (%s): %s\n", repo.RepositoryId, repo.Kind, state)
	if repo.Repository != "" {
		fmt.Printf("  publisher %s\n", repo.Repository)
	}
	if len(repo.RepositoryNames) > 0 {
		fmt.Printf("  repositories %v\n", repo.RepositoryNames)
	}
	if repo.Uri != "" {
		fmt.Printf("  source %s\n", repo.Uri)
	}
	fmt.Printf("  mounted %d (snapshots %d, chunks %d, other %d); active peers %d\n",
		repo.MountedTorrents, repo.SnapshotTorrents, repo.ChunkTorrents, repo.OtherTorrents, repo.ActivePeers)
	fmt.Printf("  verified downloaded %d bytes, uploaded %d bytes\n", repo.VerifiedBytesDownloaded, repo.VerifiedBytesUploaded)
	if repo.LastError != "" {
		fmt.Printf("  error %s\n", repo.LastError)
	}
}
