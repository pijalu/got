// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/daemon"
)

func TestDaemonRemoteUserSubcommandsLifecycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "credentials.json")
	exerciseUserAddAndRotate(t, file)
	exerciseUserRotateRefusals(t, file)
	exerciseUserRevokeAndEnable(t, file)
}

func exerciseUserAddAndRotate(t *testing.T, file string) {
	t.Helper()

	// Explicit add subcommand.
	withStdinHolding(t, "first-pass\n")
	out := captureRun(t, "daemon", "remote", "user", "add", "--file", file, "--user", "op", "--admin")
	for _, want := range []string{"op", "admin", file, "--remote-basic-file"} {
		if !strings.Contains(out, want) {
			t.Fatalf("add output omits %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "first-pass") {
		t.Fatalf("add output echoed password:\n%s", out)
	}

	// Legacy flag-only add form stays compatible and refuses overwrite.
	withStdinHolding(t, "reader-pass\n")
	captureRun(t, "daemon", "remote", "user", "--file", file, "--user", "reader")
	withStdinHolding(t, "other-pass\n")
	if err := run([]string{"daemon", "remote", "user", "add", "--file", file, "op"}); err == nil {
		t.Fatal("explicit add overwrote an existing user")
	}

	// Rotate replaces password, keeps admin role, and re-enables the account.
	withStdinHolding(t, "second-pass\n")
	rotOut := captureRun(t, "daemon", "remote", "user", "rotate", "--file", file, "op")
	if strings.Contains(rotOut, "second-pass") {
		t.Fatalf("rotate output echoed password:\n%s", rotOut)
	}
	store, err := daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if !store.Verify("op", "second-pass") || store.Verify("op", "first-pass") {
		t.Fatal("rotate did not switch password from old to new")
	}
	if !store.Verify("reader", "reader-pass") {
		t.Fatal("rotate disturbed another user's record")
	}
	rec, _ := store.Lookup("op")
	if !rec.Admin || !rec.Enabled {
		t.Fatalf("rotate lost admin or enabled state: %+v", rec)
	}

}

func exerciseUserRotateRefusals(t *testing.T, file string) {
	t.Helper()
	// Rotate refuses missing users and empty passwords without changing the file.
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	withStdinHolding(t, "new-pass\n")
	if err := run([]string{"daemon", "remote", "user", "rotate", "--file", file, "--user", "nobody"}); err == nil {
		t.Fatal("rotate accepted a missing user")
	}
	withStdinHolding(t, "\n")
	if err := run([]string{"daemon", "remote", "user", "rotate", "--file", file, "--user", "op"}); err == nil {
		t.Fatal("rotate accepted an empty password")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatalf("refused rotate modified credential file: %v", err)
	}

}

func exerciseUserRevokeAndEnable(t *testing.T, file string) {
	t.Helper()
	store, err := daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := store.Lookup("op")
	// Revoke disables without needing a password or altering the stored hash.
	hashBefore := rec.Hash
	withStdinHolding(t, "")
	revOut := captureRun(t, "daemon", "remote", "user", "revoke", "--file", file, "--user", "op")
	if strings.Contains(revOut, "second-pass") {
		t.Fatalf("revoke output leaked secret: %s", revOut)
	}
	store, err = daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ = store.Lookup("op")
	if rec.Enabled {
		t.Fatal("revoke left record enabled")
	}
	if string(rec.Hash) != string(hashBefore) {
		t.Fatal("revoke changed stored hash instead of disabling via Enabled")
	}
	if store.Verify("op", "second-pass") {
		t.Fatal("revoked user still verifies password")
	}

	// Enable restores the same password without needing stdin.
	withStdinHolding(t, "")
	captureRun(t, "daemon", "remote", "user", "enable", "--file", file, "op")
	store, err = daemon.LoadCredentialStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if !store.Verify("op", "second-pass") {
		t.Fatal("enable did not restore login with existing password")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("credential mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestDaemonRemoteUserSubcommandRefusals(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "credentials.json")
	withStdinHolding(t, "pw\n")
	captureRun(t, "daemon", "remote", "user", "--file", file, "--user", "op")
	// Baseline: valid revoke/enable work, so refusals below are not vacuous.
	captureRun(t, "daemon", "remote", "user", "revoke", "--file", file, "--user", "op")
	captureRun(t, "daemon", "remote", "user", "enable", "--file", file, "--user", "op")

	cases := [][]string{
		{"daemon", "remote", "user", "revoke", "--file", file, "--user", "op", "--admin"},
		{"daemon", "remote", "user", "enable", "--file", file, "--user", "op", "--admin"},
		{"daemon", "remote", "user", "rotate", "--file", file, "--user", "op", "--admin"},
		{"daemon", "remote", "user", "revoke", "--file", file, "--user", "missing"},
		{"daemon", "remote", "user", "enable", "--file", file, "--user", "missing"},
		{"daemon", "remote", "user", "revoke", "--user", "op"},
		{"daemon", "remote", "user", "revoke", "--file", file},
		{"daemon", "remote", "user", "bogus", "--file", file, "--user", "op"},
		{"daemon", "remote", "user", "rotate", "--file", filepath.Join(dir, "absent.json"), "--user", "op"},
	}
	for _, args := range cases {
		withStdinHolding(t, "some-password\n")
		if err := run(args); err == nil {
			t.Fatalf("%v unexpectedly succeeded", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "absent.json")); !os.IsNotExist(err) {
		t.Fatalf("rotate created a new credential file for missing path: %v", err)
	}
}
