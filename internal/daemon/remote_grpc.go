// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"

	"google.golang.org/grpc"
)

// remoteGRPCServerOptions builds the remote control-plane gRPC server options
// (§6 finite limits and interceptors). Local IPC builds its own server in
// serveUntilStopped and is unaffected by remote-plane limits.
func remoteGRPCServerOptions(cfg RemoteAccess, verifier *ThrottledVerifier, replays *replayCache) []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxRecvMsgBytes),
		grpc.MaxConcurrentStreams(maxConcurrentStreams),
		grpc.ChainUnaryInterceptor(
			remoteRecoveryUnaryInterceptor,
			RemoteAuthUnaryInterceptor(verifier),
			remoteReplayUnaryInterceptor(replays),
			remotePathScrubUnaryInterceptor(),
			remoteSourceRootUnaryInterceptor(cfg.SourceRoots),
		),
		grpc.ChainStreamInterceptor(
			remoteRecoveryStreamInterceptor,
			RemoteAuthStreamInterceptor(verifier),
		),
	}
}

// remoteRecoveryUnaryInterceptor is a RED placeholder replaced by panic
// recovery in the fix commit; kept pass-through so RED tests exercise crashes.
func remoteRecoveryUnaryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	return handler(ctx, req)
}

// remoteRecoveryStreamInterceptor is a RED placeholder replaced by panic
// recovery in the fix commit; kept pass-through so RED tests exercise crashes.
func remoteRecoveryStreamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	return handler(srv, ss)
}
