// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// receivePackChunkBytes mirrors the pack chunk size real ReceivePack clients
// stream (internal/helper streamPack and pushclient StreamPack: 64 KiB).
const receivePackChunkBytes = 64 * 1024

func remoteServerTestTLS(t *testing.T) (tlsCfg *tls.Config, certPath, basicPath string) {
	t.Helper()
	dir := t.TempDir()
	cert, key := generateTestCertificate(t, filepath.Join(dir, "tls"), "127.0.0.1")
	tlsCfg, err := LoadTLSConfig(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	basicPath = filepath.Join(dir, "basic.json")
	if err := WriteCredentialFile(basicPath, []CredentialRecord{
		mustCredentialRecord(t, "client", "client-pw", false),
		mustCredentialRecord(t, "admin", "admin-pw", true),
	}); err != nil {
		t.Fatal(err)
	}
	return tlsCfg, cert, basicPath
}

func TestRemoteTLSCredsClonesConfigAndDelegates(t *testing.T) {
	tlsCfg, _, _ := remoteServerTestTLS(t)
	nextProtos := make([]string, 1, 8)
	nextProtos[0] = "custom"
	tlsCfg.NextProtos = nextProtos
	creds := newRemoteTLSCreds(tlsCfg, 0).(*remoteTLSCreds)
	if creds.timeout != remoteHandshakeTimeout {
		t.Fatalf("zero timeout default = %v, want %v", creds.timeout, remoteHandshakeTimeout)
	}
	// Inner creds appended h2 to their clone; caller config must be untouched.
	if len(tlsCfg.NextProtos) != 1 || nextProtos[:8][1] != "" {
		t.Fatalf("caller tls.Config mutated by newRemoteTLSCreds: backing=%q", nextProtos[:8])
	}
	if info := creds.Info(); info.SecurityProtocol != "tls" {
		t.Fatalf("Info().SecurityProtocol = %q, want tls", info.SecurityProtocol)
	}
	clone, ok := creds.Clone().(*remoteTLSCreds)
	if !ok || clone == creds {
		t.Fatalf("Clone() = %#v, want distinct wrapper", clone)
	}
	if clone.timeout != creds.timeout {
		t.Fatalf("Clone() timeout = %v, want %v", clone.timeout, creds.timeout)
	}
	if err := creds.OverrideServerName("127.0.0.1"); err != nil {
		t.Fatalf("OverrideServerName delegation: %v", err)
	}
}

func assertServerTLS13Info(t *testing.T, info credentials.AuthInfo) {
	t.Helper()
	ti, ok := info.(credentials.TLSInfo)
	if !ok || ti.AuthType() != "tls" {
		t.Fatalf("AuthInfo type = %T, want credentials.TLSInfo", info)
	}
	assertTLS13MLKEMState(t, ti.State)
}

func assertTLS13MLKEMState(t *testing.T, state tls.ConnectionState) {
	t.Helper()
	if state.Version != tls.VersionTLS13 {
		t.Errorf("TLS version = 0x%x, want TLS 1.3", state.Version)
	}
	if state.CurveID != tls.X25519MLKEM768 {
		t.Errorf("TLS curve = %v, want X25519MLKEM768", state.CurveID)
	}
	if state.NegotiatedProtocol != "h2" {
		t.Errorf("ALPN = %q, want h2", state.NegotiatedProtocol)
	}
}

func TestRemoteTLSCredsClientAndServerHandshake(t *testing.T) {
	srvTLSCfg, certPath, _ := remoteServerTestTLS(t)
	cliTLSCfg := remoteLoopbackTLSConfig(t, certPath)
	srvCreds := newRemoteTLSCreds(srvTLSCfg, time.Second)
	cliCreds := newRemoteTLSCreds(cliTLSCfg, time.Second)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	type hsResult struct {
		conn net.Conn
		info credentials.AuthInfo
		err  error
	}
	srvCh := make(chan hsResult, 1)
	go func() {
		raw, aerr := ln.Accept()
		if aerr != nil {
			srvCh <- hsResult{err: aerr}
			return
		}
		conn, info, herr := srvCreds.ServerHandshake(raw)
		srvCh <- hsResult{conn: conn, info: info, err: herr}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rawClient, err := (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cliConn, cliInfo, err := cliCreds.ClientHandshake(ctx, ln.Addr().String(), rawClient)
	if err != nil {
		_ = rawClient.Close()
		t.Fatalf("ClientHandshake delegation: %v", err)
	}
	defer func() { _ = cliConn.Close() }()
	sres := <-srvCh
	if sres.err != nil {
		t.Fatalf("ServerHandshake: %v", sres.err)
	}
	defer func() { _ = sres.conn.Close() }()

	assertServerTLS13Info(t, sres.info)
	if _, ok := cliInfo.(credentials.TLSInfo); !ok {
		t.Fatalf("ClientHandshake AuthInfo type = %T, want credentials.TLSInfo", cliInfo)
	}

	// Socket deadline cleared after handshake: sleep past the 1s handshake
	// deadline and still exchange application bytes over the TLS conn.
	time.Sleep(1200 * time.Millisecond)
	assertTLSWriteRead(t, sres.conn, cliConn)
}

func assertTLSWriteRead(t *testing.T, writer, reader net.Conn) {
	t.Helper()
	if _, err := writer.Write([]byte("still-open")); err != nil {
		t.Fatalf("write after handshake timeout elapsed (stale deadline): %v", err)
	}
	buf := make([]byte, len("still-open"))
	if _, err := io.ReadFull(reader, buf); err != nil {
		t.Fatalf("read after handshake timeout elapsed: %v", err)
	}
	if string(buf) != "still-open" {
		t.Fatalf("read after handshake timeout = %q, want still-open", buf)
	}
}

func TestRemoteTLSCredsDribbleCannotExtendAbsoluteDeadline(t *testing.T) {
	tlsCfg, _, _ := remoteServerTestTLS(t)
	const timeout = 200 * time.Millisecond
	creds := newRemoteTLSCreds(tlsCfg, timeout)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	dribbleClient, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("client dial: %v", err)
	}
	defer func() { _ = dribbleClient.Close() }()
	srvConn, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer func() { _ = srvConn.Close() }()

	// Dribble one byte every 30ms: a sliding per-read timer would keep
	// resetting, while the absolute SetDeadline must fire at ~200ms.
	dribbleDone := make(chan struct{})
	go func() {
		defer close(dribbleDone)
		for {
			if _, werr := dribbleClient.Write([]byte{0x16}); werr != nil {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
	}()

	start := time.Now()
	_, _, herr := creds.ServerHandshake(srvConn)
	elapsed := time.Since(start)
	if herr == nil {
		t.Fatal("dribbling slowloris handshake succeeded, want timeout error")
	}
	if elapsed > 600*time.Millisecond {
		t.Fatalf("dribbling slowloris stretched handshake to %v, want ~%v (absolute socket deadline)", elapsed, timeout)
	}

	// Server closed the conn on handshake failure; client sees EOF/reset.
	_ = dribbleClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, rerr := dribbleClient.Read(make([]byte, 1)); rerr == nil {
		t.Fatal("server side still open after failed handshake")
	}
	select {
	case <-dribbleDone:
	case <-time.After(2 * time.Second):
		t.Fatal("dribble goroutine did not exit after server close")
	}
}

// recordingPeerServer captures server-side peer/identity context from a real
// gRPC call served over grpc.Creds + remoteGRPCServerOptions.
type recordingPeerServer struct {
	gotdv1.UnimplementedDaemonServer
	mu          sync.Mutex
	callerRem   bool
	peerAuthTyp string
	tlsState    tls.ConnectionState
	peerAddr    string
	hasPeer     bool
}

func (r *recordingPeerServer) Health(ctx context.Context, _ *gotdv1.HealthRequest) (*gotdv1.HealthReply, error) {
	p, ok := peer.FromContext(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.callerRem = callerIsRemote(ctx)
	r.hasPeer = ok
	if ok && p != nil {
		r.recordPeer(ctx, p)
	}
	return &gotdv1.HealthReply{Ready: true}, nil
}

func (r *recordingPeerServer) recordPeer(ctx context.Context, p *peer.Peer) {
	r.peerAddr = peerAddress(ctx)
	if p.AuthInfo != nil {
		r.peerAuthTyp = p.AuthInfo.AuthType()
		if ti, isTLS := p.AuthInfo.(credentials.TLSInfo); isTLS {
			r.tlsState = ti.State
		}
	}
}

func assertRecordedRemotePeer(t *testing.T, rec *recordingPeerServer) {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !rec.hasPeer || !rec.callerRem {
		t.Errorf("peer present=%v, remote caller identity set=%v; both want true", rec.hasPeer, rec.callerRem)
	}
	if rec.peerAuthTyp != "tls" || rec.peerAddr != "127.0.0.1" {
		t.Errorf("peer authType=%q addr=%q, want tls / 127.0.0.1", rec.peerAuthTyp, rec.peerAddr)
	}
	assertTLS13MLKEMState(t, rec.tlsState)
}

func TestRemoteGRPCCredsPeerAuthInfoAndIdentityPreserved(t *testing.T) {
	tlsCfg, certPath, basicPath := remoteServerTestTLS(t)
	store, err := LoadCredentialStore(basicPath)
	if err != nil {
		t.Fatal(err)
	}
	verifier := NewThrottledVerifier(store, 5, time.Minute)
	creds := newRemoteTLSCreds(tlsCfg, time.Second)
	gs := grpc.NewServer(remoteGRPCServerOptions(RemoteAccess{}, verifier, newReplayCache(remoteReplayCapacity), creds)...)
	rec := &recordingPeerServer{}
	gotdv1.RegisterDaemonServer(gs, rec)

	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := newCountedListener(raw, remoteMaxConns)
	go func() { _ = gs.Serve(ln) }()
	defer func() { gs.Stop(); _ = ln.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Production client: CA pinning + ML-DSA-87 verifyRemoteConnection + Basic auth.
	client, err := DialRemote(ctx, RemoteTarget{
		Addr: raw.Addr().String(), CACert: certPath, User: "client", Password: "client-pw",
	})
	if err != nil {
		t.Fatalf("DialRemote: %v", err)
	}
	defer func() { _ = client.Close() }()
	reply, err := client.Health(ctx)
	if err != nil || !reply.GetReady() {
		t.Fatalf("Health over remote: reply=%v err=%v", reply, err)
	}
	assertRecordedRemotePeer(t, rec)

	// Unauthenticated Basic attempt over the same TLS transport is refused.
	anon, err := DialRemote(ctx, RemoteTarget{Addr: raw.Addr().String(), CACert: certPath})
	if err != nil {
		t.Fatalf("DialRemote anon: %v", err)
	}
	defer func() { _ = anon.Close() }()
	if _, err := anon.Health(ctx); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unauthenticated Health code = %v, want Unauthenticated", status.Code(err))
	}
}

// streamHashPublisher hashes ReceivePack data bytes and reports total and
// hash on CloseSend (transport-limit test; no Git subprocess needed).
type streamHashPublisher struct {
	gotdv1.UnimplementedPublisherServer
}

func (streamHashPublisher) ReceivePack(stream grpc.BidiStreamingServer[gotdv1.ReceiveFrame, gotdv1.ReceiveEvent]) error {
	h := fnv.New64a()
	var total int64
	for {
		frame, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			msg := fmt.Sprintf("%d:%x", total, h.Sum64())
			return stream.Send(&gotdv1.ReceiveEvent{Payload: &gotdv1.ReceiveEvent_Status{Status: &gotdv1.ReceiveStatus{Message: msg}}})
		}
		if err != nil {
			return err
		}
		data := frame.GetData()
		_, _ = h.Write(data)
		total += int64(len(data))
	}
}

func sendPatternedPackFrames(stream gotdv1.Publisher_ReceivePackClient, chunkBytes, count int) (string, error) {
	h := fnv.New64a()
	chunk := make([]byte, chunkBytes)
	for i := 0; i < count; i++ {
		for j := range chunk {
			chunk[j] = byte(i*131 + j*7)
		}
		_, _ = h.Write(chunk)
		if err := stream.Send(&gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Data{Data: chunk}}); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%d:%x", count*chunkBytes, h.Sum64()), nil
}

func TestRemoteReceivePackChunkAndStreamLimits(t *testing.T) {
	if maxConcurrentStreams != 64 {
		t.Fatalf("maxConcurrentStreams = %d, want 64", maxConcurrentStreams)
	}
	maxRealFrame := &gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Data{Data: make([]byte, receivePackChunkBytes)}}
	if sz := proto.Size(maxRealFrame); sz > remoteMaxRecvMsgBytes {
		t.Fatalf("real ReceivePack chunk proto size %d exceeds MaxRecvMsgSize %d", sz, remoteMaxRecvMsgBytes)
	}

	tlsCfg, certPath, basicPath := remoteServerTestTLS(t)
	store, err := LoadCredentialStore(basicPath)
	if err != nil {
		t.Fatal(err)
	}
	verifier := NewThrottledVerifier(store, 5, time.Minute)
	creds := newRemoteTLSCreds(tlsCfg, time.Second)
	gs := grpc.NewServer(remoteGRPCServerOptions(RemoteAccess{}, verifier, newReplayCache(remoteReplayCapacity), creds)...)
	gotdv1.RegisterPublisherServer(gs, streamHashPublisher{})
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := newCountedListener(raw, remoteMaxConns)
	go func() { _ = gs.Serve(ln) }()
	defer func() { gs.Stop(); _ = ln.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Non-admin remote ReceivePack is refused by the stream auth interceptor
	// with PermissionDenied before any frame is read (also enforced by
	// authorizePushCaller in production).
	assertNonAdminReceivePackRefused(t, ctx, raw.Addr().String(), certPath)

	// Transport message/chunk limits still apply to admin callers that are
	// authorized to open ReceivePack.
	client, err := DialRemote(ctx, RemoteTarget{Addr: raw.Addr().String(), CACert: certPath, User: "admin", Password: "admin-pw"})
	if err != nil {
		t.Fatalf("DialRemote admin: %v", err)
	}
	defer func() { _ = client.Close() }()

	stream, err := client.ReceivePack(ctx)
	if err != nil {
		t.Fatalf("ReceivePack: %v", err)
	}
	if err := stream.Send(&gotdv1.ReceiveFrame{Payload: &gotdv1.ReceiveFrame_Header{
		Header: &gotdv1.ReceiveHeader{Header: header("limits"), RepositoryId: "limits-repo"},
	}}); err != nil {
		t.Fatalf("send header frame: %v", err)
	}

	// Stream 2 MiB of deterministic pack-like bytes in 64 KiB frames.
	const chunks = 32
	want, err := sendPatternedPackFrames(stream, receivePackChunkBytes, chunks)
	if err != nil {
		t.Fatalf("send data frames: %v", err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}
	ev, err := stream.Recv()
	if err != nil {
		t.Fatalf("recv terminal status: %v", err)
	}
	if got := ev.GetStatus().GetMessage(); got != want {
		t.Fatalf("server received %q, want %q", got, want)
	}
}

func assertNonAdminReceivePackRefused(t *testing.T, ctx context.Context, addr, certPath string) {
	t.Helper()
	nonAdmin, err := DialRemote(ctx, RemoteTarget{Addr: addr, CACert: certPath, User: "client", Password: "client-pw"})
	if err != nil {
		t.Fatalf("DialRemote non-admin: %v", err)
	}
	defer func() { _ = nonAdmin.Close() }()
	assertReceivePackNeedsAdminOnWire(t, ctx, nonAdmin, "client")
}
