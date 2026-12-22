// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact

// This file answers one question about a metainfo document: may its top-level
// `url-list` (BEP 19) be used? The answer is provenance, not content. A url-list
// turns a fetch into an HTTP request to URLs the info-hash does not cover — the
// info dict is hashed, the URL list is not — so a document that arrived from a
// peer could point a consumer at an attacker's origin while still naming a
// signed artifact. Only a document got itself authored for an artifact it staged
// and signed may carry instructions about where to fetch it.
//
// Even then the list is a hint about transport, never about content: bytes
// fetched over HTTP are hashed against the same piece hashes as a peer's, which
// is why accepting the list cannot make a fetch accept the wrong bytes
// (docs/archive/plan/reachability-implementation.md §5, docs/archive/plan/webseeds.md §3 W1).

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"
)

// Bounds applied to an authored url-list before any of it is used.
const (
	// MaxWebseeds caps how many origins one metainfo may name. Each one is a
	// separate HTTP client and a separate way to be slow, so the cap keeps a
	// published document from turning one fetch into unbounded fan-out.
	MaxWebseeds = 8
	// MaxWebseedURLLength caps one origin URL.
	MaxWebseedURLLength = 2048
)

// Provenance records where a metainfo document came from, which is what decides
// whether its url-list may be honoured.
type Provenance int

const (
	// ProvenanceUntrusted is metainfo that arrived from a peer, a third party, or
	// any path where got cannot say who wrote it. A url-list there is refused
	// outright: it would let whoever served the document choose where this
	// process connects.
	ProvenanceUntrusted Provenance = iota
	// ProvenancePeer is metainfo that arrived from a peer for an artifact this
	// process already bound to a signed descriptor. The info dict is proven by
	// the info-hash; the url-list is not, so it is dropped rather than refused:
	// nothing in it is ever dialled, and a publisher that does name an origin
	// still leaves the document usable over the swarm.
	ProvenancePeer
	// ProvenanceAuthored is metainfo got authored for an artifact it staged and
	// signed, so the URL list is the publisher's own hint about where the same
	// verified pieces are also available.
	ProvenanceAuthored
)

// String renders the provenance for a log line or an error.
func (p Provenance) String() string {
	switch p {
	case ProvenanceAuthored:
		return "authored"
	case ProvenancePeer:
		return "peer"
	default:
		return "untrusted"
	}
}

// ParsePeerMetainfo validates metainfo that arrived from a peer for an artifact
// whose descriptor this process already verified. It differs from Parse in one
// way: a url-list is tolerated instead of refused, and dropped. The caller gets
// no origins back, so no peer can choose where this process connects; what it
// gets is the artifact, which the swarm can still deliver.
func ParsePeerMetainfo(data []byte) (Info, error) {
	return parse(data, ProvenancePeer)
}

// ParseAuthored validates metainfo got authored for a signed artifact. It differs
// from Parse in exactly one way: a url-list is accepted and returned in
// Info.Webseeds instead of being refused as unsafe, because the publisher that
// signed the artifact named those origins itself.
//
// Every other strictness check is identical, including the ones that run before
// the url-list is looked at, so an authored document can never buy itself a
// weaker shape.
func ParseAuthored(data []byte) (Info, error) {
	return parse(data, ProvenanceAuthored)
}

// ValidateWebseedURL checks one BEP 19 origin URL: plain HTTP or HTTPS, a host to
// dial, and nothing that would make the request name somebody else — no
// credentials in the authority, no fragment.
func ValidateWebseedURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: webseed URL is empty", ErrUnsafeMetainfo)
	}
	if len(trimmed) > MaxWebseedURLLength {
		return "", fmt.Errorf("%w: webseed URL is %d bytes, limit is %d",
			ErrUnsafeMetainfo, len(trimmed), MaxWebseedURLLength)
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: webseed URL %q contains a control character", ErrUnsafeMetainfo, trimmed)
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: webseed URL %q: %v", ErrUnsafeMetainfo, trimmed, err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		// ws:// is a WebTorrent peer, not a BEP 19 origin, and every other scheme
		// (file:, ftp:) would read from somewhere a publisher cannot vouch for.
		return "", fmt.Errorf("%w: webseed URL %q must be http or https", ErrUnsafeMetainfo, trimmed)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("%w: webseed URL %q names no host", ErrUnsafeMetainfo, trimmed)
	}
	if parsed.User != nil {
		return "", fmt.Errorf("%w: webseed URL %q carries credentials", ErrUnsafeMetainfo, trimmed)
	}
	if parsed.Fragment != "" {
		return "", fmt.Errorf("%w: webseed URL %q carries a fragment", ErrUnsafeMetainfo, trimmed)
	}
	return trimmed, nil
}

// validateWebseeds bounds and checks an authored url-list. Nothing is returned:
// acceptance is the whole result, because the origins a fetch dials are the
// operator's, not a document's.
func validateWebseeds(urls []string) error {
	if len(urls) > MaxWebseeds {
		return fmt.Errorf("%w: %d webseeds named, limit is %d", ErrUnsafeMetainfo, len(urls), MaxWebseeds)
	}
	for _, raw := range urls {
		if _, err := ValidateWebseedURL(raw); err != nil {
			return err
		}
	}
	return nil
}

// WebseedRoutePrefix is the route a publisher's own webseed origin serves: a
// request for <prefix><info-hash>/<name> reads that staged artifact. It lives
// here because both halves name it — the origin that binds the route and the
// publisher that writes the url-list pointing at it — and a route only one side
// knows is a route nobody can reach.
const WebseedRoutePrefix = "/webseed/"

// WebseedURLFor builds the url-list entry naming one artifact on a publisher
// origin, given the origin base (scheme://host:port). It is the URL shape the
// route above serves, so a BEP 19 client appending a single file's name lands
// exactly on the staged payload.
func WebseedURLFor(base, infohash string) string {
	return strings.TrimSuffix(base, "/") + WebseedRoutePrefix + infohash
}

// WithWebseeds returns the document with its top-level url-list replaced by
// origins, or with the list removed when origins is empty. The info dict is
// copied byte for byte, so no info-hash, chunk name, or signed digest changes:
// BEP 19 says where the same verified pieces also live, never what they are.
func WithWebseeds(data []byte, origins []string) ([]byte, error) {
	if len(origins) == 0 {
		origins = nil
	}
	if err := validateWebseeds(origins); err != nil {
		return nil, err
	}
	mi, err := loadMetainfo(data)
	if err != nil {
		return nil, err
	}
	before := mi.HashInfoBytes()
	infoBytes := mi.InfoBytes
	mi.UrlList = origins
	var buf bytes.Buffer
	if err := mi.Write(&buf); err != nil {
		return nil, fmt.Errorf("encode metainfo with webseeds: %w", err)
	}
	// MetaInfo.Write re-encodes the info dict; a document carrying only the
	// top-level list must come back with the same bytes it went in with.
	reloaded, err := loadMetainfo(buf.Bytes())
	if err != nil {
		return nil, err
	}
	if reloaded.HashInfoBytes() != before || !bytes.Equal(reloaded.InfoBytes, infoBytes) {
		return nil, fmt.Errorf("%w: rewriting the url-list changed the info dict", ErrUnsafeMetainfo)
	}
	if buf.Len() > MaxMetainfoBytes {
		return nil, fmt.Errorf("%w: metainfo is %d bytes, limit is %d", ErrUnsafeMetainfo, buf.Len(), MaxMetainfoBytes)
	}
	return buf.Bytes(), nil
}
