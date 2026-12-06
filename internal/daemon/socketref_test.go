// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// longStateRoot builds a state root whose endpoint reference cannot fit an
// AF_UNIX sockaddr, forcing the out-of-tree bind with a reference file.
func longStateRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), strings.Repeat("deep/", 30))
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if len(socketPath(root)) <= maxSunPathBytes {
		t.Fatalf("test state root %s does not exercise the long-root fallback", socketPath(root))
	}
	return root
}

// bindResolved binds the long root's endpoint and asserts the full
// reference contract: the reference file names the out-of-tree bind, and
// dialTarget resolves through it to a live listener. The returned cleanup
// closes the listener and removes both endpoint files; registering it with
// t.Cleanup keeps failing tests from leaking sockets.
func bindResolved(t *testing.T, root string) (bound, ref string, cleanup func()) {
	t.Helper()
	l, cleanupFn, err := listenLocal(root)
	if err != nil {
		t.Fatalf("bind long-root control socket: %v", err)
	}
	t.Cleanup(cleanupFn)
	bound = l.Addr().String()
	ref = socketPath(root)

	recorded, err := readSocketRef(ref)
	if err != nil {
		t.Fatalf("read reference after bind: %v", err)
	}
	if recorded != bound {
		t.Fatalf("reference %q does not name the bound socket %q", recorded, bound)
	}
	if bound == ref {
		t.Fatalf("long root bound in-tree at %s; fallback did not engage", bound)
	}
	target, _, err := dialTarget(root)
	if err != nil {
		t.Fatalf("dial through reference: %v", err)
	}
	if want := "unix://" + bound; target != want {
		t.Fatalf("dial target %q, want %q", target, want)
	}
	return bound, ref, cleanupFn
}

// TestLongStateRootBindsThroughAReferenceFile pins the coordination rule:
// when the in-root socket name outgrows AF_UNIX, the socket binds
// out-of-tree and the reference file at Layout.Socket records where, so
// every process that knows the state root resolves the same live endpoint
// regardless of what its own environment says about the temporary
// directory. Without the reference, two processes that agreed on the state
// root but disagreed on $TMPDIR each started their own daemon against one
// state dir — the seed-handoff split-brain.
func TestLongStateRootBindsThroughAReferenceFile(t *testing.T) {
	root := longStateRoot(t)
	bound, ref, cleanup := bindResolved(t, root)

	// A client reaches the resolved endpoint without any bind-path
	// arithmetic of its own.
	conn, err := net.Dial("unix", bound)
	if err != nil {
		t.Fatalf("resolved endpoint is not accepting: %v", err)
	}
	_ = conn.Close()

	// A second binder must see the live daemon through the reference —
	// exactly the check that stops a second daemon from spawning against
	// one state dir.
	_, _, err = listenLocal(root)
	if err == nil || !strings.Contains(err.Error(), "in use by a live daemon") {
		t.Fatalf("second bind %v, want the live-daemon refusal", err)
	}

	// Shutdown removes both the bound socket and the reference.
	shutdownEndpoint(t, root, cleanup, bound, ref)
}

// shutdownEndpoint drives the listener cleanup and verifies that both the
// bound socket and the reference file are gone.
func shutdownEndpoint(t *testing.T, root string, cleanup func(), bound, ref string) {
	t.Helper()
	cleanup()
	if _, err := os.Stat(bound); !os.IsNotExist(err) {
		t.Fatalf("bound socket survived shutdown: %v", err)
	}
	if _, err := os.Stat(ref); !os.IsNotExist(err) {
		t.Fatalf("reference file survived shutdown: %v", err)
	}
	if _, _, err := dialTarget(root); err == nil {
		t.Fatal("dial succeeded after shutdown")
	}
}

// TestShortStateRootHasNoReferenceFile pins the cheap path: when the
// in-root socket name fits AF_UNIX, the socket binds in place and no
// reference file exists to resolve through.
func TestShortStateRootHasNoReferenceFile(t *testing.T) {
	root := t.TempDir()
	if len(socketPath(root)) > maxSunPathBytes {
		t.Skip("host temp paths are too long for the in-tree case")
	}
	l, cleanup, err := listenLocal(root)
	if err != nil {
		t.Fatalf("bind short-root control socket: %v", err)
	}
	t.Cleanup(cleanup)
	if l.Addr().String() != socketPath(root) {
		t.Fatalf("bound %s, want the in-root path", l.Addr().String())
	}
	if _, err := os.Stat(socketPath(root)); err != nil {
		t.Fatalf("socket file missing: %v", err)
	}
	if fi, err := os.Lstat(socketPath(root)); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("endpoint is not a socket: %v (%v)", fi, err)
	}
}

// TestStaleReferenceRebinds covers crash recovery: a reference naming a
// dead socket is cleaned and rebound, and a garbage reference cannot hide a
// startable daemon.
func TestStaleReferenceRebinds(t *testing.T) {
	root := longStateRoot(t)
	ref := socketPath(root)

	// A dangling reference: nothing answers at the recorded path.
	if err := writeSocketRef(ref, filepath.Join(t.TempDir(), "gone.sock")); err != nil {
		t.Fatal(err)
	}
	l, cleanup, err := listenLocal(root)
	if err != nil {
		t.Fatalf("rebind past dangling reference: %v", err)
	}
	t.Cleanup(cleanup)
	if _, err := readSocketRef(ref); err != nil {
		t.Fatalf("reference not rewritten: %v", err)
	}
	if recorded, _ := readSocketRef(ref); recorded != l.Addr().String() {
		t.Fatalf("reference %q, want the fresh bind %q", recorded, l.Addr().String())
	}
}
