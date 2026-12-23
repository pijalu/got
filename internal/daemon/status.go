// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"os"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/version"
)

func (s *server) Status(ctx context.Context, req *gotdv1.StatusRequest) (*gotdv1.StatusReply, error) {
	running := !s.isStopping()
	registry := &gotdv1.RegistrySummary{}
	jobs := &gotdv1.JobsSummary{}
	if s.jobs != nil {
		active, queued := s.jobs.Counts()
		jobs.Active = int32(active)
		jobs.Queued = int32(queued)
	}
	if s.isStopping() || s.reg == nil {
		registry = nil
		if registry == nil {
			registry = &gotdv1.RegistrySummary{}
		}
	} else {
		records := s.reg.List()
		registry.Repositories = int32(len(records))
		for _, rec := range records {
			if rec.Degraded {
				registry.Degraded++
			}
		}
	}
	listen := "local"
	if s.remoteListen != "" {
		listen = s.remoteListen
	}
	relayEndpoint, relayConnected, relayRegistered := s.engine.RelayState()
	return &gotdv1.StatusReply{
		Running:               running,
		Pid:                   int32(os.Getpid()),
		Version:               version.String(),
		Endpoint:              listen,
		UptimeSeconds:         int64(time.Since(s.start).Seconds()),
		Listen:                listen,
		Registry:              registry,
		Jobs:                  jobs,
		SwarmAddrs:            s.engine.AdvertiseAddrsCached(),
		SwarmBindAddrs:        s.engine.ListenAddrs(),
		RelayEndpoint:         relayEndpoint,
		RelayConnected:        relayConnected,
		RelayRegisteredHashes: int32(relayRegistered),
		RelayRouteConflicts:   int32(s.engine.RelayRouteConflicts()),
		LocalDiscovery:        s.engine.LocalDiscovery(),
		SuperSeeding:          s.engine.SuperSeeding(),
		WebseedListen:         s.webseed.Addr(),
		MetricsListen:         s.metrics.Addr(),
		// The effective posture, read back from the running peer: an operator
		// who never set --encryption still has one, and status says which.
		Encryption:    s.engine.EncryptionPolicy().String(),
		BannedPeerIps: s.engine.BannedPeerIPs(),
		// Torrents carries per-peer detail and piece progress with the same
		// snapshot: "what is seeding and who is connected" is one question.
		Torrents: torrentProgress(s.engine.TorrentViews()),
	}, nil
}
