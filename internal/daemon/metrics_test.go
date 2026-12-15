// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/torrentx"
)

// TestMetricsResolutionDefaultsToLoopback pins the endpoint's posture: off when
// unset, loopback when only a port is named (the default for metrics is the
// machine the daemon runs on), an explicit host taken as given, and a wildcard
// refused rather than assumed.
func TestMetricsResolutionDefaultsToLoopback(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		fail bool
	}{
		{name: "unset is off", in: "", want: ""},
		{name: "bare port binds loopback", in: "9719", want: "127.0.0.1:9719"},
		{name: "host-less port binds loopback", in: ":9719", want: "127.0.0.1:9719"},
		{name: "ephemeral loopback port", in: "127.0.0.1:0", want: "127.0.0.1:0"},
		{name: "explicit host is kept", in: "203.0.113.5:9719", want: "203.0.113.5:9719"},
		{name: "wildcard ipv4 refused", in: "0.0.0.0:9719", fail: true},
		{name: "wildcard ipv6 refused", in: "[::]:9719", fail: true},
		{name: "garbage refused", in: "not-an-address", fail: true},
		{name: "bad port refused", in: "127.0.0.1:99999", fail: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveMetricsListen(tc.in)
			if tc.fail {
				if err == nil {
					t.Fatalf("resolveMetricsListen(%q) = %q, want a refusal", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveMetricsListen(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("resolveMetricsListen(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// expositionSnapshot is the state one test scrape renders: counters, two
// torrents in the wrong order, and a peer list, which is enough to cover every
// series shape the renderer produces.
func expositionSnapshot() metricsSnapshot {
	return metricsSnapshot{
		Version:       "v0.9.0",
		UptimeSeconds: 42,
		Stats: &gotdv1.StatisticsReply{
			VerifiedBytesDownloaded: 1 << 20,
			VerifiedBytesUploaded:   2048,
			Repositories:            2,
			Serving:                 1,
			Torrents:                2,
			ActivePeers:             3,
			PiecesComplete:          7,
			PiecesTotal:             9,
			Announces:               2,
			AnnouncesLive:           1,
			TrackerAnnouncing:       2,
			JobsSucceeded:           4,
			JobsFailed:              1,
			BannedPeerIps:           []string{"127.0.0.1"},
		},
		Torrents: []torrentx.TorrentView{
			{InfoHash: "bbbb", PiecesTotal: 5, PiecesComplete: 5, BytesCompleted: 512, Complete: true,
				Peers: []torrentx.PeerView{{Addr: "127.0.0.1:1"}, {Addr: "127.0.0.1:2"}}},
			{InfoHash: "aaaa", PiecesTotal: 4, PiecesComplete: 2, BytesCompleted: 128},
		},
	}
}

// parsedExposition is a scrape read back the way a scraper reads it: the comment
// lines counted per metric name, and every series line with its value.
type parsedExposition struct {
	help    map[string]int
	types   map[string]int
	values  map[string]string
	series  []string
	invalid []string
}

var (
	expositionLine    = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]*)(\{[^}]*\})? (\S+)$`)
	expositionNumeric = regexp.MustCompile(`^-?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$`)
)

// parseExposition reads a rendered scrape line by line. Structural problems are
// collected rather than fatal, so one test reports every defect in a body.
func parseExposition(text string) parsedExposition {
	parsed := parsedExposition{
		help:   map[string]int{},
		types:  map[string]int{},
		values: map[string]string{},
	}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		fields := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "# HELP ") && len(fields) >= 3:
			parsed.help[fields[2]]++
		case strings.HasPrefix(line, "# TYPE ") && len(fields) >= 4:
			parsed.types[fields[2]]++
			if fields[3] != "counter" && fields[3] != "gauge" {
				parsed.invalid = append(parsed.invalid, "bad TYPE: "+line)
			}
		case strings.HasPrefix(line, "#"):
			parsed.invalid = append(parsed.invalid, "unexpected comment: "+line)
		default:
			parseSeriesLine(line, &parsed)
		}
	}
	return parsed
}

// parseSeriesLine records one series line, flagging a line that carries no name,
// no value, or a value that is not a number.
func parseSeriesLine(line string, parsed *parsedExposition) {
	match := expositionLine.FindStringSubmatch(line)
	if match == nil {
		parsed.invalid = append(parsed.invalid, "not a series: "+line)
		return
	}
	if !expositionNumeric.MatchString(match[3]) {
		parsed.invalid = append(parsed.invalid, "non-numeric value: "+line)
		return
	}
	parsed.series = append(parsed.series, match[1])
	parsed.values[line] = match[3]
}

// TestMetricsExpositionIsWellFormed parses a rendered scrape the way a scraper
// does: every series carries a numeric value, every metric name has exactly one
// HELP and one TYPE line, the per-torrent series are ordered and labelled by
// info-hash, and whole numbers render as integers. A scrape that fails these is
// not "mostly fine": a scraper rejects the whole body.
func TestMetricsExpositionIsWellFormed(t *testing.T) {
	var body bytes.Buffer
	writeMetrics(&body, expositionSnapshot())
	text := body.String()
	parsed := parseExposition(text)

	if len(parsed.series) == 0 {
		t.Fatal("the scrape rendered no series at all")
	}
	for _, problem := range parsed.invalid {
		t.Errorf("%s", problem)
	}
	checkExpositionComments(t, parsed)
	checkRequiredSeries(t, parsed)
	checkScalarRendering(t, text, parsed)
	checkPerTorrentSeries(t, text)
}

// checkExpositionComments asserts one HELP and one TYPE line per metric name, in
// both directions: a name with a TYPE and no HELP is as much a defect as the
// reverse.
func checkExpositionComments(t *testing.T, parsed parsedExposition) {
	t.Helper()
	for name, count := range parsed.types {
		if count != 1 {
			t.Errorf("metric %s has %d TYPE lines, want exactly 1", name, count)
		}
		if parsed.help[name] != 1 {
			t.Errorf("metric %s has %d HELP lines, want exactly 1", name, parsed.help[name])
		}
	}
	for name := range parsed.help {
		if parsed.types[name] != 1 {
			t.Errorf("metric %s has a HELP line but no single TYPE line", name)
		}
	}
}

// checkRequiredSeries asserts the scalar series every scrape carries, whether or
// not anything is happening: absent and zero are different answers.
func checkRequiredSeries(t *testing.T, parsed parsedExposition) {
	t.Helper()
	for _, name := range []string{
		"got_daemon_build_info", "got_daemon_uptime_seconds",
		"got_daemon_verified_bytes_downloaded", "got_daemon_verified_bytes_uploaded",
		"got_daemon_repositories", "got_daemon_serving", "got_daemon_torrents",
		"got_daemon_active_peers", "got_daemon_pieces_complete", "got_daemon_pieces_total",
		"got_daemon_announces", "got_daemon_announces_live", "got_daemon_tracker_announcing",
		"got_daemon_jobs_succeeded", "got_daemon_jobs_failed", "got_daemon_banned_peers",
	} {
		if parsed.types[name] != 1 {
			t.Errorf("scrape is missing the %s series", name)
		}
	}
}

// checkScalarRendering asserts the scalar series values: whole numbers print as
// integers, and a labelled gauge carries its label.
func checkScalarRendering(t *testing.T, text string, parsed parsedExposition) {
	t.Helper()
	if got := parsed.values[`got_daemon_verified_bytes_downloaded 1048576`]; got != "1048576" {
		t.Errorf("byte counter rendered as %q, want the integer 1048576", got)
	}
	if !strings.Contains(text, `got_daemon_build_info{version="v0.9.0"} 1`) {
		t.Errorf("build info series missing from the scrape:\n%s", text)
	}
	if !strings.Contains(text, `got_daemon_banned_peers 1`) {
		t.Errorf("banned peer gauge missing from the scrape:\n%s", text)
	}
}

// checkPerTorrentSeries asserts the per-torrent series: ordered by info-hash, so
// one state renders identically on every scrape, and each carrying that torrent's
// own counters.
func checkPerTorrentSeries(t *testing.T, text string) {
	t.Helper()
	first := strings.Index(text, `got_daemon_torrent_pieces_complete{info_hash="aaaa"} 2`)
	second := strings.Index(text, `got_daemon_torrent_pieces_complete{info_hash="bbbb"} 5`)
	if first < 0 || second < 0 || first > second {
		t.Errorf("per-torrent series are not ordered by info-hash:\n%s", text)
	}
	for _, want := range []string{
		`got_daemon_torrent_peers{info_hash="bbbb"} 2`,
		`got_daemon_torrent_complete{info_hash="bbbb"} 1`,
		`got_daemon_torrent_pieces_total{info_hash="aaaa"} 4`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("scrape lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, `got_daemon_torrent_pieces_total{info_hash="cccc"}`) {
		t.Error("scrape mentions a torrent the snapshot never reported")
	}
}

// TestMetricsLabelValuesAreEscaped covers the one input a label value can carry
// that would otherwise break the exposition: the format requires backslash,
// quote, and newline to be escaped inside a value.
func TestMetricsLabelValuesAreEscaped(t *testing.T) {
	got := renderLabels([][2]string{{"info_hash", "a\"b\\c\nd"}})
	want := `{info_hash="a\"b\\c\nd"}`
	if got != want {
		t.Fatalf("renderLabels = %s, want %s", got, want)
	}
	if got := renderLabels(nil); got != "" {
		t.Fatalf("renderLabels(nil) = %q, want no brace pair", got)
	}
}

// httpReply is one response read to completion, so a test asserts on values
// without holding a body open.
type httpReply struct {
	status int
	header string
	body   string
}

// request performs one HTTP call and drains the body. A transport failure ends
// the test: there is nothing to assert about a connection that never happened.
func request(t *testing.T, method, url, contentType, payload string) httpReply {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(payload))
	if err != nil {
		t.Fatalf("build %s %s: %v", method, url, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s: %v", method, url, err)
	}
	return httpReply{status: resp.StatusCode, header: resp.Header.Get("Content-Type"), body: string(body)}
}

// TestMetricsEndpointServesOnlyReadRequests binds a real listener and drives the
// route the way Prometheus does: GET returns the text format with its content
// type, HEAD returns headers with no body, and every other method or path is
// refused instead of silently answered.
func TestMetricsEndpointServesOnlyReadRequests(t *testing.T) {
	endpoint, err := openMetricsListener("127.0.0.1:0", func(context.Context) metricsSnapshot {
		return expositionSnapshot()
	})
	if err != nil {
		t.Fatalf("openMetricsListener: %v", err)
	}
	t.Cleanup(func() { _ = endpoint.Close() })
	if endpoint.Addr() == "" {
		t.Fatal("the bound endpoint reports no address")
	}
	base := "http://" + endpoint.Addr()

	get := request(t, http.MethodGet, base+metricsPath, "", "")
	if get.status != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", metricsPath, get.status)
	}
	if get.header != metricsContentType {
		t.Errorf("Content-Type = %q, want %q", get.header, metricsContentType)
	}
	if !strings.Contains(get.body, `got_daemon_torrent_pieces_complete{info_hash="aaaa"} 2`) {
		t.Errorf("scrape body lacks the torrent series:\n%s", get.body)
	}
	if !strings.HasSuffix(get.body, "\n") {
		t.Error("scrape body does not end with a newline, which the format requires")
	}

	head := request(t, http.MethodHead, base+metricsPath, "", "")
	if head.status != http.StatusOK {
		t.Errorf("HEAD %s = %d, want 200", metricsPath, head.status)
	}
	if head.body != "" {
		t.Errorf("HEAD returned %d body bytes, want none", len(head.body))
	}

	post := request(t, http.MethodPost, base+metricsPath, "text/plain", "")
	if post.status != http.StatusMethodNotAllowed {
		t.Errorf("POST %s = %d, want 405", metricsPath, post.status)
	}

	missing := request(t, http.MethodGet, base+"/nope", "", "")
	if missing.status != http.StatusNotFound {
		t.Errorf("GET /nope = %d, want 404", missing.status)
	}
}

// TestMetricsEndpointBindsWhenPolicyNamesOne is the wiring proof: a daemon whose
// network policy names a scrape endpoint binds it at startup, reports the address
// it actually got through status, and answers a scrape on that address. Binding a
// real listener is what makes the reported address meaningful — an ephemeral port
// is only knowable after the bind.
func TestMetricsEndpointBindsWhenPolicyNamesOne(t *testing.T) {
	root := t.TempDir()
	policy := LoopbackPolicy()
	policy.MetricsListen = "127.0.0.1:0"
	srv, err := newServer(root, WithCacheRoot(filepath.Join(root, "cache")), WithNetworkPolicy(policy))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.engine.Close() })
	if srv.metrics.Addr() != "" {
		t.Fatal("a new server already serves a metrics endpoint")
	}
	if err := openMetricsIfConfigured(srv); err != nil {
		t.Fatalf("openMetricsIfConfigured: %v", err)
	}
	t.Cleanup(func() { _ = srv.metrics.Close() })
	if srv.metrics.Addr() == "" {
		t.Fatal("a configured metrics endpoint bound nothing")
	}

	status, err := srv.Status(context.Background(),
		&gotdv1.StatusRequest{Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion}})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.GetMetricsListen() != srv.metrics.Addr() {
		t.Errorf("status reports metrics listen %q, want the bound %q",
			status.GetMetricsListen(), srv.metrics.Addr())
	}

	scrape := request(t, http.MethodGet, "http://"+status.GetMetricsListen()+metricsPath, "", "")
	if scrape.status != http.StatusOK {
		t.Fatalf("scrape = %d, want 200", scrape.status)
	}
	if !strings.Contains(scrape.body, "got_daemon_torrents 0") {
		t.Errorf("an idle daemon's scrape reports no torrent gauge:\n%s", scrape.body)
	}
}

// TestMetricsEndpointIsOffUnlessConfigured states the default: a daemon whose
// policy names no metrics endpoint binds no metrics listener at all.
func TestMetricsEndpointIsOffUnlessConfigured(t *testing.T) {
	if err := validateMetricsListen(""); err != nil {
		t.Fatalf("the empty address must mean off, got %v", err)
	}
	var off *metricsServer
	if off.Addr() != "" {
		t.Error("a nil endpoint reports an address")
	}
	if err := off.Close(); err != nil {
		t.Errorf("closing a nil endpoint: %v", err)
	}
}
