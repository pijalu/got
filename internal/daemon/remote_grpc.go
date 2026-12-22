// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	"github.com/pijalu/got/internal/logx"
)

// remoteMaxSendMsgBytes bounds one outbound remote gRPC message/event (16 MiB,
// comfortably above the largest unary reply and push advertisement/report
// events, instead of gRPC's ~2 GiB default). Local IPC keeps its own defaults.
const remoteMaxSendMsgBytes = 16 << 20

// remoteMaxRecvMsgBytes is the inbound remote message cap: maxRecvMsgBytes
// (1 MiB) is 16x the 64 KiB pack chunk real ReceivePack clients send
// (internal/helper streamPack / StreamPack), leaving ample room for protobuf
// framing while still refusing oversized unary control messages with
// ResourceExhausted. ReceivePack keeps its application-level frame check
// (maxPushFrameBytes) and session byte cap (maxPushTotalBytes) as well.
const remoteMaxRecvMsgBytes = maxRecvMsgBytes

// remoteGRPCServerOptions builds the remote control-plane gRPC server options
// (§6 finite limits and interceptors). Local IPC builds its own server in
// serveUntilStopped and is unaffected by remote-plane limits.
func remoteGRPCServerOptions(cfg RemoteAccess, verifier *ThrottledVerifier, replays *replayCache, creds credentials.TransportCredentials, srvs ...*server) []grpc.ServerOption {
	srv := firstRemoteServer(srvs)
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(remoteMaxRecvMsgBytes),
		grpc.MaxSendMsgSize(remoteMaxSendMsgBytes),
		grpc.MaxConcurrentStreams(maxConcurrentStreams),
		// Recovery is outermost defense-in-depth so it catches panics in handlers
		// and inner interceptors (KDF errors return cleanly without panicking).
		// Replay stays outer of PathScrub so cached replies are pre-scrubbed.
		grpc.ChainUnaryInterceptor(
			remoteRecoveryUnaryInterceptor,
			RemoteAuthUnaryInterceptor(verifier),
			remoteReplayUnaryInterceptor(replays),
			remotePathScrubUnaryInterceptor(srv),
			remoteSourceRootUnaryInterceptor(cfg.SourceRoots),
		),
		// RemoteAuthStreamInterceptor enforces default-deny stream role policy
		// (ReceivePack admin-only refused here before any frame is read; WatchJob
		// open to non-admin callers and owner-scoped in the handler).
		grpc.ChainStreamInterceptor(
			remoteRecoveryStreamInterceptor,
			RemoteAuthStreamInterceptor(verifier),
			remotePathScrubStreamInterceptor(srv),
		),
	}
	if creds != nil {
		opts = append(opts, grpc.Creds(creds))
	}
	return opts
}

func firstRemoteServer(srvs []*server) *server {
	if len(srvs) == 0 {
		return nil
	}
	return srvs[0]
}

// remoteRecoveryUnaryInterceptor recovers panics from inner interceptors and
// handlers, logs panic type and stack server-side (never the panic value text,
// which can carry credentials or private paths), and returns a generic
// codes.Internal status to the client.
func remoteRecoveryUnaryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	method := ""
	if info != nil {
		method = info.FullMethod
	}
	defer func() {
		if r := recover(); r != nil {
			logRemoteRecoveredPanic(method, r)
			resp = nil
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(ctx, req)
}

// remoteRecoveryStreamInterceptor is the streaming twin of
// remoteRecoveryUnaryInterceptor: it returns the Internal error to terminate
// the RPC cleanly rather than writing to a broken stream after a panic.
func remoteRecoveryStreamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	method := ""
	if info != nil {
		method = info.FullMethod
	}
	defer func() {
		if r := recover(); r != nil {
			logRemoteRecoveredPanic(method, r)
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(srv, ss)
}

func logRemoteRecoveredPanic(method string, recovered any) {
	logx.Slogger().Error("remote gRPC panic recovered",
		"method", method,
		"panic_type", fmt.Sprintf("%T", recovered),
		"stack", string(debug.Stack()),
	)
}

// remoteTLSCreds wraps credentials.NewTLS so gRPC's concurrent per-connection
// handshake goroutines run ServerHandshake under an absolute socket deadline,
// clearing that deadline as soon as the handshake succeeds. Returning the
// inner AuthInfo unchanged preserves peer.FromContext(ctx).AuthInfo as
// standard credentials.TLSInfo with its tls.ConnectionState.
type remoteTLSCreds struct {
	inner   credentials.TransportCredentials
	timeout time.Duration
}

var _ credentials.TransportCredentials = (*remoteTLSCreds)(nil)

func newRemoteTLSCreds(cfg *tls.Config, timeout time.Duration) credentials.TransportCredentials {
	if timeout <= 0 {
		timeout = remoteHandshakeTimeout
	}
	return &remoteTLSCreds{inner: credentials.NewTLS(cfg.Clone()), timeout: timeout}
}

// ServerHandshake bounds the entire handshake (not a sliding per-read timer)
// with one socket deadline so a slowloris peer dribbling bytes cannot extend
// it. gRPC also closes failed handshakes; closing here releases the counted
// listener slot immediately and double Close is safe via countedConn's once.
func (c *remoteTLSCreds) ServerHandshake(rawConn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	if err := rawConn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		_ = rawConn.Close()
		return nil, nil, fmt.Errorf("set remote TLS handshake deadline: %w", err)
	}
	conn, info, err := c.inner.ServerHandshake(rawConn)
	if err != nil {
		_ = rawConn.SetDeadline(time.Time{})
		_ = rawConn.Close()
		return nil, nil, err
	}
	if err := rawConn.SetDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("clear remote TLS handshake deadline: %w", err)
	}
	return conn, info, nil
}

func (c *remoteTLSCreds) ClientHandshake(ctx context.Context, authority string, rawConn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return c.inner.ClientHandshake(ctx, authority, rawConn)
}

func (c *remoteTLSCreds) Info() credentials.ProtocolInfo { return c.inner.Info() }

func (c *remoteTLSCreds) Clone() credentials.TransportCredentials {
	return &remoteTLSCreds{inner: c.inner.Clone(), timeout: c.timeout}
}

func (c *remoteTLSCreds) OverrideServerName(name string) error {
	// Local interface type: TransportCredentials.OverrideServerName carries a
	// Deprecated doc comment for callers outside implementations, but gRPC
	// still requires TransportCredentials to implement it.
	o, ok := c.inner.(interface{ OverrideServerName(string) error })
	if !ok {
		return errors.New("inner remote TLS credentials lack OverrideServerName")
	}
	return o.OverrideServerName(name)
}
