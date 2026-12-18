// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file owns automatic registration (archive/plan/daemon.md §3): successful got
// init, clone, pull, and publish register their repository with the daemon
// when daemon mode is enabled. init registers only — it never signs or
// publishes an ordinary Git repository. Under --no-daemon the hook is a
// no-op: it neither starts, contacts, nor depends on a daemon.

package daemon

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/pijalu/got/internal/progress"
)

// RegisterAfterCommand registers one source path with the local daemon after
// a successful got command. It resolves the daemon policy from the
// environment (a Git remote helper has no ordinary CLI argument channel),
// reuses or starts the local daemon, and reports failures to the caller —
// which warns instead of failing the finished operation, because the CLI
// must not claim a repository is seeding when registration failed.
//
// Under a disabled or remote policy it does nothing: a remote endpoint
// selects remote-state administration, never an automatic local fork.
func RegisterAfterCommand(path string, warn func(string)) error {
	settings, err := Resolve(Options{})
	if err != nil {
		return err
	}
	return RegisterAfterCommandSettings(settings, path, warn)
}

// RegisterAfterCommandSettings is RegisterAfterCommand with the policy the
// command's own daemon flags resolved to: an explicit flag outranks the
// environment the no-argument variant reads. The same rules apply — a bypass
// or remote policy registers nothing, and failures are reported, not fatal.
//
// The path is resolved on the client side, here: the daemon may have been
// started from any directory (it survives the command that started it), so a
// relative spelling such as init's default "." would otherwise resolve
// against the daemon's working directory and register — or refuse — the
// wrong place.
func RegisterAfterCommandSettings(settings Settings, path string, warn func(string)) error {
	return registerAfterCommand(context.Background(), settings, path, warn, PolicyOverrides{})
}

// RegisterAfterCommandWithPolicy is RegisterAfterCommandSettings with the
// network policy the command's own flags and environment ask the daemon to
// serve (bugs.md §8 phase 8.2): publish --offline must not hand its seed to
// a public-facing daemon, and a publisher with a private bootstrap list must
// not silently attach to one configured for the public routers. Incompatible
// requests are refused with the remedy, and the finished operation stays
// complete — publication and registration are separate contracts.
func RegisterAfterCommandWithPolicy(settings Settings, path string, warn func(string), ov PolicyOverrides) error {
	return RegisterAfterCommandWithPolicyContext(context.Background(), settings, path, warn, ov)
}

// RegisterAfterCommandWithPolicyContext adds caller cancellation and operational
// progress to the automatic handoff. The bounded startup and RPC waits remain in
// force when the caller has no deadline.
func RegisterAfterCommandWithPolicyContext(ctx context.Context, settings Settings, path string, warn func(string), ov PolicyOverrides) error {
	return registerAfterCommand(ctx, settings, path, warn, ov)
}

// registerAfterCommand is the shared registration path. The path is resolved
// on the client side, here: the daemon may have been started from any
// directory (it survives the command that started it), so a relative spelling
// such as init's default "." would otherwise resolve against the daemon's
// working directory and register — or refuse — the wrong place.
func registerAfterCommand(ctx context.Context, settings Settings, path string, warn func(string), ov PolicyOverrides) error {
	if !settings.UseDaemon || settings.IsRemote() {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	// The policy rides the child command line when a daemon must start: it is
	// the lossless channel that survives environment sanitation. An already
	// running daemon is checked against the request before anything registers.
	if err := ensureRegisteredContext(ctx, settings.StateDir, path, ov); err != nil {
		if warn != nil {
			warn(err.Error())
		}
		return err
	}
	return nil
}

// RegisterForPublish performs the verified handoff and returns the accepting
// daemon's current advertised peer addresses. Those addresses, not the closing
// foreground listener's, must be carried by the returned publication's locators.
func RegisterForPublish(ctx context.Context, settings Settings, path string, warn func(string), ov PolicyOverrides) ([]string, error) {
	if !settings.UseDaemon || settings.IsRemote() {
		return nil, nil
	}
	if err := registerAfterCommand(ctx, settings, path, warn, ov); err != nil {
		return nil, err
	}
	progress.Report(ctx, "reading daemon seed addresses", "")
	rpcCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, err := DialLocal(rpcCtx, settings.StateDir)
	if err != nil {
		return nil, fmt.Errorf("connect to registered daemon: %w", err)
	}
	defer func() { _ = client.Close() }()
	status, err := client.Status(rpcCtx)
	if err != nil {
		return nil, fmt.Errorf("read registered daemon addresses: %w", err)
	}
	if !status.GetRunning() {
		return nil, fmt.Errorf("registered daemon is not running")
	}
	return status.GetSwarmAddrs(), nil
}

// ensureRegistered makes the local daemon know path: reuse or start it, then
// add the record. Start is idempotent, so concurrent registering commands
// share one daemon. The policy arguments reach a fresh child on its command
// line; a running daemon must already agree with what the command asks for,
// and refuses otherwise (§8.2).
func ensureRegistered(stateDir, path string, ov PolicyOverrides) error {
	return ensureRegisteredContext(context.Background(), stateDir, path, ov)
}

func ensureRegisteredContext(ctx context.Context, stateDir, path string, ov PolicyOverrides) error {
	progress.Report(ctx, "contacting daemon", "")
	result, err := StartDetachedContext(ctx, stateDir, 0, ov.ChildArgs()...)
	if err != nil {
		return fmt.Errorf("start daemon for registration: %w", err)
	}
	if result.AlreadyRunning {
		if err := CheckNetworkPolicyMatches(stateDir, ov); err != nil {
			return fmt.Errorf("daemon handoff refused: %w", err)
		}
	}
	progress.Report(ctx, "connecting to daemon", "")
	rpcCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c, err := DialLocal(rpcCtx, stateDir)
	if err != nil {
		return fmt.Errorf("connect to daemon for registration: %w", err)
	}
	defer func() { _ = c.Close() }()
	progress.Report(ctx, "registering repository", "")
	reply, err := c.AddRepository(rpcCtx, path)
	if err != nil {
		return fmt.Errorf("register %s: %w", path, err)
	}
	if reply.GetCode() != CodeOK() {
		return fmt.Errorf("register %s: %s", path, reply.GetMessage())
	}
	record := reply.GetRepository()
	if record == nil {
		return fmt.Errorf("register %s: daemon returned no repository record", path)
	}
	if !record.GetEnabled() || record.GetDegraded() {
		return fmt.Errorf("daemon did not accept verified seeding for %s: %s", path, record.GetLastError())
	}
	progress.Report(ctx, "daemon registration complete", "")
	return nil
}
