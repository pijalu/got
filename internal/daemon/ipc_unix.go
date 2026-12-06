// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import (
	"fmt"
	"net"
	"os"
)

// listenLocal binds the local control socket. The endpoint reference at
// socketPath(stateDir) is the coordination point: when the in-root path
// fits an AF_UNIX sockaddr the socket binds there; a long state root binds
// out-of-tree (bindPath) and the reference file records where, so every
// process that knows the state root resolves the same live endpoint no
// matter what its own environment says about the temporary directory.
//
// A stale endpoint (leftover socket whose connect fails, or a reference
// naming a dead socket) is removed and rebound: refusing would leave the
// daemon permanently unstartable after a crash. An endpoint that answers
// belongs to a live daemon; the caller must reuse or stop it instead of
// stealing the name.
func listenLocal(stateDir string) (net.Listener, func(), error) {
	ref := socketPath(stateDir)
	if bound := bindPath(stateDir); bound != ref {
		return listenLongRoot(ref, bound)
	}

	// Short state root: the reference is the socket itself. A regular file
	// at the endpoint can only be debris — it cannot be a live endpoint —
	// so it is removed before the bind.
	if fi, err := os.Stat(ref); err == nil && fi.Mode()&os.ModeSocket == 0 {
		if err := os.Remove(ref); err != nil {
			return nil, nil, err
		}
	}
	l, err := bindSocket(ref)
	if err != nil {
		return nil, nil, err
	}
	return l, func() { _ = os.Remove(ref) }, nil
}

// listenLongRoot binds a long state root's socket out-of-tree and publishes
// the bind location in the reference file. A live recorded endpoint refuses;
// a stale one is cleaned up and rebound, and the reference is rewritten.
func listenLongRoot(ref, bound string) (net.Listener, func(), error) {
	if target, err := readSocketRef(ref); err == nil {
		if !staleSocket(target) {
			return nil, nil, fmt.Errorf("control socket %s is in use by a live daemon", target)
		}
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return nil, nil, err
		}
	} else if _, statErr := os.Stat(ref); statErr == nil {
		// Unreadable reference debris: it cannot name a live endpoint.
		if err := os.Remove(ref); err != nil {
			return nil, nil, err
		}
	}
	l, err := bindSocket(bound)
	if err != nil {
		return nil, nil, err
	}
	if err := writeSocketRef(ref, bound); err != nil {
		_ = l.Close()
		_ = os.Remove(bound)
		return nil, nil, err
	}
	return l, func() {
		_ = l.Close()
		_ = os.Remove(bound)
		_ = os.Remove(ref)
	}, nil
}

// bindSocket binds one socket path, removing a stale leftover first.
func bindSocket(path string) (net.Listener, error) {
	if _, err := os.Stat(path); err == nil {
		if !staleSocket(path) {
			return nil, fmt.Errorf("control socket %s is in use by a live daemon", path)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return net.Listen("unix", path)
}

// staleSocket reports whether a socket file at path has no live owner. A
// file that is not a socket at all (for example debris from a crashed
// machine) is stale by definition.
func staleSocket(path string) bool {
	c, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return true
	}
	_ = c.Close()
	return false
}
