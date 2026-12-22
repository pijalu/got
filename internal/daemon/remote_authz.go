// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// Remote role authorization is default-deny for non-administrators. Only the
// RPCs explicitly listed in remoteNonAdminUnaryAllowed (unary) or
// remoteNonAdminStreamAllowed (streaming) may be invoked by a non-admin remote
// credential; every other method on both registered services (Daemon and
// Publisher) requires an administrator credential. Administrators never gain
// access to local-only RPCs by virtue of being admin: PruneRoot refuses every
// remote caller inside its own handler. Local IPC carries no remoteUserKey and
// remains fully trusted as before.

// remoteNonAdminUnaryAllowed is the exact unary allowlist for non-admin remote
// callers, keyed by generated gRPC full method constants (never string literals).
var remoteNonAdminUnaryAllowed = map[string]bool{
	// Read-only node info and sanitized registry reads.
	gotdv1.Daemon_Health_FullMethodName:           true,
	gotdv1.Daemon_Status_FullMethodName:           true,
	gotdv1.Daemon_Statistics_FullMethodName:       true,
	gotdv1.Daemon_GetLimits_FullMethodName:        true,
	gotdv1.Daemon_ListRepositories_FullMethodName: true,
	// Owned job operations (owner enforced by jobManager / WatchJob handler).
	gotdv1.Daemon_GetJob_FullMethodName:    true,
	gotdv1.Daemon_ListJobs_FullMethodName:  true,
	gotdv1.Daemon_CancelJob_FullMethodName: true,
}

// remoteNonAdminStreamAllowed is the stream allowlist for non-admin remote
// callers. Publisher ReceivePack is deliberately absent: pushing writes refs and
// spends signing keys, so streams default to admin-only as well.
var remoteNonAdminStreamAllowed = map[string]bool{
	gotdv1.Daemon_WatchJob_FullMethodName: true,
}

// authorizeRemote enforces default-deny remote role policy on one full RPC
// method. Both RemoteAuthUnaryInterceptor and RemoteAuthStreamInterceptor call
// it, so non-admin stream denials (such as ReceivePack) refuse at stream open
// before any frame is read or any push quota claimed.
func authorizeRemote(user remoteUser, fullMethod string) error {
	if user.admin || remoteNonAdminAllowed(fullMethod) {
		return nil
	}
	return remoteAdminRequiredError(fullMethod)
}

func remoteNonAdminAllowed(fullMethod string) bool {
	return remoteNonAdminUnaryAllowed[fullMethod] || remoteNonAdminStreamAllowed[fullMethod]
}

// requireAdminForRemote is the handler-level defense-in-depth check for
// admin-only node mutations. Local IPC callers pass; non-admin remote callers
// receive the exact same PermissionDenied status the interceptor returns.
func requireAdminForRemote(ctx context.Context, fullMethod string) error {
	if !callerIsRemote(ctx) {
		return nil
	}
	user, _ := ctx.Value(remoteUserKey{}).(remoteUser)
	if !user.admin {
		return remoteAdminRequiredError(fullMethod)
	}
	return nil
}

func remoteAdminRequiredError(fullMethod string) error {
	return status.Errorf(codes.PermissionDenied, "%s needs an administrator credential", shortMethod(fullMethod))
}

func shortMethod(fullMethod string) string {
	if _, name, found := cutMethod(fullMethod); found {
		return name
	}
	return fullMethod
}

func cutMethod(fullMethod string) (service, method string, found bool) {
	for i := len(fullMethod) - 1; i >= 0; i-- {
		if fullMethod[i] == '/' {
			return fullMethod[:i], fullMethod[i+1:], true
		}
	}
	return fullMethod, "", false
}
