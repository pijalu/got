// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"maps"
	"os"
	"time"

	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/state"
)

// EnvSourcePollInterval overrides how often a registered or foreground seeder
// checks public Git refs. It is a timing control, not a publication policy.
const EnvSourcePollInterval = "GOT_SOURCE_POLL_INTERVAL"

const defaultSourcePollInterval = 2 * time.Second

// SourcePollInterval returns the source-ref polling cadence. Invalid or
// non-positive values keep the default so a timing typo cannot disable seeding.
func SourcePollInterval() time.Duration {
	raw := os.Getenv(EnvSourcePollInterval)
	if raw == "" {
		return defaultSourcePollInterval
	}
	interval, err := time.ParseDuration(raw)
	if err != nil || interval <= 0 {
		return defaultSourcePollInterval
	}
	return interval
}

// PublicationChanged reports whether the frozen public ref view differs from
// the last completed publication. Comparing every ref, rather than only HEAD,
// catches new branches and tags that leave the checked-out commit untouched.
func PublicationChanged(previous *state.Publisher, current *gitops.RefSet) bool {
	if current == nil {
		return false
	}
	if previous == nil {
		return true
	}
	return previous.HeadRef != current.Head || previous.HeadOID != current.OID ||
		!maps.Equal(previous.Refs, current.Refs)
}
