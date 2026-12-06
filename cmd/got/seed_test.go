// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

// TestParseSeedArgsCarriesTheListenFlag pins the regression where --listen was
// copied out of the flag set at registration time: flag.Parse writes through
// the pointer fs.String returned, so the copy kept the ":0" default forever and
// `got seed --listen 127.0.0.1:0` silently bound every interface, announcing
// the LAN address a loopback walkthrough must never name (bugs.md item 8).
func TestParseSeedArgsCarriesTheListenFlag(t *testing.T) {
	in, err := parseSeedArgs([]string{"--listen", "127.0.0.1:0", "--offline", "--cache", t.TempDir()})
	if err != nil {
		t.Fatalf("parse seed args: %v", err)
	}
	if in.listen != "127.0.0.1:0" {
		t.Fatalf("--listen 127.0.0.1:0 reached seed serving as %q: the flag was dropped", in.listen)
	}
	if !in.flags.offline {
		t.Fatal("--offline was dropped while --listen was honored")
	}
	def, err := parseSeedArgs([]string{"--cache", t.TempDir()})
	if err != nil {
		t.Fatalf("parse seed defaults: %v", err)
	}
	if def.listen != ":0" {
		t.Fatalf("default listen = %q, want the documented %q", def.listen, ":0")
	}
}
