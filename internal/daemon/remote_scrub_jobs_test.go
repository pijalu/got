// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// TestRemoteJobAndErrorPathScrubbing proves server-local filesystem paths are
// kept out of every remote egress channel: JobReply.Message, ListJobsReply
// items, WatchJob JobEvent.Message and returned gRPC error messages — while
// gRPC codes, machine ErrorCode values and local IPC diagnostics stay intact.
func TestRemoteJobAndErrorPathScrubbing(t *testing.T) {
	t.Run("job paths scrubbed over real remote listener", testRemoteJobPathsScrubbedOnWire)
	t.Run("unary interceptor scrubs job replies and errors", func(t *testing.T) {
		f := newScrubFixture(t)
		t.Run("JobReply.Message", f.testJobReply)
		t.Run("ListJobsReply items", f.testListJobsReply)
		t.Run("RepositoryReply and ListRepositoriesReply messages", f.testRepositoryReplies)
		t.Run("errors preserve code and scrub path", f.testErrors)
	})
	t.Run("path scrub interceptor does not enforce PruneRoot auth", testPathScrubHasNoAuthGuard)
}

func testRemoteJobPathsScrubbedOnWire(t *testing.T) {
	srv, addr, caPath := startAuthzRemoteListener(t, defaultAuthzCreds(t))
	admin := dialTestRemote(t, addr, caPath, "admin", "admin-pw")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	secretFile := filepath.Join(srv.cacheRoot, "missing-pointer.json")
	jobID := submitRemotePullAndAwaitFailed(t, ctx, admin, secretFile)

	// Non-vacuous control: local IPC still sees the real server path.
	local, err := srv.GetJob(context.Background(), &gotdv1.GetJobRequest{Header: header(""), JobId: jobID})
	if err != nil {
		t.Fatalf("local GetJob: %v", err)
	}
	if !strings.Contains(local.GetMessage(), srv.cacheRoot) || !strings.Contains(local.GetMessage(), "missing-pointer.json") {
		t.Fatalf("local job message did not contain expected server path (vacuous test risk): %q", local.GetMessage())
	}

	forbidden := []string{srv.root, srv.cacheRoot, secretFile, "missing-pointer.json"}
	assertScrubbedMessage(t, "remote GetJob JobReply.Message", getRemoteJob(t, ctx, admin, jobID).GetMessage(), forbidden, syscall.ENOENT.Error())
	assertRemoteListScrubbed(t, ctx, admin, jobID, forbidden)
	assertRemoteWatchScrubbed(t, ctx, admin, jobID, forbidden)
}

func submitRemotePullAndAwaitFailed(t *testing.T, ctx context.Context, admin *Client, locator string) string {
	t.Helper()
	sub, err := admin.raw.Pull(ctx, pullMsg("", locator))
	if err != nil {
		t.Fatalf("submit failing pull job: %v", err)
	}
	jobID := sub.GetJobId()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r := getRemoteJob(t, ctx, admin, jobID)
		if r.GetState() == gotdv1.JobState_JOB_STATE_FAILED {
			return jobID
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("job %s never failed (locator should be unreadable)", jobID)
	return ""
}

func getRemoteJob(t *testing.T, ctx context.Context, admin *Client, jobID string) *gotdv1.JobReply {
	t.Helper()
	r, err := admin.raw.GetJob(ctx, &gotdv1.GetJobRequest{Header: header(""), JobId: jobID})
	if err != nil {
		t.Fatalf("GetJob(%s): %v", jobID, err)
	}
	return r
}

func assertRemoteListScrubbed(t *testing.T, ctx context.Context, admin *Client, jobID string, forbidden []string) {
	t.Helper()
	lst, err := admin.raw.ListJobs(ctx, &gotdv1.ListJobsRequest{Header: header("")})
	if err != nil {
		t.Fatalf("remote ListJobs: %v", err)
	}
	for _, j := range lst.GetJobs() {
		if j.GetJobId() != jobID {
			continue
		}
		assertScrubbedMessage(t, "remote ListJobsReply item Message", j.GetMessage(), forbidden, syscall.ENOENT.Error())
		if j.GetCode() != gotdv1.ErrorCode_ERROR_CODE_INTERNAL || j.GetState() != gotdv1.JobState_JOB_STATE_FAILED {
			t.Fatalf("ListJobs item code/state mangled: %v / %v", j.GetCode(), j.GetState())
		}
		return
	}
	t.Fatalf("admin ListJobs did not contain submitted job %s", jobID)
}

func assertRemoteWatchScrubbed(t *testing.T, ctx context.Context, admin *Client, jobID string, forbidden []string) {
	t.Helper()
	events := watchAllRemoteEvents(t, ctx, admin, jobID)
	if len(events) == 0 {
		t.Fatalf("WatchJob delivered no events for terminal job %s", jobID)
	}
	sawTerminalMsg := false
	for _, ev := range events {
		if ev.GetSequence() <= 0 {
			t.Fatalf("non-positive event sequence: %+v", ev)
		}
		assertScrubbedMessage(t, "WatchJob JobEvent.Message", ev.GetMessage(), forbidden)
		if ev.GetState() == gotdv1.JobState_JOB_STATE_FAILED {
			assertScrubbedMessage(t, "WatchJob terminal JobEvent.Message", ev.GetMessage(), forbidden, syscall.ENOENT.Error())
			sawTerminalMsg = true
		}
	}
	if !sawTerminalMsg {
		t.Fatal("WatchJob stream had no FAILED terminal event with diagnostic message")
	}
}

func assertScrubbedMessage(t *testing.T, label, msg string, forbidden []string, wantSubstr ...string) {
	t.Helper()
	for _, bad := range forbidden {
		if bad != "" && strings.Contains(msg, bad) {
			t.Errorf("%s leaks %q: %q", label, bad, msg)
		}
	}
	for _, want := range wantSubstr {
		if !strings.Contains(msg, want) {
			t.Errorf("%s lost diagnostic text %q: %q", label, want, msg)
		}
	}
}

func watchAllRemoteEvents(t *testing.T, ctx context.Context, c *Client, jobID string) []*gotdv1.JobEvent {
	t.Helper()
	stream, err := c.raw.WatchJob(ctx, &gotdv1.WatchJobRequest{Header: header(""), JobId: jobID})
	if err != nil {
		t.Fatalf("WatchJob open: %v", err)
	}
	var out []*gotdv1.JobEvent
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("WatchJob Recv: %v", err)
		}
		out = append(out, ev)
	}
}

type scrubFixture struct {
	ic                    grpc.UnaryServerInterceptor
	info                  *grpc.UnaryServerInfo
	secretDir, secretPath string
	msg                   string
	forbidden             []string
}

func newScrubFixture(t *testing.T) *scrubFixture {
	secretDir := filepath.Join(t.TempDir(), "srv-secret")
	secretPath := filepath.Join(secretDir, "nested", "secret-pack.pack")
	return &scrubFixture{
		ic:        remotePathScrubUnaryInterceptor(),
		info:      &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_GetJob_FullMethodName},
		secretDir: secretDir, secretPath: secretPath,
		msg:       "open " + secretPath + ": permission denied",
		forbidden: []string{secretDir, secretPath, "secret-pack.pack"},
	}
}

func (f *scrubFixture) run(handler grpc.UnaryHandler) (any, error) {
	return f.ic(context.Background(), nil, f.info, handler)
}

func (f *scrubFixture) testJobReply(t *testing.T) {
	t.Helper()
	r, err := f.run(func(context.Context, any) (any, error) {
		return &gotdv1.JobReply{Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: f.msg, JobId: "j-1", State: gotdv1.JobState_JOB_STATE_FAILED}, nil
	})
	jr, ok := r.(*gotdv1.JobReply)
	if err != nil || !ok || jr == nil {
		t.Fatalf("unexpected reply %T err=%v", r, err)
	}
	assertScrubbedMessage(t, "JobReply.Message", jr.GetMessage(), f.forbidden, "permission denied")
	if jr.GetCode() != gotdv1.ErrorCode_ERROR_CODE_INTERNAL || jr.GetJobId() != "j-1" || jr.GetState() != gotdv1.JobState_JOB_STATE_FAILED {
		t.Fatalf("JobReply fields mangled: %+v", jr)
	}
}

func (f *scrubFixture) testListJobsReply(t *testing.T) {
	t.Helper()
	r, err := f.run(func(context.Context, any) (any, error) {
		return &gotdv1.ListJobsReply{Jobs: []*gotdv1.JobReply{
			{Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: f.msg, JobId: "j-1"},
			{Code: gotdv1.ErrorCode_ERROR_CODE_CONFLICT, Message: "conflict at " + f.secretPath, JobId: "j-2"},
		}}, nil
	})
	lr, ok := r.(*gotdv1.ListJobsReply)
	if err != nil || !ok || len(lr.GetJobs()) != 2 {
		t.Fatalf("unexpected ListJobsReply %v err=%v", r, err)
	}
	for _, j := range lr.GetJobs() {
		assertScrubbedMessage(t, "ListJobsReply item", j.GetMessage(), f.forbidden)
	}
	if lr.GetJobs()[1].GetCode() != gotdv1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("ListJobsReply item Code changed")
	}
}

func (f *scrubFixture) testRepositoryReplies(t *testing.T) {
	t.Helper()
	r, _ := f.run(func(context.Context, any) (any, error) {
		return &gotdv1.RepositoryReply{
			Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: f.msg,
			Repository: &gotdv1.Repository{Source: f.secretPath, LastError: f.msg},
		}, nil
	})
	rr, _ := r.(*gotdv1.RepositoryReply)
	if rr == nil || rr.GetRepository().GetSource() != "" {
		t.Fatalf("RepositoryReply Source not cleared: %+v", rr)
	}
	assertScrubbedMessage(t, "RepositoryReply.Message", rr.GetMessage(), f.forbidden)
	assertScrubbedMessage(t, "RepositoryReply.LastError", rr.GetRepository().GetLastError(), f.forbidden)

	r2, _ := f.run(func(context.Context, any) (any, error) {
		return &gotdv1.ListRepositoriesReply{Repositories: []*gotdv1.Repository{{Source: f.secretPath, LastError: f.msg}}}, nil
	})
	lr, _ := r2.(*gotdv1.ListRepositoriesReply)
	if lr == nil || len(lr.GetRepositories()) != 1 || lr.GetRepositories()[0].GetSource() != "" {
		t.Fatalf("ListRepositoriesReply Source not cleared: %+v", r2)
	}
	assertScrubbedMessage(t, "ListRepositoriesReply LastError", lr.GetRepositories()[0].GetLastError(), f.forbidden)
}

func (f *scrubFixture) testErrors(t *testing.T) {
	t.Helper()
	_, err := f.run(func(context.Context, any) (any, error) {
		return nil, status.Error(codes.FailedPrecondition, f.msg)
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("error code changed: got %v, want FailedPrecondition (err=%v)", status.Code(err), err)
	}
	assertScrubbedMessage(t, "status error message", status.Convert(err).Message(), f.forbidden, "permission denied")

	_, err = f.run(func(context.Context, any) (any, error) {
		return nil, errors.New(f.msg)
	})
	if err == nil {
		t.Fatal("plain error swallowed into nil")
	}
	assertScrubbedMessage(t, "plain error message", err.Error(), f.forbidden)
}

func testPathScrubHasNoAuthGuard(t *testing.T) {
	ic := remotePathScrubUnaryInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: gotdv1.Daemon_PruneRoot_FullMethodName}
	// Path scrubbing owns redaction only: for PruneRoot (or any method) it must
	// pass the handler's outcome through rather than enforcing role/plane auth.
	want := &gotdv1.PruneReply{Code: gotdv1.ErrorCode_ERROR_CODE_OK}
	got, err := ic(context.Background(), nil, info, func(context.Context, any) (any, error) {
		return want, nil
	})
	if err != nil || got != want {
		t.Fatalf("path scrub interceptor overrode PruneRoot handler outcome: got=%v err=%v, want handler reply", got, err)
	}
}
