// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// Job ownership and payload-bound idempotency regression tests (#174, #175).

func TestRemoteJobsAreOwnerScoped(t *testing.T) {
	srv := newJobTestServer(t)
	f := ownerFixture{
		srv:   srv,
		alice: remoteCallerCtx("alice", false),
		bob:   remoteCallerCtx("bob", false),
		admin: remoteCallerCtx("admin", true),
	}
	f.jobA1 = submitJobForUser(t, srv, f.alice, "alice-k1")
	f.jobA2 = submitJobForUser(t, srv, f.alice, "alice-k2")
	f.jobB1 = submitJobForUser(t, srv, f.bob, "bob-k1")
	f.missingMsg = jobMissingMessage(t, srv, f.bob, "job-99999999")

	t.Run("GetJob cross-owner NotFound and uniform", func(t *testing.T) { f.testGet(t) })
	t.Run("CancelJob cross-owner NotFound, owner and admin allowed", func(t *testing.T) { f.testCancel(t) })
	t.Run("WatchJob cross-owner NotFound, owner allowed", func(t *testing.T) { f.testWatch(t) })
	t.Run("ListJobs filtered per user; admin and local see all", func(t *testing.T) { f.testList(t) })
}

type ownerFixture struct {
	srv               *server
	alice, bob, admin context.Context
	jobA1, jobA2      string
	jobB1             string
	missingMsg        string
}

func (f *ownerFixture) testGet(t *testing.T) {
	t.Helper()
	_, err := f.srv.GetJob(f.bob, &gotdv1.GetJobRequest{Header: header(""), JobId: f.jobA1})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("bob GetJob on alice job: err=%v, want NotFound", err)
	}
	if got := status.Convert(err).Message(); got != f.missingMsg {
		t.Fatalf("cross-owner message %q differs from missing-job message %q (existence oracle)", got, f.missingMsg)
	}
	rep, err := f.srv.GetJob(f.alice, &gotdv1.GetJobRequest{Header: header(""), JobId: f.jobA1})
	if err != nil || rep.GetJobId() != f.jobA1 {
		t.Fatalf("alice GetJob on own job: rep=%v err=%v", rep, err)
	}
	if _, err := f.srv.GetJob(f.alice, &gotdv1.GetJobRequest{Header: header(""), JobId: f.jobB1}); status.Code(err) != codes.NotFound {
		t.Fatalf("alice GetJob on bob job: err=%v, want NotFound", err)
	}
}

func (f *ownerFixture) testCancel(t *testing.T) {
	t.Helper()
	_, err := f.srv.CancelJob(f.bob, &gotdv1.CancelJobRequest{Header: header("bob-cancel-a"), JobId: f.jobA1})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("bob CancelJob on alice job: err=%v, want NotFound", err)
	}
	if got := status.Convert(err).Message(); got != f.missingMsg {
		t.Fatalf("CancelJob cross-owner message %q differs from missing message %q", got, f.missingMsg)
	}
	if _, err := f.srv.CancelJob(f.alice, &gotdv1.CancelJobRequest{Header: header("alice-cancel-a2"), JobId: f.jobA2}); err != nil {
		t.Fatalf("alice CancelJob own job: %v", err)
	}
	if _, err := f.srv.CancelJob(f.admin, &gotdv1.CancelJobRequest{Header: header("admin-cancel-b"), JobId: f.jobB1}); err != nil {
		t.Fatalf("admin CancelJob bob job: %v", err)
	}
}

func (f *ownerFixture) testWatch(t *testing.T) {
	t.Helper()
	werr := watchJobDirect(f.srv, f.bob, f.jobA1)
	if status.Code(werr) != codes.NotFound {
		t.Fatalf("bob WatchJob on alice job: err=%v, want NotFound", werr)
	}
	if got := status.Convert(werr).Message(); got != f.missingMsg {
		t.Fatalf("WatchJob cross-owner message %q differs from missing message %q", got, f.missingMsg)
	}
	// jobA1's body fails fast on a nonexistent pointer, so watching own
	// terminal job replays its bounded ring and finishes cleanly.
	if err := watchJobDirect(f.srv, f.alice, f.jobA1); err != nil {
		t.Fatalf("alice WatchJob on own job: %v", err)
	}
}

func (f *ownerFixture) testList(t *testing.T) {
	t.Helper()
	assertListedJobIDs(t, f.srv, f.bob, []string{f.jobB1}, []string{f.jobA1, f.jobA2})
	assertListedJobIDs(t, f.srv, f.alice, []string{f.jobA1, f.jobA2}, []string{f.jobB1})
	assertListedJobIDs(t, f.srv, f.admin, []string{f.jobA1, f.jobA2, f.jobB1}, nil)
	assertListedJobIDs(t, f.srv, context.Background(), []string{f.jobA1, f.jobA2, f.jobB1}, nil)
}

func submitJobForUser(t *testing.T, srv *server, ctx context.Context, key string) string {
	t.Helper()
	locator := filepath.Join(t.TempDir(), "missing-pointer.json")
	rep, err := srv.Pull(ctx, pullMsg(key, locator))
	if err != nil || rep.GetJobId() == "" {
		t.Fatalf("submit job key=%s: rep=%v err=%v", key, rep, err)
	}
	return rep.GetJobId()
}

func jobMissingMessage(t *testing.T, srv *server, ctx context.Context, id string) string {
	t.Helper()
	_, err := srv.GetJob(ctx, &gotdv1.GetJobRequest{Header: header(""), JobId: id})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound for %s, got %v", id, err)
	}
	return status.Convert(err).Message()
}

func watchJobDirect(srv *server, ctx context.Context, jobID string) error {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	st := &fakeWatchStream{ctx: cctx}
	return srv.WatchJob(&gotdv1.WatchJobRequest{Header: header(""), JobId: jobID}, st)
}

func assertListedJobIDs(t *testing.T, srv *server, ctx context.Context, want, absent []string) {
	t.Helper()
	rep, err := srv.ListJobs(ctx, &gotdv1.ListJobsRequest{Header: header("")})
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	got := map[string]bool{}
	for _, j := range rep.GetJobs() {
		got[j.GetJobId()] = true
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("ListJobs missing expected job %s (got %v)", id, got)
		}
	}
	for _, id := range absent {
		if got[id] {
			t.Errorf("ListJobs leaked another owner's job %s", id)
		}
	}
}

// --- Payload-bound idempotency and replay ---

func TestIdempotencyKeyBoundToPayloadAndUser(t *testing.T) {
	t.Run("Submit binds key to payload and owner", testSubmitBindsKeyToPayloadAndOwner)
	t.Run("concurrent Submit is single-flight", testConcurrentSubmitSingleFlight)
	t.Run("replay interceptor binds key to payload per user", testReplayInterceptorPayloadAndUser)
	t.Run("replay interceptor never caches errors or failed replies", func(t *testing.T) {
		t.Run("gRPC error not cached", testReplayDoesNotCacheGRPCError)
		t.Run("non-OK JobReply not cached", testReplayDoesNotCacheFailedJobReply)
	})
	t.Run("replay interceptor handles non-proto request safely", testReplayInterceptorNonProtoSafe)
}

func testSubmitBindsKeyToPayloadAndOwner(t *testing.T) {
	srv := newJobTestServer(t)
	alice := remoteCallerCtx("alice", false)
	bob := remoteCallerCtx("bob", false)
	p1 := filepath.Join(t.TempDir(), "payload-one.pointer")
	p2 := filepath.Join(t.TempDir(), "payload-two.pointer")

	r1, err := srv.Pull(alice, pullMsg("shared-k", p1))
	if err != nil {
		t.Fatalf("first Pull: %v", err)
	}
	rAgain, err := srv.Pull(alice, pullMsg("shared-k", p1))
	if err != nil || rAgain.GetJobId() != r1.GetJobId() {
		t.Fatalf("same user+key+payload did not dedup: first=%s again=%s err=%v", r1.GetJobId(), rAgain.GetJobId(), err)
	}
	if rDiff, err := srv.Pull(alice, pullMsg("shared-k", p2)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("same user+key DIFFERENT payload: rep=%v err=%v, want InvalidArgument", rDiff, err)
	}
	// Different user with the same key and own payload gets an independent job.
	rBob, err := srv.Pull(bob, pullMsg("shared-k", p2))
	if err != nil || rBob.GetJobId() == "" || rBob.GetJobId() == r1.GetJobId() {
		t.Fatalf("different user same key collided: alice=%s bob=%s err=%v", r1.GetJobId(), rBob.GetJobId(), err)
	}
	// Local IPC is a separate owner from any remote user.
	rLocal, err := srv.Pull(context.Background(), pullMsg("shared-k", p1))
	if err != nil || rLocal.GetJobId() == r1.GetJobId() || rLocal.GetJobId() == rBob.GetJobId() {
		t.Fatalf("local IPC collided with remote idempotency key: local=%v alice=%s bob=%s err=%v",
			rLocal, r1.GetJobId(), rBob.GetJobId(), err)
	}
}

func testConcurrentSubmitSingleFlight(t *testing.T) {
	srv := newJobTestServer(t)
	alice := remoteCallerCtx("alice", false)
	p1 := filepath.Join(t.TempDir(), "concurrent-one.pointer")

	const n = 32
	ids := make([]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rep, err := srv.Pull(alice, pullMsg("race-key", p1))
			if rep != nil {
				ids[i] = rep.GetJobId()
			}
			errs[i] = err
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 0; i < n; i++ {
		if errs[i] != nil || ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("concurrent call %d got id=%q err=%v, want all id=%q err=nil", i, ids[i], errs[i], ids[0])
		}
	}
	list, err := srv.ListJobs(alice, &gotdv1.ListJobsRequest{Header: header("")})
	if err != nil {
		t.Fatalf("ListJobs alice: %v", err)
	}
	if len(list.GetJobs()) != 1 {
		t.Fatalf("concurrent same-key submissions created %d jobs, want 1", len(list.GetJobs()))
	}
}

func replayPullCtx(user string) context.Context {
	return context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: user, admin: true})
}

func pullMsg(key, locator string) *gotdv1.PullRequest {
	return &gotdv1.PullRequest{Header: header(key), Locator: locator}
}

func testReplayInterceptorPayloadAndUser(t *testing.T) {
	ic := remoteReplayUnaryInterceptor(newReplayCache(16))
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Pull_FullMethodName}

	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, JobId: fmt.Sprintf("job-%d", calls)}, nil
	}

	ctxA := replayPullCtx("alice")
	first, err := ic(ctxA, pullMsg("k", "locator-A"), info, handler)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	second, err := ic(ctxA, pullMsg("k", "locator-A"), info, handler)
	if err != nil || first != second || calls != 1 {
		t.Fatalf("identical retry did not replay cached response: first=%p second=%p calls=%d err=%v", first, second, calls, err)
	}

	// Same key with a DIFFERENT payload must never return the old reply nor run.
	third, err := ic(ctxA, pullMsg("k", "locator-B"), info, handler)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("same key different payload: resp=%v err=%v, want InvalidArgument", third, err)
	}
	if calls != 1 {
		t.Fatalf("payload-mismatched request executed handler (calls=%d, want 1)", calls)
	}

	// Another user with the same key is independent.
	bobResp, err := ic(replayPullCtx("bob"), pullMsg("k", "locator-B"), info, handler)
	if err != nil || calls != 2 || bobResp == first {
		t.Fatalf("different user same key not independent: resp=%v first=%v calls=%d err=%v", bobResp, first, calls, err)
	}
}

func testReplayDoesNotCacheGRPCError(t *testing.T) {
	ic := remoteReplayUnaryInterceptor(newReplayCache(16))
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Pull_FullMethodName}
	ctx := replayPullCtx("alice")
	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		if calls == 1 {
			return nil, status.Error(codes.Unavailable, "transient backend outage")
		}
		return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, JobId: "recovered-job"}, nil
	}
	if _, err := ic(ctx, pullMsg("err-k", "L"), info, handler); status.Code(err) != codes.Unavailable {
		t.Fatalf("first transient error: %v, want Unavailable", err)
	}
	rep, err := ic(ctx, pullMsg("err-k", "L"), info, handler)
	jr, _ := rep.(*gotdv1.JobReply)
	if err != nil || jr == nil || jr.GetJobId() != "recovered-job" || calls != 2 {
		t.Fatalf("retry after transient error stuck: rep=%v err=%v calls=%d, want retry succeeded on 2nd call", rep, err, calls)
	}
}

func testReplayDoesNotCacheFailedJobReply(t *testing.T) {
	ic := remoteReplayUnaryInterceptor(newReplayCache(16))
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Pull_FullMethodName}
	ctx := replayPullCtx("alice")
	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		if calls == 1 {
			return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, State: gotdv1.JobState_JOB_STATE_FAILED, Message: "failed submission"}, nil
		}
		return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK, JobId: "good-job"}, nil
	}
	if _, err := ic(ctx, pullMsg("jobfail-k", "L"), info, handler); err != nil {
		t.Fatalf("first call transport err: %v", err)
	}
	rep, err := ic(ctx, pullMsg("jobfail-k", "L"), info, handler)
	jr, _ := rep.(*gotdv1.JobReply)
	if err != nil || jr == nil || jr.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK || jr.GetJobId() != "good-job" || calls != 2 {
		t.Fatalf("failed JobReply was cached: rep=%v err=%v calls=%d, want uncached retry OK", rep, err, calls)
	}
}

func testReplayInterceptorNonProtoSafe(t *testing.T) {
	ic := remoteReplayUnaryInterceptor(newReplayCache(16))
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_Prune_FullMethodName}
	ctx := replayPullCtx("admin")
	calls := 0
	handler := func(context.Context, any) (any, error) {
		calls++
		return fmt.Sprintf("resp-%d", calls), nil
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("replay interceptor panicked on non-proto request: %v", r)
		}
	}()
	r1, e1 := ic(ctx, replayRequest("np-key"), info, handler)
	r2, e2 := ic(ctx, replayRequest("np-key"), info, handler)
	if e1 != nil || e2 != nil || calls != 2 || r1 == r2 {
		t.Fatalf("non-proto requests must not be payload-cached: r1=%v r2=%v e1=%v e2=%v calls=%d", r1, r2, e1, e2, calls)
	}
}
