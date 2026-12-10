// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"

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
			"served_repositories":     stats.ServedRepositories,
		}
	}
	return map[string]any{
		"verified_bytes_downloaded": stats.VerifiedBytesDownloaded,
		"verified_bytes_uploaded":   stats.VerifiedBytesUploaded,
		"repositories":              stats.Repositories,
		"serving":                   stats.Serving,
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
	}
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
