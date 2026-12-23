// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

const maxJSONDepth = 64

// validateJSONDocument rejects invalid UTF-8, unpaired \u surrogate escapes,
// duplicate keys and excessive nesting before encoding/json can silently
// replace invalid code units with U+FFFD or collapse duplicate keys into a map.
// This is especially important for signed hash-pair aliases and JCS canonicalization.
func validateJSONDocument(data []byte) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("JSON document contains invalid UTF-8")
	}
	if err := validateJSONSurrogates(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := scanJSONValue(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON token")
		}
		return err
	}
	return nil
}

// validateJSONSurrogates rejects lone UTF-16 surrogate \u escapes in raw JSON text.
// encoding/json decodes both a lone \ud800 and a literal U+FFFD into U+FFFD, which
// would make distinct JSON texts canonicalize identically under RFC 8785.
func validateJSONSurrogates(data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		if c == '"' {
			inString = false
			continue
		}
		if c != '\\' {
			continue
		}
		next, err := consumeEscapeSurrogates(data, i)
		if err != nil {
			return err
		}
		i = next
	}
	return nil
}

// consumeEscapeSurrogates inspects one backslash escape starting at index i
// inside a JSON string and returns the last index consumed. Malformed or
// truncated non-surrogate escapes are left for encoding/json to report.
func consumeEscapeSurrogates(data []byte, i int) (int, error) {
	if i+1 >= len(data) {
		return i, nil
	}
	if data[i+1] != 'u' {
		return i + 1, nil
	}
	hi, ok := parseHex4(data, i+2)
	if !ok {
		return i, nil
	}
	if hi >= 0xDC00 && hi <= 0xDFFF {
		return i, fmt.Errorf("unpaired low surrogate escape \\u%04x in JSON string", hi)
	}
	if hi < 0xD800 || hi > 0xDBFF {
		return i + 5, nil
	}
	return consumeHighSurrogate(data, i, hi)
}

func consumeHighSurrogate(data []byte, i int, hi int) (int, error) {
	if i+11 >= len(data) || data[i+6] != '\\' || data[i+7] != 'u' {
		return i, fmt.Errorf("unpaired high surrogate escape \\u%04x in JSON string", hi)
	}
	lo, ok := parseHex4(data, i+8)
	if !ok || lo < 0xDC00 || lo > 0xDFFF {
		return i, fmt.Errorf("high surrogate escape \\u%04x is not followed by a low surrogate", hi)
	}
	return i + 11, nil
}

func parseHex4(data []byte, start int) (int, bool) {
	if start < 0 || start+4 > len(data) {
		return 0, false
	}
	value := 0
	for j := start; j < start+4; j++ {
		d, ok := hexDigitValue(data[j])
		if !ok {
			return 0, false
		}
		value = value<<4 | d
	}
	return value, true
}

func hexDigitValue(b byte) (int, bool) {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0'), true
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10, true
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10, true
	default:
		return 0, false
	}
}

func scanJSONValue(dec *json.Decoder, depth int) error {
	if depth > maxJSONDepth {
		return fmt.Errorf("JSON nesting exceeds %d", maxJSONDepth)
	}
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		return scanJSONObject(dec, depth)
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
}

func scanJSONObject(dec *json.Decoder, depth int) error {
	seen := make(map[string]struct{})
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("JSON object key is %T, not string", token)
		}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate JSON object key %q", key)
		}
		seen[key] = struct{}{}
		if err := scanJSONValue(dec, depth+1); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}
