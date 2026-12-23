// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file owns the daemon's bandwidth policy (issue #131). It is a sibling of the
// network policy, not a part of it: the swarm policy says who this daemon talks to,
// this one says how fast. A daemon that seeds several repositories for a shared link
// needs the caps to be changeable without a restart, ownable per repository, and
// able to fall back to a reduced schedule at night — none of which a flag read once
// at startup can do.
//
// The policy value itself is torrentx.Limits: the caps, the peer budget, and the
// alt-speed window are one thing, so the daemon persists, reports, and applies the
// same type the peer reads. A second policy struct here would be a second place for
// the meaning of a cap to drift.

package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pijalu/got/internal/artifact"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// Environment variables that configure the daemon's bandwidth policy. The daemon
// resolves the process environment itself (the detached child keeps these variables),
// so an env-only configuration needs no argument channel. They are the same variables
// the direct-mode commands read, so a service unit that sets them once configures both
// modes.
const (
	// EnvMaxUpload caps what the daemon's swarm peer sends.
	EnvMaxUpload = torrentx.EnvMaxUpload
	// EnvMaxDownload caps what it receives.
	EnvMaxDownload = torrentx.EnvMaxDownload
	// EnvMaxPeersPerTorrent caps established connections for one torrent.
	EnvMaxPeersPerTorrent = torrentx.EnvMaxPeers
	// EnvMaxTotalPeers caps established connections for the whole client.
	EnvMaxTotalPeers = torrentx.EnvMaxTotalPeers
	// EnvAltSpeedUp, EnvAltSpeedDown, EnvAltSpeedStart and EnvAltSpeedEnd describe
	// the reduced-cap window: the two caps and the local times it covers.
	EnvAltSpeedUp    = torrentx.EnvAltSpeedUpload
	EnvAltSpeedDown  = torrentx.EnvAltSpeedDownload
	EnvAltSpeedStart = torrentx.EnvAltSpeedStart
	EnvAltSpeedEnd   = torrentx.EnvAltSpeedEnd
)

// ErrBadQoSPolicy reports a bandwidth policy the daemon refuses: a usage error,
// never a half-started daemon and never a silently ignored cap.
var ErrBadQoSPolicy = errors.New("invalid daemon bandwidth policy")

// QoSFromEnv reads the bandwidth policy the environment names explicitly. A
// malformed value is refused with the variable named: an operator who set a cap
// believes it is in force. The variables are the ones the direct-mode commands read
// (torrentx.LimitsFromEnv), so a service unit configures both modes at once.
func QoSFromEnv() (torrentx.Limits, error) {
	limits, err := torrentx.LimitsFromEnv()
	if err != nil {
		return torrentx.Limits{}, fmt.Errorf("%w: %v", ErrBadQoSPolicy, err)
	}
	return limits, nil
}

// WithQoS pins the bandwidth policy the daemon seeds under. The CLI resolves the
// operator's flags and environment into one value and passes it here; the zero value
// keeps the unlimited engine a daemon with no QoS configuration runs.
func WithQoS(limits torrentx.Limits) ServeOption {
	return func(o *serveOpts) { o.qos = limits }
}

// QoS reports the bandwidth policy configured for this daemon.
func (s *server) QoS() torrentx.Limits {
	s.qosMu.Lock()
	defer s.qosMu.Unlock()
	return s.qos
}

// applyQoS installs a policy on the running engine: the caps reach the limiters the
// client is reading now, and the alt-speed window is re-armed. It is the one place a
// policy becomes effective, so a start and a control call cannot diverge.
func (s *server) applyQoS(limits torrentx.Limits) error {
	if err := limits.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrBadQoSPolicy, err)
	}
	if err := s.engine.SetLimits(limits); err != nil {
		return fmt.Errorf("%w: %v", ErrBadQoSPolicy, err)
	}
	s.qosMu.Lock()
	s.qos = limits
	s.qosMu.Unlock()
	return nil
}

// GetLimits reports the bandwidth policy in force: what the operator configured,
// what the peer is running under right now (they differ while the alt-speed window
// is open), and each repository's own caps.
func (s *server) GetLimits(ctx context.Context, req *gotdv1.GetLimitsRequest) (*gotdv1.LimitsReply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_OK, ""), nil
}

// SetLimits replaces the bandwidth policy without restarting the daemon: the caps
// reach the limiters the client is reading now, the alt-speed window is re-armed,
// and every named repository's caps are written to its registry record and installed
// on the torrents it owns.
func (s *server) SetLimits(ctx context.Context, req *gotdv1.SetLimitsRequest) (*gotdv1.LimitsReply, error) {
	if err := requireAdminForRemote(ctx, gotdv1.Daemon_SetLimits_FullMethodName); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkVersion(req.GetHeader()); err != nil {
		return nil, err
	}
	limits := limitsFromProto(req.GetLimits(), req.GetAltSpeed())
	if err := limits.Validate(); err != nil {
		return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error()), nil
	}
	// Every named repository is validated before anything is applied: a request
	// naming one unknown record must not leave the process half re-limited.
	for _, entry := range req.GetRepositoryLimits() {
		if !s.knowsRepository(entry.GetRepositoryId()) {
			return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_NOT_FOUND,
				fmt.Sprintf("repository %s is not registered", entry.GetRepositoryId())), nil
		}
	}
	if err := s.applyQoS(limits); err != nil {
		return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error()), nil
	}
	if code, message := s.applyRepositoryLimits(req.GetRepositoryLimits()); code != gotdv1.ErrorCode_ERROR_CODE_OK {
		return s.limitsReply(code, message), nil
	}
	if err := s.persist(); err != nil {
		return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_INTERNAL, err.Error()), nil
	}
	return s.limitsReply(gotdv1.ErrorCode_ERROR_CODE_OK, ""), nil
}

// knowsRepository reports whether one repository is registered. A daemon that has no
// registry open yet knows none, which is the answer a repository-scoped request has to
// hear rather than a crash.
func (s *server) knowsRepository(id string) bool {
	if s.reg == nil || id == "" {
		return false
	}
	_, ok := s.reg.Get(id)
	return ok
}

// applyRepositoryLimits writes each named repository's caps to its record and installs
// them on the torrents it owns. It reports the first refusal as a stable code.
func (s *server) applyRepositoryLimits(entries []*gotdv1.RepositoryLimits) (gotdv1.ErrorCode, string) {
	for _, entry := range entries {
		id := entry.GetRepositoryId()
		upload, download := entry.GetLimits().GetMaxUploadBytesPerSecond(), entry.GetLimits().GetMaxDownloadBytesPerSecond()
		if err := s.reg.SetLimits(id, upload, download); err != nil {
			return protoCode(err), err.Error()
		}
		if err := s.engine.SetRepositoryCap(id, upload, download); err != nil {
			return gotdv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error()
		}
		s.assignRepositoryTorrents(id)
	}
	return gotdv1.ErrorCode_ERROR_CODE_OK, ""
}

// limitsFromProto reads one bandwidth policy out of a control request.
func limitsFromProto(bandwidth *gotdv1.BandwidthLimits, alt *gotdv1.AltSpeedWindow) torrentx.Limits {
	return torrentx.Limits{
		UploadBytesPerSecond:   bandwidth.GetMaxUploadBytesPerSecond(),
		DownloadBytesPerSecond: bandwidth.GetMaxDownloadBytesPerSecond(),
		PeersPerTorrent:        int(bandwidth.GetMaxPeersPerTorrent()),
		TotalPeers:             int(bandwidth.GetMaxTotalPeers()),
		AltSpeed: torrentx.AltSpeedWindow{
			Start:                  alt.GetStart(),
			End:                    alt.GetEnd(),
			UploadBytesPerSecond:   alt.GetMaxUploadBytesPerSecond(),
			DownloadBytesPerSecond: alt.GetMaxDownloadBytesPerSecond(),
		},
	}
}

// limitsReply renders the policy in force. It is one function because a status read
// and a cap change have to answer the same question the same way.
func (s *server) limitsReply(code gotdv1.ErrorCode, message string) *gotdv1.LimitsReply {
	configured := s.QoS()
	effective := s.engine.EffectiveLimits()
	reply := &gotdv1.LimitsReply{
		Code:            code,
		Message:         message,
		Limits:          protoBandwidthLimits(configured),
		EffectiveLimits: protoBandwidthLimits(effective),
		AltSpeed: &gotdv1.AltSpeedWindow{
			Start:                     configured.AltSpeed.Start,
			End:                       configured.AltSpeed.End,
			MaxUploadBytesPerSecond:   configured.AltSpeed.UploadBytesPerSecond,
			MaxDownloadBytesPerSecond: configured.AltSpeed.DownloadBytesPerSecond,
		},
		AltSpeedActive: s.engine.AltSpeedActive(),
	}
	if s.reg == nil {
		return reply
	}
	for _, rec := range s.reg.List() {
		if rec.MaxUploadBytesPerSecond == 0 && rec.MaxDownloadBytesPerSecond == 0 {
			continue
		}
		reply.RepositoryLimits = append(reply.RepositoryLimits, &gotdv1.RepositoryLimits{
			RepositoryId: rec.ID,
			Limits: &gotdv1.BandwidthLimits{
				MaxUploadBytesPerSecond:   rec.MaxUploadBytesPerSecond,
				MaxDownloadBytesPerSecond: rec.MaxDownloadBytesPerSecond,
			},
		})
	}
	return reply
}

// protoBandwidthLimits renders one limit set for the control protocol.
func protoBandwidthLimits(limits torrentx.Limits) *gotdv1.BandwidthLimits {
	return &gotdv1.BandwidthLimits{
		MaxUploadBytesPerSecond:   limits.UploadBytesPerSecond,
		MaxDownloadBytesPerSecond: limits.DownloadBytesPerSecond,
		MaxPeersPerTorrent:        int32(limits.PeersPerTorrent),
		MaxTotalPeers:             int32(limits.TotalPeers),
	}
}

// assignRepositoryTorrents hands every torrent a record owns the repository's cap.
// Ownership is the seed record: a torrent the daemon recovered for this record is
// the one the cap applies to, whether the record was registered before the cap or
// after it.
func (s *server) assignRepositoryTorrents(id string) {
	s.seedMu.Lock()
	metainfos := append([][]byte(nil), s.seeds[id]...)
	s.seedMu.Unlock()
	for _, raw := range metainfos {
		info, err := artifact.ParseAuthored(raw)
		if err != nil {
			continue
		}
		s.engine.AssignRepository(info.InfoHash, id)
	}
}

// ResolveQoS resolves the bandwidth policy one daemon start serves. An explicit
// policy (flags or environment) wins; otherwise the policy the last daemon was
// re-limited to is reloaded from daemon.json, and a state root with no recorded
// policy starts unlimited. This is the precedence the network policy already uses, so
// a daemon re-limited over the control API comes back re-limited after a restart.
func ResolveQoS(root string, explicit bool, limits torrentx.Limits) (torrentx.Limits, error) {
	if explicit {
		return limits, nil
	}
	cfg, err := LoadConfig(root)
	if errors.Is(err, ErrNoState) {
		return limits, nil
	}
	if err != nil {
		return torrentx.Limits{}, fmt.Errorf("read saved bandwidth policy: %w", err)
	}
	if cfg.QoS == nil {
		return limits, nil
	}
	return *cfg.QoS, nil
}

// CheckQoSMatch refuses a `daemon start` whose bandwidth policy disagrees with the
// daemon already running. An absent state file matches anything: nothing is running.
func CheckQoSMatch(root string, limits torrentx.Limits) error {
	cfg, err := LoadConfig(root)
	if errors.Is(err, ErrNoState) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read running daemon configuration: %w", err)
	}
	running := torrentx.Limits{}
	if cfg.QoS != nil {
		running = *cfg.QoS
	}
	if running == limits {
		return nil
	}
	return fmt.Errorf(
		"running daemon seeds under %s but this start requests %s; change the caps with 'got daemon limits' or restart it with 'got daemon stop'",
		running, limits)
}
