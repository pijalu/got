// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/torrentx"
)

// staticRoots is the roots provider for a test origin that serves one directory.
func staticRoots(dirs ...string) func() []string {
	return func() []string { return dirs }
}

// stagedTestArtifact provisions a staging directory the way publish does: one
// payload named by its torrent plus the stored metainfo sidecar that names it.
func stagedTestArtifact(t *testing.T, name string) (dataDir string, desc artifact.Descriptor) {
	t.Helper()
	dataDir = t.TempDir()
	payload := make([]byte, 64*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	src := filepath.Join(t.TempDir(), "bundle")
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatalf("write source bundle: %v", err)
	}
	dir, err := artifact.NewDir(dataDir)
	if err != nil {
		t.Fatalf("open staging directory: %v", err)
	}
	desc, err = dir.Ingest(src, name)
	if err != nil {
		t.Fatalf("stage artifact: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, name+".torrent"), desc.Metainfo, 0o600); err != nil {
		t.Fatalf("write metainfo sidecar: %v", err)
	}
	return dataDir, desc
}

// startTestWebseed binds an origin on an ephemeral loopback port and returns its
// base URL; the listener is closed when the test ends.
func startTestWebseed(t *testing.T, dataDir string) string {
	t.Helper()
	origin, err := openWebseedListener(staticRoots(dataDir), "127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("open webseed listener: %v", err)
	}
	t.Cleanup(func() { _ = origin.Close() })
	return "http://" + origin.Addr()
}

// getWebseed performs one request and returns the response and its body.
func getWebseed(t *testing.T, url string, header map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build request for %s: %v", url, err)
	}
	for key, value := range header {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body of %s: %v", url, err)
	}
	return resp, body
}

// TestWebseedServesFullArtifact is the plain case: the origin returns the staged
// bytes and says it takes ranges.
func TestWebseedServesFullArtifact(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-abc.got")
	base := startTestWebseed(t, dataDir)

	resp, body := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("Accept-Ranges = %q, want bytes", got)
	}
	want, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatalf("read staged artifact: %v", err)
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("body is %d bytes, want the %d staged bytes", len(body), len(want))
	}
}

// TestWebseedRangeMatchesFile is the gate's byte-range equality: a range read
// returns exactly the file's bytes for that range, with 206 and Content-Range.
func TestWebseedRangeMatchesFile(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-range.got")
	base := startTestWebseed(t, dataDir)
	want, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatalf("read staged artifact: %v", err)
	}

	cases := []struct {
		header string
		from   int64
		to     int64
	}{
		{"bytes=0-1023", 0, 1023},
		{"bytes=4096-8191", 4096, 8191},
		{fmt.Sprintf("bytes=%d-", len(want)-100), int64(len(want) - 100), int64(len(want) - 1)},
	}
	for _, tc := range cases {
		resp, body := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name,
			map[string]string{"Range": tc.header})
		if resp.StatusCode != http.StatusPartialContent {
			t.Fatalf("%s: status = %d, want 206", tc.header, resp.StatusCode)
		}
		wantRange := fmt.Sprintf("bytes %d-%d/%d", tc.from, tc.to, len(want))
		if got := resp.Header.Get("Content-Range"); got != wantRange {
			t.Fatalf("%s: Content-Range = %q, want %q", tc.header, got, wantRange)
		}
		if !bytes.Equal(body, want[tc.from:tc.to+1]) {
			t.Fatalf("%s: body does not match the file's bytes for that range", tc.header)
		}
	}
}

// TestWebseedUnsatisfiableRangeIs416 covers the third status the plan names.
func TestWebseedUnsatisfiableRangeIs416(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-416.got")
	base := startTestWebseed(t, dataDir)

	resp, _ := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name,
		map[string]string{"Range": "bytes=99999999-100000000"})
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("status = %d, want 416", resp.StatusCode)
	}
}

// TestWebseedRefusesTraversal is the path-resolution half of the gate: a name
// that is not a single sanitized segment never resolves, whether it arrives as
// a literal or percent-encoded separator.
func TestWebseedRefusesTraversal(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-escape.got")
	base := startTestWebseed(t, dataDir)
	// A file outside the staging directory that a traversal would reach.
	outside := filepath.Join(filepath.Dir(dataDir), "outside-secret")
	if err := os.WriteFile(outside, []byte("not yours"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	paths := []string{
		desc.InfoHash + "/../outside-secret",
		desc.InfoHash + "/%2e%2e%2foutside-secret",
		desc.InfoHash + "/sub/" + desc.Name,
		desc.InfoHash + "/" + desc.Name + "/..",
		desc.InfoHash + "/..",
		"/" + desc.InfoHash, // no name at all
		desc.InfoHash + "/",
		"nothex/" + desc.Name,
	}
	for _, suffix := range paths {
		resp, body := getWebseed(t, base+webseedRoutePrefix+suffix, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%q: status = %d, want 404", suffix, resp.StatusCode)
		}
		if bytes.Contains(body, []byte("not yours")) {
			t.Fatalf("%q: served bytes from outside the staging root", suffix)
		}
	}
}

// TestWebseedRefusesSymlinkEscape is the symlink half of the gate: a staged name
// that is a symlink to somewhere else is not served, because the open goes
// through the staging root rather than the path string.
func TestWebseedRefusesSymlinkEscape(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-symlink.got")
	base := startTestWebseed(t, dataDir)
	outside := filepath.Join(t.TempDir(), "outside-secret")
	if err := os.WriteFile(outside, []byte("not yours"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	// Replace the staged payload with a symlink under the same name: the name
	// sanitizer accepts it, so only the root-scoped open can refuse it.
	if err := os.Remove(desc.Path); err != nil {
		t.Fatalf("remove staged payload: %v", err)
	}
	if err := os.Symlink(outside, desc.Path); err != nil {
		t.Fatalf("create escaping symlink: %v", err)
	}

	resp, body := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a symlink out of the staging root", resp.StatusCode)
	}
	if bytes.Contains(body, []byte("not yours")) {
		t.Fatalf("served bytes through a symlink out of the staging root")
	}
}

// TestWebseedRefusesUnknownOrMismatchedHash keeps the origin from pairing one
// artifact's info-hash with another artifact's bytes.
func TestWebseedRefusesUnknownOrMismatchedHash(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-hash.got")
	otherDir, other := stagedTestArtifact(t, "chunk-other.got")
	_ = otherDir
	base := startTestWebseed(t, dataDir)

	cases := []string{
		strings.Repeat("a", 40) + "/" + desc.Name, // unknown info-hash
		other.InfoHash + "/" + desc.Name,          // someone else's info-hash
		desc.InfoHash + "/chunk-other.got",        // missing payload
	}
	for _, suffix := range cases {
		resp, _ := getWebseed(t, base+webseedRoutePrefix+suffix, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%q: status = %d, want 404", suffix, resp.StatusCode)
		}
	}
}

// TestWebseedReadOnlyMethods makes the origin a reader: no upload route exists
// for a stranger to write through.
func TestWebseedReadOnlyMethods(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-methods.got")
	base := startTestWebseed(t, dataDir)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req, err := http.NewRequestWithContext(context.Background(), method,
			base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name, strings.NewReader("x"))
		if err != nil {
			t.Fatalf("build %s request: %v", method, err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s: status = %d, want 405", method, resp.StatusCode)
		}
	}
}

// TestWebseedOffByDefaultAndNeverWildcard is the opt-in half of the gate: no
// listener unless the operator names one, and a wildcard host is refused rather
// than assumed.
func TestWebseedOffByDefaultAndNeverWildcard(t *testing.T) {
	if policy := InternetPolicy(); policy.WebseedListen != "" {
		t.Fatalf("internet policy webseed listen = %q, want off by default", policy.WebseedListen)
	}
	if policy := LoopbackPolicy(); policy.WebseedListen != "" {
		t.Fatalf("loopback policy webseed listen = %q, want off by default", policy.WebseedListen)
	}
	for _, addr := range []string{"0.0.0.0:8080", "[::]:8080", "::8080", ":8080"} {
		if err := validateWebseedListen(addr); err == nil {
			t.Fatalf("webseed listen %q was accepted, want a refusal for a wildcard", addr)
		}
	}
	if origin, err := openWebseedListener(staticRoots(t.TempDir()), "", nil); err != nil || origin != nil {
		t.Fatalf("empty address opened %v (err %v), want no listener", origin, err)
	}
	for _, addr := range []string{"127.0.0.1:0", "localhost:8080", "[::1]:9090"} {
		if err := validateWebseedListen(addr); err != nil {
			t.Fatalf("webseed listen %q was refused: %v", addr, err)
		}
	}
}

// TestWebseedListenFromPolicyAndEnvironment proves the flag and the environment
// both reach the listener address, and that the off spelling stays off.
func TestWebseedListenFromPolicyAndEnvironment(t *testing.T) {
	t.Setenv(EnvWebseedListen, "127.0.0.1:7777")
	if got := OverridesFromEnv().WebseedListen; got != "127.0.0.1:7777" {
		t.Fatalf("environment webseed listen = %q, want 127.0.0.1:7777", got)
	}
	policy, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{WebseedListen: "127.0.0.1:8888"})
	if err != nil {
		t.Fatalf("resolve policy: %v", err)
	}
	if policy.WebseedListen != "127.0.0.1:8888" {
		t.Fatalf("resolved webseed listen = %q, want the explicit flag value", policy.WebseedListen)
	}
	if _, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{WebseedListen: "0.0.0.0:8888"}); err == nil {
		t.Fatalf("resolved policy accepted a wildcard webseed listen")
	}
	off, err := ResolveNetworkPolicy(t.TempDir(), PolicyOverrides{ClearWebseed: true})
	if err != nil {
		t.Fatalf("resolve policy with webseed off: %v", err)
	}
	if off.WebseedListen != "" {
		t.Fatalf("cleared webseed listen = %q, want empty", off.WebseedListen)
	}
}

// TestWebseedListenerServesLoopbackURL is one end-to-end read through the real
// socket, so a bound origin is proven reachable and not merely constructed.
func TestWebseedListenerServesLoopbackURL(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-e2e.got")
	base := startTestWebseed(t, dataDir)

	conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatalf("dial webseed listener: %v", err)
	}
	_ = conn.Close()

	resp, body := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name,
		map[string]string{"Range": "bytes=0-15"})
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", resp.StatusCode)
	}
	if len(body) != 16 {
		t.Fatalf("range body is %d bytes, want 16", len(body))
	}
}

// TestWebseedOriginAdvertisedOnlyWhenReachable is the publication gate in the
// daemon's own terms: the URL a publication may carry comes from the origin the
// operator opted into, and only when another machine could dial it. A loopback
// bind is a working origin and an honest "not advertised".
func TestWebseedOriginAdvertisedOnlyWhenReachable(t *testing.T) {
	origin, err := openWebseedListener(staticRoots(t.TempDir()), "127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("open loopback webseed listener: %v", err)
	}
	defer func() { _ = origin.Close() }()
	if origin.Addr() == "" {
		t.Fatalf("loopback origin bound no address")
	}
	if base := origin.BaseURL(); base != "" {
		t.Fatalf("loopback origin advertised %q, want no url-list entry", base)
	}

	// An origin bound to a routable-looking address is what a publication
	// names; the route it names is the one this handler serves.
	external := &webseedServer{addr: "203.0.113.5:8080"}
	base := external.BaseURL()
	if base != "http://203.0.113.5:8080" {
		t.Fatalf("external origin base = %q, want http://203.0.113.5:8080", base)
	}
	infohash := strings.Repeat("0123456789", 4)
	if url := artifact.WebseedURLFor(base, infohash); url != base+webseedRoutePrefix+infohash {
		t.Fatalf("url-list entry = %q, want the route this origin serves", url)
	}

	var none *webseedServer
	if base := none.BaseURL(); base != "" {
		t.Fatalf("absent origin advertised %q", base)
	}
	for _, host := range []string{"localhost", "127.0.0.1", "::1", "0.0.0.0", "::", ""} {
		if reachableWebseedHost(host) {
			t.Fatalf("host %q was reported reachable from another machine", host)
		}
	}
	for _, host := range []string{"203.0.113.5", "2001:db8::1", "seed.example.test"} {
		if !reachableWebseedHost(host) {
			t.Fatalf("host %q was reported unreachable", host)
		}
	}
}

// TestWebseedResponsesObeyUploadLimit proves the origin spends one upload
// budget: a reader under GOT_MAX_UPLOAD is slowed to the configured rate, so an
// HTTP read cannot outrun the cap the swarm peer obeys.
func TestWebseedResponsesObeyUploadLimit(t *testing.T) {
	dataDir, desc := stagedTestArtifact(t, "chunk-limit.got")
	// 4 KiB burst minimum, 64 KiB/s: reading 32 KiB must take measurable time.
	limits := torrentx.Limits{UploadBytesPerSecond: 64 << 10}
	limiter := limits.UploadLimiter()
	if limiter == nil {
		t.Fatalf("upload limiter is nil for a capped limit")
	}
	origin, err := openWebseedListener(staticRoots(dataDir), "127.0.0.1:0", limiter)
	if err != nil {
		t.Fatalf("open rate-limited webseed listener: %v", err)
	}
	t.Cleanup(func() { _ = origin.Close() })
	base := "http://" + origin.Addr()

	started := time.Now()
	resp, body := getWebseed(t, base+webseedRoutePrefix+desc.InfoHash+"/"+desc.Name, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	elapsed := time.Since(started)
	if len(body) == 0 {
		t.Fatalf("rate-limited read returned no bytes")
	}
	// The payload is 64 KiB at a 64 KiB/s cap with an 8 KiB burst: anything
	// faster than a quarter of the transfer time means the limiter was skipped.
	if elapsed < 250*time.Millisecond {
		t.Fatalf("read %d bytes in %s, faster than the configured upload cap", len(body), elapsed)
	}
}

// TestWebseedServesEverySeedingRoot covers the daemon's actual layout: publisher
// data is staged inside each repository's own state directory, so the origin has
// several roots and no single staging directory. A file in the second root must
// be served, and a hash from one root must never pair with a name from another.
func TestWebseedServesEverySeedingRoot(t *testing.T) {
	firstDir, first := stagedTestArtifact(t, "chunk-root-one.got")
	secondDir, second := stagedTestArtifact(t, "chunk-root-two.got")
	origin, err := openWebseedListener(staticRoots(firstDir, secondDir), "127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("open multi-root webseed listener: %v", err)
	}
	t.Cleanup(func() { _ = origin.Close() })
	base := "http://" + origin.Addr()

	resp, body := getWebseed(t, base+webseedRoutePrefix+second.InfoHash+"/"+second.Name, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second root: status = %d, want 200", resp.StatusCode)
	}
	if len(body) != int(second.Size) {
		t.Fatalf("second root: served %d bytes, want %d", len(body), second.Size)
	}

	// The name exists in the first root under a different info-hash: the
	// registry's own pairing is the only one served.
	resp, _ = getWebseed(t, base+webseedRoutePrefix+second.InfoHash+"/"+first.Name, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-root pairing: status = %d, want 404", resp.StatusCode)
	}
}
