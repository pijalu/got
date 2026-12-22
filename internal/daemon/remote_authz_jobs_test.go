// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// These tests pin remote default-deny authorization. Policy tables use
// generated _FullMethodName constants and cross-check ServiceDesc so a newly
// added RPC cannot slip through unclassified or default to non-admin open.

var remoteNonAdminUnarySpec = map[string]bool{
	gotdv1.Daemon_Health_FullMethodName:           true,
	gotdv1.Daemon_Status_FullMethodName:           true,
	gotdv1.Daemon_Statistics_FullMethodName:       true,
	gotdv1.Daemon_GetLimits_FullMethodName:        true,
	gotdv1.Daemon_ListRepositories_FullMethodName: true,
	gotdv1.Daemon_GetJob_FullMethodName:           true,
	gotdv1.Daemon_ListJobs_FullMethodName:         true,
	gotdv1.Daemon_CancelJob_FullMethodName:        true,
}

var remoteNonAdminStreamSpec = map[string]bool{
	gotdv1.Daemon_WatchJob_FullMethodName: true,
}

func generatedUnaryFullMethods() []string {
	return []string{
		gotdv1.Daemon_Health_FullMethodName,
		gotdv1.Daemon_Status_FullMethodName,
		gotdv1.Daemon_Statistics_FullMethodName,
		gotdv1.Daemon_GetLimits_FullMethodName,
		gotdv1.Daemon_SetLimits_FullMethodName,
		gotdv1.Daemon_Stop_FullMethodName,
		gotdv1.Daemon_ListRepositories_FullMethodName,
		gotdv1.Daemon_AddRepository_FullMethodName,
		gotdv1.Daemon_RemoveRepository_FullMethodName,
		gotdv1.Daemon_RescanRepository_FullMethodName,
		gotdv1.Daemon_Pull_FullMethodName,
		gotdv1.Daemon_Publish_FullMethodName,
		gotdv1.Daemon_GetJob_FullMethodName,
		gotdv1.Daemon_ListJobs_FullMethodName,
		gotdv1.Daemon_CancelJob_FullMethodName,
		gotdv1.Daemon_Prune_FullMethodName,
		gotdv1.Daemon_PruneRoot_FullMethodName,
	}
}

func generatedStreamFullMethods() []string {
	return []string{
		gotdv1.Daemon_WatchJob_FullMethodName,
		gotdv1.Publisher_ReceivePack_FullMethodName,
	}
}

func serviceDescriptorMethods(sd *grpc.ServiceDesc, stream bool) map[string]bool {
	out := map[string]bool{}
	if stream {
		for _, m := range sd.Streams {
			out["/"+sd.ServiceName+"/"+m.StreamName] = true
		}
		return out
	}
	for _, m := range sd.Methods {
		out["/"+sd.ServiceName+"/"+m.MethodName] = true
	}
	return out
}

func allRemoteDescriptorMethods(stream bool) map[string]bool {
	out := serviceDescriptorMethods(&gotdv1.Daemon_ServiceDesc, stream)
	for m := range serviceDescriptorMethods(&gotdv1.Publisher_ServiceDesc, stream) {
		out[m] = true
	}
	return out
}

func stringSliceSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		out[s] = true
	}
	return out
}

func assertSameMethodSet(t *testing.T, label string, a, b map[string]bool) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s: sets differ in size: %d vs %d (%v vs %v)", label, len(a), len(b), a, b)
	}
	for k := range a {
		if !b[k] {
			t.Fatalf("%s: %s missing from comparison set (%v vs %v)", label, k, a, b)
		}
	}
}

func TestRemoteNonAdminMethodMatrix(t *testing.T) {
	t.Run("policy covers every service RPC via default-deny", testNonAdminPolicyClassification)
	t.Run("SetLimits remote roles and handler guard", testSetLimitsRolesAndGuard)
	t.Run("PruneRoot handler guard and remote refusal", testPruneRootHandlerGuard)
	t.Run("admin-only mutations refused over real remote listener", testAdminMutationsRefusedOnWire)
}

func testNonAdminPolicyClassification(t *testing.T) {
	unaryFromDesc := allRemoteDescriptorMethods(false)
	streamFromDesc := allRemoteDescriptorMethods(true)

	genUnary := stringSliceSet(generatedUnaryFullMethods())
	if len(generatedUnaryFullMethods()) != 17 {
		t.Fatalf("generated unary count = %d, want 17", len(generatedUnaryFullMethods()))
	}
	assertSameMethodSet(t, "unary _FullMethodName vs ServiceDesc.Methods", genUnary, unaryFromDesc)

	genStream := stringSliceSet(generatedStreamFullMethods())
	if len(generatedStreamFullMethods()) != 2 {
		t.Fatalf("generated stream count = %d, want 2", len(generatedStreamFullMethods()))
	}
	assertSameMethodSet(t, "stream _FullMethodName vs ServiceDesc.Streams", genStream, streamFromDesc)

	assertRolePolicyOnMethods(t, unaryFromDesc, remoteNonAdminUnarySpec, "unary")
	assertRolePolicyOnMethods(t, streamFromDesc, remoteNonAdminStreamSpec, "stream")
}

func assertRolePolicyOnMethods(t *testing.T, methods, nonAdminAllowed map[string]bool, kind string) {
	t.Helper()
	client := remoteUser{name: "client", admin: false}
	admin := remoteUser{name: "admin", admin: true}
	for m := range methods {
		wantAllowed := nonAdminAllowed[m]
		err := authorizeRemote(client, m)
		if wantAllowed && err != nil {
			t.Errorf("non-admin %s %s refused: %v, want allowed", kind, m, err)
		}
		if !wantAllowed && status.Code(err) != codes.PermissionDenied {
			t.Errorf("non-admin %s %s: err=%v (code=%v), want PermissionDenied", kind, m, err, status.Code(err))
		}
		if err := authorizeRemote(admin, m); err != nil {
			t.Errorf("admin %s %s refused by role check: %v", kind, m, err)
		}
	}
}

func remoteCallerCtx(user string, admin bool) context.Context {
	return context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: user, admin: admin})
}

func testSetLimitsRolesAndGuard(t *testing.T) {
	srv, addr, caPath := startAuthzRemoteListener(t, defaultAuthzCreds(t))
	if err := srv.persist(); err != nil {
		t.Fatalf("baseline persist: %v", err)
	}
	cfgPath := NewLayout(srv.root).Config
	before, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read baseline daemon.json: %v", err)
	}
	initialCap := srv.QoS().UploadBytesPerSecond

	admin := dialTestRemote(t, addr, caPath, "admin", "admin-pw")
	alice := dialTestRemote(t, addr, caPath, "alice", "alice-pw")

	t.Run("non-admin over real listener refused and not persisted",
		func(t *testing.T) { assertNonAdminSetLimitsUnchanged(t, alice, srv, cfgPath, before, initialCap) })
	t.Run("direct handler refuses non-admin remote caller", func(t *testing.T) {
		req := &gotdv1.SetLimitsRequest{
			Header: header("direct-nonadmin-limits"),
			Limits: &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: 2},
		}
		if _, err := srv.SetLimits(remoteCallerCtx("alice", false), req); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("direct SetLimits from non-admin remote ctx: err=%v, want PermissionDenied", err)
		}
	})
	adminCall := func(req *gotdv1.SetLimitsRequest) (*gotdv1.LimitsReply, error) {
		return admin.raw.SetLimits(context.Background(), req)
	}
	localCall := func(req *gotdv1.SetLimitsRequest) (*gotdv1.LimitsReply, error) {
		return srv.SetLimits(context.Background(), req)
	}
	t.Run("admin remote SetLimits works", func(t *testing.T) {
		assertSetLimitsCapApplied(t, srv, "admin-limits", 123456, adminCall)
	})
	t.Run("local IPC SetLimits still works", func(t *testing.T) {
		assertSetLimitsCapApplied(t, srv, "local-limits", 654321, localCall)
	})
}

func assertSetLimitsCapApplied(t *testing.T, srv *server, key string, cap int64, call func(*gotdv1.SetLimitsRequest) (*gotdv1.LimitsReply, error)) {
	t.Helper()
	req := &gotdv1.SetLimitsRequest{Header: header(key), Limits: &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: cap}}
	rep, err := call(req)
	if err != nil || rep.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
		t.Fatalf("SetLimits cap=%d: rep=%v err=%v", cap, rep, err)
	}
	if got := srv.QoS().UploadBytesPerSecond; got != cap {
		t.Fatalf("SetLimits upload cap = %d, want %d", got, cap)
	}
}

func assertNonAdminSetLimitsUnchanged(t *testing.T, alice *Client, srv *server, cfgPath string, before []byte, initialCap int64) {
	t.Helper()
	req := &gotdv1.SetLimitsRequest{Header: header("nonadmin-limits"), Limits: &gotdv1.BandwidthLimits{MaxUploadBytesPerSecond: 1}}
	if _, err := alice.raw.SetLimits(context.Background(), req); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("non-admin remote SetLimits: err=%v, want PermissionDenied", err)
	}
	after, rerr := os.ReadFile(cfgPath)
	if rerr != nil {
		t.Fatalf("read daemon.json after refused SetLimits: %v", rerr)
	}
	if string(after) != string(before) {
		t.Fatal("refused non-admin SetLimits changed persisted daemon.json")
	}
	if got := srv.QoS().UploadBytesPerSecond; got != initialCap {
		t.Fatalf("refused non-admin SetLimits changed live upload cap to %d, want %d", got, initialCap)
	}
}

func testPruneRootHandlerGuard(t *testing.T) {
	srv, addr, caPath := startAuthzRemoteListener(t, defaultAuthzCreds(t))
	if err := os.MkdirAll(srv.cacheRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	req := &gotdv1.PruneRequest{Header: header("prune-root-guard"), Keep: 1, DryRun: true, CacheRoot: srv.cacheRoot}

	// Direct handler calls without the path-scrub or auth interceptor: the
	// handler itself must refuse every remote caller, admin or not.
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{{"non-admin", remoteCallerCtx("alice", false)}, {"admin", remoteCallerCtx("admin", true)}} {
		t.Run("direct handler "+tc.name, func(t *testing.T) {
			_, err := srv.PruneRoot(tc.ctx, req)
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("direct PruneRoot from remote %s: err=%v, want PermissionDenied", tc.name, err)
			}
		})
	}

	t.Run("over wire non-admin and admin refused", func(t *testing.T) {
		for _, u := range [][2]string{{"alice", "alice-pw"}, {"admin", "admin-pw"}} {
			c := dialTestRemote(t, addr, caPath, u[0], u[1])
			if _, err := c.raw.PruneRoot(context.Background(), req); status.Code(err) != codes.PermissionDenied {
				t.Fatalf("wire PruneRoot as %s: err=%v, want PermissionDenied", u[0], err)
			}
		}
	})

	t.Run("local IPC PruneRoot still works", func(t *testing.T) {
		rep, err := srv.PruneRoot(context.Background(), req)
		if err != nil || rep.GetCode() != gotdv1.ErrorCode_ERROR_CODE_OK {
			t.Fatalf("local PruneRoot: rep=%+v err=%v, want OK", rep, err)
		}
	})
}

func testAdminMutationsRefusedOnWire(t *testing.T) {
	_, addr, caPath := startAuthzRemoteListener(t, defaultAuthzCreds(t))
	alice := dialTestRemote(t, addr, caPath, "alice", "alice-pw")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if _, err := alice.raw.Pull(ctx, pullMsg("na-pull", "magnet:?xt=urn:btih:0000000000000000000000000000000000000000")); status.Code(err) != codes.PermissionDenied {
		t.Errorf("non-admin wire Pull: err=%v, want PermissionDenied", err)
	}
	if _, err := alice.raw.Publish(ctx, &gotdv1.PublishRequest{Header: header("na-pub"), RepositoryId: "no-such-repo"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("non-admin wire Publish: err=%v, want PermissionDenied", err)
	}
	if _, err := alice.raw.RescanRepository(ctx, &gotdv1.RescanRepositoryRequest{Header: header("na-rescan"), RepositoryId: "no-such-repo"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("non-admin wire RescanRepository: err=%v, want PermissionDenied", err)
	}

	// Non-admin WatchJob is allowed by stream policy: watching an unknown job
	// must fail with NotFound (job missing), never PermissionDenied.
	ws, err := alice.raw.WatchJob(ctx, &gotdv1.WatchJobRequest{Header: header(""), JobId: "job-does-not-exist"})
	if err != nil {
		t.Fatalf("non-admin WatchJob stream open: %v", err)
	}
	if _, err := ws.Recv(); status.Code(err) != codes.NotFound {
		t.Fatalf("non-admin WatchJob on unknown job: err=%v, want NotFound", err)
	}
	assertReceivePackNeedsAdminOnWire(t, ctx, alice, "alice")
}

func assertReceivePackNeedsAdminOnWire(t *testing.T, ctx context.Context, c *Client, user string) {
	t.Helper()
	pub := gotdv1.NewPublisherClient(c.conn)
	rs, err := pub.ReceivePack(ctx)
	if err == nil {
		err = rs.Send(&gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Header{
			Header: &gotdv1.ReceiveHeader{Header: header("na-push"), RepositoryId: "any-repo"},
		}})
		if err == nil {
			_, err = rs.Recv()
		}
	}
	if status.Code(err) != codes.PermissionDenied || !strings.Contains(status.Convert(err).Message(), "administrator") {
		t.Fatalf("non-admin ReceivePack refusal for %s: err=%v, want PermissionDenied naming administrator", user, err)
	}
}

func defaultAuthzCreds(t testingTB) []CredentialRecord {
	t.Helper()
	return []CredentialRecord{
		mustCredentialRecord(t, "admin", "admin-pw", true),
		mustCredentialRecord(t, "alice", "alice-pw", false),
		mustCredentialRecord(t, "bob", "bob-pw", false),
	}
}

// startAuthzRemoteListener runs openRemoteListener (the real production remote
// TLS + Basic + interceptor chain) against a fresh loopback *server.
func startAuthzRemoteListener(t *testing.T, creds []CredentialRecord) (srv *server, addr, caPath string) {
	t.Helper()
	dir := t.TempDir()
	cert, key := generateTestCertificate(t, filepath.Join(dir, "tls"), "127.0.0.1")
	basic := filepath.Join(dir, "basic.json")
	if err := WriteCredentialFile(basic, creds); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	srv, err := newServer(filepath.Join(work, "state"), WithCacheRoot(filepath.Join(work, "cache")), WithNetworkPolicy(LoopbackPolicy()))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() {
		_ = srv.engine.Close()
		if srv.discovery != nil {
			_ = srv.discovery.Close()
		}
	})
	if err := srv.recoverState(); err != nil {
		t.Fatalf("recoverState: %v", err)
	}
	jobsCtx, stopJobs := context.WithCancel(context.Background())
	jobsDone := make(chan struct{})
	go func() {
		defer close(jobsDone)
		srv.jobs.Serve(jobsCtx)
	}()
	t.Cleanup(func() {
		stopJobs()
		<-jobsDone
		srv.jobs.wait()
	})

	cfg := RemoteAccess{ListenAddr: "127.0.0.1:0", TLSCert: cert, TLSKey: key, BasicFile: basic}
	gs, ln, listenAddr, closeLn, err := openRemoteListener(cfg, srv)
	if err != nil {
		t.Fatalf("openRemoteListener: %v", err)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- gs.Serve(ln) }()
	t.Cleanup(func() {
		gs.Stop()
		closeLn()
		<-serveErr
	})
	return srv, listenAddr, cert
}

func dialTestRemote(t *testing.T, addr, caPath, user, pass string) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := DialRemote(ctx, RemoteTarget{Addr: addr, CACert: caPath, User: user, Password: pass})
	if err != nil {
		t.Fatalf("DialRemote %s: %v", user, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}
