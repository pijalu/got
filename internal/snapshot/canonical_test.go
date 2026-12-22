// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

const (
	jcsSigningDomain = "got/snapshot/v1\x00"
	jcsVecPre        = `{"artifacts":[{"creationToken":7,"infoHash":"bbbb","kind":"git-pack","role":"base","sha256":"dddd","size":200},{"creationToken":3,"infoHash":"aaaa","kind":"git-pack","role":"base","sha256":"cccc","size":100}],"extensions":`
	jcsVecMid        = `,"format":2,"head":{"oid":"0123456789abcdef0123456789abcdef01234567","ref":"refs/heads/main"},"name":"demo<&>`
	jcsVecEnd        = `","objectFormat":"sha1","previous":"prev-sha","publicKey":"pk-test","publishedAt":"2026-12-22T00:00:00Z","refs":{"refs/heads/main":"0123456789abcdef0123456789abcdef01234567","refs/tags/v10":"cccccccccccccccccccccccccccccccccccccccc","refs/tags/v2":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"repository":"got1vec","sequence":7,"upstream":null}`
)

func jcsVectorSnapshot() Snapshot {
	previous := "prev-sha"
	return Snapshot{
		Format:       2,
		Repository:   "got1vec",
		Name:         "demo<&>\u2028",
		Sequence:     7,
		ObjectFormat: "sha1",
		Head:         Head{Ref: "refs/heads/main", OID: "0123456789abcdef0123456789abcdef01234567"},
		Refs: map[string]string{
			"refs/tags/v2":    strings.Repeat("b", 40),
			"refs/heads/main": "0123456789abcdef0123456789abcdef01234567",
			"refs/tags/v10":   strings.Repeat("c", 40),
		},
		Artifacts: []Artifact{
			{Kind: "git-pack", Role: "base", InfoHash: "bbbb", SHA256: "dddd", Size: 200, CreationToken: 7},
			{Kind: "git-pack", Role: "base", InfoHash: "aaaa", SHA256: "cccc", Size: 100, CreationToken: 3},
		},
		Previous:    &previous,
		Upstream:    nil,
		PublishedAt: "2026-12-22T00:00:00Z",
		Extensions: map[string]json.RawMessage{
			"b": json.RawMessage(`{"z": 1, "a": 2}`),
			"a": json.RawMessage(`[3, 1, 2]`),
		},
		PublicKey: "pk-test",
		Signature: "MUST_BE_OMITTED_FROM_CANONICAL_BYTES",
	}
}

func expectedJCSVecBody(extCanonical string) string {
	return jcsVecPre + extCanonical + jcsVecMid + "\u2028" + jcsVecEnd
}

func requireCanonicalBytes(t *testing.T, s *Snapshot, wantBody string) []byte {
	t.Helper()
	got, err := s.CanonicalBytes()
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	want := append([]byte(jcsSigningDomain), wantBody...)
	if !bytes.Equal(got, want) {
		t.Fatalf("canonical bytes mismatch\n got: %q\nwant: %q", got, want)
	}
	return got
}

func TestCanonicalBytesMatchesHandWrittenJCSTVector(t *testing.T) {
	s := jcsVectorSnapshot()
	got := requireCanonicalBytes(t, &s, expectedJCSVecBody(`{"a":[3,1,2],"b":{"a":2,"z":1}}`))
	if bytes.Contains(got, []byte(`"signature"`)) {
		t.Fatalf("canonical bytes contain signature key: %q", got)
	}
	if bytes.HasSuffix(got, []byte("\n")) || bytes.HasSuffix(got, []byte(" ")) {
		t.Fatalf("canonical bytes have trailing whitespace: %q", got[len(got)-20:])
	}
	digest, err := s.Digest()
	if err != nil {
		t.Fatalf("Digest: %v", err)
	}
	const wantDigest = "f102000491b4ae9221bac53da59f4abac618fde645533e5a34b03a5d5b754adf"
	if digest != wantDigest {
		t.Fatalf("Digest() = %s, want independently computed %s", digest, wantDigest)
	}
	if gotSHA := sha256Hex(got); gotSHA != wantDigest {
		t.Fatalf("sha256(domain+canonical) = %s, want %s", gotSHA, wantDigest)
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestCrossLanguageMLDSA87JCSTestVector(t *testing.T) {
	// Fixed vector for non-Go implementations (documented in docs/decisions.md):
	// ML-DSA-87 seed 000102..1f, deterministic FIPS 204 signing with empty context.
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i)
	}
	priv, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
	if err != nil {
		t.Fatalf("NewPrivateKey: %v", err)
	}
	pub := priv.PublicKey()
	if got := sha256Hex(pub.Bytes()); got != "91dc389cfaa01470b7f66eee45a4ae9026d154817c754dfe22298b3fa241ffcd" {
		t.Fatalf("public key sha256 = %s", got)
	}
	s := jcsVectorSnapshot()
	msg := requireCanonicalBytes(t, &s, expectedJCSVecBody(`{"a":[3,1,2],"b":{"a":2,"z":1}}`))
	if got := sha256Hex(msg); got != "f102000491b4ae9221bac53da59f4abac618fde645533e5a34b03a5d5b754adf" {
		t.Fatalf("signed message sha256 = %s", got)
	}
	sig, err := priv.SignDeterministic(msg, nil)
	if err != nil {
		t.Fatalf("SignDeterministic: %v", err)
	}
	if err := mldsa.Verify(pub, msg, sig, nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got := sha256Hex(sig); got != "c19ef8a4819139d4a4e36049efd898a9a693de4371e8e7f03350333041313e90" {
		t.Fatalf("deterministic signature sha256 = %s", got)
	}
}

func TestJCSUTF16KeyOrderDiscriminatesUTF8(t *testing.T) {
	// U+1F600 UTF-16 lead surrogate 0xD83D < U+FFFD (0xFFFD), so emoji sorts FIRST
	// in UTF-16. In UTF-8 bytes emoji F0 9F 98 80 > U+FFFD EF BF BD, so Go string
	// comparison puts U+FFFD first. Assert the discriminator itself:
	emoji, fffd := "\U0001F600", "\uFFFD"
	if strings.Compare(fffd, emoji) >= 0 {
		t.Fatal("test pair does not discriminate UTF-8 from UTF-16 order")
	}
	ext := map[string]json.RawMessage{
		"":       json.RawMessage(`0`),
		"\u0001": json.RawMessage(`1`),
		"a":      json.RawMessage(`2`),
		"€":      json.RawMessage(`3`),
		emoji:    json.RawMessage(`4`),
		fffd:     json.RawMessage(`5`),
	}
	s := jcsVectorSnapshot()
	s.Extensions = ext
	wantExt := "{\"\":0,\"\\u0001\":1,\"a\":2,\"€\":3,\"" + emoji + "\":4,\"" + fffd + "\":5}"
	got := requireCanonicalBytes(t, &s, expectedJCSVecBody(wantExt))
	// Upper bound check: keys also avoid unnecessary \u escapes on BMP/astral runes.
	if bytes.Contains(got, []byte(`\u20ac`)) || bytes.Contains(got, []byte(`\ud83d`)) {
		t.Fatalf("non-ASCII characters were escaped instead of raw UTF-8: %q", got)
	}
}

func TestJCSStringEscapingVector(t *testing.T) {
	s := jcsVectorSnapshot()
	s.Extensions = map[string]json.RawMessage{
		"esc": json.RawMessage(`"placeholder"`),
	}
	// Build the raw JSON string input by hand so input escaping is standard JSON
	// (\u00xx uppercase/lowercase hex accepted on input, normalized on output).
	inputJSON := "\"quote:\\\" slash:\\\\ bs:\\b ft:\\f nl:\\n cr:\\r tab:\\t vt:\\u000B so:\\u000E ctrl:\\u0000\\u001F " +
		"html:<tag>& ls:\\u2028 ps:\\u2029 uni:é日本語 del:\\u007F\""
	s.Extensions["esc"] = json.RawMessage(inputJSON)

	// Expected JCS string: minimal escapes only, lowercase hex for other <0x20,
	// raw <>&, raw U+2028/U+2029, raw non-ASCII, raw DEL (0x7F >= 0x20 is unescaped).
	wantEsc := "\"quote:\\\" slash:\\\\ bs:\\b ft:\\f nl:\\n cr:\\r tab:\\t vt:\\u000b so:\\u000e ctrl:\\u0000\\u001f " +
		"html:<tag>& ls:" + "\u2028" + " ps:" + "\u2029" + " uni:é日本語 del:\x7f\""
	wantExt := "{\"esc\":" + wantEsc + "}"
	got := requireCanonicalBytes(t, &s, expectedJCSVecBody(wantExt))
	lower := strings.ToLower(string(got))
	for _, forbidden := range []string{`\u003c`, `\u003e`, `\u0026`, `\u2028`, `\u2029`, `\u007f`} {
		if strings.Contains(lower, strings.ToLower(forbidden)) {
			t.Fatalf("canonical bytes contain forbidden escape %s: %q", forbidden, got)
		}
	}
}

func TestJCSValueTypesArraysAndIntegers(t *testing.T) {
	s := jcsVectorSnapshot()
	s.Extensions = map[string]json.RawMessage{
		"types": json.RawMessage(`{"null":null,"bool":[false,true],"arr":[{"b":2,"a":1},[3,1,2]],"n":[-0,0,18446744073709551615,-9223372036854775808,9223372036854775807]}`),
	}
	wantExt := `{"types":{"arr":[{"a":1,"b":2},[3,1,2]],"bool":[false,true],"n":[0,0,18446744073709551615,-9223372036854775808,9223372036854775807],"null":null}}`
	requireCanonicalBytes(t, &s, expectedJCSVecBody(wantExt))
}

func TestJCSIntegerBoundsInStructFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		seq  int64
		want string
	}{
		{"max int64", math.MaxInt64, `"sequence":9223372036854775807`},
		{"min int64", math.MinInt64, `"sequence":-9223372036854775808`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := jcsVectorSnapshot()
			s.Sequence = tc.seq
			got, err := s.CanonicalBytes()
			if err != nil {
				t.Fatalf("CanonicalBytes: %v", err)
			}
			if !bytes.Contains(got, []byte(tc.want+`,"upstream":null}`)) {
				t.Fatalf("canonical bytes lack %s at end of object: %s", tc.want, got)
			}
		})
	}
}

func TestJCSNegativeZeroFromWireNormalizes(t *testing.T) {
	s := jcsVectorSnapshot()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	wire := bytes.Replace(raw, []byte(`"sequence":7`), []byte(`"sequence":-0`), 1)
	if bytes.Equal(wire, raw) {
		t.Fatal("failed to inject -0 into wire JSON")
	}
	decoded, err := Decode(wire)
	if err != nil {
		t.Fatalf("Decode -0 sequence: %v", err)
	}
	got, err := decoded.CanonicalBytes()
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	if bytes.Contains(got, []byte(`"sequence":-0`)) || !bytes.Contains(got, []byte(`"sequence":0,`)) {
		t.Fatalf("sequence -0 not normalized to 0: %s", got)
	}
}

func TestJCSRejectsNonIntegerNumbers(t *testing.T) {
	for _, num := range []string{`1.0`, `1.5`, `-0.0`, `1e3`, `1E3`, `1e+30`, `1e-3`, `{"a":2.5}`, `[1,2.0]`} {
		t.Run(num, func(t *testing.T) {
			s := jcsVectorSnapshot()
			s.Extensions = map[string]json.RawMessage{"n": json.RawMessage(num)}
			if _, err := s.CanonicalBytes(); err == nil {
				t.Fatalf("CanonicalBytes accepted non-integer number %s", num)
			}
		})
	}
}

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
			if got, err := Decode(tc.wire); err == nil || !errors.Is(err, ErrInvalidSnapshot) {
				t.Fatalf("Decode(%s) = (%v, %v), want ErrInvalidSnapshot", tc.name, got, err)
			}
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

	// Valid surrogate pair decodes to the rune and re-emits as raw UTF-8 in JCS.
	paired := replaceName(`"\ud83d\ude00"`)
	gotPair, err := Decode(paired)
	if err != nil {
		t.Fatalf("Decode valid surrogate pair: %v", err)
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
	if err := s.ValidateForRepository(); !errors.Is(err, ErrUnsupported) || errors.Is(err, ErrBadSignature) {
		t.Fatalf("ValidateForRepository format 1 error = %v, want ErrUnsupported (not ErrBadSignature)", err)
	}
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
	if !errors.Is(err, ErrUnsupported) || errors.Is(err, ErrBadSignature) {
		t.Fatalf("format-1 wire ValidateForRepository error = %v, want ErrUnsupported", err)
	}
	if !strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "2") {
		t.Fatalf("format-1 refusal does not name both format versions: %v", err)
	}
}

func TestJCSWireWhitespaceAndKeyOrderDoNotAffectSignature(t *testing.T) {
	s, _ := signedSnapshot(t)
	can, err := s.CanonicalBytes()
	if err != nil {
		t.Fatal(err)
	}
	// Build a wire JSON map with deliberately different key order, whitespace,
	// and escape spelling (\u003c is equivalent to '<' on decode).
	wire, err := json.Marshal(map[string]any{
		"signature":    s.Signature,
		"sequence":     s.Sequence,
		"repository":   s.Repository,
		"publicKey":    s.PublicKey,
		"publishedAt":  s.PublishedAt,
		"previous":     s.Previous,
		"objectFormat": s.ObjectFormat,
		"name":         s.Name,
		"upstream":     s.Upstream,
		"refs":         s.Refs,
		"format":       s.Format,
		"head":         s.Head,
		"extensions":   s.Extensions,
		"artifacts":    s.Artifacts,
	})
	if err != nil {
		t.Fatal(err)
	}
	pretty := bytes.Buffer{}
	if err := json.Indent(&pretty, wire, "\n\t", "\t"); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(pretty.Bytes())
	if err != nil {
		t.Fatalf("Decode reordered/pretty JSON: %v", err)
	}
	if err := decoded.ValidateForRepository(); err != nil {
		t.Fatalf("signature failed on equivalent JCS value with non-canonical wire layout: %v", err)
	}
	gotCan, err := decoded.CanonicalBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(can, gotCan) {
		t.Fatal("CanonicalBytes changed after decode of equivalent JSON value")
	}
}
