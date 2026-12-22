// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

const (
	healthyUnderSlowlorisBudget = 300 * time.Millisecond
	panicChildEnv               = "GOT_G4_PANIC_RECOVERY_CHILD"
)

// remoteLoopbackTLSConfig mirrors DialRemote's TLS policy: TLS 1.3,
// X25519MLKEM768 only, pinned loopback CA, and ML-DSA-87 chain verification.
func remoteLoopbackTLSConfig(t *testing.T, caPath string) *tls.Config {
	t.Helper()
	pem, err := os.ReadFile(caPath)
	if err != nil {
		t.Fatalf("read test CA: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("test CA unreadable")
	}
	cfg := remoteTLSConfig()
	cfg.RootCAs = pool
	cfg.ServerName = "127.0.0.1"
	cfg.VerifyConnection = verifyRemoteConnection
	cfg.NextProtos = []string{"h2"}
	return cfg
}

// assertHealthyHandshakeAndRPC checks both a raw tls.Client handshake and a
// real Basic-authenticated Health RPC complete well inside budget.
func assertHealthyHandshakeAndRPC(t *testing.T, addr, caPath string, budget time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	tlsCfg := remoteLoopbackTLSConfig(t, caPath)
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		t.Fatalf("dial tcp behind silent socket: %v", err)
	}
	start := time.Now()
	tc := tls.Client(raw, tlsCfg)
	err = tc.HandshakeContext(ctx)
	tlsElapsed := time.Since(start)
	if err != nil {
		_ = raw.Close()
		t.Fatalf("healthy TLS handshake behind silent socket failed after %v: %v", tlsElapsed, err)
	}
	state := tc.ConnectionState()
	_ = tc.Close()
	if state.Version != tls.VersionTLS13 || state.CurveID != tls.X25519MLKEM768 {
		t.Errorf("negotiated TLS version=0x%x curve=%v, want TLS 1.3 + X25519MLKEM768", state.Version, state.CurveID)
	}
	if tlsElapsed >= budget {
		t.Errorf("healthy TLS handshake behind silent socket took %v, want < %v", tlsElapsed, budget)
	}

	rpcStart := time.Now()
	client, err := DialRemote(ctx, RemoteTarget{Addr: addr, CACert: caPath, User: "client", Password: "client-pw"})
	if err != nil {
		t.Fatalf("DialRemote: %v", err)
	}
	defer func() { _ = client.Close() }()
	reply, err := client.Health(ctx)
	rpcElapsed := time.Since(rpcStart)
	if err != nil {
		t.Fatalf("healthy Health RPC behind silent socket failed after %v: %v", rpcElapsed, err)
	}
	if !reply.GetReady() {
		t.Errorf("healthy Health RPC reported not ready")
	}
	// scrypt KDF (N=32768) is deliberately slow: one Verify costs ~315ms
	// under -race on this host. The strict <300ms budget guards the TLS
	// handshake above; RPC asserts non-starved completion well under the
	// test handshake timeout multiplied by the silent-socket count.
	const rpcStarvationCeiling = 2 * time.Second
	if rpcElapsed >= rpcStarvationCeiling {
		t.Errorf("healthy Health RPC starved behind silent socket: took %v, want < %v", rpcElapsed, rpcStarvationCeiling)
	}
}

func dialSilentTCP(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial silent tcp: %v", err)
	}
	return c
}

func openSilentTCPConns(t *testing.T, addr string, n int) []net.Conn {
	t.Helper()
	conns := make([]net.Conn, 0, n)
	for i := 0; i < n; i++ {
		conns = append(conns, dialSilentTCP(t, addr))
	}
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return conns
}

// TestRemoteListenerSlowlorisDoesNotBlockHealthyHandshake proves one silent
// TCP socket cannot stall TLS handshakes for other clients (#172).
func TestRemoteListenerSlowlorisDoesNotBlockHealthyHandshake(t *testing.T) {
	addr, caPath, _ := startRemoteDaemonRemote(t, func(r *RemoteAccess) {
		r.handshakeTimeout = time.Second
	})

	silent := dialSilentTCP(t, addr)
	defer func() { _ = silent.Close() }()
	// Let the server accept the silent socket before the healthy client dials.
	time.Sleep(50 * time.Millisecond)

	assertHealthyHandshakeAndRPC(t, addr, caPath, healthyUnderSlowlorisBudget)
}

// TestRemoteListenerMultiSocketSlowlorisAndSlotRecovery proves many silent
// sockets neither starve healthy handshakes nor leak connection-cap slots.
func TestRemoteListenerMultiSocketSlowlorisAndSlotRecovery(t *testing.T) {
	addr, caPath, _ := startRemoteDaemonRemote(t, func(r *RemoteAccess) {
		r.handshakeTimeout = time.Second
	})

	openSilentTCPConns(t, addr, 16)
	time.Sleep(50 * time.Millisecond)
	assertHealthyHandshakeAndRPC(t, addr, caPath, healthyUnderSlowlorisBudget)

	// Occupy every connection-cap slot with silent sockets, then check that
	// the cap still refuses extras and that timeouts release the slots.
	rest := openSilentTCPConns(t, addr, remoteMaxConns-16)
	time.Sleep(50 * time.Millisecond)
	assertRefusedOverCap(t, addr)
	assertServerClosedConns(t, rest, 4*time.Second)
	assertHealthyHandshakeAndRPC(t, addr, caPath, healthyUnderSlowlorisBudget)
}

func assertRefusedOverCap(t *testing.T, addr string) {
	t.Helper()
	c := dialSilentTCP(t, addr)
	defer func() { _ = c.Close() }()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatalf("connection beyond remoteMaxConns=%d was not closed by the server", remoteMaxConns)
	}
}

func assertServerClosedConns(t *testing.T, conns []net.Conn, budget time.Duration) {
	t.Helper()
	for i, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(budget))
		_, err := c.Read(make([]byte, 1))
		if err == nil {
			t.Fatalf("silent conn %d still open past handshake timeout", i)
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			t.Fatalf("silent conn %d timed out in test read instead of being closed by server", i)
		}
	}
}

// TestRemoteHandshakeTimeoutDoesNotKillEstablishedRPC proves clearing the
// handshake deadline after ServerHandshake keeps idle/unary and streaming
// RPCs alive well past the handshake timeout.
func TestRemoteHandshakeTimeoutDoesNotKillEstablishedRPC(t *testing.T) {
	t.Run("unary after idle past timeout", func(t *testing.T) {
		addr, caPath, _ := startRemoteDaemonRemote(t, func(r *RemoteAccess) {
			r.handshakeTimeout = 200 * time.Millisecond
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		client, err := DialRemote(ctx, RemoteTarget{Addr: addr, CACert: caPath, User: "client", Password: "client-pw"})
		if err != nil {
			t.Fatalf("DialRemote: %v", err)
		}
		defer func() { _ = client.Close() }()

		if _, err := client.Health(ctx); err != nil {
			t.Fatalf("initial Health: %v", err)
		}
		time.Sleep(450 * time.Millisecond)
		if _, err := client.Health(ctx); err != nil {
			t.Fatalf("Health after idle past handshake timeout (stale socket deadline?): %v", err)
		}
		if _, err := client.Status(ctx); err != nil {
			t.Fatalf("Status after idle past handshake timeout: %v", err)
		}
	})
	t.Run("stream open across timeout", testStreamSurvivesHandshakeTimeout)
}

func testStreamSurvivesHandshakeTimeout(t *testing.T) {
	const hsTimeout = 200 * time.Millisecond
	addr, caPath, srv := startRemoteJobListener(t, hsTimeout)

	started := make(chan struct{})
	resume := make(chan struct{})
	// Owner matches the non-admin "client" remote account watching below.
	ownerCtx := context.WithValue(context.Background(), remoteUserKey{}, remoteUser{name: "client", admin: false})
	job, err := srv.jobs.Submit(ownerCtx, "pull", "", [32]byte{}, func(ctx context.Context, emit jobEmit) error {
		emit(JobUpdate{State: gotdv1.JobState_JOB_STATE_RESOLVING, Phase: "before-wait"})
		close(started)
		select {
		case <-resume:
			emit(JobUpdate{State: gotdv1.JobState_JOB_STATE_DOWNLOADING, Phase: "after-wait"})
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	if err != nil {
		t.Fatalf("submit job: %v", err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("job never started")
	}
	var resumeOnce sync.Once
	releaseJob := func() { resumeOnce.Do(func() { close(resume) }) }
	defer releaseJob()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client, err := DialRemote(ctx, RemoteTarget{Addr: addr, CACert: caPath, User: "client", Password: "client-pw"})
	if err != nil {
		t.Fatalf("DialRemote: %v", err)
	}
	defer func() { _ = client.Close() }()

	stream, err := client.WatchJob(ctx, job.ID, 0)
	if err != nil {
		t.Fatalf("WatchJob: %v", err)
	}
	ev, err := stream.Recv()
	if err != nil {
		t.Fatalf("WatchJob initial Recv: %v", err)
	}
	if ev.GetPhase() != "before-wait" {
		t.Fatalf("first WatchJob event phase = %q, want before-wait", ev.GetPhase())
	}

	// Keep the stream idle past twice the handshake timeout, then drive both
	// a unary RPC on the same connection and the stream to completion.
	time.Sleep(450 * time.Millisecond)
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("unary Health on stream's connection after handshake timeout: %v", err)
	}
	releaseJob()
	assertWatchSeesPhase(t, stream, "after-wait")
}

func assertWatchSeesPhase(t *testing.T, stream grpc.ServerStreamingClient[gotdv1.JobEvent], want string) {
	t.Helper()
	for i := 0; i < 16; i++ {
		ev, err := stream.Recv()
		if err != nil {
			t.Fatalf("WatchJob Recv while waiting for %q (stream cut by stale deadline?): %v", want, err)
		}
		if ev.GetPhase() == want {
			return
		}
	}
	t.Fatalf("WatchJob never emitted phase %q within 16 events", want)
}

// startRemoteJobListener runs openRemoteListener against a real *server whose
// job queue is live, so tests can drive WatchJob without a full Serve loop.
func startRemoteJobListener(t *testing.T, hsTimeout time.Duration) (addr, caPath string, srv *server) {
	t.Helper()
	dir := t.TempDir()
	cert, key := generateTestCertificate(t, filepath.Join(dir, "tls"), "127.0.0.1")
	basic := filepath.Join(dir, "basic.json")
	if err := WriteCredentialFile(basic, []CredentialRecord{
		mustCredentialRecord(t, "client", "client-pw", false),
	}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "state")
	srv, err := newServer(root, WithCacheRoot(filepath.Join(dir, "cache")), WithNetworkPolicy(LoopbackPolicy()))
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

	cfg := RemoteAccess{
		ListenAddr:       "127.0.0.1:0",
		TLSCert:          cert,
		TLSKey:           key,
		BasicFile:        basic,
		handshakeTimeout: hsTimeout,
	}
	gs, ln, addr, closeLn, err := openRemoteListener(cfg, srv)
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
	return addr, cert, srv
}

// panicTestDaemonServer panics inside real unary and stream handlers to prove
// the remote gRPC server recovers panics at the transport boundary.
type panicTestDaemonServer struct {
	gotdv1.UnimplementedDaemonServer
}

func (panicTestDaemonServer) Health(context.Context, *gotdv1.HealthRequest) (*gotdv1.HealthReply, error) {
	panic("boom secret-path /tmp/xyz")
}

func (panicTestDaemonServer) WatchJob(*gotdv1.WatchJobRequest, gotdv1.Daemon_WatchJobServer) error {
	panic("stream boom secret-path /tmp/xyz")
}

type panicTestStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s panicTestStream) Context() context.Context { return s.ctx }

func assertGenericInternal(t *testing.T, label string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected Internal error, got nil", label)
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("%s: code = %v, want Internal (err=%v)", label, status.Code(err), err)
	}
	for _, leak := range []string{"boom", "secret-path", "/tmp/xyz", "scrypt"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("%s: client error %q leaks panic detail %q", label, err.Error(), leak)
		}
	}
}

// TestRemotePanicRecoveryInterceptors runs inside a child process so a RED
// failure is a reported crash of the child, never a dead parent test binary.
func TestRemotePanicRecoveryInterceptors(t *testing.T) {
	if os.Getenv(panicChildEnv) == "1" {
		runRemotePanicChildChecks(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRemotePanicRecoveryInterceptors$", "-test.v")
	cmd.Env = append(os.Environ(), panicChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("panic recovery child failed or crashed (err=%v, want clean recovered Internal)\n%s", err, out)
	}
	text := string(out)
	if !strings.Contains(text, "--- PASS: TestRemotePanicRecoveryInterceptors") {
		t.Fatalf("panic recovery child did not report PASS:\n%s", text)
	}
	if !strings.Contains(text, "goroutine ") || !strings.Contains(text, "panic_type=") {
		t.Fatalf("server log did not record panic type and stack trace:\n%s", text)
	}
	if strings.Contains(text, "boom secret-path") || strings.Contains(text, "panic: ") {
		t.Fatalf("panic value text leaked into server logs or output:\n%s", text)
	}
}

func runRemotePanicChildChecks(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	// Direct interceptor invocation, including nil *grpc.UnaryServerInfo.
	_, uerr := remoteRecoveryUnaryInterceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/gotd.v1.Daemon/Health"},
		func(context.Context, any) (any, error) { panic("boom secret-path /tmp/xyz") })
	assertGenericInternal(t, "unit unary", uerr)
	_, uerr = remoteRecoveryUnaryInterceptor(ctx, nil, nil,
		func(context.Context, any) (any, error) { panic("boom secret-path /tmp/xyz") })
	assertGenericInternal(t, "unit unary nil info", uerr)
	serr := remoteRecoveryStreamInterceptor(nil, panicTestStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/gotd.v1.Daemon/WatchJob"},
		func(any, grpc.ServerStream) error { panic("stream boom secret-path /tmp/xyz") })
	assertGenericInternal(t, "unit stream", serr)
	serr = remoteRecoveryStreamInterceptor(nil, panicTestStream{ctx: ctx}, nil,
		func(any, grpc.ServerStream) error { panic("stream boom secret-path /tmp/xyz") })
	assertGenericInternal(t, "unit stream nil info", serr)

	runRemotePanicChainChecks(t)
}

func runRemotePanicChainChecks(t *testing.T) {
	t.Helper()
	// Two distinct properties:
	//  1. G6: a non-power-of-two N=16385 record NEVER panics; Verify returns false
	//     cleanly after one dummy derivation and the RPC gets Unauthenticated.
	//  2. G4: recovery stays outermost ahead of auth interceptors — proven with an
	//     explicit derive hook panic on kdfpanic's salt (not via KDF params).
	panicSalt := strings.Repeat("S", saltLen)
	store := NewCredentialStore([]CredentialRecord{
		mustCredentialRecord(t, "client", "client-pw", false),
		{User: "kdfbad", Enabled: true, N: 16385, R: scryptR, P: 1, Salt: make([]byte, saltLen), Hash: make([]byte, keyLen)},
		{User: "kdfpanic", Enabled: true, N: scryptN, R: scryptR, P: 1, Salt: []byte(panicSalt), Hash: make([]byte, keyLen)},
	})
	store.derive = func(password string, salt []byte, n, r, p int) ([]byte, error) {
		if string(salt) == panicSalt {
			panic("boom secret-path /tmp/xyz")
		}
		return deriveAuthenticator(password, salt, n, r, p)
	}
	verifier := NewThrottledVerifier(store, 5, time.Minute)
	gs := grpc.NewServer(remoteGRPCServerOptions(RemoteAccess{}, verifier, newReplayCache(remoteReplayCapacity), nil)...)
	gotdv1.RegisterDaemonServer(gs, panicTestDaemonServer{})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { gs.Stop(); _ = ln.Close() }()
	go func() { _ = gs.Serve(ln) }()

	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	defer func() { _ = conn.Close() }()
	client := gotdv1.NewDaemonClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	clientCtx := remoteMetadataContext(ctx, basicAuth("client", "client-pw"))
	_, err = client.Health(clientCtx, &gotdv1.HealthRequest{Header: header("panic-u")})
	assertGenericInternal(t, "server unary handler panic", err)

	stream, err := client.WatchJob(clientCtx, &gotdv1.WatchJobRequest{Header: header("panic-s"), JobId: "j1"})
	if err == nil {
		_, err = stream.Recv()
	}
	assertGenericInternal(t, "server stream handler panic", err)

	// Panic inside the auth interceptor (injected derive hook panic): recovery
	// catches it only when it is outermost in both chains.
	kdfCtx := remoteMetadataContext(ctx, basicAuth("kdfpanic", "pw"))
	_, err = client.Health(kdfCtx, &gotdv1.HealthRequest{Header: header("kdf-u")})
	assertGenericInternal(t, "unary auth interceptor panic", err)

	stream, err = client.WatchJob(kdfCtx, &gotdv1.WatchJobRequest{Header: header("kdf-s"), JobId: "j1"})
	if err == nil {
		_, err = stream.Recv()
	}
	assertGenericInternal(t, "stream auth interceptor panic", err)

	// Malformed KDF record: NO panic, clean Unauthenticated on unary and stream.
	badCtx := remoteMetadataContext(ctx, basicAuth("kdfbad", "pw"))
	_, err = client.Health(badCtx, &gotdv1.HealthRequest{Header: header("kdfbad-u")})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unary bad-KDF credential: code = %v, want Unauthenticated (err=%v)", status.Code(err), err)
	}
	stream, err = client.WatchJob(badCtx, &gotdv1.WatchJobRequest{Header: header("kdfbad-s"), JobId: "j1"})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("stream bad-KDF credential: code = %v, want Unauthenticated (err=%v)", status.Code(err), err)
	}
}
