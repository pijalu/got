// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var errRemoteHelperNotFound = errors.New("git-remote-got not found")

// remoteHelperDir locates and starts the exact helper before Git creates a clone.
func remoteHelperDir() (string, error) {
	dir, err := helperInstallDir()
	if err != nil {
		return "", err
	}
	if err := probeRemoteHelper(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func warnRemoteHelperFallback(err error) {
	if errors.Is(err, errRemoteHelperNotFound) {
		warnf("git remote helper is missing; using built-in clone")
		return
	}
	warnf("git remote helper is unavailable: %v; using built-in clone", err)
}

// probeRemoteHelper proves that Git will be able to execute the helper before
// git clone creates a destination or requires a second network transfer. EOF
// after the capabilities exchange performs no repository or discovery work.
func probeRemoteHelper(helperDir string) error {
	path := filepath.Join(helperDir, helperBinaryNames()[0])
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "probe", "got::")
	cmd.Stdin = strings.NewReader("capabilities\n\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return fmt.Errorf("remote helper capabilities probe timed out")
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return fmt.Errorf("remote helper cannot start: %w: %s", err, detail)
		}
		return fmt.Errorf("remote helper cannot start: %w", err)
	}
	if !strings.Contains(stdout.String(), "connect\n") {
		return fmt.Errorf("remote helper returned an incompatible capabilities exchange")
	}
	return nil
}
