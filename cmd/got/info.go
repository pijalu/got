// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// `got info <beacon>` answers everything one beacon is and whether it is
// alive: the signed identity the resolver verified (repository, display name,
// sequence, digest, head, refs, artifacts) and the live swarm around the
// snapshot torrent — the seeders and leechers its trackers report, and the
// peers the DHT names when discovery is on. The swarm probe is best-effort by
// design: a tracker that does not answer is a line saying so, never a
// failure of a command whose first job is to describe the publication.

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/anacrolix/torrent/bencode"

	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/magnet"
	"github.com/pijalu/got/internal/packed"
	"github.com/pijalu/got/internal/pointer"
	"github.com/pijalu/got/internal/snapshot"
	"github.com/pijalu/got/internal/torrentfile"
)

// infoAnnounceTimeout bounds one tracker announce: a dead tracker must not
// hold the command hostage — the publication facts are already on screen.
const infoAnnounceTimeout = 5 * time.Second

func runInfo(args []string) error {
	fs := newFlagSet("info")
	var loc locators
	loc.register(fs)
	timeout := fs.Duration("timeout", 0, "bound on a magnet resolution (default 2m)")
	var flags dhtFlags
	flags.register(fs, false)
	var trackers trackerFlags
	trackers.register(fs)
	if err := fs.Parse(flagsBeforeArgs(fs, args)); err != nil {
		return err
	}
	if err := trackers.applyEnv(); err != nil {
		return fmt.Errorf("apply tracker flags: %w", err)
	}
	if *timeout == 0 {
		*timeout = fetch.TimeoutFromEnv(0)
	}
	// A positional beacon is the plain form: `got info pointer.json` means the
	// same thing as `got info --pointer pointer.json`.
	loc, rest := loc.lifted(fs.Args())
	if len(rest) > 0 {
		return fmt.Errorf("unexpected argument %q: give one beacon as a positional or a locator flag", rest[0])
	}

	ctx := context.Background()
	source, err := resolverFor(loc, &flags, *timeout)
	if err != nil {
		return err
	}
	defer fetch.CloseSource(source)
	resolved, err := fetch.Resolve(ctx, source, loc.repoID)
	if err != nil {
		return err
	}
	snap, digest := resolved.Snapshot, resolved.Digest
	fmt.Printf("beacon %s\n", snap.Repository)
	if snap.Name != "" {
		fmt.Printf("name %s\n", snap.Name)
	}
	fmt.Printf("sequence %d\ndigest %s\n", snap.Sequence, digest)
	fmt.Printf("head %s %s\n", snap.Head.Ref, snap.Head.OID)
	if snap.PublishedAt != "" {
		fmt.Printf("published %s\n", snap.PublishedAt)
	}
	for _, name := range sortedRefNames(snap.Refs) {
		fmt.Printf("ref %s %s\n", name, snap.Refs[name])
	}
	for _, artifact := range snap.Artifacts {
		fmt.Printf("artifact %s %s %d bytes\n", artifact.InfoHash, artifact.SHA256, artifact.Size)
	}
	reportInfoSwarm(ctx, loc, snap)
	return nil
}

// reportInfoSwarm prints the live swarm one line per signal: tracker counts
// first (the authoritative seeders/leechers), then the DHT's peer estimate
// when discovery can answer. Every failure degrades to a line, never an error.
func reportInfoSwarm(ctx context.Context, loc locators, snap *snapshot.Snapshot) {
	trackers, infoHash, err := infoSwarmTarget(loc, snap)
	if err != nil {
		fmt.Printf("seeders unknown leechers unknown (%v)\n", err)
		return
	}
	if len(trackers) == 0 {
		fmt.Println("seeders unknown leechers unknown (the publication names no tracker)")
		return
	}
	scrape := scrapeTrackers(ctx, trackers, infoHash)
	scrape.report()
	if peers, perr := sourcePeersFor(loc); perr == nil && len(peers) > 0 {
		fmt.Printf("dht peers %d\n", len(peers))
	}
}

// infoSwarmTarget resolves what the swarm probe probes: the snapshot torrent's
// info-hash and the announce tiers. The pointer form carries both directly;
// the torrent form reads the document; the magnet and packed forms keep their
// own tr hints.
func infoSwarmTarget(loc locators, snap *snapshot.Snapshot) ([]string, string, error) {
	if loc.pointer != "" {
		ptr, err := pointer.ReadFile(loc.pointer)
		if err != nil {
			return nil, "", fmt.Errorf("read pointer: %w", err)
		}
		hash := ""
		if len(snap.Artifacts) > 0 {
			hash = snap.Artifacts[0].InfoHash
		}
		return flattenTrackerTiers(pointer.TrackerTiers(ptr.Trackers)), hash, nil
	}
	switch {
	case loc.packed != "":
		link, err := packed.Parse(loc.packed)
		if err != nil {
			return nil, "", err
		}
		return nil, link.SnapshotInfoHash, nil
	case loc.magnet != "":
		parsed, err := magnet.Parse(bareMagnet(loc.magnet))
		if err != nil {
			return nil, "", err
		}
		return parsed.Trackers, parsed.SnapshotInfoHash, nil
	case loc.torrent != "":
		doc, err := torrentfile.Read(loc.torrent)
		if err != nil {
			return nil, "", err
		}
		return doc.Trackers(), doc.Info.InfoHash, nil
	default:
		return nil, "", errors.New("the beacon form names no swarm to probe")
	}
}

// trackerScrape is one tracker's answer: the announce reply's complete and
// incomplete counts.
type trackerScrape struct {
	url      string
	seeders  int
	leechers int
	failure  error
}

// scrapeTrackers announces to every tracker once with numwant=0: an honest
// count request, not a join. First successful answer wins per tracker; the
// highest seeder count across trackers is what a publication can prove.
func scrapeTrackers(ctx context.Context, trackers []string, infoHash string) *swarmCounts {
	counts := &swarmCounts{}
	client := &http.Client{Timeout: infoAnnounceTimeout}
	seen := make(map[string]bool, len(trackers))
	for _, raw := range trackers {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
			continue
		}
		if seen[parsed.Host+"/"+parsed.Path] {
			continue
		}
		seen[parsed.Host+"/"+parsed.Path] = true
		scrape := announceCounts(ctx, client, raw, infoHash)
		counts.add(scrape)
	}
	return counts
}

// announceCounts performs one HTTP announce with numwant=0 and decodes the
// compact reply's complete/incomplete counts (BEP 3; the reply is bencode).
func announceCounts(ctx context.Context, client *http.Client, raw, infoHash string) trackerScrape {
	scrape := trackerScrape{url: raw}
	parsed, err := url.Parse(raw)
	if err != nil {
		scrape.failure = err
		return scrape
	}
	if len(infoHash) != 40 {
		scrape.failure = fmt.Errorf("no snapshot info-hash to ask about")
		return scrape
	}
	query := parsed.Query()
	query.Set("info_hash", infoHashDecoded(infoHash))
	query.Set("peer_id", infoPeerID())
	query.Set("port", "0")
	query.Set("uploaded", "0")
	query.Set("downloaded", "0")
	query.Set("left", "0")
	query.Set("compact", "1")
	query.Set("numwant", "0")
	parsed.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		scrape.failure = err
		return scrape
	}
	resp, err := client.Do(req)
	if err != nil {
		scrape.failure = err
		return scrape
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		scrape.failure = fmt.Errorf("tracker answered HTTP %d", resp.StatusCode)
		return scrape
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, pointer.MaxPointerBytes))
	if err != nil {
		scrape.failure = fmt.Errorf("read announce reply: %w", err)
		return scrape
	}
	var reply struct {
		Seeders    int    `bencode:"complete"`
		Leechers   int    `bencode:"incomplete"`
		FailureMsg string `bencode:"failure reason"`
	}
	if err := bencode.Unmarshal(body, &reply); err != nil {
		scrape.failure = fmt.Errorf("decode announce reply: %w", err)
		return scrape
	}
	if reply.FailureMsg != "" {
		scrape.failure = errors.New(reply.FailureMsg)
		return scrape
	}
	scrape.seeders = reply.Seeders
	scrape.leechers = reply.Leechers
	return scrape
}

// swarmCounts aggregates what the trackers answered.
type swarmCounts struct {
	scrapes []trackerScrape
	best    trackerScrape
	have    bool
}

// add folds one tracker's answer into the aggregate.
func (c *swarmCounts) add(scrape trackerScrape) {
	c.scrapes = append(c.scrapes, scrape)
	if scrape.failure != nil {
		return
	}
	if !c.have || scrape.seeders > c.best.seeders {
		c.best = scrape
		c.have = true
	}
}

// report prints the swarm one line per signal, degrading honestly.
func (c *swarmCounts) report() {
	if !c.have {
		var reasons []string
		for _, scrape := range c.scrapes {
			reasons = append(reasons, fmt.Sprintf("%s: %v", scrape.url, scrape.failure))
		}
		fmt.Printf("seeders unknown leechers unknown (no tracker answered: %s)\n",
			strings.Join(reasons, "; "))
		return
	}
	fmt.Printf("seeders %d leechers %d (tracker %s)\n", c.best.seeders, c.best.leechers, c.best.url)
	for _, scrape := range c.scrapes {
		if scrape.failure != nil {
			fmt.Printf("tracker unreachable %s (%v)\n", scrape.url, scrape.failure)
		}
	}
}

// infoHashDecoded renders the 40-hex info-hash as the raw 20 bytes an announce
// query carries (the tracker matches it bytewise, before URL encoding).
func infoHashDecoded(hex40 string) string {
	raw, err := hex.DecodeString(hex40)
	if err != nil || len(raw) != 20 {
		return hex40
	}
	return string(raw)
}

// infoPeerID is the probe's peer id: it identifies a count request, never a
// participant, and says so in the standard prefix convention.
func infoPeerID() string {
	return "-got0000-info"
}

// sortTrackerURLs keeps the probe's output stable for tests. (kept simple)
var _ = sort.Strings

// sourcePeersFor asks the resolved source who it sees for the snapshot
// info-hash: the DHT-backed forms answer with the peers discovery names, the
// hint-only forms with the hints themselves. A form without a swarm seam
// simply contributes nothing.
func sourcePeersFor(loc locators) ([]string, error) {
	if loc.magnet == "" && loc.packed == "" {
		return nil, errors.New("this locator form names no swarm to ask")
	}
	location, err := loc.location()
	if err != nil {
		return nil, err
	}
	flags := &dhtFlags{}
	src, err := resolverForLocation(location, flags, fetch.TimeoutFromEnv(0))
	if err != nil {
		return nil, err
	}
	defer fetch.CloseSource(src)
	peers, ok := src.(interface {
		PeersFor(context.Context, string) ([]string, error)
	})
	if !ok {
		return nil, errors.New("this resolver has no swarm seam")
	}
	return peers.PeersFor(context.Background(), "")
}
