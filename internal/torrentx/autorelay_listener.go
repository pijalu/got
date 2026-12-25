// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package torrentx

import (
	"net"
	"sync"

	"github.com/pijalu/got/internal/gotrelay"
)

const autoRelayListenerName = "got-auto-relay"

// autoRelayListener is the single long-lived torrent.Listener registered on an
// auto-relay Peer. It never closes while the client lives: anacrolix's
// acceptConnections loops on Accept until client.Close, so returning an error
// on session rotation would spin. Session swaps happen behind it via pumps.
type autoRelayListener struct {
	conns     chan net.Conn
	done      chan struct{}
	closeOnce sync.Once
}

func newAutoRelayListener() *autoRelayListener {
	return &autoRelayListener{
		conns: make(chan net.Conn, 64),
		done:  make(chan struct{}),
	}
}

// Accept blocks until a relayed connection arrives or Close is called.
func (l *autoRelayListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

// Close unblocks Accept. It is idempotent and called only after client.Close.
func (l *autoRelayListener) Close() error {
	l.closeOnce.Do(func() { close(l.done) })
	return nil
}

// Addr names no host or port: net.SplitHostPort fails on it, so anacrolix's
// addrPortOrZero returns 0 (LocalPort ignores it) and IP lookups skip it.
func (l *autoRelayListener) Addr() net.Addr { return autoListenerAddr{} }

type autoListenerAddr struct{}

func (autoListenerAddr) Network() string { return autoRelayListenerName }
func (autoListenerAddr) String() string  { return autoRelayListenerName }

// runAutoPump forwards one publisher's accepted connections into l until pub
// closes, pumpStop closes, or the listener closes. It exits (closing done)
// deterministically once pub.Close and pumpStop have both been closed.
func runAutoPump(pub *gotrelay.Publisher, l *autoRelayListener, pumpStop <-chan struct{}, done chan<- struct{}, wg *sync.WaitGroup) {
	defer wg.Done()
	defer close(done)
	for {
		conn, err := pub.Accept()
		if err != nil {
			return
		}
		if conn == nil {
			continue
		}
		select {
		case l.conns <- conn:
		case <-pumpStop:
			_ = conn.Close()
			return
		case <-l.done:
			_ = conn.Close()
			return
		}
	}
}
