// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// Remote path scrubbing (§10) is presentation hygiene only, never an
// authorization boundary: every remote reply and error passes through these
// interceptors on the wire while local IPC diagnostics keep real server paths.
// Authorization belongs to remote_authz.go and individual handlers (PruneRoot).

const redactedPathToken = "[redacted]"

// remotePathScrubUnaryInterceptor scrubs server-local filesystem paths from
// remote unary replies and returned errors. Replies are copied rather than
// mutated so shared job state is never touched. srv is optional so tests and
// panic-chain harnesses can exercise pure scrubbing without a daemon instance.
func remotePathScrubUnaryInterceptor(srvs ...*server) grpc.UnaryServerInterceptor {
	s := firstRemoteServer(srvs)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		r, err := handler(ctx, req)
		return s.scrubRemoteUnaryReply(r), s.scrubRemoteError(err)
	}
}

// remotePathScrubStreamInterceptor scrubs JobEvent messages on their way to
// remote stream clients (both ring replay and live fan-out go through
// SendMsg) and scrubs the terminal stream error while preserving its code.
func remotePathScrubStreamInterceptor(srvs ...*server) grpc.StreamServerInterceptor {
	s := firstRemoteServer(srvs)
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		err := handler(srv, &remoteScrubServerStream{ServerStream: ss, s: s})
		return s.scrubRemoteError(err)
	}
}

// remoteScrubServerStream wraps SendMsg so wrapped streams (GenericServerStream
// calls ServerStream.SendMsg) emit scrubbed copies of shared JobEvent pointers.
type remoteScrubServerStream struct {
	grpc.ServerStream
	s *server
}

func (w *remoteScrubServerStream) SendMsg(m any) error {
	return w.ServerStream.SendMsg(w.s.scrubRemoteStreamMessage(m))
}

func (s *server) scrubRemoteStreamMessage(m any) any {
	ev, ok := m.(*gotdv1.JobEvent)
	if !ok || ev == nil {
		return m
	}
	msg := s.scrubRemoteText(ev.Message)
	phase := s.scrubRemoteText(ev.Phase)
	if msg == ev.Message && phase == ev.Phase {
		return m
	}
	cp := proto.Clone(ev).(*gotdv1.JobEvent)
	cp.Message = msg
	cp.Phase = phase
	return cp
}

func (s *server) scrubRemoteError(err error) error {
	if err == nil {
		return nil
	}
	if st, ok := status.FromError(err); ok {
		msg := s.scrubRemoteText(st.Message())
		if msg == st.Message() {
			return err
		}
		// Fresh status drops any error details that could also embed paths.
		return status.Error(st.Code(), msg)
	}
	msg := s.scrubRemoteText(err.Error())
	if msg == err.Error() {
		return err
	}
	// A non-status error would become codes.Unknown on the gRPC wire anyway.
	return status.Error(codes.Unknown, msg)
}

func (s *server) scrubRemoteUnaryReply(r any) any {
	switch out := r.(type) {
	case *gotdv1.JobReply:
		return s.scrubJobReply(out)
	case *gotdv1.ListJobsReply:
		return s.scrubListJobsReply(out)
	case *gotdv1.RepositoryReply:
		return s.scrubRepositoryReply(out)
	case *gotdv1.ListRepositoriesReply:
		return s.scrubListRepositoriesReply(out)
	case *gotdv1.PruneReply:
		return s.scrubPruneReply(out)
	case *gotdv1.LimitsReply:
		return s.scrubLimitsReply(out)
	case *gotdv1.StopReply:
		return s.scrubStopReply(out)
	case *gotdv1.StatisticsReply:
		return s.scrubStatisticsReply(out)
	default:
		return r
	}
}

func (s *server) scrubJobReply(out *gotdv1.JobReply) *gotdv1.JobReply {
	if out == nil {
		return nil
	}
	msg := s.scrubRemoteText(out.Message)
	if msg == out.Message {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.JobReply)
	cp.Message = msg
	return cp
}

func (s *server) scrubListJobsReply(out *gotdv1.ListJobsReply) *gotdv1.ListJobsReply {
	if out == nil {
		return nil
	}
	jobs := make([]*gotdv1.JobReply, len(out.Jobs))
	changed := false
	for i, j := range out.Jobs {
		jobs[i] = s.scrubJobReply(j)
		if jobs[i] != j {
			changed = true
		}
	}
	if !changed {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.ListJobsReply)
	cp.Jobs = jobs
	return cp
}

func (s *server) scrubRemoteRepository(rec *gotdv1.Repository) (*gotdv1.Repository, bool) {
	if rec == nil {
		return nil, false
	}
	lastErr := s.scrubRemoteText(rec.LastError)
	if rec.Source == "" && lastErr == rec.LastError {
		return rec, false
	}
	cp := proto.Clone(rec).(*gotdv1.Repository)
	cp.Source = ""
	cp.LastError = lastErr
	return cp, true
}

func (s *server) scrubRepositoryReply(out *gotdv1.RepositoryReply) *gotdv1.RepositoryReply {
	if out == nil {
		return nil
	}
	msg := s.scrubRemoteText(out.Message)
	repo, repoChanged := s.scrubRemoteRepository(out.Repository)
	if msg == out.Message && !repoChanged {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.RepositoryReply)
	cp.Message = msg
	cp.Repository = repo
	return cp
}

func (s *server) scrubListRepositoriesReply(out *gotdv1.ListRepositoriesReply) *gotdv1.ListRepositoriesReply {
	if out == nil {
		return nil
	}
	repos := make([]*gotdv1.Repository, len(out.Repositories))
	changed := false
	for i, r := range out.Repositories {
		cp, ch := s.scrubRemoteRepository(r)
		repos[i] = cp
		if ch {
			changed = true
		}
	}
	if !changed {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.ListRepositoriesReply)
	cp.Repositories = repos
	return cp
}

func (s *server) scrubPruneReply(out *gotdv1.PruneReply) *gotdv1.PruneReply {
	if out == nil {
		return nil
	}
	msg := s.scrubRemoteText(out.Message)
	if msg == out.Message && len(out.RemovedPaths) == 0 && len(out.Removals) == 0 {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.PruneReply)
	cp.Message = msg
	cp.RemovedPaths = nil
	cp.Removals = nil
	return cp
}

func (s *server) scrubLimitsReply(out *gotdv1.LimitsReply) *gotdv1.LimitsReply {
	if out == nil {
		return nil
	}
	msg := s.scrubRemoteText(out.Message)
	if msg == out.Message {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.LimitsReply)
	cp.Message = msg
	return cp
}

func (s *server) scrubStopReply(out *gotdv1.StopReply) *gotdv1.StopReply {
	if out == nil {
		return nil
	}
	msg := s.scrubRemoteText(out.Message)
	if msg == out.Message {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.StopReply)
	cp.Message = msg
	return cp
}

func (s *server) scrubStatisticsReply(out *gotdv1.StatisticsReply) *gotdv1.StatisticsReply {
	if out == nil || len(out.ServedRepositories) == 0 {
		return out
	}
	details := make([]*gotdv1.ServedRepositoryStatistics, len(out.ServedRepositories))
	changed := false
	for i, d := range out.ServedRepositories {
		details[i] = d
		if d == nil {
			continue
		}
		lastErr := s.scrubRemoteText(d.LastError)
		if d.Source != "" || lastErr != d.LastError {
			cp := proto.Clone(d).(*gotdv1.ServedRepositoryStatistics)
			cp.Source = ""
			cp.LastError = lastErr
			details[i] = cp
			changed = true
		}
	}
	if !changed {
		return out
	}
	cp := proto.Clone(out).(*gotdv1.StatisticsReply)
	cp.ServedRepositories = details
	return cp
}

// scrubRemoteText replaces path tokens rooted at any known server directory
// with a fixed placeholder, removing subpaths and basenames while keeping
// surrounding diagnostic text (e.g. ": no such file or directory") intact.
// It never touches repository URIs, got1 beacons, or magnet links.
func (s *server) scrubRemoteText(text string) string {
	if text == "" {
		return text
	}
	for _, root := range s.remoteScrubRoots() {
		text = redactPathTokens(text, root)
	}
	return text
}

// remoteScrubRoots collects server-local directory prefixes that must never
// appear in remote messages. Safe on a nil receiver (uses temp/home roots).
func (s *server) remoteScrubRoots() []string {
	candidates := []string{os.TempDir()}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, home)
	}
	if s != nil {
		candidates = append(candidates, s.root, s.cacheRoot)
		if s.reg != nil {
			for _, rec := range s.reg.List() {
				candidates = append(candidates, rec.Source)
			}
		}
	}
	seen := make(map[string]bool, len(candidates))
	roots := make([]string, 0, len(candidates))
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if p == "." || p == string(filepath.Separator) || seen[p] {
			return
		}
		seen[p] = true
		roots = append(roots, p)
	}
	for _, c := range candidates {
		add(c)
		add(resolveThroughExisting(c))
	}
	// Longest roots first so specific prefixes win deterministically.
	sort.Slice(roots, func(i, j int) bool {
		if len(roots[i]) != len(roots[j]) {
			return len(roots[i]) > len(roots[j])
		}
		return roots[i] < roots[j]
	})
	return roots
}

// redactPathTokens replaces every path token beginning with root (up to the
// next whitespace or delimiter character, never stopping at a path separator)
// with [redacted].
func redactPathTokens(text, root string) string {
	if root == "" || !strings.Contains(text, root) {
		return text
	}
	var b strings.Builder
	rest := text
	for {
		idx := strings.Index(rest, root)
		if idx < 0 {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:idx])
		end := idx + len(root)
		for end < len(rest) && !isPathTokenStop(rest[end]) {
			end++
		}
		b.WriteString(redactedPathToken)
		rest = rest[end:]
	}
}

func isPathTokenStop(c byte) bool {
	return c <= ' ' || strings.IndexByte(":'\"`()[]{},;<>|", c) >= 0
}
