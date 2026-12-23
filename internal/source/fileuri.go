// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"
)

const fileScheme = "file:"

// IsFileURI reports whether target carries the file: scheme (case-insensitive).
func IsFileURI(target string) bool {
	return len(target) >= len(fileScheme) && strings.EqualFold(target[:len(fileScheme)], fileScheme)
}

// FileURIPath parses a file: URI into a local filesystem path on this host.
// An empty authority, localhost, or (on Windows) a drive-letter authority like
// "D:" is local; percent escapes are decoded once and the path is formatted for
// the running operating system.
func FileURIPath(target string) (string, error) {
	return FileURIPathForOS(target, runtime.GOOS)
}

// FileURIPathForOS parses a file: URI into a path formatted for goos. It exists
// so Windows drive and separator conversion is deterministic and unit-testable
// on any host operating system.
func FileURIPathForOS(target, goos string) (string, error) {
	u, err := url.Parse(target)
	if err != nil {
		return "", fmt.Errorf("parse file URI %q: %w", target, err)
	}
	return fileURIPath(u, goos)
}

// fileURIPath converts one parsed file: URL to a local path for goos. url.Parse
// already percent-decodes u.Path, so u.Path is used as-is (never unescaped twice);
// an opaque path from file:relative forms is unescaped once explicitly.
func fileURIPath(u *url.URL, goos string) (string, error) {
	if !strings.EqualFold(u.Scheme, "file") {
		return "", fmt.Errorf("file URI scheme is %q; pass a file: URI or local path", u.Scheme)
	}
	prefix, err := fileURIAuthorityPrefix(u.Host, goos)
	if err != nil {
		return "", err
	}
	p := u.Path
	if p == "" && u.Opaque != "" {
		decoded, err := url.PathUnescape(u.Opaque)
		if err != nil {
			return "", fmt.Errorf("decode file URI path %q: %w", u.Opaque, err)
		}
		p = decoded
	}
	if p == "" {
		return "", errors.New("file URI path is empty; use file:///absolute/path or a local path")
	}
	p = prefix + p
	if strings.HasPrefix(p, "//") {
		// file:////host/share has an empty authority but a UNC-shaped path; refuse
		// it too so a network share can never slip in through the path alone.
		return "", errors.New("file URI path has a network double-slash prefix; use file:///absolute/path")
	}
	if goos == "windows" {
		// p[0] == '/' only for URL paths like /D:/..., never for D:/... from prefix.
		if isWindowsDrivePath(p) {
			p = p[1:]
		}
		return strings.ReplaceAll(p, "/", `\`), nil
	}
	return p, nil
}

// fileURIAuthorityPrefix validates the authority and returns a path prefix for
// a Windows drive-letter authority (file://D:/... parses as Host "D:" with Path
// "/..."). Empty authority and localhost return no prefix; every other host is
// refused so remote shares never turn into local paths.
func fileURIAuthorityPrefix(host, goos string) (string, error) {
	if host == "" || strings.EqualFold(host, "localhost") {
		return "", nil
	}
	if goos == "windows" && isWindowsDriveAuthority(host) {
		return host, nil
	}
	return "", fmt.Errorf("file URI host %q is not local; use a local file path", host)
}

// isWindowsDriveAuthority reports a bare drive letter and colon ("D:") host.
func isWindowsDriveAuthority(host string) bool {
	if len(host) != 2 || host[1] != ':' {
		return false
	}
	c := host[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isWindowsDrivePath reports a URL-style /C:/... path whose leading slash must
// not become part of the Windows filesystem path.
func isWindowsDrivePath(p string) bool {
	if len(p) < 3 || p[0] != '/' || p[2] != ':' {
		return false
	}
	c := p[1]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
