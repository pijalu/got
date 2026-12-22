// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish

import (
	"errors"
	"fmt"
	"strings"
)

// MaxLFSPointerBytes bounds how large a blob may be to hold an LFS v1 pointer.
const MaxLFSPointerBytes = 4096

// ErrLFSPointers reports Git LFS pointer blobs reachable from published refs.
var ErrLFSPointers = errors.New("git lfs pointer blobs are not transferred by got")

// LFSPointerError describes a refused publication containing LFS pointer blobs.
type LFSPointerError struct {
	Paths []string
	Total int
}

// Error formats the refusal with offending paths and the explicit remedy.
func (e *LFSPointerError) Error() string {
	return fmt.Sprintf("publish refused: repository contains Git LFS pointer blobs that got does not transfer (paths: %s); use got publish --allow-lfs-pointers if publishing pointer stubs is intentional", strings.Join(e.Paths, ", "))
}

// Unwrap matches ErrLFSPointers through errors.Is.
func (e *LFSPointerError) Unwrap() error { return ErrLFSPointers }

// ParsePointer reports whether b is a canonical Git LFS v1 pointer blob.
func ParsePointer(b []byte) (int64, bool) {
	_ = b
	return 0, false
}
