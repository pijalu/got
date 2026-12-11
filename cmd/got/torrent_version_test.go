// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/pijalu/got/internal/publish"
)

func TestPublishTorrentVersionFlagDefaultHybridAndInvalid(t *testing.T) {
	stop := errors.New("stop after forwarding options")
	for _, test := range []struct {
		name    string
		flag    string
		version string
	}{
		{name: "default", version: publish.TorrentVersionV1},
		{name: "hybrid", flag: "--torrent-version=hybrid", version: publish.TorrentVersionHybrid},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := []string{"--no-tracker"}
			if test.flag != "" {
				args = append(args, test.flag)
			}
			called := false
			err := runSeedCommand(args, "publish", func(_ context.Context, opts publish.Options) (*publish.Result, error) {
				called = true
				if opts.TorrentVersion != test.version {
					t.Fatalf("forwarded torrent version = %q, want %q", opts.TorrentVersion, test.version)
				}
				return nil, stop
			})
			if !called || !errors.Is(err, stop) {
				t.Fatalf("publish run = called %t, err %v", called, err)
			}
		})
	}

	called := false
	err := runSeedCommand([]string{"--torrent-version=v2"}, "publish", func(_ context.Context, _ publish.Options) (*publish.Result, error) {
		called = true
		return nil, nil
	})
	if err == nil || called {
		t.Fatalf("invalid torrent version: err %v, publisher called %t", err, called)
	}
	if err := runSeedCommand([]string{"--torrent-version=hybrid"}, "serve", func(_ context.Context, _ publish.Options) (*publish.Result, error) {
		return nil, nil
	}); err == nil {
		t.Fatal("serve accepted a version-rewrite flag instead of mounting signed metainfo")
	}
}
