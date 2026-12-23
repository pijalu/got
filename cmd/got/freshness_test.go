// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/state"
)

func captureFreshnessRun(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	dir := t.TempDir()
	outFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatalf("create stdout capture: %v", err)
	}
	errFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		_ = outFile.Close()
		t.Fatalf("create stderr capture: %v", err)
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outFile, errFile
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
		_ = outFile.Close()
		_ = errFile.Close()
	}()

	runErr := run(args)
	outBytes, readOutErr := os.ReadFile(outFile.Name())
	errBytes, readErrErr := os.ReadFile(errFile.Name())
	if readOutErr != nil || readErrErr != nil {
		t.Fatalf("read captured streams: %v / %v", readOutErr, readErrErr)
	}
	return string(outBytes), string(errBytes), runErr
}

// rollbackCLIFixture publishes one signed DHT item at sequence 1 while the
// consumer cache root holds verified state and a cached snapshot at sequence 3.
func rollbackCLIFixture(t *testing.T) (repoID, relayAddr string, verifiedSeq int64) {
	t.Helper()
	key, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	repoID = key.ID()
	verifiedSeq = 3
	const itemSeq = 1

	snap := &snapshot.Snapshot{
		Format: snapshot.Format, Repository: repoID, Name: "cli-rollback", Sequence: verifiedSeq,
		ObjectFormat: snapshot.ObjectFormatSHA1,
		Head:         snapshot.Head{Ref: "refs/heads/main", OID: strings.Repeat("a", 40)},
		Refs:         map[string]string{"refs/heads/main": strings.Repeat("a", 40)},
		Artifacts: []snapshot.Artifact{{
			Kind: snapshot.KindGitPack, Role: snapshot.RoleBase, InfoHash: strings.Repeat("b", 40),
			SHA256: strings.Repeat("c", 64), Size: 128, CreationToken: 1,
		}},
		PublishedAt: "2026-11-27T00:00:00Z",
	}
	if err := snap.Sign(key); err != nil {
		t.Fatalf("sign snapshot: %v", err)
	}
	snapBytes, err := snap.Encode()
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	digest, err := snap.Digest()
	if err != nil {
		t.Fatalf("digest: %v", err)
	}

	cacheRoot := t.TempDir()
	repoDir := filepath.Join(cacheRoot, "repos", repoID)
	dataDir := filepath.Join(cacheRoot, "dht", repoID)
	for _, d := range []string{repoDir, dataDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	rec := &state.Client{
		Repository: repoID, Sequence: verifiedSeq, SnapshotDigest: digest,
		Snapshot: filepath.Join("snapshots", "3.json"), Mirror: "mirror.git",
	}
	if err := rec.Save(repoDir); err != nil {
		t.Fatalf("save client state: %v", err)
	}
	cachedName := fmt.Sprintf("%s.%d%s", repoID, verifiedSeq, magnet.SnapshotSuffix)
	if err := os.WriteFile(filepath.Join(dataDir, cachedName), snapBytes, 0o600); err != nil {
		t.Fatalf("write cached snapshot: %v", err)
	}

	relay, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("start relay dht: %v", err)
	}
	t.Cleanup(func() { _ = relay.Close() })
	pub, err := dhtx.New(dhtx.Config{ListenAddr: "127.0.0.1:0", Bootstrap: []string{relay.Addr()}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("start publisher dht: %v", err)
	}
	t.Cleanup(func() { _ = pub.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := pub.Put(ctx, key, dhtx.Item{Sequence: itemSeq, InfoHash: strings.Repeat("d", 40)}); err != nil {
		t.Fatalf("put dht item: %v", err)
	}

	t.Setenv("GOT_CACHE", cacheRoot)
	t.Setenv("GOT_DHT", "on")
	t.Setenv("GOT_NO_TRACKER", "1")
	t.Setenv("GOT_NO_DAEMON", "1")
	return repoID, relay.Addr(), verifiedSeq
}

func TestRunResolveBeaconRollbackDefaultRefusalAndAllowStaleOptIn(t *testing.T) {
	repoID, relayAddr, verifiedSeq := rollbackCLIFixture(t)

	t.Run("default refuses rollback non-zero with remedy", func(t *testing.T) {
		out, stderr, err := captureFreshnessRun(t, "resolve", "--id", repoID, "--bootstrap", relayAddr, "--timeout", "10s")
		if err == nil {
			t.Fatalf("got resolve --id on rolled-back beacon exited 0:\nstdout:\n%s\nstderr:\n%s", out, stderr)
		}
		combined := strings.ToLower(err.Error() + "\n" + stderr)
		for _, want := range []string{"rollback", "--allow-stale", strconv.FormatInt(verifiedSeq, 10)} {
			if !strings.Contains(combined, strings.ToLower(want)) {
				t.Errorf("rollback refusal output lacks %q:\n%s", want, combined)
			}
		}
	})

	t.Run("allow-stale serves verified cache with warning", func(t *testing.T) {
		out, stderr, err := captureFreshnessRun(t, "resolve", "--id", repoID, "--bootstrap", relayAddr, "--timeout", "10s", "--allow-stale")
		if err != nil {
			t.Fatalf("got resolve --allow-stale failed: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr)
		}
		if !strings.Contains(out, fmt.Sprintf("sequence %d", verifiedSeq)) || !strings.Contains(out, "cached true") {
			t.Fatalf("got resolve --allow-stale stdout = %q, want verified sequence %d and cached true", out, verifiedSeq)
		}
		if !strings.Contains(stderr, "--allow-stale") || !strings.Contains(stderr, "sequence 1") {
			t.Fatalf("got resolve --allow-stale stderr warning missing rollback/--allow-stale notice:\n%s", stderr)
		}
	})
}

func TestAllowStaleFlagRegisteredAndHelpDocumented(t *testing.T) {
	for _, topic := range []string{"resolve", "clone", "pull"} {
		out := captureRun(t, "help", topic)
		if !strings.Contains(out, "--allow-stale") {
			t.Errorf("got help %s does not document --allow-stale:\n%s", topic, out)
		}
	}

	// Parse each command's flags far enough to prove --allow-stale is accepted:
	// failures must come from locator/repo validation, never "flag provided but not defined".
	t.Run("pull parses allow-stale", func(t *testing.T) {
		err := runPull([]string{"--allow-stale", "--repo", filepath.Join(t.TempDir(), "not-a-repo")})
		if err == nil || strings.Contains(err.Error(), "flag provided but not defined") {
			t.Fatalf("runPull --allow-stale flag error = %v, want flag accepted then repo validation failure", err)
		}
	})
	t.Run("clone parses allow-stale", func(t *testing.T) {
		err := runClone([]string{"--allow-stale", "--id", "got1invalid", t.TempDir()})
		if err == nil || strings.Contains(err.Error(), "flag provided but not defined") {
			t.Fatalf("runClone --allow-stale flag error = %v, want flag accepted then locator validation failure", err)
		}
	})
}
