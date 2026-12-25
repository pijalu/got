// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package relaydir

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/anacrolix/dht/v2"
)

// AnnounceConfig configures RunAnnounce, which advertises a relay's TCP Port on
// DirectoryInfoHash. The caller owns the decision to announce and is
// responsible for advertising only public relays.
type AnnounceConfig struct {
	Port            int
	ListenAddr      string
	Bootstrap       []string
	GlobalBootstrap bool
	Interval        time.Duration
	RoundTimeout    time.Duration
	Logf            func(string)
}

// Validate checks the announce configuration without opening any socket.
// Zero Interval and RoundTimeout select their defaults and are valid.
func (c AnnounceConfig) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("invalid Port %d: must be in 1..65535", c.Port)
	}
	if c.Interval < 0 {
		return fmt.Errorf("invalid Interval %s: must not be negative", c.Interval)
	}
	if c.RoundTimeout < 0 {
		return fmt.Errorf("invalid RoundTimeout %s: must not be negative", c.RoundTimeout)
	}
	if _, err := newStartingNodesGetter(c.Bootstrap, c.GlobalBootstrap); err != nil {
		return err
	}
	if _, err := resolveListenAddr(c.ListenAddr); err != nil {
		return err
	}
	return nil
}

// RunAnnounce announces cfg.Port on DirectoryInfoHash immediately and then every
// Interval until ctx is cancelled. Round failures are logged through cfg.Logf
// and never stop the loop. Clean ctx cancellation returns nil after closing the
// server and UDP socket.
func RunAnnounce(ctx context.Context, cfg AnnounceConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	starting, err := newStartingNodesGetter(cfg.Bootstrap, cfg.GlobalBootstrap)
	if err != nil {
		return err
	}
	udpAddr, err := resolveListenAddr(cfg.ListenAddr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("cannot listen on ListenAddr %q: %w", cfg.ListenAddr, err)
	}
	srv, err := dht.NewServer(newServerConfig(conn, starting, false))
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("start announce dht server: %w", err)
	}
	defer func() {
		srv.Close()
		_ = conn.Close()
	}()

	interval, roundTimeout := announceTimings(cfg.Interval, cfg.RoundTimeout)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		runAnnounceRound(ctx, srv, cfg.Port, roundTimeout, cfg.Logf)
		if ctx.Err() != nil {
			return nil
		}
		resetTimer(timer, interval)
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
		}
	}
}

func announceTimings(interval, roundTimeout time.Duration) (time.Duration, time.Duration) {
	if interval == 0 {
		interval = DefaultAnnounceInterval
	}
	if roundTimeout == 0 {
		roundTimeout = DefaultRoundTimeout
	}
	return interval, roundTimeout
}

func resetTimer(timer *time.Timer, d time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(d)
}

func logMessage(logf func(string), msg string) {
	if logf != nil {
		logf(msg)
	}
}

// runAnnounceRound runs one non-passive announce traversal bounded by
// roundTimeout (and parent ctx). ann.Peers is drained concurrently from the
// start because getPeers sends on the unbuffered channel before the traversal
// can close it. The drain goroutine is always joined before returning so rounds
// never overlap and no goroutine is left behind.
func runAnnounceRound(ctx context.Context, srv *dht.Server, port int, roundTimeout time.Duration, logf func(string)) {
	roundCtx, cancel := context.WithTimeout(ctx, roundTimeout)
	defer cancel()

	ann, err := srv.AnnounceTraversal(DirectoryInfoHash, dht.AnnouncePeer(dht.AnnouncePeerOpts{
		Port:        port,
		ImpliedPort: false,
	}))
	if err != nil {
		if ctx.Err() == nil {
			logMessage(logf, fmt.Sprintf("relay directory announce startup failed: %v", err))
		}
		return
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range ann.Peers {
		}
	}()

	select {
	case <-drained:
		ann.Close()
	case <-roundCtx.Done():
		ann.Close()
		<-drained
		if ctx.Err() == nil {
			logMessage(logf, fmt.Sprintf("relay directory announce round timed out: %v", roundCtx.Err()))
		}
	}
}
