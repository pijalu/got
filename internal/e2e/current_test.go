// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/state"
)

func TestE2EDirectPublisherFollowsSourceChanges(t *testing.T) {
	h := newHarness(t)
	relay := dhtRelay(t)
	publisher := startProcess(t, envWith(h.gitEnv(),
		"GOT_DHT=on", "GOT_SOURCE_POLL_INTERVAL=25ms"), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer,
		"--listen", "127.0.0.1:0", "--bootstrap", relay.Addr())
	if beacon := h.beaconFrom(t, publisher); beacon != h.pubKey {
		t.Fatalf("stable beacon = %q, want %q", beacon, h.pubKey)
	}
	waitForItem(t, relay.Addr(), h.pubKey, 1)
	firstSeeder := latestOutputValue(publisher.output(), "seeders ")

	head := gittest.Commit(t, h.repoDir, "automatic.txt", "automatic\n", "automatic commit")
	waitForItemSequence(t, relay.Addr(), h.pubKey, 2)
	if got := latestOutputValue(publisher.output(), "seeders "); got != firstSeeder {
		t.Fatalf("automatic publication changed listener: first %q, second %q\n%s", firstSeeder, got, publisher.output())
	}

	cloneDir := filepath.Join(h.root, "direct-current-clone")
	if out, err := runGot(t, h.dhtEnv(relay.Addr()), "clone", h.pubKey, cloneDir); err != nil {
		t.Fatalf("clone after direct automatic publication: %v\n%s\npublisher:\n%s", err, out, publisher.output())
	}
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("clone HEAD = %s, want automatically published %s", got, head)
	}
}

func TestE2ERegisteredDaemonKeepsStableCloneAndAllRefsCurrent(t *testing.T) {
	h := newHarness(t)
	relay := dhtRelay(t)
	stateDir := filepath.Join(h.root, "current-daemon")
	publisherCache := filepath.Join(h.root, "current-publisher-cache")
	startDaemon(t, filepath.Join(binaries, "got"), stateDir,
		"GOT_DAEMON_PROFILE=internet", "GOT_DHT=on", "GOT_DHT_BOOTSTRAP="+relay.Addr(),
		"GOT_SOURCE_POLL_INTERVAL=25ms", "GOT_CACHE="+publisherCache)

	publisher := startProcess(t, envWith(h.gitEnv(),
		"GOT_NO_DAEMON=", "GOT_DHT=on", "GOT_DAEMON_STATE_DIR="+stateDir,
		"GOT_CACHE="+publisherCache), filepath.Join(binaries, "got"),
		"publish", "--repo", h.repoDir, "--pointer", h.pointer,
		"--listen", "127.0.0.1:0", "--bootstrap", relay.Addr())
	beacon := h.beaconFrom(t, publisher)
	waitForItem(t, relay.Addr(), h.pubKey, 1)
	// Only the registered daemon remains, so every later transfer proves that
	// its automatic publication and seeds are sufficient.
	publisher.kill()

	consumerEnv := envWith(h.dhtEnv(relay.Addr()),
		"GOT_CACHE="+filepath.Join(h.root, "current-consumer-cache"), "GOT_NO_DAEMON=1")
	cloneDir := filepath.Join(h.root, "stable-current-clone")
	if out, err := runGot(t, consumerEnv, "clone", beacon, cloneDir); err != nil {
		t.Fatalf("stable clone from registered daemon: %v\n%s", err, out)
	}
	if origin := strings.TrimSpace(h.mustGit(cloneDir, "config", "--get", "remote.origin.url")); origin != "got::"+beacon {
		t.Fatalf("stable clone origin = %q, want got::%s", origin, beacon)
	}
	gittest.Commit(t, cloneDir, "local.txt", "local\n", "local commit")

	upstream := gittest.Commit(t, h.repoDir, "upstream.txt", "upstream\n", "upstream commit")
	gittest.Git(t, h.repoDir, "branch", "feature")
	gittest.Git(t, h.repoDir, "tag", "-a", "v1", "-m", "release one")
	sequence := waitForPublishedRefs(t, h.repoDir, 2, map[string]string{
		"refs/heads/main":    upstream,
		"refs/heads/feature": upstream,
	})
	waitForItemSequence(t, relay.Addr(), h.pubKey, sequence)

	// A divergent pull refuses to move local main, but it must first install all
	// objects and refs so the prescribed rebase works immediately.
	if out, err := runGot(t, consumerEnv, "pull", "--repo", cloneDir); err == nil ||
		!strings.Contains(out, "diverged") {
		t.Fatalf("divergent pull = (%v, %s), want the rebase remedy", err, out)
	}
	assertCurrentGitRefs(t, h, cloneDir, map[string]string{
		"refs/remotes/origin/main":    upstream,
		"refs/remotes/origin/feature": upstream,
	})
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "refs/tags/v1^{}")); got != upstream {
		t.Errorf("v1 peels to %s, want %s", got, upstream)
	}
	if out, err := runGot(t, consumerEnv, "rebase", "--repo", cloneDir); err != nil {
		t.Fatalf("rebase after automatically refreshed pull: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(h.mustGit(cloneDir, "rev-parse", "HEAD~1")); got != upstream {
		t.Fatalf("rebased parent = %s, want upstream %s", got, upstream)
	}
	if out, err := h.gitWithEnv(consumerEnv, cloneDir, "fetch", "origin"); err != nil {
		t.Fatalf("canonical git fetch from stable origin: %v\n%s", err, out)
	}
	assertCurrentGitRefs(t, h, cloneDir, map[string]string{"refs/remotes/origin/feature": upstream})
	assertCurrentWorktreeFiles(t, cloneDir, "local.txt", "upstream.txt")
}

func waitForPublishedRefs(t *testing.T, repoDir string, minimumSequence int64, refs map[string]string) int64 {
	t.Helper()
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		record, err := state.LoadPublisher(state.PublisherDir(gitDir))
		if err == nil && record != nil && record.Sequence >= minimumSequence {
			matches := true
			for name, oid := range refs {
				if record.Refs[name] != oid {
					matches = false
					break
				}
			}
			// The annotated tag must be present too, not only the two heads.
			if matches && record.Refs["refs/tags/v1"] != "" {
				return record.Sequence
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("publisher never reached refs %v after sequence %d", refs, minimumSequence)
	return 0
}

func assertCurrentGitRefs(t *testing.T, h *harness, repoDir string, refs map[string]string) {
	t.Helper()
	for ref, want := range refs {
		if got := strings.TrimSpace(h.mustGit(repoDir, "rev-parse", ref)); got != want {
			t.Errorf("%s = %s, want %s", ref, got, want)
		}
	}
}

func assertCurrentWorktreeFiles(t *testing.T, repoDir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(repoDir, name)); err != nil {
			t.Errorf("updated worktree is missing %s: %v", name, err)
		}
	}
}

func latestOutputValue(output, prefix string) string {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], prefix) {
			return strings.TrimSpace(strings.TrimPrefix(lines[i], prefix))
		}
	}
	return fmt.Sprintf("<missing %q>", prefix)
}
