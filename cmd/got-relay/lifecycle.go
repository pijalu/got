// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const detachedStartTimeout = 15 * time.Second

// startDetachedRelay re-executes this binary in foreground mode with its output
// attached to an append-only log. A goroutine retains Wait after a successful
// start, so a still-running parent reaps the child if it later exits; the normal
// short-lived CLI parent simply exits and leaves the detached service running.
func startDetachedRelay(ctx context.Context, args []string, logPath string, stdout io.Writer) error {
	if strings.TrimSpace(logPath) == "" {
		return fmt.Errorf("got-relay log file path is empty")
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate got-relay executable: %w", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open got-relay log: %w", err)
	}
	info, err := logFile.Stat()
	if err != nil {
		_ = logFile.Close()
		return fmt.Errorf("stat got-relay log: %w", err)
	}
	offset := info.Size()
	childArgs := append(append([]string(nil), args...), "-foreground")
	command := exec.Command(executable, childArgs...)
	command.Stdout = logFile
	command.Stderr = logFile
	command.SysProcAttr = detachedRelaySysProcAttr()
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start got-relay daemon: %w", err)
	}
	if err := logFile.Close(); err != nil {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
		return fmt.Errorf("close got-relay log: %w", err)
	}

	wait := make(chan error, 1)
	go func() { wait <- command.Wait() }()
	return awaitDetachedRelay(ctx, command, wait, logPath, offset, stdout)
}

func awaitDetachedRelay(ctx context.Context, command *exec.Cmd, wait <-chan error, logPath string, offset int64, stdout io.Writer) error {
	timer := time.NewTimer(detachedStartTimeout)
	defer timer.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			stopDetachedRelay(command, wait)
			return fmt.Errorf("got-relay startup: %w", ctx.Err())
		case <-timer.C:
			stopDetachedRelay(command, wait)
			return fmt.Errorf("got-relay startup timed out: %s", detachedDiagnostic(logPath, offset, nil))
		case err := <-wait:
			return fmt.Errorf("got-relay startup failed: %s", detachedDiagnostic(logPath, offset, err))
		case <-ticker.C:
			data, err := readDetachedLog(logPath, offset)
			if err != nil {
				stopDetachedRelay(command, wait)
				return err
			}
			address := listenAddressFromLog(string(data))
			if address == "" {
				continue
			}
			if _, err := fmt.Fprintf(stdout, "listening on %s\npid=%d\nlog file %s\n", address, command.Process.Pid, logPath); err != nil {
				stopDetachedRelay(command, wait)
				return fmt.Errorf("report got-relay startup: %w", err)
			}
			return nil
		}
	}
}

func stopDetachedRelay(command *exec.Cmd, wait <-chan error) {
	_ = command.Process.Kill()
	<-wait
}

func readDetachedLog(path string, offset int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read got-relay startup log: %w", err)
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek got-relay startup log: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(file, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("read got-relay startup log: %w", err)
	}
	return data, nil
}

func listenAddressFromLog(output string) string {
	for line := range strings.Lines(output) {
		if _, address, ok := strings.Cut(line, "listening on "); ok {
			return strings.TrimSpace(address)
		}
	}
	return ""
}

func detachedDiagnostic(path string, offset int64, processErr error) string {
	data, err := readDetachedLog(path, offset)
	if err == nil {
		if diagnostic := strings.TrimSpace(string(data)); diagnostic != "" {
			if len(diagnostic) > 2048 {
				diagnostic = diagnostic[len(diagnostic)-2048:]
			}
			return diagnostic
		}
	}
	if processErr != nil {
		return processErr.Error()
	}
	return "no diagnostic output"
}
