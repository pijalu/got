// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/packed"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/source"
	"github.com/pijalu/got/internal/torrentx"
)

// pullFlags holds either one selected remote or an explicit locator. With no
// positional remote or locator, the clone's origin remains the default.
type pullFlags struct {
	repo       string
	remote     string
	loc        locators
	follow     bool
	merge      bool
	allowStale bool
	timeout    time.Duration
	discovery  dhtFlags
	trackers   trackerFlags
	webseeds   webseedFlags
	daemon     daemonFlags
	encryption encryptionFlags
	// resolved is the posture this pull runs under: the flag, then
	// GOT_ENCRYPTION, then the default, resolved once before any dial.
	resolved torrentx.EncryptionPolicy
}

// runPull brings an existing clone up to the newest published snapshot.
//
// This is the missing half of `got clone`: cloning into a directory that already
// holds a repository fails (canonical git refuses it too), so an update needs its
// own verb — and it has to work with no `git` binary on PATH, because a clone made
// by got must stay usable without one.
func runPull(args []string) error {
	fs := newFlagSet("pull")
	var opts pullFlags
	fs.StringVar(&opts.repo, "repo", ".", "path inside the working copy to update")
	opts.loc.register(fs)
	fs.BoolVar(&opts.follow, "follow", false,
		"follow the newest publication of the selected remote instead of the one it pins")
	fs.BoolVar(&opts.merge, "merge", false,
		"merge the snapshot into a diverged branch instead of refusing it (a merge commit the next publish distributes)")
	fs.BoolVar(&opts.allowStale, "allow-stale", false,
		"use the last verified cached snapshot on beacon sequence rollback (never bypasses integrity checks)")
	fs.DurationVar(&opts.timeout, "timeout", 0, "inactivity window for discovery and transfer (default 5m)")
	opts.discovery.register(fs, false)
	opts.trackers.register(fs)
	opts.webseeds.register(fs)
	opts.daemon.register(fs)
	opts.encryption.register(fs)
	if err := parsePullFlags(fs, args, &opts); err != nil {
		return err
	}
	// The daemon policy validates before the update starts: a bypass with a
	// remote endpoint is a usage error, and a remote endpoint never pulls
	// through a local fork.
	daemonSettings, err := opts.daemon.settings()
	if err != nil {
		return err
	}
	if err := applyDiscoveryFlags(&opts.discovery); err != nil {
		return err
	}
	if err := opts.trackers.applyEnv(); err != nil {
		return fmt.Errorf("apply tracker flags: %w", err)
	}
	if err := opts.webseeds.validate(); err != nil {
		return err
	}
	// The flag wins when given; otherwise GOT_FETCH_TIMEOUT names the bound,
	// so one variable covers both this command and the remote helper.
	if opts.timeout == 0 {
		opts.timeout = fetch.TimeoutFromEnv(0)
	}
	repo, err := gitlocal.Open(opts.repo)
	if err != nil {
		return err
	}
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return err
	}
	locator, remote, err := pullLocator(repo, &opts)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// An ordinary Git URL carries no beacon: canonical Git fetches it with the
	// remote's own refspec, and only the tag mirror is got's addition. An
	// explicit locator flag always keeps the beacon path.
	if opts.loc.count() == 0 && plainGitURL(locator) {
		return pullFromGitURL(ctx, repo, remote, opts.merge)
	}
	return pullFromBeacon(ctx, repo, &opts, locator, remote, cacheRoot, daemonSettings)
}

// pullFromBeacon is the beacon path of a pull: resolve the locator, transfer
// the missing chunks, synchronize the selected remote's refs, integrate the
// checked-out branch, and hand the verified artifacts to the daemon.
func pullFromBeacon(ctx context.Context, repo *gitlocal.Repo, opts *pullFlags, locator, remote, cacheRoot string, daemonSettings daemon.Settings) error {
	locator = followLocator(locator, opts.follow)
	src, err := source.For(locator, cacheRoot, opts.timeout, warn)
	if err != nil {
		return err
	}
	defer fetch.CloseSource(src)
	webseeds, err := pullWebseeds(opts)
	if err != nil {
		return err
	}
	result, err := fetch.Fetch(ctx, fetch.Options{
		CacheDir: cacheRoot,
		Source:   src,
		Peers:    pullPeers(opts, locator),
		Webseeds: webseeds,
		Timeout:  opts.timeout,
		Warn:     warn,
		// The pull joins the swarm under the posture this command resolved.
		Encryption: opts.resolved,
		AllowStale: opts.allowStale,
	})
	if err != nil {
		return err
	}
	defer result.Close()
	applied, err := applyMirror(ctx, result.MirrorDir, repo.Path(), remote, opts.merge)
	if err != nil {
		return err
	}
	reportPull(applied)
	reportPinnedOrigin(applied, locator, result.Snapshot, remote)
	// The pulled artifacts are verified cache content now: the daemon takes
	// over the persistent seeding the in-process peer cannot keep doing, under
	// the posture this pull ran with.
	network := daemon.OverridesFromEnv()
	encryptionOverride(&network, opts.encryption)
	registerWithDaemon(daemonSettings, cacheRoot, "pull", network)
	return nil
}

// followLocator applies the follow marker: a locator that pins one publication is
// asked for its repository's newest publication first, with the pin as fallback. An
// explicit --follow also covers a locator the user pasted, so nobody has to edit the
// clone's origin by hand to get updates.
func followLocator(locator string, follow bool) string {
	if !follow {
		// The marker may already be recorded in the origin URL, in which case it is
		// what the clone was created with and the resolver reads it there.
		return locator
	}
	return followOrigin(locator)
}

// parsePullFlags handles interspersed flags before validating the remote
// selection, so the command fails before any network or repository update.
func parsePullFlags(fs *flag.FlagSet, args []string, opts *pullFlags) error {
	if err := fs.Parse(flagsBeforeArgs(fs, args)); err != nil {
		return err
	}
	if err := selectPullRemote(fs, opts); err != nil {
		return err
	}
	return resolvePullEncryption(opts)
}

// resolvePullEncryption turns the flag, then GOT_ENCRYPTION, then the default into
// the posture this pull runs under. A mistyped mode is refused here, with the
// flags, before anything is dialled.
func resolvePullEncryption(opts *pullFlags) error {
	mode, err := opts.encryption.resolve()
	if err != nil {
		return err
	}
	opts.resolved = mode
	return nil
}

// selectPullRemote accepts at most one remote name and no explicit locator.
func selectPullRemote(fs *flag.FlagSet, opts *pullFlags) error {
	if len(fs.Args()) > 1 {
		return errors.New("pull accepts at most one remote name")
	}
	opts.remote = fs.Arg(0)
	if opts.remote != "" && opts.loc.count() > 0 {
		return errors.New("cannot combine a remote name with an explicit locator")
	}
	return nil
}

// pullPeers merges the peer hints a pull has: what the flags asked for, and what the
// origin locator carries. Reusing the origin's hints is what makes `got pull --id` work
// on a network where the name resolves to an address this machine cannot dial back — a
// router rarely lets a host reach its own external address — and nothing is deduplicated
// here because the fetch path normalizes the list.
func pullPeers(opts *pullFlags, locator string) []string {
	peers := append([]string(nil), opts.discovery.peerHints()...)
	return append(peers, source.PeersOf(locator)...)
}

// pullWebseeds returns the origins --webseed named, or nothing so the fetch reads
// GOT_WEBSEED itself. A bad value fails the command rather than being dropped: an
// operator who typed an origin expects it to be used, and a pull that silently
// ignored it would look like a slow swarm.
func pullWebseeds(opts *pullFlags) ([]string, error) {
	urls, err := opts.webseeds.urls()
	if err != nil {
		return nil, err
	}
	return urls, nil
}

// reportPinnedOrigin names the one thing a reader of "Already up to date" can get
// wrong. An origin that is a plain packed or magnet link pins one publication, so being
// up to date means "this publication", not "the newest one": following the repository
// is one flag away, and making that permanent is one line.
func reportPinnedOrigin(applied applyResult, locator string, snap *snapshot.Snapshot, remote string) {
	if !applied.UpToDate || snap == nil {
		return
	}
	target := strings.TrimPrefix(locator, source.Prefix)
	if strings.HasPrefix(target, source.FollowPrefix) {
		return
	}
	if !strings.HasPrefix(target, packed.Prefix) && !strings.HasPrefix(target, magnet.Scheme) {
		return
	}
	if remote == "origin" {
		fmt.Printf("the origin pins sequence %d; to follow the newest publication run:\n"+
			"  got pull --follow\n"+
			"or make it permanent with:\n"+
			"  got remote set-url origin %s%s%s\n", snap.Sequence, source.Prefix, source.FollowPrefix, target)
		return
	}
	fmt.Printf("the %s remote pins sequence %d; to follow the newest publication run:\n"+
		"  got pull %s --follow\n"+
		"or make it permanent with:\n"+
		"  got remote set-url %s %s%s%s\n", remote, snap.Sequence, remote, remote, source.Prefix, source.FollowPrefix, target)
}

// pullLocator resolves an explicit locator or the selected remote's retained
// URL. No positional name defaults to origin; an explicit locator keeps the
// historical origin tracking namespace.
func pullLocator(repo *gitlocal.Repo, opts *pullFlags) (string, string, error) {
	selected := opts.remote
	if selected == "" {
		selected = "origin"
	}
	if err := gitlocal.ValidateRemoteName(selected); err != nil {
		return "", "", fmt.Errorf("pull: %w", err)
	}
	if opts.loc.count() > 0 {
		locator, err := opts.loc.location()
		return locator, selected, err
	}
	remotes, err := repo.Remotes()
	if err != nil {
		return "", "", err
	}
	for _, remote := range remotes {
		if remote.Name != selected || len(remote.URLs) == 0 {
			continue
		}
		return remote.URLs[0], selected, nil
	}
	return "", "", fmt.Errorf("this working copy has no %s remote to update from: "+
		"give --pointer, --magnet, --packed, --torrent or --id, or `got remote add %s got::<locator>`", selected, selected)
}

// reportPull prints what moved, in the same key-value shape the other got commands
// use, and says plainly when there was nothing to do.
func reportPull(applied applyResult) {
	if applied.UpToDate {
		fmt.Println("Already up to date.")
		return
	}
	fmt.Printf("from %s\n", shortCommit(applied.From))
	fmt.Printf("to %s\n", shortCommit(applied.To))
	fmt.Printf("ref %s\n", applied.Ref)
	if applied.Merged {
		fmt.Printf("merged as %s\n", shortCommit(applied.To))
		return
	}
	fmt.Printf("fast-forward %s..%s\n", shortCommit(applied.From), shortCommit(applied.To))
}

// shortCommit renders the first seven characters of a commit id, as the CLI does
// everywhere else it prints one.
func shortCommit(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}
