// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/testtracker"
)

// TestE2EBeaconInfo is the `got info` contract: one command answers everything
// a beacon is and whether it is alive — the signed identity (repository, name,
// sequence, digest), the published state (head, refs, artifacts), and the live
// swarm (seeders and leechers the tracker reports). The publisher seeds
// through a private test tracker, so the seeder count is a real announce
// answer, not a guess.
func TestE2EBeaconInfo(t *testing.T) {
	if testing.Short() {
		t.Skip("info E2E starts real subprocesses")
	}
	tr, err := testtracker.NewRecorder()
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	h := newHarness(t)
	gittest.Commit(t, h.repoDir, "info.txt", "info beacon\n", "info commit")
	writeFreshTrackerCache(t, h.cache, tr.URL())
	env := envWith(h.gitEnv(), "GOT_NO_TRACKER=0", "GOT_TRACKERS=", "GOT_TRACKER_LIST=")

	publisher := startCLIPublish(t, env, h)
	publisher.kill()

	// The seeding daemon: the swarm `got info` reports on. It announces to the
	// pointer's tracker tiers, so the recorder sees the daemon as a seeder.
	envDaemon := envWith(os.Environ(),
		"GOT_CACHE="+filepath.Join(h.root, "daemon-cache"),
		"GOT_DHT=off", "GOT_NO_TRACKER=0", "GOT_TRACKERS=", "GOT_TRACKER_LIST=",
	)
	d := startDaemon(t, filepath.Join(binaries, "got"), filepath.Join(h.root, "daemon-state"), envDaemon...)
	gitDir := strings.TrimSpace(gittest.Git(t, h.repoDir, "rev-parse", "--absolute-git-dir"))
	if out, err := d.runGot("daemon", "repo", "add", gitDir); err != nil || !strings.Contains(out, "got1") {
		t.Fatalf("daemon repo add: %v\n%s", err, out)
	}

	// The recorder must actually see a seeder before info can be expected to
	// count one.
	var published trackerPointer
	loadPointerJSON(t, h.pointer, &published)
	if len(published.Trackers) == 0 || published.Trackers[0][0] != tr.URL() {
		t.Fatalf("pointer carries no test tracker: %+v", published.Trackers)
	}
	eventually(t, 30*time.Second, "tracker sees the daemon's seeder announce", func() bool {
		return len(published.Hashes) > 0 && tr.Started(published.Hashes[0].InfoHash) > 0
	})

	// The command under test.
	info := exec.Command(filepath.Join(binaries, "got"), "info", "--pointer", h.pointer)
	info.Env = envWith(env, "GOT_NO_DAEMON=1", "GOT_DHT=off")
	raw, infoErr := info.CombinedOutput()
	out := string(raw)
	if infoErr != nil {
		t.Fatalf("got info: %v\n%s", infoErr, out)
	}
	t.Logf("got info output:\n%s", out)

	assertInfoLine(t, out, "beacon ")
	assertInfoLine(t, out, "sequence ")
	assertInfoContains(t, out, "refs/heads/main")
	assertInfoContains(t, out, "artifact ")
	if len(published.Hashes) == 0 {
		t.Fatalf("pointer names no artifacts: %+v", published)
	}
	assertInfoContains(t, out, published.Hashes[0].InfoHash)
	if n := parseSeeders(out); n < 1 {
		t.Fatalf("got info reports %q seeders, want at least the daemon's:\n%s", parseSeedersField(out), out)
	}
	if !strings.Contains(out, "leechers ") {
		t.Fatalf("got info does not report leechers:\n%s", out)
	}
}

// parseSeeders extracts the seeder count from a "seeders N leechers M" line;
// -1 when the command did not report a count.
func parseSeeders(out string) int {
	field := parseSeedersField(out)
	n, err := strconv.Atoi(field)
	if err != nil {
		return -1
	}
	return n
}

// parseSeedersField returns the token after "seeders " on the swarm line.
func parseSeedersField(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "seeders ") {
			continue
		}
		rest := strings.TrimPrefix(line, "seeders ")
		field, _, _ := strings.Cut(rest, " ")
		return field
	}
	return ""
}

// assertInfoLine proves one labeled line carries a non-empty value.
func assertInfoLine(t *testing.T, out, prefix string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) && strings.TrimSpace(strings.TrimPrefix(line, prefix)) != "" {
			return
		}
	}
	t.Fatalf("got info output omits a %s… line:\n%s", prefix, out)
}

// assertInfoContains proves the output names one fact.
func assertInfoContains(t *testing.T, out, want string) {
	t.Helper()
	if !strings.Contains(out, want) {
		t.Fatalf("got info output omits %q:\n%s", want, out)
	}
}
