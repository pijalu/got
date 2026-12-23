// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

func TestReplayCacheRoundTrip(t *testing.T) {
	c := newReplayCache(8)
	h1 := sha256.Sum256([]byte("payload-1"))
	h2 := sha256.Sum256([]byte("payload-2"))
	c.put("admin", gotdv1.Daemon_AddRepository_FullMethodName, "k1", "resp", h1)

	resp, hit, mismatch := c.get("admin", gotdv1.Daemon_AddRepository_FullMethodName, "k1", h1)
	if !hit || mismatch {
		t.Fatalf("cached key reported hit=%v mismatch=%v, want hit", hit, mismatch)
	}
	if resp != "resp" {
		t.Fatalf("cached entry corrupted: %v", resp)
	}
	// A replay must stay stable: repeated hits return the same entry.
	if _, hit, mismatch := c.get("admin", gotdv1.Daemon_AddRepository_FullMethodName, "k1", h1); !hit || mismatch {
		t.Fatal("second get missed")
	}
	if _, hit, mismatch := c.get("admin", gotdv1.Daemon_AddRepository_FullMethodName, "other", h1); hit || mismatch {
		t.Fatal("unknown key reported a hit or mismatch")
	}
	assertReplayCachePayloadMismatch(t, c, h1, h2)
}

func assertReplayCachePayloadMismatch(t *testing.T, c *replayCache, h1, h2 [32]byte) {
	t.Helper()
	// Same key with a different payload hash is a mismatch, not a hit, and does
	// not evict the legitimate original entry.
	if resp, hit, mismatch := c.get("admin", gotdv1.Daemon_AddRepository_FullMethodName, "k1", h2); hit || !mismatch || resp != nil {
		t.Fatalf("different payload hash: resp=%v hit=%v mismatch=%v, want mismatch only", resp, hit, mismatch)
	}
	if _, hit, mismatch := c.get("admin", gotdv1.Daemon_AddRepository_FullMethodName, "k1", h1); !hit || mismatch {
		t.Fatal("mismatch evicted or dirtied the original entry")
	}
}

func TestReplayCacheScopesKeys(t *testing.T) {
	c := newReplayCache(8)
	h1 := sha256.Sum256([]byte("payload-1"))
	c.put("admin", gotdv1.Daemon_Prune_FullMethodName, "shared", "a", h1)

	// The same key from a different identity or method must not resolve to
	// another caller's cached response.
	if _, hit, mismatch := c.get("client", gotdv1.Daemon_Prune_FullMethodName, "shared", h1); hit || mismatch {
		t.Fatal("key leaked across users")
	}
	if _, hit, mismatch := c.get("admin", gotdv1.Daemon_Stop_FullMethodName, "shared", h1); hit || mismatch {
		t.Fatal("key leaked across methods")
	}
}

func TestReplayCacheBounded(t *testing.T) {
	c := newReplayCache(3)
	h1 := sha256.Sum256([]byte("payload-1"))
	c.put("u", "m", "k1", 1, h1)
	c.put("u", "m", "k2", 2, h1)
	c.put("u", "m", "k3", 3, h1)
	// Refreshing k1 makes k2 the least recently used entry.
	if _, hit, _ := c.get("u", "m", "k1", h1); !hit {
		t.Fatal("fresh entry missed")
	}
	c.put("u", "m", "k4", 4, h1)
	if len(c.entries) != 3 {
		t.Fatalf("cache grew to %d entries, want bounded 3", len(c.entries))
	}
	if _, hit, _ := c.get("u", "m", "k2", h1); hit {
		t.Fatal("least recently used entry survived eviction")
	}
	for _, k := range []string{"k1", "k3", "k4"} {
		if _, hit, _ := c.get("u", "m", k, h1); !hit {
			t.Fatalf("entry %s evicted early", k)
		}
	}
}

// TestReplayCacheEvictsLeastRecentlyTouched pins the clock so every entry
// carries the same timestamp: eviction must then follow true LRU order by
// insertion/touch sequence, not map iteration luck.
func TestReplayCacheEvictsLeastRecentlyTouched(t *testing.T) {
	c := newReplayCache(3)
	h1 := sha256.Sum256([]byte("payload-1"))
	c.now = func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) }
	c.put("u", "m", "k1", 1, h1)
	c.put("u", "m", "k2", 2, h1)
	c.put("u", "m", "k3", 3, h1)
	if _, hit, _ := c.get("u", "m", "k1", h1); !hit {
		t.Fatal("fresh entry missed")
	}
	c.put("u", "m", "k4", 4, h1)
	if len(c.entries) != 3 {
		t.Fatalf("cache grew to %d entries, want bounded 3", len(c.entries))
	}
	if _, hit, _ := c.get("u", "m", "k2", h1); hit {
		t.Fatal("least recently touched entry survived eviction")
	}
	for _, k := range []string{"k1", "k3", "k4"} {
		if _, hit, _ := c.get("u", "m", k, h1); !hit {
			t.Fatalf("entry %s evicted early", k)
		}
	}
}

func TestReplayCacheExpiry(t *testing.T) {
	now := time.Now()
	h1 := sha256.Sum256([]byte("payload-1"))
	c := newReplayCache(8)
	fake := now
	c.now = func() time.Time { return fake }
	c.put("u", "m", "k1", 1, h1)
	if _, hit, _ := c.get("u", "m", "k1", h1); !hit {
		t.Fatal("live entry missed")
	}
	fake = now.Add(remoteReplayTTL + time.Minute)
	if _, hit, _ := c.get("u", "m", "k1", h1); hit {
		t.Fatal("expired entry still served")
	}
	if len(c.entries) != 0 {
		t.Fatalf("expired entry retained: %d", len(c.entries))
	}
}

// mutationCounter is a minimal unary handler that counts executions and
// returns a marker response, so tests can observe whether a request re-ran.
type mutationCounter struct {
	mu    sync.Mutex
	calls int
	resp  any
}

func (m *mutationCounter) handler(context.Context, any) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.resp, nil
}

func (m *mutationCounter) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

// idempotentProbe is a minimal non-protobuf stand-in carrying only a header:
// the replay interceptor must pass it through uncached without panicking.
type idempotentProbe struct {
	key string
}

func (p *idempotentProbe) GetHeader() *gotdv1.RequestHeader {
	return &gotdv1.RequestHeader{IdempotencyKey: p.key}
}

func replayRequest(key string) *idempotentProbe {
	return &idempotentProbe{key: key}
}

func pruneRequestWithKey(key string, keep int32) *gotdv1.PruneRequest {
	return &gotdv1.PruneRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion, IdempotencyKey: key},
		Keep:   keep,
	}
}

func addRepositoryRequest(path string) *gotdv1.AddRepositoryRequest {
	return &gotdv1.AddRepositoryRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion},
		Path:   path,
	}
}

func TestRemoteReplayInterceptorReplaysMutations(t *testing.T) {
	cache := newReplayCache(16)
	ic := remoteReplayUnaryInterceptor(cache)
	counter := &mutationCounter{resp: &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, Message: "pruned"}}
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Prune_FullMethodName}

	ctx := peerToContext(context.Background(), &mockPeer{addr: "10.0.0.1:1"})
	ctx = remoteMetadataContext(ctx, basicAuth("admin", "admin-pw"))
	// Replay sits behind the auth interceptor in production; emulate the
	// identity it would have attached.
	ctx = context.WithValue(ctx, remoteUserKey{}, remoteUser{name: "admin", admin: true})

	first, err := ic(ctx, pruneRequestWithKey("job-1", 1), info, counter.handler)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	second, err := ic(ctx, pruneRequestWithKey("job-1", 1), info, counter.handler)
	if err != nil {
		t.Fatalf("replayed call: %v", err)
	}
	if first != second {
		t.Fatal("replay returned a different response")
	}
	if counter.count() != 1 {
		t.Fatalf("mutation executed %d times, want exactly 1", counter.count())
	}

	// Same key with a different request payload is InvalidArgument and never
	// runs the handler or returns the old response.
	if _, err := ic(ctx, pruneRequestWithKey("job-1", 99), info, counter.handler); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("same key different payload: err=%v, want InvalidArgument", err)
	}
	if counter.count() != 1 {
		t.Fatalf("mismatched payload executed handler: %d", counter.count())
	}

	// A different key is a fresh mutation, not a replay.
	if _, err := ic(ctx, pruneRequestWithKey("job-2", 1), info, counter.handler); err != nil {
		t.Fatalf("fresh key: %v", err)
	}
	if counter.count() != 2 {
		t.Fatalf("fresh key did not execute: %d", counter.count())
	}
}

func TestRemoteReplayInterceptorIgnoresReadsAndEmptyKeys(t *testing.T) {
	cache := newReplayCache(16)
	ic := remoteReplayUnaryInterceptor(cache)
	counter := &mutationCounter{resp: &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK}}

	ctx := context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: "admin", admin: true})

	// Reads and empty keys must never be cached: every call executes.
	readInfo := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Health_FullMethodName}
	for i := 0; i < 3; i++ {
		if _, err := ic(ctx, &gotdv1.HealthRequest{Header: &gotdv1.RequestHeader{IdempotencyKey: "same"}}, readInfo, counter.handler); err != nil {
			t.Fatalf("read call: %v", err)
		}
	}
	emptyInfo := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Prune_FullMethodName}
	for i := 0; i < 2; i++ {
		if _, err := ic(ctx, pruneRequestWithKey("", 1), emptyInfo, counter.handler); err != nil {
			t.Fatalf("empty key call: %v", err)
		}
	}
	if counter.count() != 5 {
		t.Fatalf("uncached calls executed %d times, want 5", counter.count())
	}
	if len(cache.entries) != 0 {
		t.Fatalf("reads/empty keys cached: %d entries", len(cache.entries))
	}
}

func TestRemoteReplayInterceptorDoesNotCacheErrors(t *testing.T) {
	cache := newReplayCache(16)
	ic := remoteReplayUnaryInterceptor(cache)
	wantErr := errors.New("registry closed")
	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		if calls == 1 {
			return nil, wantErr
		}
		return &gotdv1.StopReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK}, nil
	}
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Stop_FullMethodName}
	ctx := context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: "admin", admin: true})

	if _, first := ic(ctx, pruneRequestWithKey("k", 1), info, handler); !errors.Is(first, wantErr) {
		t.Fatalf("first call: %v, want %v", first, wantErr)
	}
	if len(cache.entries) != 0 {
		t.Fatalf("error cached: %d entries", len(cache.entries))
	}
	resp, again := ic(ctx, pruneRequestWithKey("k", 1), info, handler)
	if again != nil || resp == nil || calls != 2 {
		t.Fatalf("retry after error did not execute cleanly: resp=%v err=%v calls=%d", resp, again, calls)
	}
}

func TestRemoteReplayInterceptorDoesNotCacheNonOKReply(t *testing.T) {
	cache := newReplayCache(16)
	ic := remoteReplayUnaryInterceptor(cache)
	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		code := gotdv1.ErrorCode_ERROR_CODE_INTERNAL
		if calls > 1 {
			code = gotdv1.ErrorCode_ERROR_CODE_OK
		}
		return &gotdv1.JobReply{Code: code, JobId: "j"}, nil
	}
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Pull_FullMethodName}
	ctx := context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: "admin", admin: true})
	_, _ = ic(ctx, pruneRequestWithKey("j", 1), info, handler)
	resp, err := ic(ctx, pruneRequestWithKey("j", 1), info, handler)
	if err != nil || calls != 2 || resp.(*gotdv1.JobReply).GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("non-OK reply cached: resp=%v err=%v calls=%d", resp, err, calls)
	}
}

func TestRemoteSourceRootInterceptor(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")

	counter := &mutationCounter{resp: "added"}
	ic := remoteSourceRootUnaryInterceptor([]string{inside})
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_AddRepository_FullMethodName}
	ctx := context.Background()

	if _, err := ic(ctx, addRepositoryRequest(filepath.Join(inside, "repo.git")), info, counter.handler); err != nil {
		t.Fatalf("path inside the source root refused: %v", err)
	}
	if counter.count() != 1 {
		t.Fatal("allowed path did not reach the handler")
	}
	_, err := ic(ctx, addRepositoryRequest(outside), info, counter.handler)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("path outside source roots: %v, want PermissionDenied", err)
	}
	if counter.count() != 1 {
		t.Fatal("refused path still executed")
	}
	// Non-add methods pass through untouched: the restriction is only for
	// remote `repo add PATH`.
	other := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Status_FullMethodName}
	if _, err := ic(ctx, replayRequest("x"), other, counter.handler); err != nil {
		t.Fatalf("unrelated method refused: %v", err)
	}
}

func TestRemoteSourceRootInterceptorDeniesByDefault(t *testing.T) {
	counter := &mutationCounter{resp: "added"}
	ic := remoteSourceRootUnaryInterceptor(nil) // no roots configured
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_AddRepository_FullMethodName}

	_, err := ic(context.Background(), addRepositoryRequest(t.TempDir()), info, counter.handler)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("add without configured roots: %v, want PermissionDenied", err)
	}
	if counter.count() != 0 {
		t.Fatal("denied add still executed")
	}
}

func TestRemoteSourceRootInterceptorSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	// A symlink inside the root pointing outside must not pass the check.
	escape := filepath.Join(root, "elsewhere")
	if err := os.MkdirAll(escape, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(inside, "jump")
	if err := os.Symlink(escape, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	ic := remoteSourceRootUnaryInterceptor([]string{inside})
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_AddRepository_FullMethodName}
	if _, err := ic(context.Background(), addRepositoryRequest(link), info, func(context.Context, any) (any, error) {
		return nil, nil
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("symlink escape accepted: %v, want PermissionDenied", err)
	}
}
