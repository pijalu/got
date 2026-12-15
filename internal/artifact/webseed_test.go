// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/anacrolix/torrent/metainfo"

	"github.com/pijalu/got/internal/artifact"
)

// webseedHostileMetainfo is the rejection table for the untrusted entry point: a
// url-list arriving from nobody in particular stays refused, with the same error
// and the same wording the build has always used.
func TestUrlListUntrustedStaysRefused(t *testing.T) {
	dir, src := stageFixture(t, 4096)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]string{
		"single origin": {"https://example.invalid/payload"},
		"two origins":   {"https://example.invalid/a", "http://example.invalid/b"},
		"empty origin":  {""},
		"ws origin":     {"ws://example.invalid/payload"},
	}
	for name, urls := range cases {
		t.Run(name, func(t *testing.T) {
			data := rewriteMetainfo(t, desc.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
				mi.UrlList = urls
			})
			_, err := artifact.Parse(data)
			if !errors.Is(err, artifact.ErrUnsafeMetainfo) {
				t.Fatalf("Parse error = %v, want ErrUnsafeMetainfo", err)
			}
			if !strings.Contains(err.Error(), "webseeds are not supported") {
				t.Fatalf("Parse error = %q, want the historical webseed wording", err)
			}
		})
	}
}

// TestWebseedUrlListProvenanceSplit is gate H4's first half: the same document is
// accepted, tolerated, or refused depending on who wrote it, and no path hands a
// caller origins to dial.
func TestWebseedUrlListProvenanceSplit(t *testing.T) {
	dir, src := stageFixture(t, 4096)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	urls := []string{"https://example.invalid/payload", "http://127.0.0.1:8080/x/"}
	signed := rewriteMetainfo(t, desc.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
		mi.UrlList = urls
	})

	authored, err := artifact.ParseAuthored(signed)
	if err != nil {
		t.Fatalf("ParseAuthored: %v", err)
	}
	if authored.InfoHash != desc.InfoHash || authored.Length != desc.Size {
		t.Fatalf("authored identity = %s/%d, want %s/%d",
			authored.InfoHash, authored.Length, desc.InfoHash, desc.Size)
	}

	peer, err := artifact.ParsePeerMetainfo(signed)
	if err != nil {
		t.Fatalf("ParsePeerMetainfo: %v", err)
	}
	if peer != authored {
		t.Fatalf("peer view = %+v, want %+v: only the url-list rule differs", peer, authored)
	}

	if _, err := artifact.Parse(signed); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
		t.Fatalf("Parse error = %v, want ErrUnsafeMetainfo", err)
	}
}

// TestWebseedUrlListBoundsAndURLRules covers the authored list's own validation:
// an origin got cannot dial, or more of them than the bound allows, is refused
// rather than silently used.
func TestWebseedUrlListBoundsAndURLRules(t *testing.T) {
	dir, src := stageFixture(t, 4096)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, artifact.MaxWebseeds+1)
	for i := range tooMany {
		tooMany[i] = "https://example.invalid/x"
	}
	cases := map[string][]string{
		"ftp origin":   {"ftp://example.invalid/x"},
		"file origin":  {"file:///etc/passwd"},
		"no host":      {"https:///x"},
		"credentials":  {"https://user:pass@example.invalid/x"},
		"fragment":     {"https://example.invalid/x#frag"},
		"control char": {"https://example.invalid/x\x00"},
		"too long":     {"https://example.invalid/" + strings.Repeat("a", artifact.MaxWebseedURLLength)},
		"too many":     tooMany,
		"empty":        {""},
	}
	for name, urls := range cases {
		t.Run(name, func(t *testing.T) {
			data := rewriteMetainfo(t, desc.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
				mi.UrlList = urls
			})
			if _, err := artifact.ParseAuthored(data); !errors.Is(err, artifact.ErrUnsafeMetainfo) {
				t.Fatalf("ParseAuthored error = %v, want ErrUnsafeMetainfo", err)
			}
		})
	}
	if _, err := artifact.ValidateWebseedURL("https://example.invalid/ok"); err != nil {
		t.Fatalf("ValidateWebseedURL on a dialable origin: %v", err)
	}
}

// TestWebseedMetainfoStillVerifiesData proves the provenance split did not open a
// verification shortcut: a document naming origins is re-hashed exactly like one
// that does not.
func TestWebseedMetainfoStillVerifiesData(t *testing.T) {
	dir, src := stageFixture(t, artifact.PieceLengthFloor+17)
	desc, err := dir.Ingest(src, "got-1.bundle")
	if err != nil {
		t.Fatal(err)
	}
	signed := rewriteMetainfo(t, desc.Metainfo, func(mi *metainfo.MetaInfo, _ *metainfo.Info) {
		mi.UrlList = []string{"https://example.invalid/payload"}
	})
	payload, err := os.ReadFile(desc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := artifact.VerifyData(payload, signed); err != nil {
		t.Fatalf("VerifyData with a url-list: %v", err)
	}
	payload[len(payload)-1] ^= 0xff
	if err := artifact.VerifyData(payload, signed); !errors.Is(err, artifact.ErrPieceMismatch) {
		t.Fatalf("VerifyData on corrupt bytes = %v, want ErrPieceMismatch", err)
	}
}
