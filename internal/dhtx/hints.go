// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/torrentx"
)

// PeerHintSalt separates optional peer hints from the legacy rendezvous item.
// Keeping the records separate lets older readers continue to decode v1 names.
const PeerHintSalt = "got/v1/peers"

const maxPeerHintValueBytes = 1000

// PeerHintItem is the auxiliary record matching one ordinary name item.
type PeerHintItem struct {
	Sequence int64
	InfoHash string
	Peers    []string
}

func (it PeerHintItem) item() Item {
	return Item{Sequence: it.Sequence, InfoHash: it.InfoHash}
}

// PutPeerHints publishes the locator's dialable addresses at an auxiliary
// mutable target. The ordinary name item still names only the snapshot hash.
func (n *Node) PutPeerHints(ctx context.Context, key *identity.Key, it PeerHintItem) error {
	value, err := EncodePeerHints(it)
	if err != nil {
		return err
	}
	return n.putValue(ctx, key, it.item(), PeerHintSalt, value, func(value []byte) (Item, error) {
		decoded, err := DecodePeerHints(value)
		return decoded.item(), err
	})
}

// EncodePeerHints encodes the auxiliary record as v1|hash|peer[|peer...].
func EncodePeerHints(it PeerHintItem) ([]byte, error) {
	if err := ValidateItem(it.item()); err != nil {
		return nil, err
	}
	if len(it.Peers) == 0 {
		return nil, fmt.Errorf("%w: peer hint record is empty", ErrBadItem)
	}
	peers, err := normalizePeerHints(it.Peers)
	if err != nil {
		return nil, err
	}
	value := valuePrefix + it.InfoHash + "|" + strings.Join(peers, "|")
	if len(value) > maxPeerHintValueBytes {
		return nil, fmt.Errorf("%w: peer hint value is %d bytes, limit is %d", ErrBadItem, len(value), maxPeerHintValueBytes)
	}
	return []byte(value), nil
}

// DecodePeerHints parses and validates an auxiliary signed record.
func DecodePeerHints(value []byte) (PeerHintItem, error) {
	if len(value) > maxPeerHintValueBytes {
		return PeerHintItem{}, fmt.Errorf("%w: peer hint value is %d bytes, limit is %d", ErrBadItem, len(value), maxPeerHintValueBytes)
	}
	parts := strings.Split(string(value), "|")
	if len(parts) < 3 || parts[0] != strings.TrimSuffix(valuePrefix, "|") {
		return PeerHintItem{}, fmt.Errorf("%w: malformed peer hint value", ErrBadItem)
	}
	peers, err := normalizePeerHints(parts[2:])
	if err != nil {
		return PeerHintItem{}, err
	}
	it := PeerHintItem{InfoHash: parts[1], Peers: peers}
	if err := ValidateItem(Item{Sequence: 1, InfoHash: it.InfoHash}); err != nil {
		return PeerHintItem{}, err
	}
	return it, nil
}

func normalizePeerHints(peers []string) ([]string, error) {
	out := make([]string, 0, len(peers))
	seen := make(map[string]struct{}, len(peers))
	for _, peer := range peers {
		normalized, err := torrentx.PeerAddr(strings.TrimSpace(peer))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadItem, err)
		}
		if _, duplicate := seen[normalized]; duplicate {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: peer hint record is empty", ErrBadItem)
	}
	return out, nil
}

// PeerHints returns only hints whose signed sequence and snapshot hash exactly
// match the ordinary item. They remain availability hints, never trust inputs.
func (n *Node) PeerHints(ctx context.Context, repoID string, want Item) ([]string, error) {
	pub, err := identity.ParseRepoID(repoID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	target := targetAtSalt(pub, PeerHintSalt)
	for attempt := 0; ; attempt++ {
		replies, queryErr := n.replies(ctx, target)
		if len(replies) > 0 {
			return selectPeerHints(pub, replies, want)
		}
		if !n.retry(ctx, attempt) {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if queryErr != nil {
				return nil, fmt.Errorf("%w: %w", ErrNoItem, queryErr)
			}
			return nil, fmt.Errorf("%w: no signed peer hints for %s", ErrNoItem, repoID)
		}
	}
}

func selectPeerHints(pub []byte, replies []reply, want Item) ([]string, error) {
	var peers []string
	var rejected []error
	for _, candidate := range replies {
		item, err := validateReplyWithDecoder(pub, candidate, PeerHintSalt, DecodePeerHints)
		if err != nil {
			rejected = append(rejected, err)
			continue
		}
		item.Sequence = candidate.seq
		if item.Sequence != want.Sequence || item.InfoHash != want.InfoHash {
			continue
		}
		peers = append(peers, item.Peers...)
	}
	peers = mergePeers(peers)
	if len(peers) > 0 {
		return peers, nil
	}
	if len(rejected) > 0 {
		return nil, fmt.Errorf("%w: %w", ErrNoItem, errors.Join(rejected...))
	}
	return nil, ErrNoItem
}
