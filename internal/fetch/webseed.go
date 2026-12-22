// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package fetch

// This file is the consumer's webseed surface: which BEP 19 origins an operator
// asked for, and never which ones a document did. A url-list inside a metainfo is
// handled in internal/artifact by provenance and is dropped for any peer-supplied
// document, so the only origins a fetch dials are the ones named here
// (docs/archive/plan/reachability-implementation.md §5, docs/archive/plan/webseeds.md §3 W1 and W4).
//
// A webseed changes where bytes come from, never whether they are believed: the
// library hashes every piece it assembles against the metainfo, and the digest the
// signed snapshot names is checked again afterwards. A wrong origin therefore
// costs time, not correctness.

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pijalu/got/internal/artifact"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/torrentx"
)

// EnvWebseed names the origins a fetch may use, the way GOT_PEERS names peers. It
// exists because a clone goes through the Git remote helper, a separate process
// that no --webseed flag can reach.
const EnvWebseed = "GOT_WEBSEED"

// WebseedsFromEnv reads GOT_WEBSEED. Comma or whitespace separated, like every
// other got list, so a shell can pass several origins in one variable.
func WebseedsFromEnv() []string {
	return swarm.SplitList(os.Getenv(EnvWebseed))
}

// usableWebseeds checks operator-supplied origins once, before any transfer, and
// returns the dialable subset in order. An unusable URL is reported and skipped:
// the swarm path still exists, so one typo must not fail a fetch — but it is said
// out loud, because silently fetching from nowhere is worse than the typo.
func usableWebseeds(urls []string, warn func(string)) []string {
	if len(urls) == 0 {
		return nil
	}
	out := make([]string, 0, len(urls))
	seen := make(map[string]struct{}, len(urls))
	for _, raw := range urls {
		checked, err := artifact.ValidateWebseedURL(raw)
		if err != nil {
			warnf(warn, "%v", err)
			continue
		}
		if _, duplicate := seen[checked]; duplicate {
			continue
		}
		seen[checked] = struct{}{}
		out = append(out, checked)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DescribeWebseeds renders the origins a run will dial, for a header line that says
// where the bytes may come from. Empty means none: the swarm is the only path.
func DescribeWebseeds(urls []string) string {
	switch len(urls) {
	case 0:
		return ""
	case 1:
		return urls[0]
	default:
		return strings.Join(urls, ", ")
	}
}

// reportWebseed says where one artifact's bytes came from when the answer is not
// the obvious "the swarm". It is the status line P4 asks for, in the one place a
// consumer can honestly produce it: the run that moved the bytes.
//
// Three outcomes are worth a line, and nothing else is printed:
//   - a webseed carried the artifact, so a reader does not mistake it for swarm
//     throughput ("source webseed");
//   - the transfer failed while origins were configured, in which case the
//     library's last webseed warning is attached, because a broken origin must not
//     look like a slow swarm;
//   - the run succeeded anyway but no origin contributed a byte, which means the
//     operator's URL is wrong in a way that did not fail the fetch.
func reportWebseed(ctx context.Context, opts Options, serving *Serving, identity torrentx.Identity, transferErr error) {
	if len(opts.Webseeds) == 0 {
		return
	}
	stats := serving.Peer().WebseedStats(identity.Primary())
	switch {
	case transferErr == nil && stats.ServedByWebseed():
		progress.Report(ctx, "fetched from webseed", fmt.Sprintf("%s: %d bytes from %d origin(s)",
			DescribeWebseeds(opts.Webseeds), stats.Bytes, len(opts.Webseeds)))
	case transferErr == nil && stats.Bytes == 0:
		warnf(opts.Warn, "webseed %s served no bytes%s", DescribeWebseeds(opts.Webseeds), webseedDetail(stats))
	case transferErr != nil:
		warnf(opts.Warn, "webseed %s did not deliver %s%s", DescribeWebseeds(opts.Webseeds), identity.Primary(),
			webseedDetail(stats))
	}
}

// webseedDetail appends the library's last webseed warning when there is one.
func webseedDetail(stats torrentx.WebseedStats) string {
	if stats.LastError == "" {
		return ""
	}
	return ": " + stats.LastError
}
