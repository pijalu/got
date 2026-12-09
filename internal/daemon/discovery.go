// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"io"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/swarm"
)

// errDiscoveryUnavailable reports a daemon whose DHT node could not start:
// the operator asked for discovery, and the process must say so instead of
// silently serving without it.
var errDiscoveryUnavailable = errors.New("start discovery")

// discoveryNode is the part of a DHT node the daemon's lifecycle needs: the
// peer announcer the engine borrows, the signed name-item publisher (§8.5),
// and shutdown. *dhtx.Node satisfies it; tests substitute fakes.
type discoveryNode interface {
	swarm.Announcer
	nameItemPutter
	io.Closer
}

// nameItemPutter publishes one signed mutable item: the repository's name in
// the DHT. Only publisher records reach it, always with the repository's own
// key loaded from its durable state.
type nameItemPutter interface {
	Put(ctx context.Context, key *identity.Key, item dhtx.Item) error
	PutPeerHints(ctx context.Context, key *identity.Key, item dhtx.PeerHintItem) error
}

// discovery is the daemon-owned DHT participant: one node for the whole
// process, opened before the engine so a seed can announce from birth, and
// closed after the engine drained, because nothing may announce through a
// socket that is gone. The node doubles as the announcer; a nil announcer is
// the --no-announce shape — the node stays up because signed name items
// (§8.5) still need the DHT, but no torrent is advertised through it.
type discovery struct {
	node      discoveryNode
	announcer swarm.Announcer
}

// Close releases the node; a handle without a node (discovery off) closes
// as a no-op, so every shutdown path can call it unconditionally.
func (d *discovery) Close() error {
	if d == nil || d.node == nil {
		return nil
	}
	return d.node.Close()
}

// openDiscovery builds the node the resolved policy asks for. A policy with
// discovery off (--offline, the loopback posture) returns a nil handle:
// running without discovery is a mode, not an error. A --no-announce policy
// still opens the node. The bootstrap list comes from the policy alone — the
// recorded decision of the operator — and an explicit list is the whole
// network definition: a private deployment never falls back to the public
// routers.
func openDiscovery(policy NetworkPolicy) (*discovery, error) {
	if policy.Offline() {
		return nil, nil
	}
	cfg, err := (dhtx.Options{Bootstrap: policy.Bootstrap}).Config()
	if err != nil {
		return nil, err
	}
	node, err := dhtx.New(cfg)
	if err != nil {
		return nil, err
	}
	d := &discovery{node: node, announcer: announceFor(policy, node)}
	return d, nil
}

// announceFor decides whether the engine may advertise through the node: a
// --no-announce policy keeps the node (signed name items still need the DHT)
// but hands the engine silence.
func announceFor(policy NetworkPolicy, node discoveryNode) swarm.Announcer {
	if policy.NoAnnounce {
		return nil
	}
	return node
}

// WithDiscoveryOpener replaces the daemon's discovery constructor. Production
// never passes it: the zero opener is openDiscovery, which builds the node
// from the resolved policy. Tests inject fakes to prove wiring, ownership,
// and failure handling without real sockets.
func WithDiscoveryOpener(opener func(NetworkPolicy) (*discovery, error)) ServeOption {
	return func(o *serveOpts) { o.discoveryOpener = opener }
}
