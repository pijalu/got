// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// got-proxy is the standalone authenticated BitTorrent route relay. It does
// not link Git, snapshot, DHT, tracker, or torrent client implementations.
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

	"github.com/pijalu/got/internal/gotproxy"
)

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		log.Printf("got-proxy: %v", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("got-proxy", flag.ContinueOnError)
	flags.SetOutput(stdout)
	listen := flags.String("listen", ":7443", "public TCP listen address")
	keyFile := flags.String("key-file", "", "32-byte publisher key file")
	keygen := flags.String("keygen", "", "create a new key file without printing its contents")
	setupTimeout := flags.Duration("setup-timeout", gotproxy.DefaultSetupLimit, "authentication and route setup timeout")
	maxSetup := flags.Int("max-setup", 64, "maximum concurrent setup handshakes")
	maxSetupIP := flags.Int("max-setup-per-ip", 8, "maximum concurrent setups per source IP")
	maxIdle := flags.Int("max-idle", 1024, "maximum registered idle streams")
	maxIdlePublisher := flags.Int("max-idle-per-publisher", 256, "maximum idle streams per publisher")
	maxActive := flags.Int("max-active", 128, "maximum active relayed peers")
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
		if err := gotproxy.GenerateKeyFile(*keygen); err != nil {
			return err
		}
		_, err := fmt.Fprintf(stdout, "created private publisher key at %s (never commit or print it)\n", *keygen)
		return err
	}
	if *keyFile == "" {
		return fmt.Errorf("-key-file is required; generate one with -keygen PATH")
	}
	key, err := gotproxy.LoadKeyFile(*keyFile)
	if err != nil {
		return err
	}
	server, err := gotproxy.Listen(gotproxy.Config{
		ListenAddr: *listen, Key: key, SetupTimeout: *setupTimeout,
		MaxSetup: *maxSetup, MaxSetupPerIP: *maxSetupIP, MaxIdle: *maxIdle,
		MaxIdlePerPublisher: *maxIdlePublisher, MaxActive: *maxActive,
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
