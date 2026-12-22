// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// The daemon's Prometheus text-format endpoint (docs/archive/plan/daemon.md §9): a small,
// read-only scrape target that renders the counters and gauges the statistics
// reply already carries, plus per-torrent piece progress. It is a rendering of
// state the daemon owns, never a second source of truth, and metrics are
// best-effort observability, never proof of publication.
//
// The exposition format is written here rather than through a client library:
// it is a few lines of text per series, and a daemon that prints two dozen
// numbers should not link a metrics framework to do it.
//
// The listener is opt-in and loopback by default. A bare port (or ":port") binds
// 127.0.0.1, and a wildcard host is refused for the reason the webseed origin
// refuses one: exposing a listener on every interface is a decision the
// operator spells out per host, not one implied by a port number.

package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/torrentx"
	"github.com/pijalu/got/internal/version"
)

// EnvMetricsListen is GOT_METRICS_LISTEN: the opt-in for the metrics endpoint.
// Unset (or empty) means no listener at all.
const EnvMetricsListen = "GOT_METRICS_LISTEN"

// metricsPath is the one route the endpoint serves.
const metricsPath = "/metrics"

// metricsContentType is the Prometheus text exposition format's content type.
const metricsContentType = "text/plain; version=0.0.4; charset=utf-8"

// resolveMetricsListen normalises the configured metrics address. Empty means
// off; a bare port or a bare ":port" means loopback on that port; an explicit
// host:port is taken as given. A wildcard host is refused.
func resolveMetricsListen(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		if _, portErr := strconv.Atoi(addr); portErr != nil {
			return "", fmt.Errorf("%w: metrics listen %q is not host:port or a port", ErrBadNetworkPolicy, addr)
		}
		host, port = "127.0.0.1", addr
	}
	if host == "" {
		// The loopback default: a metrics endpoint is for the machine it runs
		// on unless the operator names another address.
		host = "127.0.0.1"
	}
	if dialableHostOf(host) == "" {
		return "", fmt.Errorf("%w: metrics listen %q must name an explicit host, not a wildcard", ErrBadNetworkPolicy, addr)
	}
	if number, err := strconv.Atoi(port); err != nil || number < 0 || number > 65535 {
		return "", fmt.Errorf("%w: metrics listen %q has no usable port", ErrBadNetworkPolicy, addr)
	}
	return net.JoinHostPort(host, port), nil
}

// validateMetricsListen is the policy half of the resolution: a configured
// metrics address has to name a listener that can actually bind.
func validateMetricsListen(addr string) error {
	_, err := resolveMetricsListen(addr)
	return err
}

// metricsSnapshot is everything one scrape renders. It is a snapshot, not a
// live handle: a scrape must not hold engine locks while the response is
// written to a possibly slow client.
type metricsSnapshot struct {
	Version       string
	UptimeSeconds int64
	Stats         *gotdv1.StatisticsReply
	Torrents      []torrentx.TorrentView
}

// metricsServer is the running scrape endpoint.
type metricsServer struct {
	snapshot func(context.Context) metricsSnapshot
	listener net.Listener
	// addr is what the listener actually bound, which for an ephemeral port is
	// not what the operator typed.
	addr      string
	http      *http.Server
	closeOnce sync.Once
	closeErr  error
}

// openMetricsIfConfigured starts the scrape endpoint the network policy names,
// or does nothing when the operator left it off — which is the default. Like
// the webseed origin, an endpoint that cannot bind fails the whole startup: a
// daemon that promised a scrape target must not quietly run without one.
func openMetricsIfConfigured(srv *server) error {
	addr := srv.network.MetricsListen
	if addr == "" {
		return nil
	}
	endpoint, err := openMetricsListener(addr, srv.metricsSnapshot)
	if err != nil {
		return err
	}
	srv.metrics = endpoint
	return nil
}

// openMetricsListener binds the endpoint and serves the single metrics route.
func openMetricsListener(addr string, snapshot func(context.Context) metricsSnapshot) (*metricsServer, error) {
	resolved, err := resolveMetricsListen(addr)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, nil
	}
	listener, err := net.Listen("tcp", resolved)
	if err != nil {
		return nil, fmt.Errorf("bind metrics listener %s: %w", resolved, err)
	}
	endpoint := &metricsServer{
		snapshot: snapshot,
		listener: listener,
		addr:     listener.Addr().String(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc(metricsPath, endpoint.serveMetrics)
	endpoint.http = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	go func() {
		if serveErr := endpoint.http.Serve(listener); serveErr != nil &&
			!errors.Is(serveErr, http.ErrServerClosed) {
			logx.Infof("metrics endpoint stopped: %v", serveErr)
		}
	}()
	return endpoint, nil
}

// Addr reports the address actually bound, or "" when the endpoint is off.
func (m *metricsServer) Addr() string {
	if m == nil {
		return ""
	}
	return m.addr
}

// Close shuts the endpoint down. It is idempotent: the shutdown path and a
// failed-start unwind both release the same listener.
func (m *metricsServer) Close() error {
	if m == nil {
		return nil
	}
	m.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		m.closeErr = m.http.Shutdown(ctx)
		if closeErr := m.listener.Close(); closeErr != nil && m.closeErr == nil {
			m.closeErr = closeErr
		}
	})
	return m.closeErr
}

// metricsSnapshot collects everything one scrape renders. It is read from the
// same sources the statistics reply is built from, so a scrape and a
// statistics call cannot disagree about a counter.
func (s *server) metricsSnapshot(ctx context.Context) metricsSnapshot {
	stats, err := s.Statistics(ctx, &gotdv1.StatisticsRequest{
		Header: &gotdv1.RequestHeader{Protocol: ProtocolVersion},
	})
	if err != nil {
		// A scrape is best-effort observability (docs/archive/plan/daemon.md §9): a failed
		// read renders the zeros with the build info rather than failing the
		// scrape and hiding the reason the daemon is up.
		logx.Infof("metrics snapshot: statistics unavailable: %v", err)
		stats = nil
	}
	return metricsSnapshot{
		Version:       version.String(),
		UptimeSeconds: int64(time.Since(s.start).Seconds()),
		Stats:         stats,
		Torrents:      s.engine.TorrentViews(),
	}
}

// serveMetrics answers one scrape. Only GET and HEAD exist: the endpoint is
// read-only, and anything else is a client error rather than a silent no-op.
func (m *metricsServer) serveMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body bytes.Buffer
	writeMetrics(&body, m.snapshot(r.Context()))
	w.Header().Set("Content-Type", metricsContentType)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body.Bytes())
}

// metricPoint is one rendered series: its metric name, the exposition kind, the
// labels identifying it, and its value.
type metricPoint struct {
	name   string
	help   string
	kind   string
	labels [][2]string
	value  float64
}

// writeMetrics renders the whole exposition: every scalar series first, then the
// per-torrent series grouped by metric name so each name's HELP and TYPE lines
// appear exactly once, immediately before its series, as the format requires.
func writeMetrics(out io.Writer, snapshot metricsSnapshot) {
	points := scalarMetrics(snapshot)
	views := torrentsByHash(snapshot.Torrents)
	points = append(points,
		perTorrent("got_daemon_torrent_pieces_complete",
			"Verified pieces of one mounted torrent.", "gauge", views,
			func(v torrentx.TorrentView) float64 { return float64(v.PiecesComplete) })...,
	)
	points = append(points,
		perTorrent("got_daemon_torrent_pieces_total",
			"Pieces one mounted torrent is made of.", "gauge", views,
			func(v torrentx.TorrentView) float64 { return float64(v.PiecesTotal) })...,
	)
	points = append(points,
		perTorrent("got_daemon_torrent_bytes_completed",
			"Bytes of one mounted torrent that are present and verified.", "gauge", views,
			func(v torrentx.TorrentView) float64 { return float64(v.BytesCompleted) })...,
	)
	points = append(points,
		perTorrent("got_daemon_torrent_peers",
			"Live peer connections of one mounted torrent.", "gauge", views,
			func(v torrentx.TorrentView) float64 { return float64(len(v.Peers)) })...,
	)
	points = append(points,
		perTorrent("got_daemon_torrent_complete",
			"1 when every byte of one mounted torrent is present and verified, else 0.", "gauge", views,
			func(v torrentx.TorrentView) float64 {
				if v.Complete {
					return 1
				}
				return 0
			})...,
	)
	var last string
	for _, point := range points {
		if point.name != last {
			fmt.Fprintf(out, "# HELP %s %s\n", point.name, point.help)
			fmt.Fprintf(out, "# TYPE %s %s\n", point.name, point.kind)
			last = point.name
		}
		fmt.Fprintf(out, "%s%s %s\n", point.name, renderLabels(point.labels), formatMetricValue(point.value))
	}
}

// scalarMetrics is the process-wide series: the same counters and gauges the
// statistics reply reports. Every name is present on every scrape, zero
// included, because a missing series and a zero are different answers: absent
// means the daemon did not report it, zero means it reported none.
func scalarMetrics(snapshot metricsSnapshot) []metricPoint {
	stats := snapshot.Stats
	if stats == nil {
		stats = &gotdv1.StatisticsReply{}
	}
	return []metricPoint{
		{"got_daemon_build_info", "Build information for the running daemon.", "gauge",
			[][2]string{{"version", snapshot.Version}}, 1},
		{"got_daemon_uptime_seconds", "Seconds since the daemon process started.", "gauge",
			nil, float64(snapshot.UptimeSeconds)},
		{"got_daemon_verified_bytes_downloaded",
			"Bytes downloaded and verified, cumulative since the counters file was created.", "counter",
			nil, float64(stats.GetVerifiedBytesDownloaded())},
		{"got_daemon_verified_bytes_uploaded",
			"Verified bytes uploaded, cumulative since the counters file was created.", "counter",
			nil, float64(stats.GetVerifiedBytesUploaded())},
		{"got_daemon_repositories", "Registered repositories, degraded ones included.", "gauge",
			nil, float64(stats.GetRepositories())},
		{"got_daemon_serving", "Registered repositories with at least one mounted torrent.", "gauge",
			nil, float64(stats.GetServing())},
		{"got_daemon_torrents", "Mounted torrents.", "gauge", nil, float64(stats.GetTorrents())},
		{"got_daemon_active_peers", "Live peer connections over every mounted torrent.", "gauge",
			nil, float64(stats.GetActivePeers())},
		{"got_daemon_pieces_complete", "Verified pieces over every mounted torrent.", "gauge",
			nil, float64(stats.GetPiecesComplete())},
		{"got_daemon_pieces_total", "Pieces every mounted torrent is made of.", "gauge",
			nil, float64(stats.GetPiecesTotal())},
		{"got_daemon_announces", "Torrents the daemon wants advertised on the DHT.", "gauge",
			nil, float64(stats.GetAnnounces())},
		{"got_daemon_announces_live",
			"Torrents whose DHT announcement has succeeded at least once.", "gauge",
			nil, float64(stats.GetAnnouncesLive())},
		{"got_daemon_tracker_announcing", "Mounted torrents that carry announce URLs.", "gauge",
			nil, float64(stats.GetTrackerAnnouncing())},
		{"got_daemon_jobs_succeeded", "Daemon jobs that reached a terminal success.", "counter",
			nil, float64(stats.GetJobsSucceeded())},
		{"got_daemon_jobs_failed", "Daemon jobs that reached a terminal failure.", "counter",
			nil, float64(stats.GetJobsFailed())},
		{"got_daemon_banned_peers",
			"Peer addresses banned for serving bytes that failed a piece hash (in memory only).",
			"gauge", nil, float64(len(stats.GetBannedPeerIps()))},
	}
}

// perTorrent renders one metric name for every monitored torrent, labelled by
// info-hash. The list is bounded by the same ceiling a status reply uses, so a
// scrape cannot be turned into an unbounded metrics-cardinality endpoint either
// (docs/archive/plan/daemon.md §9).
func perTorrent(name, help, kind string, views []torrentx.TorrentView,
	value func(torrentx.TorrentView) float64,
) []metricPoint {
	out := make([]metricPoint, 0, len(views))
	for _, view := range views {
		out = append(out, metricPoint{
			name:   name,
			help:   help,
			kind:   kind,
			labels: [][2]string{{"info_hash", view.InfoHash}},
			value:  value(view),
		})
	}
	return out
}

// torrentsByHash orders the per-torrent series by info-hash, so one state
// renders identically on every scrape, and cuts the list at the reply bound.
func torrentsByHash(views []torrentx.TorrentView) []torrentx.TorrentView {
	ordered := append([]torrentx.TorrentView(nil), views...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].InfoHash < ordered[j].InfoHash })
	if len(ordered) > maxStatusTorrents {
		ordered = ordered[:maxStatusTorrents]
	}
	return ordered
}

// renderLabels formats a series' labels, escaped per the exposition format.
// No labels means no brace pair at all: "metric 1", not "metric{} 1".
func renderLabels(labels [][2]string) string {
	if len(labels) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("{")
	for i, label := range labels {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(label[0])
		b.WriteString("=\"")
		b.WriteString(escapeLabelValue(label[1]))
		b.WriteString("\"")
	}
	b.WriteString("}")
	return b.String()
}

// escapeLabelValue escapes a label value the way the exposition format
// requires: backslash, double quote, and newline.
func escapeLabelValue(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return replacer.Replace(value)
}

// formatMetricValue prints a value in the shortest exact form: whole numbers as
// integers, so a byte counter reads as 1024 rather than 1.024e+03.
func formatMetricValue(value float64) string {
	if value == math.Trunc(value) && math.Abs(value) < 1e15 {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'g', -1, 64)
}
