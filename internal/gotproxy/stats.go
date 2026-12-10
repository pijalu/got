// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package gotproxy

// Stats is a point-in-time operator/test view of relay resource use.
// PublisherSessions is cumulative authenticated sessions since Listen; the
// other fields are current gauges.
type Stats struct {
	PublisherSessions    int64
	IdleRegistrations    int
	PendingRegistrations int
	ActiveRelays         int
}

// Stats observes counters without interrupting publishers or consumers.
func (s *Server) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Stats{
		PublisherSessions:    s.publisherSessions,
		IdleRegistrations:    s.idle,
		PendingRegistrations: s.pending,
		ActiveRelays:         len(s.active),
	}
}
