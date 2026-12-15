// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/torrentx"
)

// encryptionFlags is the BitTorrent header obfuscation surface every command that
// joins a swarm shares. It is one word — prefer, require, or disable — so a
// clone, the seeder it dials, and the daemon that replaces both are configured
// the same way, and `got daemon status` reports the posture actually in force.
type encryptionFlags struct {
	value string
}

// register adds the flag. A typo is refused by resolve before any transfer or
// publication starts, never silently turned into the default posture.
func (f *encryptionFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.value, "encryption", "",
		"BitTorrent header obfuscation: prefer (default), require, or disable (default GOT_ENCRYPTION): prefer obfuscates the handshake and still talks to a plaintext peer, require refuses a peer whose handshake is not obfuscated, disable offers plaintext first")
}

// resolve turns the flag, then GOT_ENCRYPTION, then the default into one policy.
// The flag wins over the environment so a one-off `--encryption=require` works in
// a shell that exports a different posture for the service.
func (f encryptionFlags) resolve() (torrentx.EncryptionPolicy, error) {
	if strings.TrimSpace(f.value) != "" {
		return torrentx.ParseEncryptionPolicy(f.value)
	}
	return torrentx.EncryptionPolicyFromEnv()
}

// override is the explicit policy this command line named, for the daemon
// handoff: an unset flag says nothing, so the saved policy and the environment
// keep deciding. The value is validated by resolve before any handoff happens.
func (f encryptionFlags) override() string {
	return strings.TrimSpace(f.value)
}

// childEnv passes the resolved posture to a child process — the git remote
// helper a clone or fetch spawns has no flags of its own, so the value travels
// in GOT_ENCRYPTION the way the discovery switches do.
func (f encryptionFlags) childEnv() []string {
	if value := strings.TrimSpace(f.value); value != "" {
		return []string{torrentx.EnvEncryption + "=" + value}
	}
	return nil
}

// encryptionOverride folds the flag into daemon policy overrides. It is separate
// from the discovery switches because the policy outlives one command: the
// daemon that takes over seeding keeps the posture this command ran with.
func encryptionOverride(ov *daemon.PolicyOverrides, f encryptionFlags) {
	if value := f.override(); value != "" {
		ov.Encryption = value
	}
}

// printEncryptionText renders the status line for the posture in force. Every
// mode is spelled out with what it does to a handshake, because "require" is a
// swarm-wide consequence the operator should read once, not guess from a word.
// An empty value means the daemon answered before the field existed, which is
// the default posture.
func printEncryptionText(value string) {
	switch value {
	case "require":
		fmt.Println("encryption: require (obfuscated handshakes only; a peer that will not obfuscate is refused)")
	case "disable":
		fmt.Println("encryption: disable (plaintext handshake offered first; obfuscation never required)")
	default:
		fmt.Println("encryption: prefer (obfuscated handshake offered first; plaintext peers still served)")
	}
}
