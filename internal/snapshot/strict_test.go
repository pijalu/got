// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCanonicalBytesRejectsInvalidUTF8(t *testing.T) {
	badBytes := string([]byte{0xff, 0xfe})
	cases := []struct {
		name   string
		mutate func(*Snapshot)
	}{
		{"name", func(s *Snapshot) { s.Name = badBytes }},
		{"repository", func(s *Snapshot) { s.Repository = badBytes }},
		{"refs key", func(s *Snapshot) { s.Refs = map[string]string{badBytes: "v"} }},
		{"refs value", func(s *Snapshot) { s.Refs = map[string]string{"k": badBytes} }},
		{"head ref", func(s *Snapshot) { s.Head.Ref = badBytes }},
		{"previous", func(s *Snapshot) { s.Previous = &badBytes }},
		{"upstream", func(s *Snapshot) { s.Upstream = &badBytes }},
		{"artifact sha256", func(s *Snapshot) { s.Artifacts[0].SHA256 = badBytes }},
		{"extension key", func(s *Snapshot) { s.Extensions = map[string]json.RawMessage{badBytes: json.RawMessage(`1`)} }},
		{"extension raw string", func(s *Snapshot) {
			s.Extensions = map[string]json.RawMessage{"x": append([]byte(`"`), append([]byte{0xff}, '"')...)}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := jcsVectorSnapshot()
			tc.mutate(&s)
			got, err := s.CanonicalBytes()
			if err == nil {
				t.Fatalf("CanonicalBytes accepted invalid UTF-8 in %s (got %q)", tc.name, got)
			}
		})
	}
	// Signature itself is omitted, so invalid bytes in Signature never enter canonical bytes.
	s := jcsVectorSnapshot()
	s.Signature = badBytes
	requireCanonicalBytes(t, &s, expectedJCSVecBody(`{"a":[3,1,2],"b":{"a":2,"z":1}}`))
}

func TestCanonicalBytesRejectsDuplicateKeysAndDepthInExtensions(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"duplicate object key", `{"a":1,"a":2}`},
		{"escaped duplicate key", `{"a":1,"\u0061":2}`},
		{"duplicate nested key", `{"outer":{"x":1,"x":2}}`},
		{"lone high surrogate escape", `{"s":"\ud800"}`},
		{"lone low surrogate escape", `"\udfff"`},
		{"depth over 64", strings.Repeat("[", 70) + "1" + strings.Repeat("]", 70)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := jcsVectorSnapshot()
			s.Extensions = map[string]json.RawMessage{"x": json.RawMessage(tc.raw)}
			if got, err := s.CanonicalBytes(); err == nil {
				t.Fatalf("CanonicalBytes accepted %s: %q", tc.name, got)
			}
		})
	}
}

func TestDecodeStrictUnicodeDuplicateAndDepth(t *testing.T) {
	s := jcsVectorSnapshot()
	s.Name = "PLACEHOLDERNAME"
	base, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	replaceName := func(rawJSONFragment string) []byte {
		return bytes.Replace(base, []byte(`"name":"PLACEHOLDERNAME"`), []byte(`"name":`+rawJSONFragment), 1)
	}
	sanity := replaceName(`"ok"`)
	if !bytes.Contains(sanity, []byte(`"name":"ok"`)) {
		t.Fatalf("base JSON did not contain expected name fragment: %s", base)
	}

	for _, tc := range []struct {
		name string
		wire []byte
	}{
		{"raw invalid utf8 in string", replaceName(string([]byte{'"', 0xff, '"'}))},
		{"lone high surrogate escape", replaceName(`"\ud800"`)},
		{"lone low surrogate escape", replaceName(`"\udfff"`)},
		{"unpaired high before ASCII", replaceName(`"\ud800\u0041"`)},
		{"two high surrogates", replaceName(`"\ud800\ud800"`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireDecodeInvalid(t, tc.wire)
		})
	}

	dupEscaped := bytes.Replace(base, []byte(`"sequence":7`), []byte(`"sequence":7,"sequenc\u0065":8`), 1)
	if _, err := Decode(dupEscaped); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("escaped duplicate key error = %v, want ErrInvalidSnapshot", err)
	}
	dupPlain := bytes.Replace(base, []byte(`"sequence":7`), []byte(`"sequence":7,"sequence":8`), 1)
	if _, err := Decode(dupPlain); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("duplicate key error = %v, want ErrInvalidSnapshot", err)
	}
	deep := bytes.Replace(base, []byte(`"extensions":{`), []byte(`"extensions":{"deep":`+strings.Repeat("[", 70)+"1"+strings.Repeat("]", 70)+","), 1)
	if _, err := Decode(deep); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("depth > 64 error = %v, want ErrInvalidSnapshot", err)
	}
	trailing := append(append([]byte(nil), base...), []byte(` {}`)...)
	if _, err := Decode(trailing); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("trailing JSON value error = %v, want ErrInvalidSnapshot", err)
	}
}

func TestDecodeAcceptsPairedSurrogatesAsRawUTF8(t *testing.T) {
	s := jcsVectorSnapshot()
	s.Name = "PLACEHOLDERNAME"
	base, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	parts := bytes.SplitN(base, []byte(`"name":"PLACEHOLDERNAME"`), 2)
	if len(parts) != 2 {
		t.Fatalf("base JSON missing placeholder name field: %s", base)
	}
	for _, rawPair := range []string{`"\ud83d\ude00"`, `"\uD83D\uDE00"`} {
		wire := append(append([]byte(nil), parts[0]...), []byte(`"name":`+rawPair)...)
		wire = append(wire, parts[1]...)
		gotPair, err := Decode(wire)
		if err != nil {
			t.Fatalf("Decode valid surrogate pair %s: %v", rawPair, err)
		}
		if gotPair.Name != "\U0001F600" {
			t.Fatalf("decoded name = %q, want emoji", gotPair.Name)
		}
		can, err := gotPair.CanonicalBytes()
		if err != nil {
			t.Fatalf("CanonicalBytes: %v", err)
		}
		if !bytes.Contains(can, []byte(`"name":"`+"\U0001F600"+`"`)) {
			t.Fatalf("paired surrogate not canonicalized as raw UTF-8: %q", can)
		}
	}
}

func requireDecodeInvalid(t *testing.T, wire []byte) {
	t.Helper()
	if got, err := Decode(wire); err == nil || !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("Decode = (%v, %v), want ErrInvalidSnapshot for %q", got, err, wire)
	}
}

func TestDecodeSurrogateEscapeBoundaries(t *testing.T) {
	baseExt := func(extJSON string) []byte {
		return []byte(`{"format":2,"name":"x","extensions":` + extJSON + `}`)
	}
	// Object keys go through the same surrogate checks as string values, and an
	// escaped backslash (`\\`) before a closing quote does not hide string end.
	requireDecodeInvalid(t, baseExt(`{"\ud800":1}`))
	requireDecodeInvalid(t, baseExt(`{"ok":"\\\\","bad":"\udc00"}`))
	requireDecodeInvalid(t, baseExt(`{"bs":"\\","q":"\"\ud800"}`))
	requireDecodeInvalid(t, []byte(`{"a"`))
	requireDecodeInvalid(t, []byte(`{"a":"unterminated\`))

	// Escaped backslash and escaped quote before a valid surrogate pair.
	okJSON := baseExt(`{"bs":"a\\b\"c","emoji":"\uD83D\uDE00"}`)
	decoded, err := Decode(okJSON)
	if err != nil {
		t.Fatalf("Decode escaped boundary JSON: %v", err)
	}
	can, err := decoded.CanonicalBytes()
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	if !bytes.Contains(can, []byte(`"emoji":"`+"\U0001F600"+`"`)) {
		t.Fatalf("unexpected canonical output: %q", can)
	}
}

func requireUnsupportedNotBadSig(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrUnsupported) || errors.Is(err, ErrBadSignature) {
		t.Fatalf("error = %v, want ErrUnsupported (not ErrBadSignature)", err)
	}
}

func TestFormatTwoAndFormatOneRejection(t *testing.T) {
	if Format != 2 {
		t.Fatalf("snapshot Format = %d, want 2 (RFC 8785 JCS schema)", Format)
	}
	key := newKey(t)
	s := newSnapshot(t, key)
	if err := s.Sign(key); err != nil {
		t.Fatalf("Sign format 2: %v", err)
	}
	if err := s.ValidateForRepository(); err != nil {
		t.Fatalf("ValidateForRepository format 2: %v", err)
	}
	s.Format = 1
	if err := s.Validate(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Validate format 1 error = %v, want ErrUnsupported", err)
	}
	requireUnsupportedNotBadSig(t, s.ValidateForRepository())
	if err := s.Sign(key); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Sign format 1 error = %v, want ErrUnsupported", err)
	}

	// Wire format-1 document fails with an unsupported-format error, never a signature error.
	one := newSnapshot(t, key)
	one.Format = 1
	wireOne, err := json.Marshal(one)
	if err != nil {
		t.Fatal(err)
	}
	decodedOne, err := Decode(wireOne)
	if err != nil {
		t.Fatalf("Decode structural format-1 JSON: %v", err)
	}
	err = decodedOne.ValidateForRepository()
	requireUnsupportedNotBadSig(t, err)
	if !strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "2") {
		t.Fatalf("format-1 refusal does not name both format versions: %v", err)
	}
}
