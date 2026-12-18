// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pijalu/got/internal/daemon"
)

// runDaemonRemote dispatches `got daemon remote ...`, the operator's
// provisioning of the remote control plane (archive/plan/daemon.md §6): an ML-DSA-87
// TLS pair and a Basic credential file. Both are local files, so neither
// command contacts a daemon; `got daemon start --remote-...` is what exposes
// them, and it still refuses a remote listener until every artifact is named.
func runDaemonRemote(args []string) error {
	args = consumeLeadingVerbosity(args)
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, "usage: got daemon remote cert --cert FILE --key FILE --host NAME|IP\n")
		fmt.Fprint(os.Stderr, "       got daemon remote user --file FILE --user NAME [--admin]\n")
		return errors.New("no remote command given")
	}
	switch args[0] {
	case "cert":
		return runDaemonRemoteCert(args[1:])
	case "user":
		return runDaemonRemoteUser(args[1:])
	case "help", "-h", "--help":
		return printCommandHelp(os.Stdout, "daemon")
	default:
		return fmt.Errorf("unknown remote command %q (want cert, user)", args[0])
	}
}

// remoteHostFlags collects --host values: the names and addresses clients may
// dial. Repeating the flag covers a host with a DNS name and an address, and a
// wildcard name such as *.example.com for a rotating deployment.
type remoteHostFlags []string

func (h *remoteHostFlags) String() string { return strings.Join(*h, ",") }

func (h *remoteHostFlags) Set(value string) error {
	for _, host := range strings.Split(value, ",") {
		if host = strings.TrimSpace(host); host != "" {
			*h = append(*h, host)
		}
	}
	return nil
}

// runDaemonRemoteCert provisions the TLS server pair for the remote listener.
func runDaemonRemoteCert(args []string) error {
	fs := newFlagSet("daemon remote cert")
	certPath := fs.String("cert", "", "path to write the ML-DSA-87 certificate PEM (also the client's trust anchor)")
	keyPath := fs.String("key", "", "path to write the ML-DSA-87 private key PEM")
	days := fs.Int("days", 0, "certificate lifetime in days (default one year)")
	var hosts remoteHostFlags
	fs.Var(&hosts, "host", "DNS name or IP address a client dials; repeat it, or comma-separate several")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: got daemon remote cert --cert FILE --key FILE --host NAME|IP")
	}
	validFor := time.Duration(*days) * 24 * time.Hour
	if *days <= 0 {
		validFor = daemon.DefaultRemoteCertValidity
	}
	if err := daemon.CreateRemoteCertificate(*certPath, *keyPath, hosts, validFor); err != nil {
		return err
	}
	fmt.Printf("wrote ML-DSA-87 certificate %s (hosts: %s, valid %d days)\n",
		*certPath, strings.Join(hosts, ", "), int(validFor/(24*time.Hour)))
	fmt.Printf("wrote owner-only private key %s\n", *keyPath)
	fmt.Printf("serve it with --remote-tls-cert %s --remote-tls-key %s\n", *certPath, *keyPath)
	fmt.Printf("client trust: --remote-ca-file %s (or GOT_REMOTE_CA)\n", *certPath)
	return nil
}

// runDaemonRemoteUser provisions one Basic credential record. The password
// arrives without echo from a terminal, or as one line on stdin so automation
// can pipe it from a protected file or secret store: there is no password flag,
// because flags are visible in the process table.
func runDaemonRemoteUser(args []string) error {
	fs := newFlagSet("daemon remote user")
	file := fs.String("file", "", "credential database to create or extend (--remote-basic-file)")
	user := fs.String("user", "", "identity the client authenticates as (--remote-basic-user)")
	admin := fs.Bool("admin", false, "grant administrator rights: register repositories and push")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: got daemon remote user --file FILE --user NAME [--admin]")
	}
	password, err := readProvisionedPassword(*user)
	if err != nil {
		return err
	}
	if err := daemon.AddCredentialRecord(*file, *user, password, *admin); err != nil {
		return err
	}
	role := "client"
	if *admin {
		role = "admin"
	}
	fmt.Printf("added %s (%s) to %s\n", *user, role, *file)
	fmt.Printf("serve it with --remote-basic-file %s\n", *file)
	return nil
}

// readProvisionedPassword reads the new user's password: twice from a terminal
// without echo (so a typo cannot become a lockout), once from a pipe.
func readProvisionedPassword(user string) (string, error) {
	if isStdinTerminal() {
		first, err := readPasswordPrompt("Password for " + user + ": ")
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		second, err := readPasswordPrompt("Repeat password for " + user + ": ")
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		if first != second {
			return "", errors.New("passwords do not match")
		}
		return first, nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password from stdin: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}
