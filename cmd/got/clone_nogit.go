// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/torrentx"
)

// cloneWithAvailableHelper selects canonical Git only when its helper also
// starts. The built-in result is returned as done=true after one verified route.
func cloneWithAvailableHelper(ctx context.Context, location, target, cacheRoot string, flags *dhtFlags,
	daemonSettings daemon.Settings, encryption torrentx.EncryptionPolicy, allowStale bool,
) (helperDir string, done bool, err error) {
	if !canonicalGitAvailable() {
		return "", true, cloneWithoutGit(ctx, location, target, cacheRoot, flags, encryption, daemonSettings, allowStale)
	}
	helperDir, err = remoteHelperDir()
	if err != nil {
		warnRemoteHelperFallback(err)
		return "", true, cloneWithoutGit(ctx, location, target, cacheRoot, flags, encryption, daemonSettings, allowStale)
	}
	return helperDir, false, nil
}

// cloneWithoutGit creates the working copy from the verified bare mirror using
// the local backend. Origin still names the got:: locator, never the cache path.
func cloneWithoutGit(ctx context.Context, location, target, cacheRoot string, flags *dhtFlags,
	encryption torrentx.EncryptionPolicy, daemonSettings daemon.Settings, allowStale bool,
) error {
	if err := applyDiscoveryFlags(flags); err != nil {
		return err
	}
	source, err := resolverForLocation(location, flags, 0)
	if err != nil {
		return err
	}
	defer fetch.CloseSource(source)
	fmt.Printf("Cloning into '%s'...\n", target)
	result, err := fetch.Fetch(ctx, fetch.Options{CacheDir: cacheRoot, Source: source, Encryption: encryption, AllowStale: allowStale})
	if err != nil {
		return err
	}
	defer result.Close()
	progress.Report(ctx, "creating working copy", "")
	repo, err := gitlocal.Clone(result.MirrorDir, target, gitlocal.CloneOptions{})
	if err != nil {
		return err
	}
	if err := repo.RemoveRemote("origin"); err != nil {
		return err
	}
	// Record the follow marker, not just the pin: the clone is the publication that
	// was shared, and later fetches follow the repository (see recordFollowOrigin).
	location = followOrigin(location)
	if err := repo.AddRemote("origin", "got::"+location); err != nil {
		return err
	}
	ref, commit, err := repo.Head()
	if err != nil {
		return err
	}
	fmt.Printf("sequence %d\nchecked out %s at %s\nremote origin %s\n", result.Sequence, ref, commit, "got::"+location)
	// The clone's verified artifacts seed persistently from the daemon, under the
	// posture this clone ran with: the policy outlives one command.
	network := daemon.OverridesFromEnv()
	if encryption != torrentx.EncryptionPrefer {
		network.Encryption = encryption.String()
	}
	registerWithDaemon(daemonSettings, cacheRoot, "clone", network)
	progress.Report(ctx, "clone complete", "")
	return nil
}

// applyDiscoveryFlags turns the parsed discovery flags into the environment the
// fetch path reads, which is what the helper route does for its child process.
// The flags win, so the caller's intent is not overridden by the shell.
func applyDiscoveryFlags(flags *dhtFlags) error {
	if flags.offline {
		if err := os.Setenv(dhtx.EnvDHT, "off"); err != nil {
			return fmt.Errorf("disable discovery: %w", err)
		}
	} else if flags.bootstrap != "" {
		if err := os.Setenv(dhtx.EnvBootstrap, flags.bootstrap); err != nil {
			return fmt.Errorf("set dht bootstrap: %w", err)
		}
	}
	if hints := flags.peerHints(); len(hints) > 0 {
		if err := os.Setenv(swarm.EnvPeers, strings.Join(hints, ",")); err != nil {
			return fmt.Errorf("set peer hints: %w", err)
		}
	}
	return nil
}
