// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotrelay

import (
	"fmt"
	"net"
)

// Live publisher session and idle quota accounting. All functions whose names
// end in Locked require s.mu to be held by the caller.

func (s *Server) beginPublisherSession(host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.publisherSessions >= int64(s.config.MaxPublishers) || s.publishersPerIP[host] >= s.config.MaxPublishersPerIP {
		return false
	}
	select {
	case <-s.ctxDone:
		return false
	default:
	}
	s.publisherSessions++
	s.publishersPerIP[host]++
	return true
}

func (s *Server) endPublisherSession(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.publisherSessions > 0 {
		s.publisherSessions--
	}
	if s.publishersPerIP[host] <= 1 {
		delete(s.publishersPerIP, host)
	} else {
		s.publishersPerIP[host]--
	}
}

func (s *Server) publisherSessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int(s.publisherSessions)
}

func (s *Server) idlePerIPCount(host string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.idlePerIP[host]
}

func (s *Server) checkRouteOwnershipLocked(reg *registration) error {
	if s.config.AllowSharedRoutes {
		return nil
	}
	r := s.routes[reg.hash]
	if r == nil || !routeConflictLocked(r, reg.publisher) {
		return nil
	}
	return fmt.Errorf("%w: infohash %x already held by another publisher session", errRouteConflict, reg.hash)
}

func routeConflictLocked(r *route, publisher *publisherSession) bool {
	for holder := range r.holders {
		if holder != publisher {
			return true
		}
	}
	return false
}

func (s *Server) idleLimitReachedLocked(publisher *publisherSession) bool {
	return s.idle >= s.config.MaxIdle ||
		s.idlePerIP[publisher.host] >= s.config.MaxIdlePerPublisher ||
		publisher.idle >= s.config.MaxIdlePerPublisher
}

func (s *Server) replaceIdleLocked(r *route, reg *registration) net.Conn {
	for i, existing := range r.idle {
		if existing.publisher != reg.publisher {
			continue
		}
		existing.mu.Lock()
		existing.closed = true
		existing.mu.Unlock()
		delete(reg.publisher.regs, existing)
		r.idle[i] = reg
		reg.publisher.regs[reg] = struct{}{}
		return existing.stream
	}
	return nil
}

func (s *Server) addIdleLocked(r *route, reg *registration) {
	r.holders[reg.publisher] = struct{}{}
	r.idle = append(r.idle, reg)
	reg.publisher.regs[reg] = struct{}{}
	reg.publisher.idle++
	s.idle++
	s.idlePerIP[reg.publisher.host]++
}

func (s *Server) decrementIdleLocked(reg *registration) {
	if s.idle > 0 {
		s.idle--
	}
	if reg.publisher.idle > 0 {
		reg.publisher.idle--
	}
	host := reg.publisher.host
	if s.idlePerIP[host] <= 1 {
		delete(s.idlePerIP, host)
	} else {
		s.idlePerIP[host]--
	}
}
