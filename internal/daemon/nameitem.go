// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/identity"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

// EnvItemRefresh is GOT_DHT_ITEM_REFRESH: the daemon's signed name-item
// refresh cadence, as a Go duration. Empty keeps the default. It exists so
// restart/crash acceptance tests (§8.7) can bound the runtime of a real
// detached daemon, and so an operator can align the cadence with a slower
// network; it is a timing knob, never a policy switch.
const EnvItemRefresh = "GOT_DHT_ITEM_REFRESH"

// defaultItemRefresh is the daemon's name-item cadence. BEP-44 mutable items
// expire in roughly two hours (dhtx.ItemExpiry); refreshing at 45 minutes —
// the cadence the foreground publisher has always used — leaves more than one
// missed round of margin.
const defaultItemRefresh = 45 * time.Minute

// itemPublishTimeout bounds one name-item Put. A dark DHT must slow the
// refresh loop, never stall it or the daemon's shutdown (§8.6).
const itemPublishTimeout = 20 * time.Second

// itemRefreshIntervalFromEnv reads GOT_DHT_ITEM_REFRESH. An unset or
// unparsable value means "keep the default": a timing typo must not poison
// the daemon.
func itemRefreshIntervalFromEnv() time.Duration {
	raw, ok := os.LookupEnv(EnvItemRefresh)
	if !ok || raw == "" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// nameItemSpec is the desired signed name state for one publisher record:
// exactly what the durable publisher state records, plus the key loaded from
// the same source. Nothing here is ever persisted — the key lives in memory
// only (§8 security boundary).
type nameItemSpec struct {
	repoID   string
	sequence int64
	infoHash string
	key      *identity.Key
}

// item is the DHT shape of the spec: the recorded sequence and info-hash,
// never a recomputed one.
func (s nameItemSpec) item() dhtx.Item {
	return dhtx.Item{Sequence: s.sequence, InfoHash: s.infoHash}
}

// namePublisher keeps every publisher record's signed name fresh in the DHT.
// It reconciles desired state from durable publisher state — register, keyed
// push, recovery, rescan, restart — refreshes on a cadence, and walks a
// bounded retry ladder when a put fails. A failed Put never erases what
// should be retried: the desired entry stands until the record is removed,
// disabled, or its durable state or key is gone.
//
// Publisher-only: cache records contribute peer announces for their verified
// torrents, never name authority; a wrong key is refused, never used.
type namePublisher struct {
	mu      sync.Mutex
	desired map[string]nameItemSpec
	// pending is the subset of desired whose last put failed; the prompt
	// ladder walks it between cadence rounds.
	pending map[string]nameItemSpec
	// stage counts the prompt retries already spent in this episode; the
	// ladder allows three before the cadence takes over.
	stage     int
	timer     *time.Timer
	wake      chan struct{}
	node      discoveryNode
	peerHints func(string) []string
	refresh   time.Duration
	warn      func(string)
}

func newNamePublisher(node discoveryNode, refresh time.Duration, warn func(string)) *namePublisher {
	if refresh <= 0 {
		refresh = defaultItemRefresh
	}
	if warn == nil {
		warn = func(string) {}
	}
	return &namePublisher{
		desired: make(map[string]nameItemSpec),
		pending: make(map[string]nameItemSpec),
		wake:    make(chan struct{}, 1),
		node:    node,
		refresh: refresh,
		warn:    warn,
	}
}

// reconcile replaces the desired map from the registry's records. Desired
// state updates only from durable sources: the publisher state file and the
// key must load, and the key must be the repository's own. Anything else is
// warned about and dropped from refresh — content keeps serving regardless.
// The swap is atomic, and changed or new items republish immediately.
func (n *namePublisher) reconcile(ctx context.Context, records []Repository) {
	next := make(map[string]nameItemSpec)
	for _, rec := range records {
		if rec.Kind != KindPublisher || !rec.Enabled {
			continue
		}
		spec, err := loadNameItemSpec(&rec)
		if err != nil {
			n.warn("name item refresh stopped for " + rec.ID + ": " + err.Error())
			continue
		}
		next[rec.ID] = spec
	}
	n.mu.Lock()
	changed := map[string]nameItemSpec{}
	for id, spec := range next {
		old, ok := n.desired[id]
		if !ok || old.sequence != spec.sequence || old.infoHash != spec.infoHash {
			changed[id] = spec
		}
	}
	n.desired = next
	if len(changed) > 0 {
		// Fresh desired state starts a fresh episode: what an older episode
		// was retrying is superseded by what the durable state now records.
		n.pending = changed
		n.stage = 0
	}
	n.mu.Unlock()
	// A change republishes right away; the cadence and the ladder cover the
	// rest.
	for id, spec := range changed {
		if n.publishOne(ctx, id, spec) == nil {
			n.clearPending(id)
		}
	}
	n.armPrompt()
}

// clearPending drops one id whose put succeeded right away.
func (n *namePublisher) clearPending(id string) {
	n.mu.Lock()
	delete(n.pending, id)
	n.mu.Unlock()
}

// loadNameItemSpec reads exactly what the durable publisher state records:
// the recorded sequence and snapshot info-hash, signed by the repository's
// own key. A wrong key is a refusal, never a publication (§8 security).
func loadNameItemSpec(rec *Repository) (nameItemSpec, error) {
	gitDir := rec.Source
	pub, err := state.LoadPublisher(state.PublisherDir(gitDir))
	if err != nil {
		return nameItemSpec{}, err
	}
	if pub == nil {
		return nameItemSpec{}, os.ErrNotExist
	}
	if rec.Repository != "" && rec.Repository != pub.Repository {
		return nameItemSpec{}, os.ErrNotExist
	}
	key, err := publish.LoadKey(gitDir)
	if err != nil {
		return nameItemSpec{}, err
	}
	if key.ID() != rec.ID {
		return nameItemSpec{}, os.ErrNotExist
	}
	return nameItemSpec{
		repoID:   rec.ID,
		sequence: pub.Sequence,
		infoHash: pub.SnapshotInfoHash,
		key:      key,
	}, nil
}

// publishOne puts one item with a bounded timeout. Failure is a warning and
// a retained desired entry: the retry ladder and the cadence both keep
// working on it (§8.6).
func (n *namePublisher) publishOne(ctx context.Context, id string, spec nameItemSpec) error {
	if n.node == nil {
		return nil
	}
	hintErr := n.putPeerHints(ctx, spec)
	putCtx, cancel := context.WithTimeout(ctx, itemPublishTimeout)
	itemErr := n.node.Put(putCtx, spec.key, spec.item())
	cancel()
	if err := errors.Join(hintErr, itemErr); err != nil {
		n.warn("dht name item not published for " + id + " (seq " +
			strconv.FormatInt(spec.sequence, 10) + "): " + err.Error())
		return err
	}
	return nil
}

// putPeerHints refreshes the addresses from the live engine, not the stale
// port stored in an earlier publication. The ordinary item is still attempted
// when this optional record fails.
func (n *namePublisher) putPeerHints(ctx context.Context, spec nameItemSpec) error {
	if n.peerHints == nil {
		return nil
	}
	peers := n.peerHints(spec.infoHash)
	if len(peers) == 0 {
		return nil
	}
	hintCtx, cancel := context.WithTimeout(ctx, itemPublishTimeout)
	defer cancel()
	return n.node.PutPeerHints(hintCtx, spec.key, dhtx.PeerHintItem{
		Sequence: spec.sequence,
		InfoHash: spec.infoHash,
		Peers:    peers,
	})
}

// desiredAll snapshots everything the node wants published.
func (n *namePublisher) desiredAll() []nameItemSpec {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := make([]nameItemSpec, 0, len(n.desired))
	for _, spec := range n.desired {
		all = append(all, spec)
	}
	return all
}

// pendingStillWanted snapshots the failed puts that are still desired: a
// reconcile that replaced the desired state supersedes what an older episode
// was retrying.
func (n *namePublisher) pendingStillWanted() []nameItemSpec {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := make([]nameItemSpec, 0, len(n.pending))
	for id, spec := range n.pending {
		if current, ok := n.desired[id]; ok && current.sequence == spec.sequence && current.infoHash == spec.infoHash {
			all = append(all, spec)
		}
	}
	return all
}

// publishRound puts the specs sequentially and folds the outcome into the
// pending set the ladder walks.
func (n *namePublisher) publishRound(ctx context.Context, specs []nameItemSpec) {
	var failed []nameItemSpec
	for _, spec := range specs {
		if ctx.Err() != nil {
			return
		}
		if n.publishOne(ctx, spec.repoID, spec) != nil {
			failed = append(failed, spec)
		}
	}
	n.record(specs, failed)
	n.armPrompt()
}

// record folds one round's outcome into the pending set: successes leave it,
// failures enter it, and a round with no failures ends the episode — the
// next cadence tick starts fresh.
func (n *namePublisher) record(specs []nameItemSpec, failed []nameItemSpec) {
	n.mu.Lock()
	defer n.mu.Unlock()
	bad := make(map[string]bool, len(failed))
	for _, spec := range failed {
		n.pending[spec.repoID] = spec
		bad[spec.repoID] = true
	}
	for _, spec := range specs {
		if !bad[spec.repoID] {
			delete(n.pending, spec.repoID)
		}
	}
	if len(n.pending) == 0 {
		n.stage = 0
	}
}

// armPrompt schedules the next prompt retry when failures remain, stepping
// the ladder: an eighth of the cadence, then a quarter, then a half, then the
// cadence itself. The previous timer is stopped first, so a fresh episode
// never stacks wakeups.
func (n *namePublisher) armPrompt() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.timer != nil {
		n.timer.Stop()
		n.timer = nil
	}
	if len(n.pending) == 0 || n.stage >= 3 {
		return
	}
	stage := n.stage
	n.stage++
	n.timer = time.AfterFunc(n.retryDelay(stage), n.wakeNow)
}

// wakeNow nudges the loop goroutine without ever blocking: a lost wakeup
// costs only the next prompt tick, and a loop already draining costs nothing.
func (n *namePublisher) wakeNow() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// retryDelay is the wait before prompt ladder step stage: an eighth of the
// cadence, then a quarter, then a half. The intervals double so a dark DHT
// is retried within minutes — never seconds-hot, never a full silent cadence
// between the first failure and the first retry (§8.6).
func (n *namePublisher) retryDelay(stage int) time.Duration {
	switch stage {
	case 0:
		return n.refresh / 8
	case 1:
		return n.refresh / 4
	default:
		return n.refresh / 2
	}
}

// run refreshes the desired items on the cadence until ctx ends, and walks
// the prompt retry ladder in between when a round left failures behind. A
// round never overlaps another: everything runs on this goroutine.
func (n *namePublisher) run(ctx context.Context) {
	ticker := time.NewTicker(n.refresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.publishRound(ctx, n.desiredAll())
		case <-n.wake:
			n.publishRound(ctx, n.pendingStillWanted())
		}
	}
}

// newNamePublisherFor builds the signed-name maintainer for a daemon's
// discovery handle. The name publisher shares the node: a node that announces
// torrents also publishes the signed names that lead to them (§8.5). Without
// a node there is nothing to publish against, and an offline daemon keeps
// that silence. A zero interval keeps the default, or GOT_DHT_ITEM_REFRESH
// when the operator set one.
func newNamePublisherFor(disc *discovery, optionInterval time.Duration, peerHints func(string) []string) *namePublisher {
	if disc == nil || disc.node == nil {
		return nil
	}
	interval := optionInterval
	if interval == 0 {
		interval = itemRefreshIntervalFromEnv()
	}
	names := newNamePublisher(disc.node, interval, func(msg string) { logx.Infof("%s", msg) })
	if disc.announcer != nil {
		names.peerHints = peerHints
	}
	return names
}

// WithItemRefreshInterval pins the signed name-item cadence. Zero keeps the
// default (or GOT_DHT_ITEM_REFRESH when the CLI resolved one). Tests inject
// a short cadence so refresh coverage does not wait 45 minutes.
func WithItemRefreshInterval(interval time.Duration) ServeOption {
	return func(o *serveOpts) { o.itemRefreshInterval = interval }
}

// reconcileNames refreshes the desired signed-name state from the registry.
// It is the one hook every trigger shares — registration, keyed push,
// recovery, rescan, removal — and a no-op when the daemon has no discovery
// node (offline), because there is nothing to publish against.
func (s *server) reconcileNames() {
	s.reconcileNamesContext(context.Background())
}

func (s *server) reconcileNamesContext(ctx context.Context) {
	if s.names == nil || s.reg == nil {
		return
	}
	s.names.reconcile(ctx, s.reg.List())
}
