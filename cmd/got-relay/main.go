// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// got-relay is the standalone BitTorrent route relay. It does not link Git,
// snapshot, DHT, tracker, or torrent client implementations. It runs public by
// default and becomes private when a publisher key file is given. The service
// detaches by default; -foreground keeps it attached to the calling terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pijalu/got/internal/gotrelay"
)

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		log.Printf("got-relay: %v", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("got-relay", flag.ContinueOnError)
	flags.SetOutput(stdout)
	foreground := flags.Bool("foreground", false, "run in the foreground without detaching")
	logFile := flags.String("log-file", "got-relay.log", "detached service log file")
	listen := flags.String("listen", ":7443", "public TCP listen address")
	keyFile := flags.String("key-file", "", "32-byte publisher key file: makes the relay private; without it the relay is public")
	keygen := flags.String("keygen", "", "create a new key file without printing its contents")
	setupTimeout := flags.Duration("setup-timeout", gotrelay.DefaultSetupLimit, "transport, authentication, and route setup timeout")
	maxSetup := flags.Int("max-setup", 64, "maximum concurrent setup handshakes")
	maxSetupIP := flags.Int("max-setup-per-ip", 8, "maximum concurrent setups per source IP")
	maxIdle := flags.Int("max-idle", 1024, "maximum registered idle streams globally")
	maxIdlePublisher := flags.Int("max-idle-per-publisher", 256, "maximum idle streams per publisher source IP")
	maxActive := flags.Int("max-active", 128, "maximum active relayed peers globally")
	maxActivePerIP := flags.Int("max-active-per-ip", 32, "maximum active relayed peers per source IP")
	maxPublishers := flags.Int("max-publishers", 512, "maximum live publisher sessions globally")
	maxPublishersPerIP := flags.Int("max-publishers-per-ip", 16, "maximum live publisher sessions per source IP")
	consumerIdleTimeout := flags.Duration("consumer-idle-timeout", 90*time.Second, "close a relayed peer after this long without traffic in either direction")
	allowSharedRoutes := flags.Bool("allow-shared-routes", false, "allow multiple publisher sessions to co-register the same infohash (default exclusive ownership per publisher session)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *keygen != "" {
		if *keyFile != "" {
			return fmt.Errorf("-keygen and -key-file are mutually exclusive")
		}
		if err := gotrelay.GenerateKeyFile(*keygen); err != nil {
			return err
		}
		_, err := fmt.Fprintf(stdout, "created private publisher key at %s (never commit or print it)\n", *keygen)
		return err
	}
	if !*foreground {
		return startDetachedRelay(ctx, args, *logFile, stdout)
	}
	var key []byte
	if *keyFile != "" {
		loaded, err := gotrelay.LoadKeyFile(*keyFile)
		if err != nil {
			return err
		}
		key = loaded
	}
	server, err := gotrelay.Listen(gotrelay.Config{
		ListenAddr: *listen, Key: key, SetupTimeout: *setupTimeout,
		MaxSetup: *maxSetup, MaxSetupPerIP: *maxSetupIP, MaxIdle: *maxIdle,
		MaxIdlePerPublisher: *maxIdlePublisher, MaxActive: *maxActive,
		MaxActivePerIP: *maxActivePerIP, MaxPublishers: *maxPublishers,
		MaxPublishersPerIP: *maxPublishersPerIP, ConsumerIdleTimeout: *consumerIdleTimeout,
		AllowSharedRoutes: *allowSharedRoutes,
	})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "listening on %s\n", server.Addr()); err != nil {
		_ = server.Close()
		return err
	}
	return server.Serve(ctx)
}
