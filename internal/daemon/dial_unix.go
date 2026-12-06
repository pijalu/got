// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package daemon

import (
	"fmt"
	"net"
	"os"

	"google.golang.org/grpc"
)

// dialTarget returns the gRPC target and dial options for the local unix
// socket. The socket lives in a user-only directory (0700), which is the
// transport's credential boundary; the serving code additionally checks peer
// credentials where the platform reports them.
//
// Resolution always goes through the endpoint reference at Layout.Socket —
// the socket itself when the in-root path fits an AF_UNIX sockaddr, or the
// path recorded in the reference file for long state roots. A client must
// never re-derive the bind location from its own environment: two processes
// that agree on the state root must agree on the live endpoint.
func dialTarget(stateDir string) (string, []grpc.DialOption, error) {
	l := NewLayout(stateDir)
	fi, err := os.Stat(l.Socket)
	if err != nil {
		return "", nil, fmt.Errorf("no daemon socket at %s: %w", l.Socket, os.ErrNotExist)
	}
	target := l.Socket
	if fi.Mode()&os.ModeSocket == 0 {
		// Reference file: the bound socket lives out-of-tree and the file
		// names it. A dangling record is the same as no daemon — the socket
		// did not survive whatever cleaned the temporary directory.
		recorded, refErr := readSocketRef(l.Socket)
		if refErr != nil {
			return "", nil, fmt.Errorf("no daemon socket at %s: %w", l.Socket, os.ErrNotExist)
		}
		if _, err := os.Stat(recorded); err != nil {
			return "", nil, fmt.Errorf("daemon socket %s recorded at %s is gone: %w", recorded, l.Socket, os.ErrNotExist)
		}
		target = recorded
	}
	// grpc.NewClient connects lazily; the unix scheme dials the absolute path.
	return "unix://" + target, nil, nil
}

// localListener binds the control listener for one foreground daemon.
func localListener(stateDir string) (net.Listener, func(), error) {
	return listenLocal(stateDir)
}
