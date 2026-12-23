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
// provisioning of the remote control plane (docs/archive/plan/daemon.md §6): an ML-DSA-87
// TLS pair and a Basic credential file. Both are local files, so neither
// command contacts a daemon; `got daemon start --remote-...` is what exposes
// them, and it still refuses a remote listener until every artifact is named.
func runDaemonRemote(args []string) error {
	args = consumeLeadingVerbosity(args)
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, "usage: got daemon remote cert --cert FILE --key FILE --host NAME|IP\n")
		fmt.Fprint(os.Stderr, "       got daemon remote user [add|rotate|revoke|enable] --file FILE (--user NAME | NAME) [--admin]\n")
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

// runDaemonRemoteUser manages Basic credential records in a local file:
// add (default when no subcommand is given, flag-only syntax compatible),
// rotate, revoke (Enabled=false), and enable (Enabled=true). Passwords for add
// and rotate arrive without echo from a terminal, or as one line on stdin so
// automation can pipe them: there is no password flag, because flags are
// visible in the process table. revoke/enable never prompt for a password.
//
// Writes are atomic 0600 replacements and a running daemon using --remote-basic-file
// hot-reloads them on the next login without a restart.
func runDaemonRemoteUser(args []string) error {
	opts, err := parseRemoteUserArgs(args)
	if err != nil {
		return err
	}
	switch opts.action {
	case "add":
		return runRemoteUserAdd(opts)
	case "rotate":
		return runRemoteUserRotate(opts)
	case "revoke":
		return runRemoteUserSetEnabled(opts, false)
	case "enable":
		return runRemoteUserSetEnabled(opts, true)
	default:
		return errors.New(remoteUserUsage)
	}
}

type remoteUserOptions struct {
	action string
	file   string
	user   string
	admin  bool
}

const remoteUserUsage = "usage: got daemon remote user [add|rotate|revoke|enable] --file FILE (--user NAME | NAME) [--admin]"

func isRemoteUserAction(s string) bool {
	switch s {
	case "add", "rotate", "revoke", "enable":
		return true
	default:
		return false
	}
}

func parseRemoteUserArgs(args []string) (remoteUserOptions, error) {
	opts := remoteUserOptions{action: "add"}
	actionSet := false
	if len(args) > 0 && isRemoteUserAction(args[0]) {
		opts.action, actionSet = args[0], true
		args = args[1:]
	}
	fs := newFlagSet("daemon remote user")
	file := fs.String("file", "", "credential database to create or update (--remote-basic-file)")
	user := fs.String("user", "", "identity the client authenticates as (--remote-basic-user)")
	admin := fs.Bool("admin", false, "grant administrator rights: register repositories and push (add only)")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	posUser, err := resolveRemoteUserPositional(fs.Args(), &opts, actionSet)
	if err != nil {
		return opts, err
	}
	opts.file, opts.user, opts.admin = *file, *user, *admin
	if posUser != "" {
		if opts.user != "" && opts.user != posUser {
			return opts, errors.New("conflicting user names: pass either --user NAME or positional NAME, not different values")
		}
		opts.user = posUser
	}
	if err := validateRemoteUserOptions(opts); err != nil {
		return opts, err
	}
	return opts, nil
}

func resolveRemoteUserPositional(rest []string, opts *remoteUserOptions, actionSet bool) (string, error) {
	posUser := ""
	for _, a := range rest {
		switch {
		case isRemoteUserAction(a) && !actionSet:
			opts.action, actionSet = a, true
		case !strings.HasPrefix(a, "-") && posUser == "":
			posUser = a
		default:
			return "", errors.New(remoteUserUsage + " (put flags before positional arguments)")
		}
	}
	return posUser, nil
}

func validateRemoteUserOptions(opts remoteUserOptions) error {
	if strings.TrimSpace(opts.file) == "" {
		return errors.New("credential file path is required: pass --file FILE")
	}
	if opts.user == "" || strings.ContainsAny(opts.user, " \t\r\n") {
		return errors.New("credential user name is required without spaces: pass --user NAME or positional NAME")
	}
	if opts.action != "add" && opts.admin {
		return errors.New("--admin applies only to add; rotate keeps the user's existing role and revoke/enable only change enabled state")
	}
	return nil
}

func printCredentialReloadHint(file string) {
	fmt.Printf("a running daemon using --remote-basic-file %s reloads changes automatically (no restart needed)\n", file)
}

func runRemoteUserAdd(opts remoteUserOptions) error {
	password, err := readProvisionedPassword(opts.user)
	if err != nil {
		return err
	}
	if err := daemon.AddCredentialRecord(opts.file, opts.user, password, opts.admin); err != nil {
		return err
	}
	role := "client"
	if opts.admin {
		role = "admin"
	}
	fmt.Printf("added %s (%s) to %s\n", opts.user, role, opts.file)
	fmt.Printf("serve it with --remote-basic-file %s\n", opts.file)
	printCredentialReloadHint(opts.file)
	return nil
}

func runRemoteUserRotate(opts remoteUserOptions) error {
	password, err := readProvisionedPassword(opts.user)
	if err != nil {
		return err
	}
	if err := daemon.RotateCredentialRecord(opts.file, opts.user, password); err != nil {
		return err
	}
	fmt.Printf("rotated password for %s in %s (enabled)\n", opts.user, opts.file)
	printCredentialReloadHint(opts.file)
	return nil
}

func runRemoteUserSetEnabled(opts remoteUserOptions, enabled bool) error {
	if err := daemon.SetCredentialEnabled(opts.file, opts.user, enabled); err != nil {
		return err
	}
	if enabled {
		fmt.Printf("enabled %s in %s\n", opts.user, opts.file)
	} else {
		fmt.Printf("revoked %s in %s (disabled)\n", opts.user, opts.file)
	}
	printCredentialReloadHint(opts.file)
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
