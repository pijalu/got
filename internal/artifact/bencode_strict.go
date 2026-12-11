// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package artifact

import (
	"bytes"
	"fmt"
)

const maxBencodeDepth = 64

// validateBencodeDocument detects duplicate dictionary keys before decoding
// into maps or structs, which would otherwise silently keep only one value.
// The ordinary anacrolix decoder remains responsible for value types.
func validateBencodeDocument(data []byte) error {
	p := bencodeValidator{data: data}
	if err := p.value(0); err != nil {
		return err
	}
	if p.offset != len(data) {
		return fmt.Errorf("trailing data at byte %d", p.offset)
	}
	return nil
}

type bencodeValidator struct {
	data   []byte
	offset int
}

func (p *bencodeValidator) value(depth int) error {
	if depth > maxBencodeDepth {
		return fmt.Errorf("nesting exceeds %d", maxBencodeDepth)
	}
	if p.offset >= len(p.data) {
		return fmt.Errorf("unexpected end of input")
	}
	switch c := p.data[p.offset]; {
	case c == 'i':
		return p.integer()
	case c == 'l':
		return p.list(depth)
	case c == 'd':
		return p.dictionary(depth)
	case c >= '0' && c <= '9':
		_, err := p.string()
		return err
	default:
		return fmt.Errorf("invalid value byte %q at %d", c, p.offset)
	}
}

func (p *bencodeValidator) integer() error {
	end := bytes.IndexByte(p.data[p.offset+1:], 'e')
	if end < 0 || end == 0 {
		return fmt.Errorf("unterminated or empty integer at %d", p.offset)
	}
	p.offset += end + 2
	return nil
}

func (p *bencodeValidator) list(depth int) error {
	p.offset++
	for {
		if p.offset >= len(p.data) {
			return fmt.Errorf("unterminated list")
		}
		if p.data[p.offset] == 'e' {
			p.offset++
			return nil
		}
		if err := p.value(depth + 1); err != nil {
			return err
		}
	}
}

func (p *bencodeValidator) dictionary(depth int) error {
	p.offset++
	seen := make(map[string]struct{})
	for {
		if p.offset >= len(p.data) {
			return fmt.Errorf("unterminated dictionary")
		}
		if p.data[p.offset] == 'e' {
			p.offset++
			return nil
		}
		key, err := p.string()
		if err != nil {
			return fmt.Errorf("dictionary key: %w", err)
		}
		if _, exists := seen[string(key)]; exists {
			return fmt.Errorf("duplicate dictionary key %q", key)
		}
		seen[string(key)] = struct{}{}
		if err := p.value(depth + 1); err != nil {
			return err
		}
	}
}

func (p *bencodeValidator) string() ([]byte, error) {
	start := p.offset
	for p.offset < len(p.data) && p.data[p.offset] >= '0' && p.data[p.offset] <= '9' {
		p.offset++
	}
	if p.offset == start || p.offset >= len(p.data) || p.data[p.offset] != ':' {
		p.offset = start
		return nil, fmt.Errorf("invalid string length at %d", start)
	}
	length := 0
	for _, digit := range p.data[start:p.offset] {
		value := int(digit - '0')
		if length > (len(p.data)-value)/10 {
			return nil, fmt.Errorf("string length overflows input at %d", start)
		}
		length = length*10 + value
	}
	p.offset++
	if length > len(p.data)-p.offset {
		return nil, fmt.Errorf("string at %d exceeds input", start)
	}
	value := p.data[p.offset : p.offset+length]
	p.offset += length
	return value, nil
}
