// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Command git-remote-got is the Git remote helper for got:: and got:// remotes.
//
// Git invokes it as `git-remote-got <remote-name> <url>` for every operation on
// a got remote. All protocol work lives in internal/helper so it stays testable
// without a subprocess; this file only wires stdio and exit codes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/helper"
	"github.com/pijalu/got/internal/progresscli"
	"github.com/pijalu/got/internal/torrentx"
)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "git-remote-got: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 3 {
		return errors.New("expected <remote-name> <url> arguments from git")
	}
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = progresscli.WithWriter(ctx, os.Stderr)
	// Git gives this process no flags, so the obfuscation posture arrives in
	// GOT_ENCRYPTION: an unset variable is the default posture, and a mistyped
	// one is refused rather than silently downgraded.
	encryption, err := torrentx.EncryptionPolicyFromEnv()
	if err != nil {
		return err
	}
	return helper.Serve(ctx, os.Args[2], helper.Options{
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
		CacheRoot: cacheRoot,
		// Git gives this process no flags, so the fetch bound is raised through
		// GOT_FETCH_TIMEOUT when a publication needs more than the default.
		Timeout:    fetch.TimeoutFromEnv(10 * time.Minute),
		Encryption: encryption,
		// got clone --allow-stale reaches this flagless helper via GOT_ALLOW_STALE.
		AllowStale: os.Getenv("GOT_ALLOW_STALE") == "1",
	})
}
