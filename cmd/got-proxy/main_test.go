// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeygenCommandDoesNotPrintKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.key")
	var output bytes.Buffer
	if err := run(context.Background(), []string{"-keygen", path}, &output); err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 32 || bytes.Contains(output.Bytes(), key) {
		t.Fatal("keygen printed key material or wrote the wrong size")
	}
	if err := run(context.Background(), []string{"-keygen", path}, &output); err == nil {
		t.Fatal("keygen overwrote an existing file")
	}
	if err := run(context.Background(), nil, &output); err == nil || !strings.Contains(err.Error(), "key-file") {
		t.Fatalf("missing key error = %v", err)
	}
}

func TestHelpDoesNotRequireAKeyOrReturnAnError(t *testing.T) {
	var output bytes.Buffer
	if err := run(context.Background(), []string{"-help"}, &output); err != nil {
		t.Fatalf("help returned an error: %v", err)
	}
	if !strings.Contains(output.String(), "max-active") {
		t.Fatalf("help omitted resource limits:\n%s", output.String())
	}
}

func TestProxyBinaryExcludesRepositoryAndTorrentEngines(t *testing.T) {
	command := exec.Command("go", "list", "-deps", "github.com/pijalu/got/cmd/got-proxy")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		"github.com/anacrolix/torrent", "github.com/anacrolix/dht", "github.com/go-git/go-git",
		"github.com/pijalu/got/internal/git", "github.com/pijalu/got/internal/snapshot",
	} {
		for _, dependency := range strings.Split(string(output), "\n") {
			if dependency == forbidden || strings.HasPrefix(dependency, forbidden+"/") {
				t.Fatalf("standalone proxy links %s", dependency)
			}
		}
	}
}
