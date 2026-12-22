// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// Non-admin allowlisted RPCs stay usable over the real remote listener while
// jobs and streams remain owner-scoped end to end.
func TestRemoteNonAdminAllowlistedMethodsOnWire(t *testing.T) {
	srv, addr, caPath := startAuthzRemoteListener(t, defaultAuthzCreds(t))
	alice := dialTestRemote(t, addr, caPath, "alice", "alice-pw")
	bob := dialTestRemote(t, addr, caPath, "bob", "bob-pw")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	t.Run("read-only and job-list allowlist calls succeed", func(t *testing.T) {
		assertNonAdminReadOnlyCalls(t, ctx, alice)
	})
	t.Run("GetJob and CancelJob on unknown ids are NotFound", func(t *testing.T) {
		if _, err := alice.raw.GetJob(ctx, &gotdv1.GetJobRequest{Header: header(""), JobId: "job-nope"}); status.Code(err) != codes.NotFound {
			t.Fatalf("non-admin GetJob unknown: err=%v, want NotFound", err)
		}
		if _, err := alice.raw.CancelJob(ctx, &gotdv1.CancelJobRequest{Header: header(""), JobId: "job-nope"}); status.Code(err) != codes.NotFound {
			t.Fatalf("non-admin CancelJob unknown: err=%v, want NotFound", err)
		}
	})

	secretPath := filepath.Join(srv.cacheRoot, "wire-private.pointer")
	job, err := srv.jobs.Submit(remoteCallerCtx("alice", false), kindPull, "", [32]byte{}, func(context.Context, jobEmit) error {
		return errors.New("open " + secretPath + ": no such file or directory")
	})
	if err != nil {
		t.Fatal(err)
	}
	<-job.Done()
	forbidden := []string{srv.cacheRoot, secretPath, "wire-private.pointer"}

	t.Run("owner GetJob scrubbed, cross-owner GetJob/CancelJob NotFound", func(t *testing.T) {
		rep, err := alice.raw.GetJob(ctx, &gotdv1.GetJobRequest{Header: header(""), JobId: job.ID})
		if err != nil || rep.GetJobId() != job.ID {
			t.Fatalf("alice GetJob own job over wire: rep=%v err=%v", rep, err)
		}
		assertScrubbedMessage(t, "wire JobReply.Message", rep.GetMessage(), forbidden)
		if _, err := bob.raw.GetJob(ctx, &gotdv1.GetJobRequest{Header: header(""), JobId: job.ID}); status.Code(err) != codes.NotFound {
			t.Fatalf("bob GetJob alice job over wire: err=%v, want NotFound", err)
		}
		if _, err := bob.raw.CancelJob(ctx, &gotdv1.CancelJobRequest{Header: header("bob-x"), JobId: job.ID}); status.Code(err) != codes.NotFound {
			t.Fatalf("bob CancelJob alice job over wire: err=%v, want NotFound", err)
		}
	})
	t.Run("owner WatchJob streams scrubbed terminal events", func(t *testing.T) {
		watchCtx, cancelWatch := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelWatch()
		ws, err := alice.raw.WatchJob(watchCtx, &gotdv1.WatchJobRequest{Header: header(""), JobId: job.ID})
		if err != nil {
			t.Fatalf("alice WatchJob open: %v", err)
		}
		assertScrubbedWatchUntilTerminal(t, ws, forbidden)
	})
}

func assertNonAdminReadOnlyCalls(t *testing.T, ctx context.Context, alice *Client) {
	t.Helper()
	if _, err := alice.raw.Health(ctx, &gotdv1.HealthRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin Health: %v", err)
	}
	if _, err := alice.raw.Status(ctx, &gotdv1.StatusRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin Status: %v", err)
	}
	if _, err := alice.raw.Statistics(ctx, &gotdv1.StatisticsRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin Statistics: %v", err)
	}
	if _, err := alice.raw.GetLimits(ctx, &gotdv1.GetLimitsRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin GetLimits: %v", err)
	}
	if _, err := alice.raw.ListRepositories(ctx, &gotdv1.ListRepositoriesRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin ListRepositories: %v", err)
	}
	if _, err := alice.raw.ListJobs(ctx, &gotdv1.ListJobsRequest{Header: header("")}); err != nil {
		t.Fatalf("non-admin ListJobs: %v", err)
	}
}

func assertScrubbedWatchUntilTerminal(t *testing.T, ws gotdv1.Daemon_WatchJobClient, forbidden []string) {
	t.Helper()
	sawTerminal := false
	for {
		ev, err := ws.Recv()
		if err != nil {
			break
		}
		assertScrubbedMessage(t, "wire JobEvent.Message", ev.GetMessage(), forbidden)
		if ev.GetState() == gotdv1.JobState_JOB_STATE_FAILED {
			sawTerminal = true
		}
	}
	if !sawTerminal {
		t.Fatal("alice WatchJob never delivered FAILED terminal event")
	}
}

func TestJobOwnerKeyAndJobOwnerField(t *testing.T) {
	assertJobOwnerKey(t, context.Background(), localJobOwner, true)
	assertJobOwnerKey(t, remoteCallerCtx("alice", false), "remote:alice", false)
	assertJobOwnerKey(t, remoteCallerCtx("alice", true), "remote:alice", true)
	t.Run("Job.Owner set from caller ctx", assertJobOwnerFields)
}

func assertJobOwnerKey(t *testing.T, ctx context.Context, wantOwner string, wantAdmin bool) {
	t.Helper()
	owner, admin := jobOwnerKey(ctx)
	if owner != wantOwner || admin != wantAdmin {
		t.Fatalf("jobOwnerKey = %q admin=%v, want %q/%v", owner, admin, wantOwner, wantAdmin)
	}
}

func assertJobOwnerFields(t *testing.T) {
	m := newJobManager(defaultJobLimits)
	jLocal, err := m.Submit(context.Background(), "pull", "", [32]byte{}, func(context.Context, jobEmit) error { return nil })
	if err != nil || jLocal.Owner != localJobOwner {
		t.Fatalf("local job Owner = %q (err=%v), want %q", jLocal.Owner, err, localJobOwner)
	}
	jRemote, err := m.Submit(remoteCallerCtx("alice", false), "pull", "", [32]byte{}, func(context.Context, jobEmit) error { return nil })
	if err != nil || jRemote.Owner != "remote:alice" {
		t.Fatalf("remote job Owner = %q (err=%v), want remote:alice", jRemote.Owner, err)
	}
	jBob, err := m.Submit(remoteCallerCtx("bob", false), "pull", "", [32]byte{}, func(context.Context, jobEmit) error { return nil })
	if err != nil || jBob.Owner != "remote:bob" || jBob.ID == jRemote.ID {
		t.Fatalf("bob job not independent: job=%+v err=%v", jBob, err)
	}
}

type captureServerStream struct {
	grpc.ServerStream
	sent []any
}

func (c *captureServerStream) SendMsg(m any) error {
	c.sent = append(c.sent, m)
	return nil
}

func TestRemoteScrubStreamSendMsgAndError(t *testing.T) {
	secretDir := filepath.Join(t.TempDir(), "daemon-secrets")
	secretPath := filepath.Join(secretDir, "inner.pack")
	fullMsg := "open " + secretPath + ": no such file or directory"
	forbidden := []string{secretDir, secretPath, "inner.pack"}

	ic := remotePathScrubStreamInterceptor()
	orig := &gotdv1.JobEvent{
		JobId: "j-9", Sequence: 3, State: gotdv1.JobState_JOB_STATE_FAILED,
		Code: gotdv1.ErrorCode_ERROR_CODE_INTERNAL, Message: fullMsg, Phase: "open " + secretPath,
	}
	capStream := &captureServerStream{}
	err := ic(nil, capStream, &grpc.StreamServerInfo{FullMethod: gotdv1.Daemon_WatchJob_FullMethodName},
		func(_ any, ss grpc.ServerStream) error {
			if err := ss.SendMsg(orig); err != nil {
				return err
			}
			return status.Error(codes.DataLoss, fullMsg)
		})
	if status.Code(err) != codes.DataLoss {
		t.Fatalf("stream error code = %v, want DataLoss (err=%v)", status.Code(err), err)
	}
	assertScrubbedMessage(t, "stream error", status.Convert(err).Message(), forbidden)
	got := sentSingleJobEvent(t, capStream, orig)
	assertScrubbedMessage(t, "JobEvent.Message", got.GetMessage(), forbidden, "no such file")
	assertScrubbedMessage(t, "JobEvent.Phase", got.GetPhase(), forbidden)
	if got.GetCode() != gotdv1.ErrorCode_ERROR_CODE_INTERNAL || got.GetSequence() != 3 || got.GetJobId() != "j-9" {
		t.Fatalf("JobEvent metadata mangled: %+v", got)
	}
	if orig.Message != fullMsg || orig.Phase != "open "+secretPath {
		t.Fatalf("original shared JobEvent mutated: %+v", orig)
	}
}

func sentSingleJobEvent(t *testing.T, capStream *captureServerStream, orig *gotdv1.JobEvent) *gotdv1.JobEvent {
	t.Helper()
	if len(capStream.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(capStream.sent))
	}
	got, ok := capStream.sent[0].(*gotdv1.JobEvent)
	if !ok || got == orig {
		t.Fatalf("stream event was not copied: %T", capStream.sent[0])
	}
	return got
}

func runScrubUnary(t *testing.T, ic grpc.UnaryServerInterceptor, resp any) any {
	t.Helper()
	r, err := ic(context.Background(), nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		return resp, nil
	})
	if err != nil {
		t.Fatalf("scrub unary: %v", err)
	}
	return r
}

func TestRemoteScrubPruneAndStatisticsReplies(t *testing.T) {
	secretDir := filepath.Join(t.TempDir(), "daemon-secrets")
	secretPath := filepath.Join(secretDir, "inner.pack")
	fullMsg := "open " + secretPath + ": no such file or directory"
	forbidden := []string{secretDir, secretPath, "inner.pack"}
	ic := remotePathScrubUnaryInterceptor(&server{})

	pr := &gotdv1.PruneReply{
		Code: gotdv1.ErrorCode_ERROR_CODE_OK, Message: fullMsg,
		RemovedPaths: []string{secretPath}, Removals: []*gotdv1.PruneRemoval{{Path: secretPath}},
	}
	gotPr := runScrubUnary(t, ic, pr).(*gotdv1.PruneReply)
	if len(gotPr.RemovedPaths) != 0 || len(gotPr.Removals) != 0 {
		t.Fatalf("PruneReply paths retained: %+v", gotPr)
	}
	assertScrubbedMessage(t, "PruneReply.Message", gotPr.GetMessage(), forbidden)
	if len(pr.RemovedPaths) != 1 {
		t.Fatal("PruneReply input mutated")
	}

	st := &gotdv1.StatisticsReply{ServedRepositories: []*gotdv1.ServedRepositoryStatistics{
		{Repository: "repo-name", Source: secretPath, LastError: fullMsg},
	}}
	gotSt := runScrubUnary(t, ic, st).(*gotdv1.StatisticsReply)
	d := gotSt.ServedRepositories[0]
	if d.Source != "" || d.Repository != "repo-name" {
		t.Fatalf("Statistics detail Source/Repository wrong: %+v", d)
	}
	assertScrubbedMessage(t, "Statistics LastError", d.GetLastError(), forbidden)
	if st.ServedRepositories[0].Source != secretPath {
		t.Fatal("StatisticsReply input mutated")
	}
}

func TestRemoteScrubLimitsAndStopReplies(t *testing.T) {
	secretDir := filepath.Join(t.TempDir(), "daemon-secrets")
	secretPath := filepath.Join(secretDir, "inner.pack")
	fullMsg := "open " + secretPath + ": no such file or directory"
	forbidden := []string{secretDir, secretPath, "inner.pack"}
	ic := remotePathScrubUnaryInterceptor()

	lr := runScrubUnary(t, ic, &gotdv1.LimitsReply{Message: fullMsg}).(*gotdv1.LimitsReply)
	assertScrubbedMessage(t, "LimitsReply.Message", lr.GetMessage(), forbidden)
	sr := runScrubUnary(t, ic, &gotdv1.StopReply{Message: fullMsg}).(*gotdv1.StopReply)
	assertScrubbedMessage(t, "StopReply.Message", sr.GetMessage(), forbidden)
}
