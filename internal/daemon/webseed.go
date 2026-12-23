// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// This file is the publisher half of the webseed path
// (docs/archive/plan/reachability-implementation.md §6, P5): an HTTP origin that serves the
// artifacts already staged in the seeding directory, so a consumer needs only
// this origin and never the swarm.
//
// It is opt-in and off by default. The listener must name an explicit host — a
// wildcard bind would publish every staged artifact on every interface of the
// machine, which is exactly the choice an operator has to make on purpose —
// and the route is read-only: only GET and HEAD exist, and only files the
// staging directory already holds under the name a torrent describes.
//
// Path resolution is the staging sanitizer, not a new one. A torrent name is a
// single path segment validated by artifact.ValidateName, and the file is
// opened through an os.Root built on the seeding directory, so a symlink that
// points outside the staging tree is refused by the filesystem layer rather
// than by a string comparison that could be fooled.

package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
	"github.com/pijalu/got/internal/torrentx"
)

// EnvWebseedListen is GOT_WEBSEED_LISTEN: the opt-in for the publisher's HTTP
// webseed origin. Unset (or empty) means no listener at all.
const EnvWebseedListen = "GOT_WEBSEED_LISTEN"

// webseedRoutePrefix is the one route the origin serves, taken from the package
// that also writes the url-list pointing at it: one route, one definition. The
// rest of the path is <info-hash>/<name>, which is the shape a BEP 19 client
// reaches when it appends a torrent's single file name to that entry.
const webseedRoutePrefix = artifact.WebseedRoutePrefix

// webseedReadChunk bounds one rate-limited read: a limiter waits per read, so
// an unbounded read would spend its budget in one burst.
const webseedReadChunk = 32 * 1024

// validateWebseedListen refuses a webseed listen address that names no
// concrete host. The port may be 0 (an ephemeral bind, which the daemon then
// reports as the address it actually got), but the host may not be a wildcard:
// a webseed published on 0.0.0.0 or :: is a decision, and this build makes the
// operator spell it out per host instead.
func validateWebseedListen(addr string) error {
	if addr == "" {
		return nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%w: webseed listen %q is not host:port", ErrBadNetworkPolicy, addr)
	}
	if dialableHostOf(host) == "" {
		return fmt.Errorf("%w: webseed listen %q must name an explicit host, not a wildcard", ErrBadNetworkPolicy, addr)
	}
	switch number, err := strconv.Atoi(port); {
	case err != nil || number < 0 || number > 65535:
		return fmt.Errorf("%w: webseed listen %q has no usable port", ErrBadNetworkPolicy, addr)
	}
	return nil
}

// openWebseedIfConfigured starts the publisher origin the network policy names,
// or does nothing when the operator left it off — which is the default. It is
// the webseed counterpart of openRemoteIfConfigured: a named origin that
// cannot bind fails the whole startup, because a daemon that promised an
// origin must not quietly run without one.
func openWebseedIfConfigured(srv *server) error {
	addr := srv.network.WebseedListen
	if addr == "" {
		return nil
	}
	limits, err := torrentx.LimitsFromEnv()
	if err != nil {
		return fmt.Errorf("webseed upload limit: %w", err)
	}
	origin, err := openWebseedListener(srv.webseedRoots, addr, limits.UploadLimiter())
	if err != nil {
		return err
	}
	srv.webseed = origin
	return nil
}

// webseedServer is a running origin over the daemon's seeding directories.
type webseedServer struct {
	// roots names the directories a request may be answered from, resolved per
	// request because the registry changes while the origin runs. Each root is
	// opened as an os.Root, so no open can leave it through a symlink.
	roots func() []string
	// listener is the bound socket; addr is what it actually bound, which for
	// an ephemeral port is not what the operator typed.
	listener net.Listener
	addr     string
	http     *http.Server
	// limiter shares the swarm's upload budget (GOT_MAX_UPLOAD) when one is
	// configured. Nil means unlimited, the same as the swarm default.
	limiter *rate.Limiter
	// closeOnce makes Close idempotent: the shutdown path and a failed-start
	// unwind both release the same origin.
	closeOnce sync.Once
	closeErr  error
}

// openWebseedListener binds the opt-in origin and starts serving. An empty addr
// means "no listener", which is the default and returns nil.
func openWebseedListener(roots func() []string, addr string, limiter *rate.Limiter) (*webseedServer, error) {
	if addr == "" {
		return nil, nil
	}
	if err := validateWebseedListen(addr); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("bind webseed listener %s: %w", addr, err)
	}
	w := &webseedServer{
		roots:    roots,
		listener: listener,
		addr:     listener.Addr().String(),
		limiter:  limiter,
	}
	w.http = &http.Server{
		Handler:           w,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = w.http.Serve(listener) }()
	return w, nil
}

// Addr is the address the origin actually bound, host:port.
func (w *webseedServer) Addr() string {
	if w == nil {
		return ""
	}
	return w.addr
}

// BaseURL is the origin as another machine would name it — scheme://host:port —
// or "" when this origin is not reachable from anywhere but this host. It is
// what a publication puts in a url-list: an origin bound to loopback is
// reachable by this process only, so advertising it would promise a consumer an
// address it can never open.
func (w *webseedServer) BaseURL() string {
	if w == nil {
		return ""
	}
	host, port, err := net.SplitHostPort(w.addr)
	if err != nil || !reachableWebseedHost(host) {
		return ""
	}
	return "http://" + net.JoinHostPort(host, port)
}

// reachableWebseedHost reports whether a bound host names an address another
// machine can dial. Loopback and unspecified addresses cannot, and a hostname
// that resolves to loopback is treated the same way: the honest answer to "can
// a consumer reach this" is no.
func reachableWebseedHost(host string) bool {
	name := strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if name == "" {
		return false
	}
	if ip := net.ParseIP(name); ip != nil {
		return !ip.IsUnspecified() && !ip.IsLoopback()
	}
	return name != "localhost"
}

// Close stops serving and releases the socket and the staging directory
// handle. It is safe on a nil server and idempotent, so a daemon that never
// opted in — and a shutdown path that runs after an error path — can call it
// unconditionally.
func (w *webseedServer) Close() error {
	if w == nil {
		return nil
	}
	w.closeOnce.Do(func() {
		if w.http != nil {
			w.closeErr = errors.Join(w.closeErr, w.http.Close())
		}
	})
	return w.closeErr
}

// ServeHTTP serves one artifact read: GET and HEAD only, everything else is a
// method that does not exist here.
func (w *webseedServer) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		http.Error(rw, "webseed serves GET and HEAD only", http.StatusMethodNotAllowed)
		return
	}
	infohash, name, err := parseWebseedPath(r.URL.Path)
	if err != nil {
		http.NotFound(rw, r)
		return
	}
	file, err := w.resolve(infohash, name)
	if err != nil {
		// Every resolution failure is a 404: which of "no such info-hash",
		// "no such name", and "that path escapes the staging root" applied is
		// not something a read-only origin tells a stranger.
		http.NotFound(rw, r)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(rw, r)
		return
	}
	http.ServeContent(rw, r, name, info.ModTime(), w.limited(file))
}

// parseWebseedPath splits /webseed/<infohash>/<name> and validates the shape
// of both halves. The name is not sanitized here — resolve runs it through the
// staging sanitizer, so there is one rule, not two.
func parseWebseedPath(urlPath string) (infohash, name string, err error) {
	if !strings.HasPrefix(urlPath, webseedRoutePrefix) {
		return "", "", fmt.Errorf("not a webseed path")
	}
	rest := strings.TrimPrefix(urlPath, webseedRoutePrefix)
	infohash, name, found := strings.Cut(rest, "/")
	if !found || infohash == "" || name == "" {
		return "", "", fmt.Errorf("webseed path needs an info-hash and a name")
	}
	normalized, err := normalizeInfoHash(infohash)
	if err != nil {
		return "", "", err
	}
	return normalized, name, nil
}

// normalizeInfoHash lowercases and checks one info-hash segment: 40 hex
// characters for v1, or 64 for a hybrid document whose v2 hash was named.
func normalizeInfoHash(segment string) (string, error) {
	if len(segment) != 40 && len(segment) != 64 {
		return "", fmt.Errorf("info-hash %q is not 40 or 64 hex characters", segment)
	}
	for _, c := range segment {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return "", fmt.Errorf("info-hash %q is not hexadecimal", segment)
		}
	}
	return strings.ToLower(segment), nil
}

// resolve opens the staged file an info-hash and a name describe. The name goes
// through the same sanitizer artifact staging applies, and every open goes
// through a root built on a seeding directory, so neither "../" nor a symlink
// can leave one.
//
// The roots are tried in order because a daemon seeds publisher data in place
// in each repository's own state directory and cache data from the owned cache:
// there is no single staging directory to serve. A name is answered by the first
// root that holds an artifact whose own torrent names the requested info-hash.
func (w *webseedServer) resolve(infohash, name string) (*os.File, error) {
	if err := artifact.ValidateName(name); err != nil {
		return nil, err
	}
	// A request may also arrive with a directory-ish tail (percent-encoded
	// separators survive decoding into the same segment); the sanitizer above
	// already refuses separators, and this keeps "/a/./b" from becoming a name.
	if path.Base(name) != name {
		return nil, fmt.Errorf("webseed name %q is not a single segment", name)
	}
	var lastErr error = fmt.Errorf("webseed has no artifact %s", name)
	for _, dir := range w.roots() {
		root, err := os.OpenRoot(dir)
		if err != nil {
			lastErr = err
			continue
		}
		file, err := openStagedWebseed(root, name, infohash)
		// The returned file stays valid after the directory handle closes.
		_ = root.Close()
		if err == nil {
			return file, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// openStagedWebseed opens one staged payload under one root and refuses it
// unless that root's metainfo for the same name describes the requested
// info-hash.
func openStagedWebseed(root *os.Root, name, infohash string) (*os.File, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("webseed target %q is not a regular file", name)
	}
	if err := matchesStagedInfoHash(root, name, infohash); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// matchesStagedInfoHash checks the metainfo sidecar next to the payload: the
// file is served only under an info-hash its own torrent describes, so a
// request cannot pair one artifact's hash with another artifact's bytes.
func matchesStagedInfoHash(root *os.Root, name, infohash string) error {
	data, err := readStagedSidecar(root, name)
	if err != nil {
		return err
	}
	info, err := artifact.ParseAuthored(data)
	if err != nil {
		return err
	}
	if info.Name != name {
		return fmt.Errorf("staged metainfo names %q, not %q", info.Name, name)
	}
	if info.InfoHash == infohash {
		return nil
	}
	if info.InfoHashV2 != "" && info.InfoHashV2 == infohash {
		return nil
	}
	return fmt.Errorf("staged artifact %q has no info-hash %s", name, infohash)
}

// readStagedSidecar returns the stored metainfo for a staged payload, trying the
// v1 sidecar first and the hybrid one second — the same two names staging writes.
func readStagedSidecar(root *os.Root, name string) ([]byte, error) {
	var lastErr error
	for _, suffix := range []string{".torrent", ".hybrid.torrent"} {
		file, err := root.Open(name + suffix)
		if err != nil {
			lastErr = err
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, artifact.MaxMetainfoBytes))
		_ = file.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return data, nil
	}
	return nil, lastErr
}

// webseedRoots names every directory the origin may read: exactly the roots the
// engine seeds from, so the origin serves what the daemon already holds and
// nothing else. It is resolved per request because the registry changes while
// the origin runs, and a record that was just added is servable immediately.
func (s *server) webseedRoots() []string {
	if s.reg == nil {
		return nil
	}
	roots := &rootList{seen: make(map[string]struct{})}
	for _, rec := range s.reg.List() {
		if rec.Enabled {
			roots.addRecord(rec)
		}
	}
	return roots.roots
}

// rootList accumulates the distinct directories an origin may read. It is a type
// rather than a closure so the per-record policy below stays readable.
type rootList struct {
	roots []string
	seen  map[string]struct{}
}

func (r *rootList) add(root string) {
	if root == "" {
		return
	}
	if _, duplicate := r.seen[root]; duplicate {
		return
	}
	r.seen[root] = struct{}{}
	r.roots = append(r.roots, root)
}

// addRecord adds the directories one enabled record seeds from: the publisher
// staging directory, or a cache's chunk directory plus any retained snapshots.
func (r *rootList) addRecord(rec Repository) {
	switch rec.Kind {
	case KindPublisher:
		r.add(publish.DataDir(state.PublisherDir(rec.Source)))
	case KindCache:
		r.add(fetch.ChunkDir(rec.Source))
		snapshotRoots, err := snapshotCacheRoots(rec.Source)
		if err != nil {
			return
		}
		for _, root := range snapshotRoots {
			r.add(root)
		}
	}
}

// limited wraps the payload reader with the upload budget. ServeContent needs a
// ReadSeeker, so the seek passes through untouched and only reads wait.
func (w *webseedServer) limited(file *os.File) io.ReadSeeker {
	if w.limiter == nil {
		return file
	}
	return &limitedReadSeeker{file: file, limiter: w.limiter}
}

// limitedReadSeeker spends the shared upload budget as bytes leave the origin.
type limitedReadSeeker struct {
	file    *os.File
	limiter *rate.Limiter
}

func (l *limitedReadSeeker) Read(p []byte) (int, error) {
	limit := webseedReadChunk
	if burst := l.limiter.Burst(); burst > 0 && burst < limit {
		// A read larger than the burst can never be admitted, so a small cap
		// would otherwise stall the origin instead of slowing it.
		limit = burst
	}
	if len(p) > limit {
		p = p[:limit]
	}
	n, err := l.file.Read(p)
	if n > 0 {
		if werr := l.limiter.WaitN(context.Background(), n); werr != nil {
			return n, werr
		}
	}
	return n, err
}

func (l *limitedReadSeeker) Seek(offset int64, whence int) (int64, error) {
	return l.file.Seek(offset, whence)
}
