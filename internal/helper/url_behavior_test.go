// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package helper_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pijalu/got/internal/helper"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/pointer"
)

func validRepoID(t *testing.T) string {
	t.Helper()
	id, err := identity.RepoIDFromPayload(bytes.Repeat([]byte{9}, identity.IDPayloadSize))
	if err != nil {
		t.Fatalf("RepoIDFromPayload: %v", err)
	}
	return id
}

func fileURLForTest(path string) string {
	p := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func TestOptionRepliesUnsupported(t *testing.T) {
	out, err := serve(t, "got::/tmp/pointer.json",
		"capabilities\noption depth 1\noption filter blob:none\noption progress true\n\n")
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	want := "option\nconnect\n\nunsupported\nunsupported\nunsupported\n"
	if out != want {
		t.Fatalf("option reply framing = %q, want %q", out, want)
	}

	out, err = serve(t, "got::/tmp/pointer.json", "option verbosity 1\n")
	if err != nil {
		t.Fatalf("Serve single option: %v", err)
	}
	if out != "unsupported\n" {
		t.Fatalf("single option reply = %q, want %q", out, "unsupported\n")
	}
}

func TestServeFetchURLFormsDecodePaths(t *testing.T) {
	t.Setenv("GOT_DHT", "off")
	t.Setenv("GOT_NO_DAEMON", "1")
	missingPtr := filepath.Join(t.TempDir(), "missing dir", "pointer.json")
	for _, remote := range []string{
		"got://" + fileURLForTest(missingPtr),
		"got::" + fileURLForTest(missingPtr),
		fileURLForTest(missingPtr),
		"got://" + filepath.ToSlash(missingPtr),
		"got::" + missingPtr,
		missingPtr,
	} {
		checkServeFetchLocalPathError(t, remote, missingPtr)
	}
}

func checkServeFetchLocalPathError(t *testing.T, remote, missingPtr string) {
	t.Helper()
	_, err := serve(t, remote, "connect git-upload-pack\n")
	if err == nil {
		t.Fatalf("Serve(%q) upload-pack succeeded on missing pointer", remote)
	}
	msg := err.Error()
	if !strings.Contains(msg, "read "+missingPtr+":") {
		t.Errorf("Serve(%q) error %q does not read decoded local path %q", remote, msg, missingPtr)
	}
	if strings.Contains(msg, "%20") || strings.Contains(msg, "got://file:") {
		t.Errorf("Serve(%q) error %q still carries raw URL syntax", remote, msg)
	}
}

func TestServeEmptyGotURLRefusedCleanly(t *testing.T) {
	t.Setenv("GOT_NO_DAEMON", "1")
	_, err := serve(t, "got://", "connect git-upload-pack\n")
	if err == nil || !strings.Contains(err.Error(), "empty") || strings.Contains(err.Error(), "stat") {
		t.Fatalf("Serve(got://) error = %v, want clean empty-locator error without stat", err)
	}
}

func TestServeRefusesNonLocalFileAuthority(t *testing.T) {
	for _, tc := range []struct {
		remote string
		input  string
	}{
		{remote: "got://file://remotehost/share/x.json", input: "connect git-upload-pack\n"},
		{remote: "file://remotehost/share/x.json", input: "connect git-receive-pack\n"},
		{remote: "got::file://remotehost/share/x.json", input: "connect git-receive-pack\n"},
	} {
		checkServeNonLocalHostError(t, tc.remote, tc.input)
	}
}

func checkServeNonLocalHostError(t *testing.T, remote, input string) {
	t.Helper()
	_, err := serve(t, remote, input)
	if err == nil || !strings.Contains(err.Error(), "is not local") {
		t.Fatalf("Serve(%q, %q) error = %v, want non-local host refusal", remote, input, err)
	}
	if strings.Contains(err.Error(), "stat") {
		t.Fatalf("Serve(%q) tried to stat a remote authority: %v", remote, err)
	}
}

func TestServeReceivePackFileURIs(t *testing.T) {
	t.Setenv("GOT_NO_DAEMON", "1")
	t.Setenv("GOT_DAEMON_ENDPOINT", "")
	dir := filepath.Join(t.TempDir(), "push ptr")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ptrPath := filepath.Join(dir, "pointer.json")
	doc := fmt.Sprintf(`{"format":%d,"repository":%q,"sequence":2,`+
		`"snapshot":"snapshot.json","snapshotSha256":%q,`+
		`"artifacts":[{"infoHash":%q,"torrent":"artifact.torrent"}]}`,
		pointer.Format, validRepoID(t), strings.Repeat("a", 64), "b73d4b9215cf138fc16d56bae909f494df863696")
	if err := os.WriteFile(ptrPath, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, remote := range []string{
		ptrPath,
		"got::" + ptrPath,
		fileURLForTest(ptrPath),
		"got::" + fileURLForTest(ptrPath),
		"got://" + fileURLForTest(ptrPath),
		"got://" + filepath.ToSlash(ptrPath),
	} {
		_, err := serve(t, remote, "connect git-receive-pack\n")
		// Pointer resolution must succeed (so NOT ErrPushNeedsPointer) and then
		// fail at daemon dialing because GOT_NO_DAEMON=1 disables daemon policy.
		if !errors.Is(err, helper.ErrPushNeedsDaemon) {
			t.Errorf("Serve(%q) receive-pack error = %v, want ErrPushNeedsDaemon after reading %q", remote, err, ptrPath)
		}
	}
}
