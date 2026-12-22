// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/sha256"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// The remote plane is reachable by untrusted networks, so every mutation it
// accepts carries extra duties (§8, §9, §10): a replayed request with the same
// idempotency key, payload, and caller must not execute twice (and a reused key
// with a different payload must fail rather than return a stale result), and
// `repo add PATH` must stay inside operator-configured source roots.

const (
	// remoteReplayCapacity bounds the replay cache; remoteReplayTTL retires
	// entries so keys cannot be replayed indefinitely after the fact.
	remoteReplayCapacity = 4096
	remoteReplayTTL      = 30 * time.Minute
)

// remoteMutationMethods are the unary RPCs that change daemon state: repeated
// submission with the same idempotency key and payload returns the first
// successful result rather than publish, stop, prune, or re-limit twice (§9).
// PruneRoot is local-only in its handler and deliberately not replay-cached.
var remoteMutationMethods = map[string]bool{
	gotdv1.Daemon_AddRepository_FullMethodName:    true,
	gotdv1.Daemon_RemoveRepository_FullMethodName: true,
	gotdv1.Daemon_RescanRepository_FullMethodName: true,
	gotdv1.Daemon_SetLimits_FullMethodName:        true,
	gotdv1.Daemon_Stop_FullMethodName:             true,
	gotdv1.Daemon_Prune_FullMethodName:            true,
	gotdv1.Daemon_Pull_FullMethodName:             true,
	gotdv1.Daemon_Publish_FullMethodName:          true,
	gotdv1.Daemon_CancelJob_FullMethodName:        true,
}

// headered matches every generated gotd request: they all expose the shared
// RequestHeader through GetHeader.
type headered interface {
	GetHeader() *gotdv1.RequestHeader
}

// requestPayloadHash computes the canonical deterministic protobuf digest of
// req. ok is false for non-protobuf requests or marshal failures, which callers
// must treat as uncacheable rather than panicking or reusing another payload's
// response.
func requestPayloadHash(req any) (hash [32]byte, ok bool) {
	msg, isProto := req.(proto.Message)
	if !isProto || msg == nil {
		return [32]byte{}, false
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		return [32]byte{}, false
	}
	return sha256.Sum256(raw), true
}

type replayKey struct {
	user   string
	method string
	key    string
}

type replayEntry struct {
	resp    any
	reqHash [32]byte
	last    time.Time
	// seq is a monotonic touch sequence: the cache evicts the entry touched
	// longest ago, which a wall-clock timestamp alone cannot order when the
	// clock ties (fast machines reuse the same instant across operations).
	seq uint64
}

// replayCache remembers one successful response per (identity, method,
// idempotency key, payload hash) so a replayed mutation returns the original
// result instead of executing again. Errors and non-OK replies are never
// cached, so transient failures do not stick for the TTL. The cache is bounded
// in entries and age; concurrent first-time misses may both execute (the
// jobManager single-flight dedups job submissions).
type replayCache struct {
	mu      sync.Mutex
	cap     int
	entries map[replayKey]*replayEntry
	now     func() time.Time
	seq     uint64
}

func newReplayCache(capacity int) *replayCache {
	return &replayCache{
		cap:     capacity,
		entries: make(map[replayKey]*replayEntry, capacity),
		now:     time.Now,
	}
}

// get looks up (user, method, key): a matching payload hash returns the cached
// response (hit=true); a different payload hash under an unexpired key reports
// mismatch=true without evicting the original entry.
func (c *replayCache) get(user, method, key string, reqHash [32]byte) (resp any, hit bool, mismatch bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := replayKey{user, method, key}
	e, ok := c.entries[k]
	if !ok {
		return nil, false, false
	}
	now := c.now()
	if now.Sub(e.last) > remoteReplayTTL {
		delete(c.entries, k)
		return nil, false, false
	}
	if e.reqHash != reqHash {
		return nil, false, true
	}
	c.seq++
	e.seq = c.seq
	e.last = now
	return e.resp, true, false
}

func (c *replayCache) put(user, method, key string, resp any, reqHash [32]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cap <= 0 {
		return
	}
	now := c.now()
	if len(c.entries) >= c.cap {
		c.sweepExpiredLocked(now)
	}
	for len(c.entries) >= c.cap {
		c.evictOldestLocked()
	}
	c.seq++
	c.entries[replayKey{user, method, key}] = &replayEntry{resp: resp, reqHash: reqHash, last: now, seq: c.seq}
}

func (c *replayCache) sweepExpiredLocked(now time.Time) {
	for k, e := range c.entries {
		if now.Sub(e.last) > remoteReplayTTL {
			delete(c.entries, k)
		}
	}
}

func (c *replayCache) evictOldestLocked() {
	var oldestKey replayKey
	var oldestSeq uint64
	first := true
	for k, e := range c.entries {
		if first || e.seq < oldestSeq {
			oldestKey, oldestSeq, first = k, e.seq, false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}

// remoteReplayUnaryInterceptor caches successful mutation responses by
// (user, method, idempotency key) bound to the canonical request payload hash.
// It must sit behind the auth interceptor and outer of PathScrub: entries are
// scoped to the authenticated identity and cached already path-scrubbed.
func remoteReplayUnaryInterceptor(cache *replayCache) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !remoteMutationMethods[info.FullMethod] {
			return handler(ctx, req)
		}
		key := ""
		if h, ok := req.(headered); ok && h.GetHeader() != nil {
			key = h.GetHeader().GetIdempotencyKey()
		}
		if key == "" {
			return handler(ctx, req)
		}
		reqHash, ok := requestPayloadHash(req)
		if !ok {
			return handler(ctx, req)
		}
		user, _ := ctx.Value(remoteUserKey{}).(remoteUser)
		if resp, hit, mismatch := cache.get(user.name, info.FullMethod, key, reqHash); hit {
			return resp, nil
		} else if mismatch {
			return nil, status.Error(codes.InvalidArgument, "idempotency key already used with a different request")
		}
		// Never hold the cache lock across handler execution.
		resp, err := handler(ctx, req)
		if err == nil && isCacheableRemoteReply(resp) {
			cache.put(user.name, info.FullMethod, key, resp, reqHash)
		}
		return resp, err
	}
}

// isCacheableRemoteReply accepts replies with no gRPC error and, when the reply
// carries a machine ErrorCode, only OK or UNSPECIFIED codes (never failed
// JobReply / LimitsReply / PruneReply envelopes).
func isCacheableRemoteReply(resp any) bool {
	if resp == nil {
		return false
	}
	if r, ok := resp.(interface{ GetCode() gotdv1.ErrorCode }); ok {
		code := r.GetCode()
		return code == gotdv1.ErrorCode_ERROR_CODE_OK || code == gotdv1.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	return true
}

// remoteSourceRootUnaryInterceptor restricts remote `repo add PATH` (§10): an
// administrator may register only paths inside the configured source roots,
// and with no roots configured no remote add is accepted at all.
func remoteSourceRootUnaryInterceptor(roots []string) grpc.UnaryServerInterceptor {
	allowed := resolveSourceRoots(roots)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if info.FullMethod != gotdv1.Daemon_AddRepository_FullMethodName {
			return handler(ctx, req)
		}
		add, ok := req.(*gotdv1.AddRepositoryRequest)
		if !ok || !pathInSourceRoots(add.GetPath(), allowed) {
			return nil, status.Error(codes.PermissionDenied,
				"remote repository add is restricted to configured source roots")
		}
		return handler(ctx, req)
	}
}

// resolveSourceRoots normalizes the operator-configured roots to resolved
// absolute paths; missing or invalid roots are dropped (and thus deny more).
func resolveSourceRoots(roots []string) []string {
	if len(roots) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(roots))
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		abs = filepath.Clean(abs)
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	return out
}

// pathInSourceRoots reports whether path resolves strictly inside one of the
// configured roots. Symlinks are resolved so a link inside a root cannot
// smuggle in a target outside it. The root itself is not a source path.
func pathInSourceRoots(path string, roots []string) bool {
	if path == "" || len(roots) == 0 {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else {
		abs = resolveThroughExisting(abs)
	}
	abs = filepath.Clean(abs)
	for _, root := range roots {
		if abs == root {
			return false
		}
		if strings.HasPrefix(abs, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// resolveThroughExisting resolves symlinks along the deepest existing
// ancestor of a not-yet-existing path.
func resolveThroughExisting(path string) string {
	p := path
	for {
		resolved, err := filepath.EvalSymlinks(p)
		if err == nil {
			if p == path {
				return resolved
			}
			return filepath.Join(resolved, strings.TrimPrefix(path, p))
		}
		parent := filepath.Dir(p)
		if parent == p {
			return path
		}
		p = parent
	}
}
