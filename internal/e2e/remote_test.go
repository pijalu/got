// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

// M24.3 acceptance over the real topology and the shipped binaries: an
// operator starts a remote daemon CLI with the TLS/Basic artifacts; an
// ordinary client with only GOT_DAEMON_ENDPOINT and credentials can read status
// and list jobs but is refused job submission and cross-owner access, an
// administrator credential submits a named repository pull job, that client
// process exits, and the remote cache keeps seeding — a separate fresh peer then
// retrieves and verifies the signed publication from the daemon alone. The
// security half proves the refusals (bad TLS, wrong password, unknown user,
// missing credentials) stay generic, that the remote helper path never falls
// back to a direct fork or a local daemon, and that a stopped remote fails its
// clients cleanly.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
)

// The identities one test remote serves: an administrator for state changes
// and the ordinary client the topology tests run as.
const (
	remoteAdminUser      = "admin"
	remoteAdminPassword  = "admin-e2e-pw"
	remoteClientUser     = "client"
	remoteClientPassword = "client-e2e-pw"
)

// remoteFixture is one started remote daemon plus the artifacts a client
// needs to reach it.
type remoteFixture struct {
	h      *harness
	d      *daemonProc
	listen string // the reported remote control address
	cert   string
	key    string
	basic  string
	cache  string // the daemon's owned cache root
	state  string
}

// TestE2ERemoteDaemonPullJobPersistsAndServes is the M24.3 topology: the
// administrator's pull job materializes the remote cache, the submitting
// process is gone, and a separate fresh peer still downloads and verifies the
// signed publication from the daemon's persistent seed.
func TestE2ERemoteDaemonPullJobPersistsAndServes(t *testing.T) {
	if testing.Short() {
		t.Skip("remote daemon E2E starts real subprocesses")
	}
	for _, version := range []string{publish.TorrentVersionV1, publish.TorrentVersionHybrid} {
		t.Run(version, func(t *testing.T) {
			h := newHarness(t)
			gittest.Commit(t, h.repoDir, "remote.txt", "remote seed payload\n", "remote commit")
			first := h.publishVersion(version)
			locator := first.Magnet
			if first.MagnetV2 != "" {
				locator = first.MagnetV2
			}

			f := startRemoteDaemon(t, h)
			clientEnv := remoteClientEnv(f)
			assertRemoteClientSeesDaemon(t, f, clientEnv)
			assertNonAdminRemoteSubmitRefused(t, clientEnv, locator)

			adminEnv := remoteAdminEnv(f)
			jobID := submitRemotePull(t, f, locator)
			assertNonAdminForeignJobHidden(t, clientEnv, jobID)
			assertWatchReportsCompletion(t, adminEnv, jobID)
			assertJobShowIsTerminal(t, adminEnv, jobID)
			assertRemoteCachePersisted(t, f)
			assertRemotePublicationFiles(t, f, first)

			// The publisher checkout exits: whatever happens next rides on the
			// daemon's own copy, never on the process that published.
			port := waitForLiveSeed(t, f.d)
			first.Seeder.Close()
			cloneDir := cloneLocatorFromDaemon(t, h, f.d, port, "--magnet", locator)
			verifyClone(t, h, cloneDir, port, first.Snapshot.Head.OID, "remote.txt")
		})
	}
}

// startRemoteDaemon runs the operator's start command — the real detached
// `got daemon start` with the full remote flag set — and waits for the
// listener to report itself through status.
func startRemoteDaemon(t *testing.T, h *harness) *remoteFixture {
	t.Helper()
	dir := filepath.Join(h.root, "remote-daemon")
	state := filepath.Join(dir, "state")
	cache := filepath.Join(dir, "cache")
	cert, key := writeLoopbackCertificate(t, filepath.Join(dir, "remote-tls"))
	basicPath := filepath.Join(dir, "basic.json")
	d := startDaemonArgs(t, filepath.Join(binaries, "got"), state, "GOT_CACHE="+cache,
		"daemon", "start",
		"--remote-listen", "127.0.0.1:0",
		"--remote-tls-cert", cert,
		"--remote-tls-key", key,
		"--remote-basic-file", writeRemoteCredentials(t, basicPath),
	)
	return &remoteFixture{
		h: h, d: d, listen: waitForRemoteListen(t, d),
		cert: cert, key: key, basic: basicPath, cache: cache, state: state,
	}
}

// writeRemoteCredentials provisions the operator's Basic credential database
// with the shipped provisioning command, so the test consumes the same file an
// operator's daemon reads rather than a hand-written copy of its format. The
// passwords arrive on stdin: that is the documented automation channel, and it
// keeps them out of the process table.
func writeRemoteCredentials(t *testing.T, path string) string {
	t.Helper()
	for _, c := range []struct {
		user, password string
		admin          bool
	}{{remoteAdminUser, remoteAdminPassword, true},
		{remoteClientUser, remoteClientPassword, false}} {
		args := []string{"daemon", "remote", "user", "--file", path, "--user", c.user}
		if c.admin {
			args = append(args, "--admin")
		}
		cmd := exec.Command(filepath.Join(binaries, "got"), args...)
		cmd.Stdin = strings.NewReader(c.password + "\n")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("provision remote credential %s: %v\n%s", c.user, err, out)
		}
	}
	return path
}

// startDaemonArgs starts the real detached daemon with extra environment and
// extra command-line arguments (the remote flags the operator passes).
func startDaemonArgs(t *testing.T, bin, stateDir, envPair string, args ...string) *daemonProc {
	t.Helper()
	trackDaemonDir(t, stateDir)
	env := envWith(os.Environ(), "GOT_DAEMON_STATE_DIR="+stateDir, "GOT_DAEMON_ENDPOINT=", "GOT_DHT=off", envPair)
	d := &daemonProc{t: t, bin: bin, stateDir: stateDir, env: env}
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("daemon start %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	// Registration order matters: cleanup runs last-in first-out, so the exit
	// wait must be registered BEFORE stop to run AFTER it — the drain's final
	// writes must be on disk before the test root vanishes.
	t.Cleanup(func() { waitForDaemonExit(t, d) })
	t.Cleanup(d.stop)
	return d
}

// waitForDaemonExit polls until the daemon's PID file is gone: stop only asks
// for the drain, the exit proves it finished.
func waitForDaemonExit(t *testing.T, d *daemonProc) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(d.stateDir, "daemon.pid")); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("daemon at %s did not exit after stop", d.stateDir)
}

// waitForRemoteListen polls status until the daemon names its remote control
// address; "local" would mean the remote flags never reached the child.
func waitForRemoteListen(t *testing.T, d *daemonProc) string {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		st, err := d.status()
		if err == nil && st.Listen != "" && st.Listen != "local" {
			return st.Listen
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("remote listener at %s never reported an address", d.stateDir)
	return ""
}

// remoteClientEnv is the environment an ordinary client needs: the endpoint,
// the pinned CA, its identity, and the password from the automation channel.
func remoteClientEnv(f *remoteFixture) []string {
	return envWith(os.Environ(),
		"GOT_DAEMON_ENDPOINT="+f.listen,
		"GOT_REMOTE_CA="+f.cert,
		"GOT_REMOTE_USER="+remoteClientUser,
		"GOT_DAEMON_PASSWORD="+remoteClientPassword,
	)
}

// assertRemoteClientSeesDaemon drives status and jobs list through the real
// CLI over TLS before any job exists.
func assertRemoteClientSeesDaemon(t *testing.T, f *remoteFixture, clientEnv []string) {
	t.Helper()
	out, err := runGot(t, clientEnv, "daemon", "status", "--json")
	if err != nil {
		t.Fatalf("remote daemon status: %v\n%s", err, out)
	}
	if !strings.Contains(out, f.listen) {
		t.Fatalf("remote status output %q does not name the endpoint %s", out, f.listen)
	}
	out, err = runGot(t, clientEnv, "daemon", "jobs", "list")
	if err != nil {
		t.Fatalf("remote jobs list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "no jobs") {
		t.Fatalf("fresh remote daemon reported jobs:\n%s", out)
	}
}

// remoteAdminEnv is remoteClientEnv for the provisioned administrator account.
func remoteAdminEnv(f *remoteFixture) []string {
	return envWith(os.Environ(),
		"GOT_DAEMON_ENDPOINT="+f.listen,
		"GOT_REMOTE_CA="+f.cert,
		"GOT_REMOTE_USER="+remoteAdminUser,
		"GOT_DAEMON_PASSWORD="+remoteAdminPassword,
	)
}

// assertNonAdminRemoteSubmitRefused proves an ordinary non-admin credential
// cannot submit a remote Pull job: PermissionDenied naming administrator, and
// no job created for that non-admin caller to list.
func assertNonAdminRemoteSubmitRefused(t *testing.T, clientEnv []string, locator string) {
	t.Helper()
	out, err := runGot(t, clientEnv, "daemon", "jobs", "submit", "pull", locator, "--json")
	if err == nil {
		t.Fatalf("non-admin remote pull submit succeeded, want PermissionDenied:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "administrator") {
		t.Fatalf("non-admin pull refusal does not explain administrator requirement:\n%s", out)
	}
	list, lerr := runGot(t, clientEnv, "daemon", "jobs", "list")
	if lerr != nil || !strings.Contains(list, "no jobs") {
		t.Fatalf("refused non-admin submit still queued a job (err=%v):\n%s", lerr, list)
	}
}

// assertNonAdminForeignJobHidden proves owner scoping over real TLS: another
// user's job is invisible in list, show, and cancel with the same NotFound as a
// nonexistent job, and non-admin list stays empty while admin sees it.
func assertNonAdminForeignJobHidden(t *testing.T, clientEnv []string, jobID string) {
	t.Helper()
	showOut, err := runGot(t, clientEnv, "daemon", "jobs", "show", jobID)
	if err == nil || !strings.Contains(showOut, "no such job") {
		t.Fatalf("non-admin jobs show on foreign job %s: err=%v, want no such job failure:\n%s", jobID, err, showOut)
	}
	cancelOut, err := runGot(t, clientEnv, "daemon", "jobs", "cancel", jobID)
	if err == nil || !strings.Contains(cancelOut, "no such job") {
		t.Fatalf("non-admin jobs cancel on foreign job %s: err=%v, want no such job failure:\n%s", jobID, err, cancelOut)
	}
	listOut, err := runGot(t, clientEnv, "daemon", "jobs", "list")
	if err != nil || strings.Contains(listOut, jobID) {
		t.Fatalf("non-admin jobs list leaked foreign job %s (err=%v):\n%s", jobID, err, listOut)
	}
}

// submitRemotePull submits the pull job with the administrator CLI over the
// authenticated TLS channel: `got daemon jobs submit pull` needs an admin
// credential remotely, and the job id it reports names the work the daemon
// scheduled — the submitting process is gone a moment later.
func submitRemotePull(t *testing.T, f *remoteFixture, locator string) string {
	t.Helper()
	out, err := runGot(t, remoteAdminEnv(f), "daemon", "jobs", "submit", "pull", locator, "--json")
	if err != nil {
		t.Fatalf("submit pull job: %v\n%s", err, out)
	}
	var reply struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		t.Fatalf("parse submit reply %q: %v", out, err)
	}
	if reply.JobID == "" {
		t.Fatalf("pull job reply carries no job id: %s", out)
	}
	return reply.JobID
}

// assertWatchReportsCompletion follows the job with the real CLI watcher and
// requires it to end at the terminal state the pull phases promise.
func assertWatchReportsCompletion(t *testing.T, clientEnv []string, jobID string) {
	t.Helper()
	watch := startProcess(t, clientEnv, filepath.Join(binaries, "got"),
		"daemon", "jobs", "watch", jobID)
	if err := watch.wait(); err != nil {
		t.Fatalf("jobs watch %s: %v\n%s", jobID, err, watch.output())
	}
	out := watch.output()
	if !strings.Contains(out, "done") {
		t.Fatalf("watch output never reached done:\n%s", out)
	}
	if strings.Contains(out, "failed") {
		t.Fatalf("watch output reported a failure:\n%s", out)
	}
}

// assertJobShowIsTerminal reads the job back through the CLI: the id the
// submission returned must be the one the daemon retained.
func assertJobShowIsTerminal(t *testing.T, clientEnv []string, jobID string) {
	t.Helper()
	out, err := runGot(t, clientEnv, "daemon", "jobs", "show", jobID)
	if err != nil {
		t.Fatalf("jobs show %s: %v\n%s", jobID, err, out)
	}
	if !strings.Contains(out, jobID) || !strings.Contains(out, "done") {
		t.Fatalf("jobs show output for %s:\n%s", jobID, out)
	}
}

// assertRemoteCachePersisted waits for the daemon to report the pulled
// torrent among its seeds and proves the owned cache root holds the
// materialized bytes.
func assertRemoteCachePersisted(t *testing.T, f *remoteFixture) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if stats, serr := daemonStatistics(t, f.d); serr == nil && stats.Torrents > 0 {
			t.Logf("remote daemon statistics after pull job: %+v", stats)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("remote daemon never reported the pulled torrent as seeded")
		}
		time.Sleep(200 * time.Millisecond)
	}
	entries, err := os.ReadDir(fetch.ChunkDir(f.cache))
	if err != nil || len(entries) == 0 {
		t.Fatalf("remote cache chunk dir is not populated: %v (%d entries)", err, len(entries))
	}
}

func assertRemotePublicationFiles(t *testing.T, f *remoteFixture, result *publish.Result) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(fetch.MirrorPath(f.cache, result.Repository), "HEAD")); err != nil {
		t.Fatalf("persistent verified mirror is missing: %v", err)
	}
	type hashPair struct{ legacy, extended string }
	want := map[hashPair]bool{}
	for _, desc := range append([]artifact.Descriptor{result.SnapshotArtifact}, result.Chunks...) {
		want[hashPair{desc.InfoHash, desc.InfoHashV2}] = false
	}
	err := filepath.WalkDir(f.cache, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(entry.Name(), ".torrent") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := artifact.Parse(data)
		if err != nil {
			return err
		}
		pair := hashPair{info.InfoHash, info.InfoHashV2}
		if _, expected := want[pair]; expected {
			want[pair] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read persistent metainfo: %v", err)
	}
	for pair, found := range want {
		if !found {
			t.Errorf("persistent cache has no exact metainfo for %s/%s", pair.legacy, pair.extended)
		}
	}
}

// writeLoopbackCertificate provisions the operator's TLS pair with the shipped
// provisioning command: the E2E proves the CLI an operator runs, and the
// certificate it writes is its own trust anchor for the loopback names.
func writeLoopbackCertificate(t *testing.T, prefix string) (certPath, keyPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(prefix), 0o700); err != nil {
		t.Fatal(err)
	}
	certPath, keyPath = prefix+".crt", prefix+".key"
	cmd := exec.Command(filepath.Join(binaries, "got"), "daemon", "remote", "cert",
		"--cert", certPath, "--key", keyPath,
		"--host", "127.0.0.1", "--host", "localhost", "--host", "::1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("provision loopback certificate: %v\n%s", err, out)
	}
	return certPath, keyPath
}

// TestE2ERemoteRefusalsDoNotLeakSecrets is the security half of the matrix
// over the real listener: every bad-credential path refuses with the generic
// message, and no refusal ever echoes the password material.
func TestE2ERemoteRefusalsDoNotLeakSecrets(t *testing.T) {
	if testing.Short() {
		t.Skip("remote daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	h.publish()
	f := startRemoteDaemon(t, h)

	assertWrongPasswordRefused(t, f)
	assertUnknownUserRefused(t, f)
	assertMissingPasswordRefused(t, f)
	assertForeignCertificateRefused(t, f)
	assertUnauthenticatedSubmitCreatesNoJob(t, f)
}

// assertNoSecrets fails when any command output echoes credential material:
// a refusal that leaks the password would turn every error path into an
// disclosure channel (§6 secret redaction).
func assertNoSecrets(t *testing.T, out string) {
	t.Helper()
	for _, secret := range []string{remoteClientPassword, remoteAdminPassword} {
		if strings.Contains(out, secret) {
			t.Fatalf("output leaks credential material:\n%s", out)
		}
	}
}

func assertWrongPasswordRefused(t *testing.T, f *remoteFixture) {
	t.Helper()
	env := envWith(remoteClientEnv(f), "GOT_DAEMON_PASSWORD=hunter2")
	out, err := runGot(t, env, "daemon", "status", "--json")
	if err == nil {
		t.Fatalf("wrong password accepted:\n%s", out)
	}
	assertNoSecrets(t, out)
	if !strings.Contains(out, f.listen) {
		t.Fatalf("wrong-password refusal does not name the endpoint:\n%s", out)
	}
}

func assertUnknownUserRefused(t *testing.T, f *remoteFixture) {
	t.Helper()
	env := envWith(remoteClientEnv(f),
		"GOT_REMOTE_USER=nobody",
		"GOT_DAEMON_PASSWORD=whatever",
	)
	out, err := runGot(t, env, "daemon", "status", "--json")
	if err == nil {
		t.Fatalf("unknown user accepted:\n%s", out)
	}
	assertNoSecrets(t, out)
}

func assertMissingPasswordRefused(t *testing.T, f *remoteFixture) {
	t.Helper()
	// An empty GOT_DAEMON_PASSWORD means "unset": stdin is not a terminal in
	// this run, so the documented automation remedy is the only way forward.
	env := envWith(remoteClientEnv(f), "GOT_DAEMON_PASSWORD=")
	out, err := runGot(t, env, "daemon", "status", "--json")
	if err == nil {
		t.Fatalf("missing password accepted:\n%s", out)
	}
	assertNoSecrets(t, out)
	if !strings.Contains(out, "GOT_DAEMON_PASSWORD") {
		t.Fatalf("missing-password refusal lacks the automation remedy:\n%s", out)
	}
}

func assertForeignCertificateRefused(t *testing.T, f *remoteFixture) {
	t.Helper()
	foreign, _ := writeLoopbackCertificate(t, filepath.Join(f.h.root, "foreign-tls"))
	env := envWith(remoteClientEnv(f), "GOT_REMOTE_CA="+foreign)
	out, err := runGot(t, env, "daemon", "status", "--json")
	if err == nil {
		t.Fatalf("foreign CA accepted:\n%s", out)
	}
	assertNoSecrets(t, out)
}

// assertUnauthenticatedSubmitCreatesNoJob proves a bad credential cannot
// create daemon work, and that the daemon's job list stays empty for the
// honest client afterwards.
func assertUnauthenticatedSubmitCreatesNoJob(t *testing.T, f *remoteFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := daemon.DialRemote(ctx, daemon.RemoteTarget{
		Addr: f.listen, CACert: f.cert,
		User: remoteClientUser, Password: "hunter2",
	})
	if err != nil {
		t.Fatalf("dial remote daemon: %v", err)
	}
	defer func() { _ = c.Close() }()
	if job, perr := c.Pull(ctx, "file:"+f.h.pointer); perr == nil {
		t.Fatalf("unauthenticated pull job accepted: %+v", job)
	}
	out, err := runGot(t, remoteClientEnv(f), "daemon", "jobs", "list")
	if err != nil {
		t.Fatalf("jobs list after refused submission: %v\n%s", err, out)
	}
	if !strings.Contains(out, "no jobs") {
		t.Fatalf("refused submission left a job behind:\n%s", out)
	}
}

// TestE2ERemoteEndpointNeverFallsBack pins the §7 contract end to end: git
// over a remote endpoint is refused with the remedy, the documented bypass
// keeps the direct path working, and a stopped remote fails its clients
// cleanly instead of starting or reaching anything local.
func TestE2ERemoteEndpointNeverFallsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("remote daemon E2E starts real subprocesses")
	}
	h := newHarness(t)
	first := h.publish()
	f := startRemoteDaemon(t, h)

	assertHelperRefusesRemoteEndpoint(t, h, f)
	assertHelperBypassKeepsDirectPath(t, h, f, first.Snapshot.Head.OID)
	assertStoppedRemoteFailsCleanly(t, f)
	assertIncompleteRemoteStartFails(t, h)
}

// gitRun runs one git command with an explicit environment.
func gitRun(t *testing.T, env []string, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// assertHelperRefusesRemoteEndpoint runs git against a got:: remote with the
// endpoint exported: the helper must refuse with the documented remedy, not
// fork a local daemon and not download directly. The harness env carries
// GOT_NO_DAEMON=1 for hermeticity, so the refusal's bypass is already armed —
// the case the next assertion (bypass keeps the direct path) covers — and
// this one strips it again to exercise the refusal a real user hits.
func assertHelperRefusesRemoteEndpoint(t *testing.T, h *harness, f *remoteFixture) {
	t.Helper()
	env := envWith(h.gitEnv(),
		"GOT_NO_DAEMON=",
		"GOT_DAEMON_ENDPOINT="+f.listen,
		"GOT_REMOTE_CA="+f.cert,
		"GOT_REMOTE_USER="+remoteClientUser,
		"GOT_DAEMON_PASSWORD="+remoteClientPassword,
	)
	out, err := gitRun(t, env, h.root, "ls-remote", h.remote())
	if err == nil {
		t.Fatalf("git ls-remote accepted a remote daemon endpoint:\n%s", out)
	}
	assertNoSecrets(t, out)
	if !strings.Contains(out, "GOT_NO_DAEMON=1") {
		t.Fatalf("helper refusal lacks the documented remedy:\n%s", out)
	}
}

// assertHelperBypassKeepsDirectPath proves the documented escape hatch still
// fetches: GOT_NO_DAEMON=1 beside the endpoint keeps the direct path, so the
// refusal never strands a user who just wants the bytes.
func assertHelperBypassKeepsDirectPath(t *testing.T, h *harness, f *remoteFixture, wantHead string) {
	t.Helper()
	env := envWith(h.gitEnv(),
		"GOT_DAEMON_ENDPOINT="+f.listen,
		"GOT_REMOTE_CA="+f.cert,
		"GOT_REMOTE_USER="+remoteClientUser,
		"GOT_DAEMON_PASSWORD="+remoteClientPassword,
		"GOT_NO_DAEMON=1",
		"GOT_FETCH_TIMEOUT=90s",
	)
	out, err := gitRun(t, env, h.root, "ls-remote", h.remote())
	if err != nil {
		t.Fatalf("git ls-remote with the GOT_NO_DAEMON=1 bypass: %v\n%s", err, out)
	}
	if !strings.Contains(out, "refs/heads/main") {
		t.Fatalf("bypassed ls-remote output:\n%s", out)
	}
	if !strings.Contains(out, wantHead[:7]) {
		t.Fatalf("bypassed ls-remote does not answer the signed head %s:\n%s", wantHead, out)
	}
}

// assertStoppedRemoteFailsCleanly stops the daemon and requires the client
// commands to fail fast, name the endpoint, and leave no local fallback
// answer behind.
func assertStoppedRemoteFailsCleanly(t *testing.T, f *remoteFixture) {
	t.Helper()
	f.d.stop()
	waitForDaemonExit(t, f.d)

	out, err := runGot(t, remoteClientEnv(f), "daemon", "status", "--json")
	if err == nil {
		t.Fatalf("status against a stopped remote succeeded:\n%s", out)
	}
	if !strings.Contains(out, f.listen) {
		t.Fatalf("stopped-remote refusal does not name the endpoint:\n%s", out)
	}
	if strings.Contains(out, `"running": true`) {
		t.Fatalf("stopped-remote status fabricated a running answer:\n%s", out)
	}
	assertNoSecrets(t, out)

	// And a job submission cannot silently materialize either.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, derr := daemon.DialRemote(ctx, daemon.RemoteTarget{
		Addr: f.listen, CACert: f.cert,
		User: remoteClientUser, Password: remoteClientPassword,
	})
	if derr != nil {
		t.Fatalf("dial after stop: %v", derr)
	}
	defer func() { _ = c.Close() }()
	if _, perr := c.Pull(ctx, "file:"+f.h.pointer); perr == nil {
		t.Fatalf("pull job accepted against a stopped remote")
	}
}

// assertIncompleteRemoteStartFails proves the operator's start command
// refuses an incomplete remote configuration at startup: the refusal names
// the missing artifact instead of binding a weaker listener.
func assertIncompleteRemoteStartFails(t *testing.T, h *harness) {
	t.Helper()
	state := filepath.Join(h.root, "half-remote", "state")
	env := envWith(os.Environ(), "GOT_DAEMON_STATE_DIR="+state, "GOT_DHT=off")
	out, err := runGot(t, env, "daemon", "start", "--remote-listen", "127.0.0.1:0")
	if err == nil {
		t.Fatalf("incomplete remote start succeeded:\n%s", out)
	}
	if !strings.Contains(out, "--remote-tls-cert") {
		t.Fatalf("incomplete remote start does not name the missing material:\n%s", out)
	}
	if _, serr := os.Stat(filepath.Join(state, "daemon.pid")); serr == nil {
		t.Fatalf("refused start left a daemon behind")
	}
}
