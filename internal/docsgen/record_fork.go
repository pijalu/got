// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// recordForkWorkflow turns the existing read-only consumer into an independent
// publisher, then gives a second upstream clone the fork's beacon as a named
// remote. Every user-visible step and its output come from the real binaries.
func (r *terminalRecorder) recordForkWorkflow() error {
	if err := runTerminalSteps(
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-init", "Create an independent beacon in the read-only clone", "consumer", r.checkout, 0, r.got(), "init")
		},
		func() error {
			return os.WriteFile(filepath.Join(r.checkout, "fork-note.txt"), []byte("published by the fork\n"), 0o644)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-add", "Stage a fork-only change", "consumer", r.checkout, 0, r.got(), "add", "fork-note.txt")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-commit", "Commit to the independent fork", "consumer", r.checkout, 0, r.got(), "commit", "-m", "fork note")
		},
	); err != nil {
		return err
	}
	publish, err := r.servePublish(r.conEnv, CapturePrivateDHT, "consumer-fork-publish", "Publish the fork under its new beacon", "consumer", r.checkout)
	if err != nil {
		return err
	}
	forkBeacon := capturedLine(publish.output.String(), "beacon ")
	if !strings.HasPrefix(forkBeacon, "got1") || forkBeacon == r.beacon {
		return fmt.Errorf("fork did not print a new independent beacon:\n%s", publish.output.String())
	}
	reader := filepath.Join(r.consumer, "fork-reader")
	if err := runTerminalSteps(
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-reader-clone", "Create another read-only upstream clone", "consumer root", r.consumer, 0, r.got(), "clone", r.beacon, reader)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-remote-add", "Retain the fork as a named source beacon", "fork reader", reader, 0, r.got(), "remote", "add", "fork", "got::"+forkBeacon)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-remotes", "List the upstream and fork beacons", "fork reader", reader, 0, r.got(), "remote")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-fetch", "Fetch only the named fork through Git", "fork reader", reader, 0, "git", "fetch", "fork")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fork-pull", "Pull the named fork without an explicit locator", "fork reader", reader, 0, r.got(), "pull", "fork")
		},
	); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(reader, "fork-note.txt")); err != nil {
		return fmt.Errorf("named fork pull did not install the fork's file: %w", err)
	}
	// The fork publisher keeps serving until the end of the workflow. Let its
	// upload reports settle before the pull event is closed: a report that
	// lands after this point would otherwise land inside the recorded output
	// of a later event on some runners (PR #94). The fork and its daemon may
	// have served everything, so zero or more reports are valid.
	if err := publish.waitForUploadReports(3*time.Second, 90*time.Second); err != nil {
		return err
	}
	remotes := r.eventOutput("consumer-fork-remotes")
	for _, want := range []string{"origin\tgot::" + r.beacon, "fork\tgot::" + forkBeacon} {
		if !strings.Contains(remotes, want) {
			return fmt.Errorf("named source listing lacks %q:\n%s", want, remotes)
		}
	}
	return publish.stop(backgroundExitStatus())
}
