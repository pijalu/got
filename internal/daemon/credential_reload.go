// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/pijalu/got/internal/logx"
)

// Hot-reloading credential store for the remote listener. It stats the file on
// each Verify call (no background goroutine or polling ticker to leak) and
// reloads synchronously when mtime/size/fileID changes, so add, rotate, revoke,
// and enable apply on the very next login without a daemon restart.
//
// Fail-closed contract:
//   - Invalid or missing file at daemon STARTUP returns an error (startup fails).
//   - After startup, a missing, corrupt, or invalid-KDF file rejects ALL logins
//     and never falls back to the previously cached store (which may still hold
//     revoked passwords). The daemon itself stays alive and serving local IPC.
//   - Failed loads are remembered per observed file state, so repeated login
//     attempts while broken neither re-parse the file nor spam logs; a later
//     file replacement (new stamp) triggers a fresh load and recovery.

type credentialFileSource struct {
	path   string
	logger *slog.Logger

	mu         sync.Mutex
	checked    bool
	missing    bool
	info       os.FileInfo
	store      *CredentialStore
	lastErr    error
	statErrStr string
}

func newCredentialFileSource(path string) (*credentialFileSource, error) {
	s := &credentialFileSource{path: path, logger: logx.Slogger()}
	if _, err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// NewFileThrottledVerifier loads path strictly at construction (invalid startup
// file fails startup) and hot-reloads it fail-closed on subsequent changes.
func NewFileThrottledVerifier(path string, maxFailures int, window time.Duration) (*ThrottledVerifier, error) {
	src, err := newCredentialFileSource(path)
	if err != nil {
		return nil, err
	}
	return newThrottledVerifierWithLoader(src.load, maxFailures, window), nil
}

func (s *credentialFileSource) load() (*CredentialStore, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	fi, statErr := os.Stat(s.path)
	if statErr != nil {
		return s.statFailureLocked(statErr)
	}
	if s.checked && !s.missing && sameCredentialStamp(fi, s.info) {
		if s.lastErr != nil {
			return nil, s.lastErr
		}
		return s.store, nil
	}
	store, loadErr := LoadCredentialStore(s.path)
	// Record post-read stamp so a change racing our read triggers another load.
	if fi2, err2 := os.Stat(s.path); err2 == nil {
		fi = fi2
	} else {
		return s.statFailureLocked(err2)
	}
	s.checked = true
	s.missing = false
	s.info = fi
	s.statErrStr = ""
	if loadErr != nil {
		s.store = nil // never serve a stale cached store over a broken file
		s.lastErr = loadErr
		if s.logger != nil {
			s.logger.Error("remote credential reload failed; refusing remote logins until credential file is valid",
				"path", s.path, "error", loadErr.Error())
		}
		return nil, loadErr
	}
	s.store = store
	s.lastErr = nil
	return store, nil
}

func (s *credentialFileSource) statFailureLocked(statErr error) (*CredentialStore, error) {
	msg := statErr.Error()
	if s.checked && s.missing && s.statErrStr == msg && s.lastErr != nil {
		return nil, s.lastErr
	}
	s.checked = true
	s.missing = true
	s.info = nil
	s.store = nil // fail closed: deleting the file revokes all credential-file logins
	s.statErrStr = msg
	s.lastErr = fmt.Errorf("%w: credential file unavailable: %w", ErrBadCredentialFile, statErr)
	if s.logger != nil {
		s.logger.Error("remote credential file unavailable; refusing remote logins until file is restored",
			"path", s.path, "error", msg)
	}
	return nil, s.lastErr
}

// sameCredentialStamp compares size, mtime, and platform file identity
// (os.SameFile works on Unix and Windows). Atomic rename replaces the inode/file
// index, so even a same-size, same-mtime replacement is always noticed.
func sameCredentialStamp(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}
