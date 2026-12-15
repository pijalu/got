// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// TestQoSFromEnvReadsTheCaps is the environment half of the daemon's bandwidth policy:
// a service unit that exports the caps once configures the daemon without passing a
// flag, and a malformed value is refused rather than silently read as "unlimited".
func TestQoSFromEnvReadsTheCaps(t *testing.T) {
	envTest(t,
		"GOT_MAX_UPLOAD=500k", "GOT_MAX_DOWNLOAD=2M",
		"GOT_MAX_PEERS=8", "GOT_MAX_TOTAL_PEERS=40",
		"GOT_ALT_SPEED_UPLOAD=64k", "GOT_ALT_SPEED_DOWNLOAD=128k",
		"GOT_ALT_SPEED_START=22:00", "GOT_ALT_SPEED_END=06:00")
	limits, err := QoSFromEnv()
	if err != nil {
		t.Fatalf("QoSFromEnv: %v", err)
	}
	if limits.UploadBytesPerSecond != 500<<10 || limits.DownloadBytesPerSecond != 2<<20 {
		t.Fatalf("caps from the environment are %+v, want 500k/2M", limits)
	}
	if limits.PeersPerTorrent != 8 || limits.TotalPeers != 40 {
		t.Fatalf("peer budget from the environment is %+v, want 8 per torrent / 40 total", limits)
	}
	window := limits.AltSpeed
	if window.Start != "22:00" || window.End != "06:00" ||
		window.UploadBytesPerSecond != 64<<10 || window.DownloadBytesPerSecond != 128<<10 {
		t.Fatalf("alt-speed window from the environment is %+v", window)
	}

	// A window nobody can read is refused, and so is a cap that is not a rate.
	envTest(t, "GOT_ALT_SPEED_START=dawn")
	if _, err := QoSFromEnv(); err == nil {
		t.Fatal("a malformed alt-speed start was accepted")
	}
	envTest(t, "GOT_ALT_SPEED_START=22:00", "GOT_MAX_UPLOAD=lots")
	if _, err := QoSFromEnv(); err == nil {
		t.Fatal("a malformed cap was accepted")
	}
}

// TestResolveQoSSavedPolicyWinsOnlyWhenNothingWasNamed pins the precedence: a daemon
// re-limited over the control API comes back re-limited after a restart, while an
// explicit flag or environment overrides what was saved.
func TestResolveQoSSavedPolicyWinsOnlyWhenNothingWasNamed(t *testing.T) {
	root := t.TempDir()
	saved := torrentx.Limits{
		UploadBytesPerSecond: 500 << 10,
		AltSpeed: torrentx.AltSpeedWindow{
			Start: "22:00", End: "06:00", UploadBytesPerSecond: 64 << 10,
		},
	}
	if err := SaveConfig(root, &Config{Format: FormatVersion, QoS: &saved}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	reloaded, err := ResolveQoS(root, false, torrentx.Limits{})
	if err != nil {
		t.Fatalf("ResolveQoS: %v", err)
	}
	if reloaded != saved {
		t.Fatalf("a restart reloaded %+v, want the saved %+v", reloaded, saved)
	}
	explicit := torrentx.Limits{UploadBytesPerSecond: 32 << 10}
	overridden, err := ResolveQoS(root, true, explicit)
	if err != nil {
		t.Fatalf("ResolveQoS explicit: %v", err)
	}
	if overridden != explicit {
		t.Fatalf("an explicit policy resolved to %+v, want %+v", overridden, explicit)
	}
	bare, err := ResolveQoS(t.TempDir(), false, torrentx.Limits{})
	if err != nil {
		t.Fatalf("ResolveQoS on a fresh root: %v", err)
	}
	if !bare.Unlimited() {
		t.Fatalf("a fresh state root resolved to %+v, want unlimited", bare)
	}
}

// TestCheckQoSMatchRefusesADisagreement is what a second `daemon start` reads: a start
// that requests a different cap than the daemon in force is refused with both spelled
// out, never silently ignored.
func TestCheckQoSMatchRefusesADisagreement(t *testing.T) {
	root := t.TempDir()
	if err := CheckQoSMatch(root, torrentx.Limits{UploadBytesPerSecond: 1 << 20}); err != nil {
		t.Fatalf("a root with no state matched nothing: %v", err)
	}
	running := torrentx.Limits{UploadBytesPerSecond: 500 << 10}
	if err := SaveConfig(root, &Config{Format: FormatVersion, QoS: &running}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	if err := CheckQoSMatch(root, running); err != nil {
		t.Fatalf("the same policy was refused: %v", err)
	}
	err := CheckQoSMatch(root, torrentx.Limits{UploadBytesPerSecond: 2 << 20})
	if err == nil {
		t.Fatal("a start asking for a different cap was accepted")
	}
	if !strings.Contains(err.Error(), "daemon limits") {
		t.Fatalf("the refusal does not name the way to change the cap: %v", err)
	}
}

// TestSetLimitsReLimitsTheRunningDaemon is the runtime half over the control API: a
// call changes the caps the running peer is using, reports them back as in force, and
// persists them so a restart serves the same policy.
func TestSetLimitsReLimitsTheRunningDaemon(t *testing.T) {
	root := t.TempDir()
	srv := newQoSServer(t, root, torrentx.Limits{UploadBytesPerSecond: 1 << 20, DownloadBytesPerSecond: 2 << 20})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if got := srv.engine.EffectiveLimits().UploadBytesPerSecond; got != 1<<20 {
		t.Fatalf("the daemon started under %d B/s, want 1M", got)
	}
	reply, err := srv.SetLimits(ctx, reLimitRequest())
	if err != nil {
		t.Fatalf("SetLimits: %v", err)
	}
	if reply.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("SetLimits refused a valid policy: %s", reply.GetMessage())
	}
	assertReLimited(t, srv, reply)
	assertSavedPolicy(t, root)
}

// newQoSServer starts an in-process daemon under the given bandwidth policy, with an
// engine that really holds the limiters the assertions read.
func newQoSServer(t *testing.T, root string, qos torrentx.Limits) *server {
	t.Helper()
	srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")),
		WithNetworkPolicy(LoopbackPolicy()), WithQoS(qos))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.engine.Close() })
	return srv
}

// reLimitRequest is the policy the runtime tests set: every cap moves, and the
// alt-speed window opens around the current instant so the reduced caps are the ones in
// force while the configured ones stay what the operator asked for.
func reLimitRequest() *gotdv1.SetLimitsRequest {
	window := windowAroundNow()
	return &gotdv1.SetLimitsRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion},
		Limits: &gotdv1.BandwidthLimits{
			MaxUploadBytesPerSecond:   64 << 10,
			MaxDownloadBytesPerSecond: 128 << 10,
			MaxTotalPeers:             20,
		},
		AltSpeed: &gotdv1.AltSpeedWindow{
			Start:                     window.Start,
			End:                       window.End,
			MaxUploadBytesPerSecond:   8 << 10,
			MaxDownloadBytesPerSecond: 16 << 10,
		},
	}
}

// assertReLimited checks the reply and the engine agree on the policy just set: the
// configured caps stay what the operator asked for, the caps in force are the window's
// while it covers now, and the peer really holds the peer budget.
func assertReLimited(t *testing.T, srv *server, reply *gotdv1.LimitsReply) {
	t.Helper()
	if reply.GetLimits().GetMaxUploadBytesPerSecond() != 64<<10 {
		t.Fatalf("configured upload = %d, want 64k", reply.GetLimits().GetMaxUploadBytesPerSecond())
	}
	if reply.GetEffectiveLimits().GetMaxUploadBytesPerSecond() != 8<<10 {
		t.Fatalf("upload in force = %d, want the window's 8k", reply.GetEffectiveLimits().GetMaxUploadBytesPerSecond())
	}
	if !reply.GetAltSpeedActive() {
		t.Fatal("a window covering the current time reports inactive")
	}
	effective := srv.engine.EffectiveLimits()
	if effective.DownloadBytesPerSecond != 16<<10 {
		t.Fatalf("the engine is downloading at %d B/s, want the window's 16k", effective.DownloadBytesPerSecond)
	}
	if effective.TotalPeers != 20 {
		t.Fatalf("the engine holds a peer budget of %d, want 20", effective.TotalPeers)
	}
}

// assertSavedPolicy checks the change was persisted: a restart must serve the same
// policy, not the one the daemon was first started with.
func assertSavedPolicy(t *testing.T, root string) {
	t.Helper()
	cfg, err := LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig after SetLimits: %v", err)
	}
	if cfg.QoS == nil || cfg.QoS.UploadBytesPerSecond != 64<<10 || cfg.QoS.TotalPeers != 20 {
		t.Fatalf("daemon.json carries %+v, want the policy just set", cfg.QoS)
	}
	if !cfg.QoS.AltSpeed.Enabled() {
		t.Fatalf("daemon.json lost the alt-speed window: %+v", cfg.QoS)
	}
}

// TestSetLimitsRefusesAnUnknownRepository proves a repository-scoped request is
// validated before anything is applied: a call naming a record that does not exist
// must not leave the daemon half re-limited.
func TestSetLimitsRefusesAnUnknownRepository(t *testing.T) {
	root := t.TempDir()
	started := torrentx.Limits{UploadBytesPerSecond: 1 << 20}
	srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")),
		WithNetworkPolicy(LoopbackPolicy()), WithQoS(started))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.engine.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	reply, err := srv.SetLimits(ctx, &gotdv1.SetLimitsRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion},
		Limits: &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: 64 << 10},
		RepositoryLimits: []*gotdv1.RepositoryLimits{{
			RepositoryId: "beacon-does-not-exist",
			Limits:       &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: 8 << 10},
		}},
	})
	if err != nil {
		t.Fatalf("SetLimits: %v", err)
	}
	if reply.GetCode() != gotdv1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("an unknown repository was answered with %v, want NOT_FOUND", reply.GetCode())
	}
	if got := srv.engine.EffectiveLimits().UploadBytesPerSecond; got != 1<<20 {
		t.Fatalf("the refused call still re-limited the daemon to %d B/s", got)
	}
	if got := srv.QoS().UploadBytesPerSecond; got != 1<<20 {
		t.Fatalf("the refused call still changed the policy to %d B/s", got)
	}
}

// TestRepositoryCapIsRecordedAndInstalled is the per-repository half: the cap lands on
// the registry record (so a restart remembers it) and on the engine's peer (so the
// torrents the repository owns are the ones bounded).
func TestRepositoryCapIsRecordedAndInstalled(t *testing.T) {
	root := t.TempDir()
	srv, recID := newQoSServerWithRepository(t, root)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	reply, err := srv.SetLimits(ctx, repositoryCapRequest(recID, 32<<10, 64<<10))
	if err != nil {
		t.Fatalf("SetLimits: %v", err)
	}
	if reply.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("SetLimits refused a known repository: %s", reply.GetMessage())
	}
	stored, ok := srv.reg.Get(recID)
	if !ok {
		t.Fatalf("the repository %s vanished from the registry", recID)
	}
	if stored.MaxUploadBytesPerSecond != 32<<10 || stored.MaxDownloadBytesPerSecond != 64<<10 {
		t.Fatalf("the registry record carries %d/%d B/s, want 32k/64k",
			stored.MaxUploadBytesPerSecond, stored.MaxDownloadBytesPerSecond)
	}
	if upload, download := srv.engine.RepositoryCap(recID); upload != 32<<10 || download != 64<<10 {
		t.Fatalf("the engine holds %d/%d B/s for the repository, want 32k/64k", upload, download)
	}
	// The reply reports the repository caps, so an operator can see them without
	// walking the registry.
	if len(reply.GetRepositoryLimits()) != 1 ||
		reply.GetRepositoryLimits()[0].GetLimits().GetMaxUploadBytesPerSecond() != 32<<10 {
		t.Fatalf("the reply carries %+v, want the repository's cap", reply.GetRepositoryLimits())
	}
}

// TestRepositoryCapCanBeCleared proves an empty cap hands the repository back to the
// daemon's process-wide caps instead of leaving the old cap charging.
func TestRepositoryCapCanBeCleared(t *testing.T) {
	root := t.TempDir()
	srv, recID := newQoSServerWithRepository(t, root)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if reply, err := srv.SetLimits(ctx, repositoryCapRequest(recID, 32<<10, 64<<10)); err != nil ||
		reply.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("SetLimits (cap): err=%v code=%v", err, reply.GetCode())
	}
	cleared, err := srv.SetLimits(ctx, repositoryCapRequest(recID, 0, 0))
	if err != nil {
		t.Fatalf("SetLimits (clear): %v", err)
	}
	if cleared.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("clearing a repository cap was refused: %s", cleared.GetMessage())
	}
	if upload, download := srv.engine.RepositoryCap(recID); upload != 0 || download != 0 {
		t.Fatalf("the engine still holds %d/%d B/s after the cap was cleared", upload, download)
	}
	stored, ok := srv.reg.Get(recID)
	if !ok || stored.MaxUploadBytesPerSecond != 0 || stored.MaxDownloadBytesPerSecond != 0 {
		t.Fatalf("the registry record still carries %+v after the cap was cleared", stored)
	}
}

// newQoSServerWithRepository starts an in-process daemon and registers one publisher
// record, returning both. A publisher record is enough to exercise the wiring: a cap is
// about the record's identity, not about how the repository was staged.
func newQoSServerWithRepository(t *testing.T, root string) (*server, string) {
	t.Helper()
	srv := newQoSServer(t, root, torrentx.Limits{})
	reg, err := OpenRegistry(NewLayout(root).Registry)
	if err != nil {
		t.Fatalf("OpenRegistry: %v", err)
	}
	srv.reg = reg
	rec, err := reg.AddPath(publisherFixture(t, root, "repo", "demo"))
	if err != nil {
		t.Fatalf("AddPath: %v", err)
	}
	return srv, rec.ID
}

// repositoryCapRequest builds a policy that keeps the process-wide cap and gives one
// repository the caps asked for.
func repositoryCapRequest(id string, upload, download int64) *gotdv1.SetLimitsRequest {
	return &gotdv1.SetLimitsRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion},
		Limits: &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: 1 << 20},
		RepositoryLimits: []*gotdv1.RepositoryLimits{{
			RepositoryId: id,
			Limits: &gotdv1.BandwidthLimits{
				MaxUploadBytesPerSecond:   upload,
				MaxDownloadBytesPerSecond: download,
			},
		}},
	}
}

// TestRegistrySetLimitsWritesThrough proves the record's caps survive a reload and that
// an unknown record is refused instead of silently dropped.
func TestRegistrySetLimitsWritesThrough(t *testing.T) {
	root := t.TempDir()
	gitDir := publisherFixture(t, root, "repo", "demo")
	reg, err := OpenRegistry(NewLayout(root).Registry)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := reg.AddPath(gitDir)
	if err != nil {
		t.Fatalf("AddPath: %v", err)
	}
	if err := reg.SetLimits(rec.ID, 256<<10, 512<<10); err != nil {
		t.Fatalf("SetLimits: %v", err)
	}
	reopened, err := OpenRegistry(NewLayout(root).Registry)
	if err != nil {
		t.Fatal(err)
	}
	stored, ok := reopened.Get(rec.ID)
	if !ok {
		t.Fatalf("the record vanished: %s", rec.ID)
	}
	if stored.MaxUploadBytesPerSecond != 256<<10 || stored.MaxDownloadBytesPerSecond != 512<<10 {
		t.Fatalf("reloaded caps are %d/%d B/s, want 256k/512k",
			stored.MaxUploadBytesPerSecond, stored.MaxDownloadBytesPerSecond)
	}
	if err := reg.SetLimits("no-such-repository", 1, 1); err == nil {
		t.Fatal("SetLimits accepted an unknown repository")
	}
	if err := reg.SetLimits(rec.ID, -1, 0); err == nil {
		t.Fatal("SetLimits accepted a negative cap")
	}
}

// windowAroundNow builds an alt-speed window that covers the current instant, so a test
// can exercise the reduced caps without waiting for a schedule boundary.
func windowAroundNow() torrentx.AltSpeedWindow {
	now := time.Now()
	return torrentx.AltSpeedWindow{
		Start:                  clockString(now.Add(-time.Hour)),
		End:                    clockString(now.Add(2 * time.Hour)),
		UploadBytesPerSecond:   8 << 10,
		DownloadBytesPerSecond: 16 << 10,
	}
}

// clockString renders an instant on the local clock as the "HH:MM" a window speaks.
func clockString(when time.Time) string {
	return torrentx.FormatClock(when.Hour()*60 + when.Minute())
}
