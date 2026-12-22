// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package source

// This file implements the `follow:` modifier: a locator that names a repository
// *and* pins one of its publications, resolved by asking for the newest publication
// first and falling back to the pinned one. It exists because the two halves of the
// obvious workflow disagree about which publication is meant.
//
//	got clone gotp1:… dir      # the link pins one publication: reproducible
//	got pull                   # …and this should follow the newest
//
// `got clone` records the link it was given with this modifier in front of it, so the
// clone itself is exactly what was shared while later fetches follow the repository.
// Nothing about verification changes: both halves run the same pipeline, and the
// sequence rule is enforced against the cache either way.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/packed"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/torrentfile"
	"github.com/pijalu/got/internal/torrentx"
)

// FollowPrefix marks a locator that should follow the newest publication of the
// repository it names, using the publication it pins as a fallback.
const FollowPrefix = "follow:"

// Follow builds the resolver for a `follow:` locator. The inner locator supplies the
// repository identity (so the newest publication can be asked for by name) and the
// peer hints (so name resolution works on a network where the DHT advertises an
// address this machine cannot dial back). When either half is unavailable the other
// still answers: a name lookup that finds nobody falls back to the pinned
// publication, and a pin whose peers are gone still resolves by name.
func Follow(inner, cacheRoot string, timeout time.Duration, warn func(string)) (fetch.Source, error) {
	// Canonical inner form without an optional got:: or got:// prefix, so String()
	// renders one exact inverse of For's follow: routing (follow:<inner>, never
	// prefix-doubled).
	cleanInner, err := StripGotPrefix(inner)
	if err != nil {
		return nil, err
	}
	pinned, err := For(cleanInner, cacheRoot, timeout, warn)
	if err != nil {
		return nil, err
	}
	repoID := RepositoryOf(cleanInner)
	if repoID == "" {
		// Nothing in the locator names the repository, so there is nothing to ask
		// the DHT for: the pin is all there is.
		return pinned, nil
	}
	// Compute the hints first: name resolution needs them, and the pin is where they
	// come from — the DHT cannot tell a publisher its own LAN address.
	hints := PeersOf(cleanInner)
	newest, err := dhtWith(repoID, cacheRoot, timeout, warn, hints)
	if err != nil {
		// Discovery is unavailable — the user asked for offline, or the node could not
		// start. Following is an improvement over the pin, not a requirement, so the
		// pin answers instead of the command failing. A deliberate offline run stays
		// silent: the user already said no network, so warning about it every time is
		// noise; an attempt that failed is worth one line.
		if warn != nil && !errors.Is(err, dhtx.ErrDiscoveryOff) {
			warn(fmt.Sprintf("cannot follow %s (%v); using the publication the origin pins", repoID, err))
		}
		return pinned, nil
	}
	return &following{
		repoID: repoID,
		pin:    cleanInner,
		newest: newest,
		pinned: pinned,
		hints:  hints,
		warn:   warn,
	}, nil
}

// followBranch records which resolver last answered Resolve so MetainfoFor asks
// the resolver that produced the snapshot first instead of stalling on DHT.
type followBranch uint8

const (
	branchUnresolved followBranch = iota
	branchNewest
	branchPinned
)

// following asks for the newest publication first and keeps the pinned one as a
// fallback for availability failures ONLY. Integrity failures (equivocation,
// unsigned items, bad signatures/commitments, equal-sequence conflicts) are fatal
// and never fall back to the pin. Always used through *following pointers so mu
// is never copied (go vet copylocks).
type following struct {
	repoID string
	pin    string
	newest fetch.Source
	pinned fetch.Source
	hints  []string
	warn   func(string)

	mu     sync.Mutex
	branch followBranch
}

// SetAllowStale propagates the explicit rollback opt-in to the resolvers that
// support it (such as the DHT resolver behind newest). Called before Resolve.
func (f *following) SetAllowStale(allow bool) {
	fetch.EnableStaleCache(f.newest, allow)
	fetch.EnableStaleCache(f.pinned, allow)
}

// Resolve asks the newest beacon first. Integrity errors (and caller cancellation)
// return immediately without touching pin or branch state; availability errors
// (and refused beacon rollbacks, where the explicit pin still answers) warn and
// fall back to the pin. The chosen branch is recorded for MetainfoFor.
func (f *following) Resolve(ctx context.Context) (pointer.Snapshot, error) {
	snap, err := f.newest.Resolve(ctx)
	if err == nil {
		f.setBranch(branchNewest)
		return snap, nil
	}
	if errors.Is(err, context.Canceled) {
		return pointer.Snapshot{}, err
	}
	if isIntegrityError(err) {
		return pointer.Snapshot{}, fmt.Errorf("follow newest beacon failed integrity check: %w", err)
	}
	// The usual cause of a name lookup that reaches nobody is an address the DHT can
	// advertise but this machine cannot dial (routers rarely route a host back to its
	// own external address), so name the one flag that fixes it.
	f.warnf("following %s: %v; using the publication the origin pins "+
		"(if the publisher is on this network, add --peer ADDR and run again)", f.repoID, err)
	pinnedSnap, pinErr := f.pinned.Resolve(ctx)
	if pinErr != nil {
		return pointer.Snapshot{}, fmt.Errorf("follow newest (%w) and pinned (%w) both failed", err, pinErr)
	}
	f.setBranch(branchPinned)
	return pinnedSnap, nil
}

// isIntegrityError classifies every authenticity failure that must never fall
// back to a pin: dhtx item/signature/equivocation/malformed-signed-item errors
// and ML-DSA signature/key-commitment errors plus fetch digest/ID mismatches.
func isIntegrityError(err error) bool {
	return dhtx.IsIntegrityError(err) ||
		errors.Is(err, fetch.ErrSnapshotDigest) ||
		errors.Is(err, fetch.ErrRepositoryMismatch)
}

func (f *following) setBranch(branch followBranch) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.branch = branch
}

func (f *following) branchChoice() followBranch {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.branch
}

// MetainfoFor uses the branch Resolve selected: after a pinned fallback it asks
// ONLY pinned (zero newest DHT lookups per artifact). After newest resolves it
// asks newest. Before any Resolve it preserves newest-then-pin order.
func (f *following) MetainfoFor(ctx context.Context, identity torrentx.Identity) ([]byte, error) {
	switch f.branchChoice() {
	case branchPinned:
		return f.pinned.MetainfoFor(ctx, identity)
	case branchNewest:
		return f.newest.MetainfoFor(ctx, identity)
	default:
		data, err := f.newest.MetainfoFor(ctx, identity)
		if err == nil {
			return data, nil
		}
		return f.pinned.MetainfoFor(ctx, identity)
	}
}

// Peers reports the hints the origin carries, which the caller merges into the
// transfer so a pinned publication stays reachable when the name resolves to an
// address this machine cannot dial.
func (f *following) Peers() []string { return append([]string(nil), f.hints...) }

// String renders the exact follow:<pin> locator this resolver was built from, so
// source.For(String()) round-trips with the same pin locator and peer hints.
func (f *following) String() string {
	if f.pin != "" {
		return FollowPrefix + f.pin
	}
	return FollowPrefix + f.repoID
}

// Close releases both resolvers; a discovery-backed source holds a socket.
func (f *following) Close() error {
	fetch.CloseSource(f.newest)
	fetch.CloseSource(f.pinned)
	return nil
}

// warnf reports one line, because a silent fallback looks like a lucky guess.
func (f *following) warnf(format string, args ...any) {
	if f.warn != nil {
		f.warn(fmt.Sprintf(format, args...))
	}
}

// RepositoryOf returns the repository ID a locator names, or "" when it names none.
// It reads the locator and nothing else: no file is opened except by the torrent-file
// and pointer branches, which are local reads of documents the caller already points
// at.
func RepositoryOf(locator string) string {
	target := followTarget(locator)
	if target == "" {
		return ""
	}
	switch {
	case packed.HasPrefix(target):
		link, err := packed.Parse(target)
		if err != nil {
			return ""
		}
		return link.Repository()
	case strings.HasPrefix(target, magnet.Scheme):
		link, err := magnet.Parse(target)
		if err != nil {
			return ""
		}
		return repositoryOfName(link.Name)
	case strings.HasSuffix(target, torrentfile.Suffix):
		file, err := torrentfile.Read(target)
		if err != nil {
			return ""
		}
		return repositoryOfName(file.Info.Name)
	case LooksLikeRepoID(target) && !NamesFile(target):
		// A repository ID resolves by name. An existing file with a `got1`-prefixed
		// name is not one: the disk wins, so it falls through and is read as a pointer.
		if !IsRepoID(target) {
			return ""
		}
		return target
	}
	// A pointer file is the remaining form: it names the repository in its own
	// document, so read it. Anything that is not a pointer leaves "".
	if ptr, err := pointer.ReadFile(target); err == nil {
		return ptr.Repository
	}
	return ""
}

// followTarget strips optional got::/got:// and follow: prefixes and converts a
// file: URI to its local path so follow inspection reads the document a caller
// actually named (percent-decoded, local host only). Invalid URLs give "".
func followTarget(locator string) string {
	target, err := StripGotPrefix(locator)
	if err != nil {
		return ""
	}
	target = strings.TrimPrefix(target, FollowPrefix)
	if target, err = StripGotPrefix(target); err != nil {
		return ""
	}
	if IsFileURI(target) {
		if path, err := FileURIPath(target); err == nil {
			return path
		}
		return ""
	}
	return target
}

// repositoryOfName extracts the repository ID from a snapshot torrent name, which
// every got link and torrent file carries: `<repoID>.<sequence>.snapshot.json`.
func repositoryOfName(name string) string {
	repository, _, err := magnet.SplitSnapshotName(name)
	if err != nil {
		return ""
	}
	return repository
}

// PeersOf returns the peer hints a locator carries, or nil. It is what makes a
// follow locator work on a LAN: the publisher's dialable address travels with the
// link, while the DHT can only advertise what it sees from outside.
func PeersOf(locator string) []string {
	target := followTarget(locator)
	if target == "" {
		return nil
	}
	switch {
	case packed.HasPrefix(target):
		link, err := packed.Parse(target)
		if err != nil {
			return nil
		}
		return link.Peers
	case strings.HasPrefix(target, magnet.Scheme):
		link, err := magnet.Parse(target)
		if err != nil {
			return nil
		}
		return link.Peers
	case strings.HasSuffix(target, torrentfile.Suffix):
		file, err := torrentfile.Read(target)
		if err != nil {
			return nil
		}
		return file.Peers
	}
	if ptr, err := pointer.ReadFile(target); err == nil {
		return ptr.Peers
	}
	return nil
}
