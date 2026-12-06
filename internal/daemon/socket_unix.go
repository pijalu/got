// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pijalu/got/internal/fsx"
)

// maxSunPathBytes is the usable path length for an AF_UNIX sockaddr on the
// strictest supported platform (the BSDs' 104-byte sun_path): state roots
// near the kernel limit must not hand the socket a path that fails to bind.
const maxSunPathBytes = 103

// socketPath is the local IPC endpoint reference under the state root. When
// the plain path fits an AF_UNIX sockaddr it is the socket itself; otherwise
// it is a small file that records where the socket actually binds (bindPath).
//
// The reference is the ONLY coordination point: every process that knows the
// state root resolves the live endpoint through it. Deriving the bind
// location from per-process state (os.TempDir follows $TMPDIR) instead let
// two processes that agreed on the state root disagree on the socket — each
// started its own daemon against one state dir, and registrations landed on
// a daemon no client could then see (the seed-handoff split-brain).
func socketPath(stateDir string) string {
	return filepath.Join(stateDir, "daemon.sock")
}

// bindPath returns where the control socket binds. The reference path is
// used whenever it fits an AF_UNIX sockaddr; a long state root falls back to
// a digest-named socket in the process's temporary directory, and the
// reference file at socketPath publishes the choice.
func bindPath(stateDir string) string {
	ref := socketPath(stateDir)
	if len(ref) <= maxSunPathBytes {
		return ref
	}
	name := fmt.Sprintf("gotd-%x.sock", sha256Prefix(stateDir))
	return filepath.Join(os.TempDir(), name)
}

// sha256Prefix is the first 8 bytes of SHA-256(stateDir) as a hex string.
func sha256Prefix(stateDir string) string {
	sum := sha256.Sum256([]byte(stateDir))
	return hex.EncodeToString(sum[:8])
}

// socketRefMaxBytes bounds a reference file read: one path line is expected,
// anything else is debris.
const socketRefMaxBytes = 1 << 10

// readSocketRef returns the socket path recorded by the reference file, or
// an error when the file is absent or not a plausible reference.
func readSocketRef(ref string) (string, error) {
	data, err := os.ReadFile(ref)
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > socketRefMaxBytes {
		return "", ErrBadState
	}
	target := strings.TrimSpace(string(data))
	if target == "" {
		return "", ErrBadState
	}
	return target, nil
}

// writeSocketRef records the bound socket path atomically, so a crash
// mid-write never leaves a partial reference behind.
func writeSocketRef(ref, bound string) error {
	return fsx.WriteFileAtomic(ref, []byte(bound+"\n"), 0o600)
}
