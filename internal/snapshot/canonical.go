// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// unsignedSnapshot mirrors Snapshot's JSON schema without the `signature` member.
// Snapshot format 2 omits `signature` entirely from the signed canonical bytes
// (format 1 included an empty `"signature":""` member in Go struct field order).
type unsignedSnapshot struct {
	Format       int                        `json:"format"`
	Repository   string                     `json:"repository"`
	Name         string                     `json:"name"`
	Sequence     int64                      `json:"sequence"`
	ObjectFormat string                     `json:"objectFormat"`
	Head         Head                       `json:"head"`
	Refs         map[string]string          `json:"refs"`
	Artifacts    []Artifact                 `json:"artifacts"`
	Previous     *string                    `json:"previous"`
	Upstream     *string                    `json:"upstream"`
	PublishedAt  string                     `json:"publishedAt"`
	Extensions   map[string]json.RawMessage `json:"extensions"`
	PublicKey    string                     `json:"publicKey"`
}

func newUnsignedSnapshot(s *Snapshot) unsignedSnapshot {
	return unsignedSnapshot{
		Format:       s.Format,
		Repository:   s.Repository,
		Name:         s.Name,
		Sequence:     s.Sequence,
		ObjectFormat: s.ObjectFormat,
		Head:         s.Head,
		Refs:         s.Refs,
		Artifacts:    s.Artifacts,
		Previous:     s.Previous,
		Upstream:     s.Upstream,
		PublishedAt:  s.PublishedAt,
		Extensions:   s.Extensions,
		PublicKey:    s.PublicKey,
	}
}

// CanonicalBytes returns the byte string covered by the ML-DSA-87 signature:
// the domain separator "got/snapshot/v1\x00" followed by the RFC 8785 (JCS)
// canonical serialization of the snapshot object with `signature` omitted.
// Object keys sort by UTF-16 code units, strings use minimal JCS escaping (raw
// <, >, &, U+2028, U+2029 and non-ASCII UTF-8), arrays keep their order, and
// numbers are integers only (with -0 normalized to 0). Input strings must be
// valid UTF-8 and contain no unpaired surrogate escapes; duplicate keys and
// nesting deeper than 64 levels are refused.
func (s *Snapshot) CanonicalBytes() ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: nil snapshot", ErrInvalidSnapshot)
	}
	unsigned := newUnsignedSnapshot(s)
	if err := validateUnsignedStrings(&unsigned); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSnapshot, err)
	}
	// Intermediate json.Marshal escapes <>& (and HTML in RawMessage) and orders
	// struct fields arbitrarily; decoding back into any with UseNumber and
	// writing JCS directly makes every intermediate choice irrelevant.
	intermediate, err := json.Marshal(unsigned)
	if err != nil {
		return nil, fmt.Errorf("%w: encode unsigned snapshot: %v", ErrInvalidSnapshot, err)
	}
	value, err := decodeCanonicalValue(intermediate)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical input: %v", ErrInvalidSnapshot, err)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: unsigned snapshot did not decode to an object", ErrInvalidSnapshot)
	}
	delete(obj, "signature") // defensive; unsignedSnapshot never emits it

	var buf bytes.Buffer
	if err := writeCanonicalValue(&buf, obj, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSnapshot, err)
	}
	out := make([]byte, 0, len(signingDomain)+buf.Len())
	out = append(out, signingDomain...)
	return append(out, buf.Bytes()...), nil
}

func decodeCanonicalValue(data []byte) (any, error) {
	if err := validateJSONDocument(data); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	if err := ensureJSONEOF(dec); err != nil {
		return nil, err
	}
	return value, nil
}

func validateUnsignedStrings(u *unsignedSnapshot) error {
	if err := checkAllUTF8(u.Repository, u.Name, u.ObjectFormat, u.Head.Ref, u.Head.OID, u.PublishedAt, u.PublicKey); err != nil {
		return err
	}
	for _, p := range []*string{u.Previous, u.Upstream} {
		if p != nil {
			if err := checkAllUTF8(*p); err != nil {
				return err
			}
		}
	}
	for k, v := range u.Refs {
		if err := checkAllUTF8(k, v); err != nil {
			return err
		}
	}
	for _, a := range u.Artifacts {
		if err := checkAllUTF8(a.Kind, a.Role, a.InfoHash, a.SHA256); err != nil {
			return err
		}
	}
	return validateExtensionsRaw(u.Extensions)
}

func validateExtensionsRaw(ext map[string]json.RawMessage) error {
	for key, raw := range ext {
		if err := checkAllUTF8(key); err != nil {
			return err
		}
		if raw == nil {
			continue // nil RawMessage marshals as JSON null
		}
		if !utf8.Valid(raw) {
			return fmt.Errorf("extension %q contains invalid UTF-8", key)
		}
		if err := validateJSONDocument(raw); err != nil {
			return fmt.Errorf("extension %q is invalid strict JSON: %w", key, err)
		}
	}
	return nil
}

func checkAllUTF8(fields ...string) error {
	for _, s := range fields {
		if !utf8.ValidString(s) {
			return fmt.Errorf("string contains invalid UTF-8")
		}
	}
	return nil
}

func writeCanonicalValue(buf *bytes.Buffer, v any, depth int) error {
	if depth > maxJSONDepth {
		return fmt.Errorf("canonical value nesting exceeds %d", maxJSONDepth)
	}
	switch val := v.(type) {
	case nil:
		buf.WriteString("null")
		return nil
	case bool:
		writeCanonicalBool(buf, val)
		return nil
	case string:
		return writeCanonicalString(buf, val)
	case json.Number:
		num, err := canonicalIntegerString(val)
		if err != nil {
			return err
		}
		buf.WriteString(num)
		return nil
	case []any:
		return writeCanonicalArray(buf, val, depth)
	case map[string]any:
		return writeCanonicalObject(buf, val, depth)
	default:
		return fmt.Errorf("unsupported canonical JSON type %T", v)
	}
}

func writeCanonicalBool(buf *bytes.Buffer, val bool) {
	if val {
		buf.WriteString("true")
		return
	}
	buf.WriteString("false")
}

func writeCanonicalArray(buf *bytes.Buffer, arr []any, depth int) error {
	buf.WriteByte('[')
	for i, elem := range arr {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeCanonicalValue(buf, elem, depth+1); err != nil {
			return err
		}
	}
	buf.WriteByte(']')
	return nil
}

type utf16Key struct {
	raw string
	u16 []uint16
}

func writeCanonicalObject(buf *bytes.Buffer, obj map[string]any, depth int) error {
	entries := make([]utf16Key, 0, len(obj))
	for k := range obj {
		entries = append(entries, utf16Key{raw: k, u16: utf16.Encode([]rune(k))})
	}
	slices.SortFunc(entries, func(a, b utf16Key) int {
		return slices.Compare(a.u16, b.u16)
	})

	buf.WriteByte('{')
	for i, e := range entries {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeCanonicalString(buf, e.raw); err != nil {
			return err
		}
		buf.WriteByte(':')
		if err := writeCanonicalValue(buf, obj[e.raw], depth+1); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

// canonicalIntegerString enforces the snapshot integer-only number domain without
// float64 conversion, so int64/uint64-range (and larger) integers never round.
// RFC 8785/ECMAScript serializes negative zero as 0.
func canonicalIntegerString(n json.Number) (string, error) {
	s := n.String()
	if s == "-0" {
		return "0", nil
	}
	digits := s
	if strings.HasPrefix(s, "-") {
		digits = s[1:]
	}
	if len(digits) == 0 || digits[0] < '0' || digits[0] > '9' {
		return "", fmt.Errorf("number %q is not an integer", s)
	}
	if digits[0] == '0' && len(digits) > 1 {
		return "", fmt.Errorf("number %q has a leading zero", s)
	}
	if !allASCIIDigits(digits[1:]) {
		return "", fmt.Errorf("number %q is outside the integer-only number domain", s)
	}
	return s, nil
}

func allASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// writeCanonicalString applies RFC 8785 / ECMAScript minimal string escaping:
// only `"`, `\`, \b, \f, \n, \r, \t and \u00xx (lowercase hex) for other U+0000..U+001F.
// Everything else — including <, >, &, U+2028, U+2029, DEL and non-ASCII — is raw UTF-8.
func writeCanonicalString(buf *bytes.Buffer, s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("string contains invalid UTF-8")
	}
	buf.WriteByte('"')
	for _, r := range s {
		writeCanonicalRune(buf, r)
	}
	buf.WriteByte('"')
	return nil
}

func writeCanonicalRune(buf *bytes.Buffer, r rune) {
	switch r {
	case '"':
		buf.WriteString(`\"`)
	case '\\':
		buf.WriteString(`\\`)
	case '\b':
		buf.WriteString(`\b`)
	case '\f':
		buf.WriteString(`\f`)
	case '\n':
		buf.WriteString(`\n`)
	case '\r':
		buf.WriteString(`\r`)
	case '\t':
		buf.WriteString(`\t`)
	default:
		if r < 0x20 {
			writeControlEscape(buf, byte(r))
			return
		}
		buf.WriteRune(r)
	}
}

func writeControlEscape(buf *bytes.Buffer, b byte) {
	const hexDigits = "0123456789abcdef"
	buf.WriteString(`\u00`)
	buf.WriteByte(hexDigits[b>>4])
	buf.WriteByte(hexDigits[b&0x0f])
}
