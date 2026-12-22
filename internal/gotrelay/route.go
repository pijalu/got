// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"errors"
	"net"
	"time"

	"github.com/hashicorp/yamux"
)

func (s *Server) claimRoute(hash [20]byte, consumer net.Conn) (*registration, error) {
	timer := time.NewTimer(s.config.SetupTimeout)
	defer timer.Stop()
	for {
		s.mu.Lock()
		r := s.routes[hash]
		if r == nil {
			s.mu.Unlock()
			return nil, errors.New("no publisher route for infohash")
		}
		// A registration still waiting to acknowledge is skipped instead of
		// claimed: the loop then waits for the signal that follows the
		// acknowledgement, so a consumer never reaches a stream whose publisher
		// is reading the status byte.
		if len(r.idle) > 0 && r.idle[0].ready {
			reg := r.idle[0]
			r.idle[0] = nil
			r.idle = r.idle[1:]
			s.decrementIdleLocked(reg)
			reg.mu.Lock()
			if reg.closed || reg.consumer != nil {
				reg.mu.Unlock()
				s.mu.Unlock()
				continue
			}
			reg.consumer = consumer
			reg.mu.Unlock()
			s.mu.Unlock()
			return reg, nil
		}
		changed := s.routeChanged
		s.mu.Unlock()
		select {
		case <-changed:
		case <-timer.C:
			return nil, errors.New("publisher route setup timed out")
		case <-s.ctxDone:
			return nil, errors.New("relay closed")
		}
	}
}

func (s *Server) signalRoutesLocked() {
	close(s.routeChanged)
	s.routeChanged = make(chan struct{})
}

func (s *Server) removeRegistration(reg *registration) {
	s.mu.Lock()
	s.removeRegistrationLocked(reg, true)
	s.mu.Unlock()
}

func (s *Server) finishRegistration(reg *registration) {
	s.mu.Lock()
	s.removeRegistrationLocked(reg, false)
	s.mu.Unlock()
}

func (s *Server) removeRegistrationLocked(reg *registration, idleFailure bool) {
	reg.mu.Lock()
	reg.closed = true
	reg.mu.Unlock()
	r := s.routes[reg.hash]
	if r != nil {
		for i, candidate := range r.idle {
			if candidate == reg {
				r.idle = append(r.idle[:i], r.idle[i+1:]...)
				s.decrementIdleLocked(reg)
				break
			}
		}
	}
	delete(reg.publisher.regs, reg)
	// Always prune holders: route ownership covers active claimed streams too
	// and ends as soon as the publisher's last stream for this hash closes.
	s.pruneRouteLocked(reg.hash, reg.publisher)
	if idleFailure {
		_ = reg.stream.Close()
	}
	s.signalRoutesLocked()
}

func (s *Server) pruneRouteLocked(hash [20]byte, publisher *publisherSession) {
	r := s.routes[hash]
	if r == nil {
		return
	}
	for reg := range publisher.regs {
		if reg.hash == hash {
			return
		}
	}
	delete(r.holders, publisher)
	if len(r.holders) == 0 && len(r.idle) == 0 {
		delete(s.routes, hash)
	}
}

func (s *Server) closePublisher(publisher *publisherSession, session *yamux.Session) {
	_ = session.Close()
	s.mu.Lock()
	for reg := range publisher.regs {
		s.removeRegistrationLocked(reg, true)
	}
	for hash, r := range s.routes {
		delete(r.holders, publisher)
		if len(r.holders) == 0 && len(r.idle) == 0 {
			delete(s.routes, hash)
		}
	}
	s.signalRoutesLocked()
	s.mu.Unlock()
}
