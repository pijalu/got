// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/pijalu/got/internal/daemon"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// The daemon's bandwidth policy is changed over the control API, not by restarting:
// a seeder on a shared link has to be re-limited while it runs, and a daemon
// serving several repositories has to be able to favour one (issue #131). The flags
// below are the same names the direct-mode commands use for the same caps, so one
// vocabulary covers `got seed --max-upload 500k` and `got daemon limits --max-upload
// 500k`.

// qosFlags wraps the shared limit flags for one command, remembering which of them
// the operator actually named. The distinction matters twice: a set value overrides
// a saved policy, and the detached daemon child has to be re-run with exactly the
// flags the operator gave.
type qosFlags struct {
	limits limitFlags
	named  map[string]bool
}

// qosFlagNames are the flags this type owns. A command's parser carries more than
// these — `daemon start` also sees --foreground and the network flags — so only these
// count as an explicit bandwidth choice.
var qosFlagNames = []string{
	"max-upload", "max-download", "max-peers", "max-total-peers",
	"alt-speed-upload", "alt-speed-download", "alt-speed-start", "alt-speed-end",
}

// registerQoSFlags adds the bandwidth flags to a command's set.
func registerQoSFlags(fs *flag.FlagSet) *qosFlags {
	f := &qosFlags{named: make(map[string]bool)}
	f.limits.register(fs)
	return f
}

// capture records which bandwidth flags were given. It must be called after the set
// is parsed.
func (f *qosFlags) capture(fs *flag.FlagSet) {
	fs.Visit(func(fl *flag.Flag) {
		for _, name := range qosFlagNames {
			if fl.Name == name {
				f.named[fl.Name] = true
				return
			}
		}
	})
}

// explicit reports whether the operator named a cap, by flag or by environment. An
// explicit choice wins over a policy the previous daemon persisted.
func (f *qosFlags) explicit() bool {
	return len(f.named) > 0 || qosEnvPresent()
}

// qosEnvPresent reports whether the environment names any bandwidth setting. The
// daemon child inherits these variables, so an env-only configuration needs no
// argument channel.
func qosEnvPresent() bool {
	for _, name := range []string{
		torrentx.EnvMaxUpload, torrentx.EnvMaxDownload,
		torrentx.EnvMaxPeers, torrentx.EnvMaxTotalPeers,
		torrentx.EnvAltSpeedUpload, torrentx.EnvAltSpeedDownload,
		torrentx.EnvAltSpeedStart, torrentx.EnvAltSpeedEnd,
	} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

// childArgs renders the named flags for the detached daemon child, which re-runs
// this command: a cap that reached only the parent's process would be a cap the
// daemon never served under.
func (f *qosFlags) childArgs() []string {
	values := map[string]string{
		"max-upload":         f.limits.upload,
		"max-download":       f.limits.download,
		"max-peers":          f.limits.peers,
		"max-total-peers":    f.limits.total,
		"alt-speed-upload":   f.limits.altUpload,
		"alt-speed-download": f.limits.altDownload,
		"alt-speed-start":    f.limits.altStart,
		"alt-speed-end":      f.limits.altEnd,
	}
	out := make([]string, 0, len(f.named))
	for _, name := range qosFlagNames {
		if f.named[name] {
			out = append(out, "--"+name+"="+values[name])
		}
	}
	return out
}

// runDaemonLimits shows or changes the running daemon's bandwidth policy.
func runDaemonLimits(args []string) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("daemon limits: %w", err)
		}
	}()
	fs := newFlagSet("daemon limits")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	repository := fs.String("repository", "",
		"apply the caps to this repository instead of the whole daemon")
	qos := registerQoSFlags(fs)
	remote := registerRemoteClientFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	qos.capture(fs)
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	ctx := context.Background()
	c, err := dialDaemon(ctx, settings, remote)
	if err != nil {
		return fmt.Errorf("connect to daemon (is it running? `got daemon start`): %w", err)
	}
	defer func() { _ = c.Close() }()
	if len(qos.named) == 0 {
		return printDaemonLimits(ctx, c, *asJSON)
	}
	return setDaemonLimits(ctx, c, qos, *repository, *asJSON)
}

// printDaemonLimits renders the policy in force.
func printDaemonLimits(ctx context.Context, c *daemon.Client, asJSON bool) error {
	reply, err := c.GetLimits(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reply)
	}
	for _, line := range describeLimitsReply(reply) {
		fmt.Println(line)
	}
	return nil
}

// setDaemonLimits changes the policy without restarting the daemon. A global change
// sends the effective policy with the named caps folded in; a repository change sends
// the current policy untouched plus that repository's caps, because the request is
// authoritative for every field it carries.
func setDaemonLimits(ctx context.Context, c *daemon.Client, qos *qosFlags, repository string, asJSON bool) error {
	current, err := c.GetLimits(ctx)
	if err != nil {
		return err
	}
	req := &gotdv1.SetLimitsRequest{
		Limits:   current.GetLimits(),
		AltSpeed: current.GetAltSpeed(),
	}
	if err := foldIntoRequest(req, qos, repository); err != nil {
		return err
	}
	reply, err := c.SetLimits(ctx, req)
	if err != nil {
		return err
	}
	if reply.GetCode() != daemon.CodeOK() {
		return fmt.Errorf("%s", reply.GetMessage())
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reply)
	}
	for _, line := range describeLimitsReply(reply) {
		fmt.Println(line)
	}
	return nil
}

// foldIntoRequest writes the operator's caps onto a request built from the policy in
// force. A repository-scoped change carries only that repository's caps: the daemon's
// process-wide policy stays exactly what it was.
func foldIntoRequest(req *gotdv1.SetLimitsRequest, qos *qosFlags, repository string) error {
	limits := torrentx.Limits{
		UploadBytesPerSecond:   req.GetLimits().GetMaxUploadBytesPerSecond(),
		DownloadBytesPerSecond: req.GetLimits().GetMaxDownloadBytesPerSecond(),
		PeersPerTorrent:        int(req.GetLimits().GetMaxPeersPerTorrent()),
		TotalPeers:             int(req.GetLimits().GetMaxTotalPeers()),
		AltSpeed: torrentx.AltSpeedWindow{
			Start:                  req.GetAltSpeed().GetStart(),
			End:                    req.GetAltSpeed().GetEnd(),
			UploadBytesPerSecond:   req.GetAltSpeed().GetMaxUploadBytesPerSecond(),
			DownloadBytesPerSecond: req.GetAltSpeed().GetMaxDownloadBytesPerSecond(),
		},
	}
	if err := qos.limits.applyOnto(&limits); err != nil {
		return err
	}
	if err := limits.Validate(); err != nil {
		return err
	}
	if repository != "" {
		req.RepositoryLimits = append(req.RepositoryLimits, &gotdv1.RepositoryLimits{
			RepositoryId: repository,
			Limits: &gotdv1.BandwidthLimits{
				MaxUploadBytesPerSecond:   limits.UploadBytesPerSecond,
				MaxDownloadBytesPerSecond: limits.DownloadBytesPerSecond,
			},
		})
		// A repository cap is its own budgets; the process-wide policy is echoed
		// back exactly as it was read.
		return nil
	}
	req.Limits = &gotdv1.BandwidthLimits{
		MaxUploadBytesPerSecond:   limits.UploadBytesPerSecond,
		MaxDownloadBytesPerSecond: limits.DownloadBytesPerSecond,
		MaxPeersPerTorrent:        int32(limits.PeersPerTorrent),
		MaxTotalPeers:             int32(limits.TotalPeers),
	}
	req.AltSpeed = &gotdv1.AltSpeedWindow{
		Start:                     limits.AltSpeed.Start,
		End:                       limits.AltSpeed.End,
		MaxUploadBytesPerSecond:   limits.AltSpeed.UploadBytesPerSecond,
		MaxDownloadBytesPerSecond: limits.AltSpeed.DownloadBytesPerSecond,
	}
	return nil
}

// describeLimitsReply renders a policy in force for a human reader: the configured
// caps, what is in force right now when the alt-speed window makes them differ, the
// schedule, and each repository's own caps.
func describeLimitsReply(reply *gotdv1.LimitsReply) []string {
	lines := []string{"limits: " + describeBandwidthLimits(reply.GetLimits())}
	if effective := describeBandwidthLimits(reply.GetEffectiveLimits()); effective != describeBandwidthLimits(reply.GetLimits()) {
		lines = append(lines, "in force: "+effective)
	}
	if window := describeAltSpeed(reply.GetAltSpeed(), reply.GetAltSpeedActive()); window != "" {
		lines = append(lines, window)
	}
	for _, entry := range reply.GetRepositoryLimits() {
		lines = append(lines, fmt.Sprintf("repository %s: %s",
			entry.GetRepositoryId(), describeBandwidthLimits(entry.GetLimits())))
	}
	return lines
}

// describeBandwidthLimits renders one limit set.
func describeBandwidthLimits(bandwidth *gotdv1.BandwidthLimits) string {
	limits := torrentx.Limits{
		UploadBytesPerSecond:   bandwidth.GetMaxUploadBytesPerSecond(),
		DownloadBytesPerSecond: bandwidth.GetMaxDownloadBytesPerSecond(),
		PeersPerTorrent:        int(bandwidth.GetMaxPeersPerTorrent()),
		TotalPeers:             int(bandwidth.GetMaxTotalPeers()),
	}
	return limits.String()
}

// describeAltSpeed renders the reduced-cap window with the state it is in, so a slow
// seeder can be told from a capped one.
func describeAltSpeed(window *gotdv1.AltSpeedWindow, active bool) string {
	if window.GetStart() == "" && window.GetEnd() == "" {
		return ""
	}
	state := "inactive"
	if active {
		state = "in force now"
	}
	rendered := torrentx.AltSpeedWindow{
		Start:                  window.GetStart(),
		End:                    window.GetEnd(),
		UploadBytesPerSecond:   window.GetMaxUploadBytesPerSecond(),
		DownloadBytesPerSecond: window.GetMaxDownloadBytesPerSecond(),
	}
	return fmt.Sprintf("%s (%s)", rendered, state)
}
