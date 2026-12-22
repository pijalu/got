// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"io"
	"net"
	"sync/atomic"
	"time"
)

// activityConn records the last time bytes moved in either direction on a
// consumer connection, whether read by the relay loop or written by readPublisher.
type activityConn struct {
	net.Conn
	last *atomic.Int64
}

func (c *activityConn) touch(n int) {
	if n > 0 {
		c.last.Store(time.Now().UnixNano())
	}
}

func (c *activityConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.touch(n)
	return n, err
}

func (c *activityConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.touch(n)
	return n, err
}

func (c *activityConn) CloseWrite() error {
	closeWrite(c.Conn)
	return nil
}

func (s *Server) acquireActive(host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active >= s.config.MaxActive || s.activePerIP[host] >= s.config.MaxActivePerIP {
		return false
	}
	select {
	case <-s.ctxDone:
		return false
	default:
	}
	s.active++
	s.activePerIP[host]++
	return true
}

func (s *Server) releaseActive(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active > 0 {
		s.active--
	}
	if s.activePerIP[host] <= 1 {
		delete(s.activePerIP, host)
	} else {
		s.activePerIP[host]--
	}
}

func (s *Server) hasRoute(hash [20]byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.routes[hash]
	return r != nil && (len(r.holders) > 0 || len(r.idle) > 0)
}

// watchConsumerIdle closes both legs once no bytes have flowed for the idle
// timeout. It exits promptly on stop so every claimed relay reaps its watcher.
func (s *Server) watchConsumerIdle(stop <-chan struct{}, last *atomic.Int64, conns ...net.Conn) {
	timeout := s.config.ConsumerIdleTimeout
	ticker := time.NewTicker(idleCheckInterval(timeout))
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-s.ctxDone:
			return
		case <-ticker.C:
			if time.Since(time.Unix(0, last.Load())) <= timeout {
				continue
			}
			for _, conn := range conns {
				closeStreamNow(conn)
			}
			return
		}
	}
}

func idleCheckInterval(timeout time.Duration) time.Duration {
	interval := timeout / 4
	if interval > 5*time.Second {
		return 5 * time.Second
	}
	if interval < 10*time.Millisecond {
		return 10 * time.Millisecond
	}
	return interval
}

// relayClaimedConsumer copies consumer→publisher while readPublisher forwards
// publisher→consumer, with one shared idle clock and half-close preservation.
func (s *Server) relayClaimedConsumer(reg *registration, tracked *activityConn) {
	stop := make(chan struct{})
	defer close(stop)
	go s.watchConsumerIdle(stop, tracked.last, tracked, reg.stream)
	_, _ = io.CopyBuffer(reg.stream, tracked, make([]byte, 32*1024))
	closeWrite(reg.stream)
	select {
	case <-reg.done:
	case <-s.ctxDone:
	}
	_ = reg.stream.Close()
}

func (s *Server) readPublisher(reg *registration) {
	defer close(reg.done)
	defer s.finishPublisherRead(reg)
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := reg.stream.Read(buffer)
		consumer := reg.getConsumer()
		if n > 0 && !relayPublisherBytes(reg, consumer, buffer[:n]) {
			return
		}
		if readErr != nil {
			if consumer != nil {
				closeWrite(consumer)
			}
			return
		}
	}
}

func relayPublisherBytes(reg *registration, consumer net.Conn, data []byte) bool {
	if consumer == nil {
		_ = reg.stream.Close()
		return false
	}
	if _, err := consumer.Write(data); err != nil {
		_ = reg.stream.Close()
		return false
	}
	return true
}

func (s *Server) finishPublisherRead(reg *registration) {
	if reg.getConsumer() == nil {
		s.removeRegistration(reg)
	} else {
		s.finishRegistration(reg)
	}
}
