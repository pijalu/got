// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package dhtx

import (
	"context"
	"fmt"
	"time"

	"github.com/anacrolix/dht/v2/bep44"
	"github.com/anacrolix/dht/v2/exts/getput"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/dht/v2/traversal"
	"github.com/anacrolix/log"

	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/logx"
)

// This file is the publishing half of the node: signing and putting the mutable
// item that makes a repository name resolvable, plus the small amount of patience
// a cold routing table requires. Reading items lives in node.go, because a lookup
// has to collect several answers to detect equivocation while a put has exactly
// one thing to accomplish.

// maxBootstrapAttempts bounds the retries spent waiting for a cold node to learn a
// peer. Each attempt is a full traversal, which is what triggers the bootstrap, so
// a handful of them covers a slow start without turning a network with nothing on
// it into a long hang.
const maxBootstrapAttempts = 4

// retryDelay separates two attempts at an operation the routing table was not yet
// ready for: long enough for a bootstrap exchange to complete, short enough to be
// invisible in a healthy run.
const retryDelay = 100 * time.Millisecond

// quietLogger drops the library's warnings. Republication is idempotent, so a
// refresh that finds this sequence already stored, or one node out of many that went
// away, is reported as a warning about that node — noise in a publisher's terminal,
// and never the reason an operation succeeded or failed. Errors still print.
func quietLogger() log.Logger { return logx.Logger() }

// putConfirmTimeout bounds the read that checks a put became visible. The
// confirm is not part of the write: it exists so a put that every target
// refused is reported instead of guessed at, and a loopback or LAN answers far
// inside the budget.
const putConfirmTimeout = 5 * time.Second

// Put publishes it at the repository's rendezvous target. Republication is
// idempotent: the same sequence with the same value is accepted, a lower sequence
// is refused, and the sequence in the item is the sequence on the wire.
//
// The put carries no CAS. The store this program ships compares the CAS it
// stored — the value the previous put claimed to have seen — with the CAS of
// the next put, and no get reply ever discloses that value, so one non-zero CAS
// in storage would refuse every future update of the name until the item
// expires (bep44.CheckIncoming). Leaving the field out is legal BEP-44 — "no
// check" — and keeps stored CAS at zero, so updates are accepted for the
// item's whole lifetime. Rollback protection lives on the read side instead:
// the sequences a traversal reports are checked locally before anything is
// written, and at resolve time before anything is trusted.
//
// Success is a confirmation read, not a response count. The library's put
// extension reports per-node refusals as warnings and returns the get phase's
// statistics, so "nodes answered" says nothing about storage. Only when the
// newest sequence visible at the target has caught up is the put reported; a
// put that never becomes visible is retried while the caller's context allows
// and then reported as the failure it is.
//
// A node bootstraps lazily, inside the traversal a put performs, so the first put
// after New can reach nobody even on a machine with working connectivity: it is
// retried while the caller's context allows before "no dht node reachable" is
// reported. A node configured without any bootstrap source has nobody to learn
// from and fails on the first attempt.
func (n *Node) Put(ctx context.Context, key *identity.Key, it Item) error {
	legacy := it
	legacy.InfoHashV2 = ""
	value, err := EncodeItem(legacy)
	if err != nil {
		return err
	}
	if err := n.putValue(ctx, key, legacy, Salt, value, DecodeItem); err != nil {
		return err
	}
	if it.InfoHashV2 == "" {
		return nil
	}
	v2Value, err := EncodeV2Item(it)
	if err != nil {
		return err
	}
	if err := n.putValue(ctx, key, it, V2Salt, v2Value, DecodeV2Item); err != nil {
		return fmt.Errorf("publish required hybrid got/v2 record (legacy got/v1 is still available): %w", err)
	}
	return nil
}

func (n *Node) putValue(ctx context.Context, key *identity.Key, it Item, salt string, value []byte, decode func([]byte) (Item, error)) error {
	signature := signItemAtSalt(key, salt, it.Sequence, value)
	// The traversals below read their logger from the context, so this is where the
	// library's per-node warnings are filtered out.
	ctx = log.ContextWithLogger(ctx, quietLogger())
	for attempt := 0; ; attempt++ {
		_, done, err := n.putAttempt(ctx, key, it, salt, value, signature, decode, attempt)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// putAttempt performs one publish attempt: a put traversal followed by the
// confirmation read. done reports that the network visibly holds the wanted
// sequence. A nil error with done false means the attempt failed but another
// one is worthwhile (no node answered yet, or the network still serves an
// older sequence).
func (n *Node) putAttempt(ctx context.Context, key *identity.Key, it Item, salt string, value, signature []byte, decode func([]byte) (Item, error), attempt int) (int64, bool, error) {
	var putErr error
	stats, err := n.putOnce(ctx, key.Public(), it, salt, value, signature, &putErr)
	if putErr != nil {
		return 0, false, putErr
	}
	if err != nil {
		return 0, false, fmt.Errorf("publish dht item for %s: %w", key.ID(), err)
	}
	if stats == nil || stats.NumResponses == 0 {
		if !n.retry(ctx, attempt) {
			return 0, false, fmt.Errorf("%w: no dht node answered a put for %s; configure GOT_DHT_BOOTSTRAP",
				ErrNoNode, key.ID())
		}
		return 0, false, nil
	}
	visible, err := n.storedSequence(ctx, key.Public(), salt, decode)
	if err != nil {
		return 0, false, fmt.Errorf("confirm dht item for %s: %w", key.ID(), err)
	}
	if visible >= it.Sequence {
		return visible, true, nil
	}
	if !n.retry(ctx, attempt) {
		return visible, false, fmt.Errorf("put dht item for %s: the network still answers sequence %d after %d attempts, wanted %d",
			key.ID(), visible, attempt+1, it.Sequence)
	}
	return visible, false, nil
}

// putOnce performs one put attempt and hands back the rollback refusal, if the
// target already holds a higher sequence.
func (n *Node) putOnce(ctx context.Context, pub []byte, it Item, salt string, value, signature []byte,
	putErr *error,
) (*traversal.Stats, error) {
	var key32 [32]byte
	copy(key32[:], pub)
	return getput.Put(ctx, krpc.ID(targetAtSalt(pub, salt)), n.srv, []byte(salt), func(autoSeq int64) bep44.Put {
		if autoSeq > it.Sequence {
			*putErr = fmt.Errorf("%w: the dht already holds sequence %d, refusing to publish %d",
				ErrRollback, autoSeq, it.Sequence)
			return bep44.Put{}
		}
		put := bep44.Put{
			V:    value,
			K:    &key32,
			Salt: []byte(salt),
			Seq:  it.Sequence,
			// No Cas: the zero value is omitted on the wire (krpc Cas is
			// omitempty), and a stored CAS is what refuses updates forever.
		}
		copy(put.Sig[:], signature)
		return put
	})
}

// storedSequence reads the newest sequence currently visible at the target
// derived from the publisher's public key. It is the confirmation half of a
// put: the traversal a reader would run, judged on the sequence alone.
func (n *Node) storedSequence(ctx context.Context, pub []byte, salt string, decode func([]byte) (Item, error)) (int64, error) {
	target := targetAtSalt(pub, salt)
	ctx, cancel := context.WithTimeout(ctx, putConfirmTimeout)
	defer cancel()
	ctx = log.ContextWithLogger(ctx, quietLogger())
	replies, err := n.replies(ctx, target)
	if len(replies) > 0 {
		item, err := selectItemWithDecoder(pub, replies, salt, decode)
		if err != nil {
			return 0, err
		}
		return item.Sequence, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrNoItem, err)
	}
	return 0, fmt.Errorf("%w: no dht node reachable while confirming a put", ErrNoItem)
}

// retry pauses between attempts and reports whether another one is worthwhile: the
// caller still has time, and this node has somewhere to learn peers from.
func (n *Node) retry(ctx context.Context, attempt int) bool {
	if !n.bootstrap || attempt >= maxBootstrapAttempts {
		return false
	}
	timer := time.NewTimer(retryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
