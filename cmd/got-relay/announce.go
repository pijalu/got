// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pijalu/got/internal/gotrelay"
	"github.com/pijalu/got/internal/relaydir"
)

// announceFlags holds the flag pointers for the opt-in DHT relay directory
// announcer declared on the got-relay FlagSet.
type announceFlags struct {
	enabled   *bool
	port      *int
	bootstrap *string
	listen    *string
	interval  *time.Duration
}

func registerAnnounceFlags(flags *flag.FlagSet) announceFlags {
	return announceFlags{
		enabled:   flags.Bool("announce", false, "opt in to announcing this relay in the DHT relay directory"),
		port:      flags.Int("announce-port", 0, "TCP port to announce (0 uses the bound TCP listen port)"),
		bootstrap: flags.String("announce-bootstrap", "", "comma/whitespace-separated DHT bootstrap host:port list (unset reads GOT_DHT_BOOTSTRAP; empty uses public routers)"),
		listen:    flags.String("announce-listen", "", "UDP listen address for the DHT announcer (empty means :0)"),
		interval:  flags.Duration("announce-interval", relaydir.DefaultAnnounceInterval, "re-announce period for the DHT relay directory"),
	}
}

// announceInputs carries the non-announce flag values and explicit flag
// presence needed by announce validation.
type announceInputs struct {
	listen  string
	keyFile string
	keygen  string
	visited map[string]bool
}

// announcePlan is the validated in-process announce configuration. No UDP or
// DHT socket is opened until serveWithAnnounce starts it after listening on.
type announcePlan struct {
	enabled         bool
	port            int
	listen          string
	bootstrap       []string
	globalBootstrap bool
	interval        time.Duration
}

func visitedFlags(flags *flag.FlagSet) map[string]bool {
	visited := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	return visited
}

// prepareAnnounce validates the announce flag combination and explicit
// sub-flag refusals without opening any socket or forking a child. It must run
// after flags.NArg() checking and before -keygen handling, startDetachedRelay,
// and gotrelay.Listen.
func prepareAnnounce(af announceFlags, in announceInputs) (announcePlan, error) {
	if !*af.enabled {
		return announcePlan{}, refuseUnannouncedSubflags(af, in.visited)
	}
	if err := validateAnnounceTarget(in); err != nil {
		return announcePlan{}, err
	}
	entries := splitAnnounceBootstrap(effectiveBootstrapText(af, in.visited))
	if err := validateAnnounceValues(entries, *af.listen, *af.port, *af.interval); err != nil {
		return announcePlan{}, err
	}
	return announcePlan{
		enabled:         true,
		port:            *af.port,
		listen:          *af.listen,
		bootstrap:       entries,
		globalBootstrap: len(entries) == 0,
		interval:        *af.interval,
	}, nil
}

func refuseUnannouncedSubflags(af announceFlags, visited map[string]bool) error {
	if *af.port != 0 {
		return fmt.Errorf("%s requires -announce", "-announce-port")
	}
	if visited["announce-bootstrap"] && *af.bootstrap != "" {
		return fmt.Errorf("%s requires -announce", "-announce-bootstrap")
	}
	if *af.listen != "" {
		return fmt.Errorf("%s requires -announce", "-announce-listen")
	}
	if visited["announce-interval"] {
		return fmt.Errorf("%s requires -announce", "-announce-interval")
	}
	return nil
}

func validateAnnounceTarget(in announceInputs) error {
	if in.keygen != "" {
		return errors.New("-announce cannot be combined with -keygen")
	}
	if in.keyFile != "" {
		return errors.New("-announce cannot be combined with -key-file: directory relays must be public")
	}
	if isLoopbackListen(in.listen) {
		return errors.New("-announce cannot announce a loopback-only -listen address")
	}
	return nil
}

func validateAnnounceValues(entries []string, listen string, port int, interval time.Duration) error {
	if port < 0 || port > 65535 {
		return errors.New("-announce-port must be between 1 and 65535")
	}
	if interval <= 0 {
		return errors.New("-announce-interval must be positive")
	}
	for _, entry := range entries {
		if invalidBootstrapEntry(entry) {
			return fmt.Errorf("-announce-bootstrap entries must be host:port: invalid entry %q", entry)
		}
	}
	if !validAnnounceListen(listen) {
		return errors.New("-announce-listen must be a valid UDP host:port")
	}
	return nil
}

func invalidBootstrapEntry(entry string) bool {
	host, portStr, err := net.SplitHostPort(entry)
	if err != nil || host == "" || !validBootstrapPort(portStr) {
		return true
	}
	_, err = net.ResolveUDPAddr("udp", entry)
	return err != nil
}

func validBootstrapPort(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	port, err := strconv.Atoi(s)
	return err == nil && port >= 1 && port <= 65535
}

func effectiveBootstrapText(af announceFlags, visited map[string]bool) string {
	if visited["announce-bootstrap"] {
		return *af.bootstrap
	}
	return os.Getenv("GOT_DHT_BOOTSTRAP")
}

func splitAnnounceBootstrap(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	if len(fields) == 0 {
		return nil
	}
	return fields
}

func validAnnounceListen(listen string) bool {
	if listen == "" {
		return true
	}
	if _, port, err := net.SplitHostPort(listen); err != nil || port == "" {
		return false
	}
	_, err := net.ResolveUDPAddr("udp", listen)
	return err == nil
}

func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		host = listen
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// serveWithAnnounce serves TCP on server and, when plan.enabled, runs the DHT
// directory announcer inside this process. It is called only after the
// "listening on" line has been written to stdout. Announce failures are
// warnings only and never stop or fail TCP serving. On Serve exit it cancels
// the child announce context and joins the announcer (which closes its UDP
// socket) before returning Serve's result.
func serveWithAnnounce(ctx context.Context, server *gotrelay.Server, plan announcePlan) error {
	if !plan.enabled {
		return server.Serve(ctx)
	}
	cfg := relaydir.AnnounceConfig{
		Port:            resolveAnnouncePort(plan.port, server.Addr()),
		ListenAddr:      plan.listen,
		Bootstrap:       plan.bootstrap,
		GlobalBootstrap: plan.globalBootstrap,
		Interval:        plan.interval,
		Logf: func(msg string) {
			log.Printf("got-relay: announce: %s", msg)
		},
	}
	annCtx, cancelAnn := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := relaydir.RunAnnounce(annCtx, cfg); err != nil && annCtx.Err() == nil {
			log.Printf("got-relay: announce stopped: %v", err)
		}
	}()
	serveErr := server.Serve(ctx)
	cancelAnn()
	wg.Wait()
	return serveErr
}

func resolveAnnouncePort(planPort int, addr net.Addr) int {
	if planPort != 0 {
		return planPort
	}
	if addr == nil {
		return 0
	}
	if _, portStr, err := net.SplitHostPort(addr.String()); err == nil {
		if port, convErr := strconv.Atoi(portStr); convErr == nil {
			return port
		}
	}
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.Port
	}
	return 0
}
