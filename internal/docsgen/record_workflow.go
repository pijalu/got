// Copyright (C) 2026 Pierre Poissenger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// RecordTerminals executes the documented workflows with real got and Git
// binaries. The general workflow records the public-capable default argv —
// no --listen, --offline, or --no-tracker flags — against the disclosed
// private DHT and tracker substitutions; the local workflow records the
// deterministic loopback/offline variant under an explicit label. Every
// displayed command and its output come from the same recorded process.
func RecordTerminals(workDir, binDir string) (rec TerminalRecording, err error) {
	r, err := newTerminalRecorder(workDir, binDir)
	if err != nil {
		return TerminalRecording{}, err
	}
	defer func() {
		if cerr := r.cleanup(); cerr != nil {
			err = errors.Join(err, cerr)
			rec = TerminalRecording{}
		}
	}()
	if err := r.recordInitialWorkflow(); err != nil {
		return TerminalRecording{}, err
	}
	if err := r.recordPushAndDivergence(); err != nil {
		return TerminalRecording{}, err
	}
	if err := r.recordForkWorkflow(); err != nil {
		return TerminalRecording{}, err
	}
	if err := r.recordLocalVariants(); err != nil {
		return TerminalRecording{}, err
	}
	if err := r.recordExistingGitWorkflow(); err != nil {
		return TerminalRecording{}, err
	}
	if err := r.recordRelayWorkflow(); err != nil {
		return TerminalRecording{}, err
	}
	recording := TerminalRecording{
		Schema: 1, Name: "cross-network-private-dht-v1",
		Description: "Real executions with isolated global identity, caches, and daemon state. The general workflow runs the public-capable default argv — no loopback, offline, or no-tracker flags — while discovery and announces resolve through a private in-process DHT bootstrap node and a private HTTP tracker. Those are test-only substitutions for the public DHT routers and public tracker lists, disclosed here; a private-DHT capture is not a public-Internet capture. The swarm addresses in the excerpts show public addressing with RFC 3849/5737 documentation values and retain the recording host's LAN address. The loopback/offline local variants run in a separate offline configuration and are labeled loopback (local test). The relay workflow runs got-relay on the recording host's loopback interface, so the relay endpoint its publish line carries is a loopback address rather than a public one; discovery and announces in that workflow still use the disclosed private substitutions. The temporary root is normalized to /work.",
		Environment: r.disclosedEnvironment(),
		Normalizations: []string{
			"The recorder replaces the temporary filesystem root with /work and substitutes RFC 3849/5737 documentation addresses for public interface addresses, including URL-encoded magnet hints.",
			"Comparison fingerprints normalize repository IDs, packed links, magnets, host:port addresses, object hashes, ports, PIDs, versions, uptime, transfer counters, the per-torrent observability counters (mounted count, piece progress, peers, and transfer totals whose chunk archive length varies by a byte between runs), and the scheduler-dependent foreground/daemon upload report set. Adjacent samples of the same transfer collapse only after byte/peer counters normalize; phase and artifact/source labels still compare. Stdout and stderr are compared exactly after those normalizations; only their redundant, nondeterministically interleaved display merge is excluded. Rendered excerpts retain every captured line; the disclosed public-address substitutions are the only address redaction.",
			"The consumer clone consumes the exact beacon captured from publisher-publish; no locator is handwritten.",
			"The named fork remote consumes the distinct beacon captured from consumer-fork-publish; the upstream origin remains unchanged.",
		},
		Events: r.events,
	}
	for i := range recording.Events {
		recording.Events[i].Fingerprint = terminalFingerprint(recording.Events[i])
	}
	if err := validateTerminalRecording(recording); err != nil {
		return TerminalRecording{}, err
	}
	return recording, nil
}

func (r *terminalRecorder) recordInitialWorkflow() error {
	if err := r.recordFirstPublication(); err != nil {
		return err
	}
	publish, err := r.servePublish(r.pubEnv, CapturePrivateDHT, "publisher-publish", "Publish sequence 1 and print its beacon", "publisher", r.publisher)
	if err != nil {
		return err
	}
	r.beacon = capturedLine(publish.output.String(), "beacon ")
	if !strings.HasPrefix(r.beacon, "got1") {
		return fmt.Errorf("publication did not print its stable repository beacon:\n%s", publish.output.String())
	}
	r.checkout = filepath.Join(r.consumer, filepath.Base(r.publisher))
	if err := runTerminalSteps(
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-clone", "Clone with the stable beacon and an inferred destination", "consumer root", r.consumer, 0, r.got(), "clone", r.beacon)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-remote", "Inspect the follow origin", "consumer", r.checkout, 0, r.got(), "remote")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-pull", "Pull in the inferred current checkout", "consumer", r.checkout, 0, r.got(), "pull")
		},
	); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(r.checkout, "README.md")); err != nil {
		return fmt.Errorf("inferred consumer checkout: %w", err)
	}
	// A foreground publisher needs its upload reports settled before interruption.
	// A daemon-backed publication has already exited and needs no such wait.
	if !publish.finished {
		if err := publish.waitForUploadReports(3*time.Second, 90*time.Second); err != nil {
			return err
		}
	}
	if err := publish.stop(backgroundExitStatus()); err != nil {
		return err
	}
	if err := r.handoffToDaemonAndCloneByID(); err != nil {
		return err
	}
	outside, err := r.servePublish(r.pubEnv, CapturePrivateDHT, "publisher-publish-outside", "Publish from outside the checkout with --repo", "work root", r.root, "--repo", r.publisher)
	if err != nil {
		return err
	}
	return outside.stop(backgroundExitStatus())
}

func (r *terminalRecorder) recordFirstPublication() error {
	if err := runTerminalSteps(
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-version", "Print the got version", "publisher", r.publisher, 0, r.got(), "version")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-init", "Initialise a new repository", "publisher", r.publisher, 0, r.got(), "init")
		},
		func() error {
			return os.WriteFile(filepath.Join(r.publisher, "README.md"), []byte("# published with got\n"), 0o644)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-add", "Stage the first file", "publisher", r.publisher, 0, r.got(), "add", "README.md")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-commit", "Commit with global Git identity", "publisher", r.publisher, 0, r.got(), "commit", "-m", "first commit")
		},
	); err != nil {
		return err
	}
	nested := filepath.Join(r.publisher, "docs", "guide")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		return err
	}
	return r.run(r.pubEnv, CapturePrivateDHT, "publisher-status-nested", "Discover the repository from a nested directory", "publisher/docs/guide", nested, 0, r.got(), "status")
}

func (r *terminalRecorder) handoffToDaemonAndCloneByID() error {
	return runTerminalSteps(
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-daemon-status", "Inspect daemon seeding after foreground handoff", "publisher", r.publisher, 0, r.got(), "daemon", "status")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-daemon-statistics", "Inspect verified consumer transfer totals", "consumer", r.checkout, 0, r.got(), "daemon", "statistics")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-cache-info", "Inspect the verified cache", "consumer", r.checkout, 0, r.got(), "cache", "info")
		},
		func() error {
			// bugs.md item 12: the general consumption example must show the
			// repository-ID clone working after the publisher CLI handed
			// seeding to the daemon — no beacon, no explicit peer hint.
			if err := r.waitForAnnounces(r.pubEnv); err != nil {
				return err
			}
			byID := filepath.Join(r.root, "consumer-by-id")
			if err := os.MkdirAll(byID, 0o755); err != nil {
				return err
			}
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-clone-id", "Clone by beacon alone after the daemon handoff", "consumer root", byID, 0, r.got(), "clone", r.beacon)
		},
	)
}

// servePublish records either a returning daemon-backed publish or a running
// foreground publish, according to the lifecycle the real command selects.
func (r *terminalRecorder) servePublish(env []string, capture, id, title, cwdLabel, cwd string, extra ...string) (*recordedProcess, error) {
	publish, err := r.start(env, capture, id, title, cwdLabel, cwd, r.got(), append([]string{"publish"}, extra...)...)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		output := publish.output.String()
		if strings.Contains(output, "daemon is seeding repository; publish complete") {
			return publish, publish.finish(0, false)
		}
		if strings.Contains(output, "serving; press ctrl-c to stop") {
			return publish, nil
		}
		select {
		case err := <-publish.done:
			return nil, fmt.Errorf("publish exited before its lifecycle was clear: %v\n%s", err, output)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("publish never reported its lifecycle\n%s", publish.output.String())
}

func (r *terminalRecorder) recordPushAndDivergence() error {
	pointer := filepath.Join(r.publisher, ".git", "got", "pointer.json")
	if err := runTerminalSteps(
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-second-clone", "Create an authorized second publisher checkout", "work root", r.root, 0, r.got(), "clone", "--pointer", pointer, r.author)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-configure-push", "Configure the publisher push remote", "second publisher", r.author, 0, "git", "remote", "set-url", "origin", "got::"+pointer)
		},
		func() error {
			return os.WriteFile(filepath.Join(r.author, "pushed.txt"), []byte("published through got push\n"), 0o644)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-add-push", "Stage a publisher update", "second publisher", r.author, 0, r.got(), "add", "pushed.txt")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-commit-push", "Commit the publisher update", "second publisher", r.author, 0, r.got(), "commit", "-m", "pushed commit")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-push", "Push through the authenticated publisher daemon", "second publisher", r.author, 0, r.got(), "push", "origin", "main")
		},
		func() error {
			return os.WriteFile(filepath.Join(r.author, "outside.txt"), []byte("published from outside the checkout\n"), 0o644)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-add-outside", "Stage the next update for the outside push", "second publisher", r.author, 0, r.got(), "add", "outside.txt")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-commit-outside", "Commit the outside-checkout update", "second publisher", r.author, 0, r.got(), "commit", "-m", "outside commit")
		},
		func() error {
			// got push has no repository flag: the outside-repository form
			// changes directory in a subshell (bugs.md item 12 point 4).
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-push-outside", "Push from outside the checkout in a subshell", "work root", r.root, 0, "sh", "-c", "(cd "+r.author+" && got push origin main)")
		},
		func() error {
			// Harness synchronization, not a recorded step: the pushed sequence
			// must be announced through the private DHT before the consumer's
			// plain pull starts its discovery round.
			return r.waitForAnnounces(r.pubEnv)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-pull-update", "Pull the newest sequence through discovery", "consumer", r.checkout, 0, r.got(), "pull")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-pull-outside", "Pull from outside the checkout with --repo", "work root", r.root, 0, r.got(), "pull", "--repo", r.checkout)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-config-name", "Set a consumer-local commit name", "consumer", r.checkout, 0, "git", "config", "user.name", "Documentation Consumer")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-config-email", "Set a consumer-local commit email", "consumer", r.checkout, 0, "git", "config", "user.email", "consumer@example.com")
		},
	); err != nil {
		return err
	}
	return r.recordDivergenceAndRecovery(pointer)
}

func (r *terminalRecorder) recordDivergenceAndRecovery(pointer string) error {
	if err := runTerminalSteps(
		func() error {
			return os.WriteFile(filepath.Join(r.checkout, "local-note.txt"), []byte("consumer local change\n"), 0o644)
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-add-local", "Stage a consumer-local commit", "consumer", r.checkout, 0, r.got(), "add", "local-note.txt")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-commit-local", "Commit consumer-local work", "consumer", r.checkout, 0, r.got(), "commit", "-m", "consumer note")
		},
		func() error {
			return os.WriteFile(filepath.Join(r.author, "pushed-again.txt"), []byte("a second publisher update\n"), 0o644)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-add-second", "Stage another publisher update", "second publisher", r.author, 0, r.got(), "add", "pushed-again.txt")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-commit-second", "Commit another publisher update", "second publisher", r.author, 0, r.got(), "commit", "-m", "second pushed commit")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "publisher-push-second", "Publish the newest sequence by authenticated push", "second publisher", r.author, 0, r.got(), "push", "origin", "main")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-diverged", "Expect a diverged pull to preserve local work", "consumer", r.checkout, 1, r.got(), "pull")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-rebase", "Replay the local commit onto the publisher tip", "consumer", r.checkout, 0, r.got(), "rebase")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-read-only", "Expect an anonymous publisher write to fail", "consumer", r.checkout, 128, "git", "push", "got::"+pointer, "main")
		},
		func() error {
			return r.run(r.conEnv, CapturePrivateDHT, "consumer-fsck", "Verify the rebased Git repository", "consumer", r.checkout, 0, "git", "fsck", "--strict", "--no-dangling", "--no-progress")
		},
	); err != nil {
		return err
	}
	if output := r.eventOutput("consumer-read-only"); !strings.Contains(output, "read-only") && !strings.Contains(output, "needs a running daemon") {
		return fmt.Errorf("anonymous push did not explain the keyed-write boundary:\n%s", output)
	}
	seed, err := r.start(r.conEnv, CapturePrivateDHT, "consumer-seed", "Seed the verified cache explicitly", "consumer", r.checkout, r.got(), "seed")
	if err != nil {
		return err
	}
	if err := seed.waitFor("serving; press ctrl-c to stop"); err != nil {
		return err
	}
	if err := seed.stop(backgroundExitStatus()); err != nil {
		return err
	}
	if err := r.run(r.pubEnv, CapturePrivateDHT, "publisher-daemon-stop", "Stop publisher daemon seeding deliberately", "publisher", r.publisher, 0, r.got(), "daemon", "stop"); err != nil {
		return err
	}
	serve, err := r.start(r.pubEnv, CapturePrivateDHT, "publisher-serve", "Recover recorded publications with got serve", "publisher", r.publisher, r.got(), "serve")
	if err != nil {
		return err
	}
	if err := serve.waitFor("serving; press ctrl-c to stop"); err != nil {
		return err
	}
	return serve.stop(backgroundExitStatus())
}

// recordLocalVariants captures the deterministic loopback/offline executions
// the Local/test variant sections present. Every argv carries the explicit
// flags that confine it to loopback; the labels say so on the page.
func (r *terminalRecorder) recordLocalVariants() error {
	localPublisher := filepath.Join(r.root, "local-publisher")
	localConsumer := filepath.Join(r.root, "local-consumer-root")
	for _, directory := range []string{localPublisher, localConsumer} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}
	if err := runTerminalSteps(
		func() error {
			return r.run(r.localEnv, CaptureLoopback, "local-publisher-init", "Initialise the local-variant repository", "local publisher", localPublisher, 0, r.got(), "init")
		},
		func() error {
			return os.WriteFile(filepath.Join(localPublisher, "README.md"), []byte("# local variant\n"), 0o644)
		},
		func() error {
			return r.run(r.localEnv, CaptureLoopback, "local-publisher-add", "Stage the local-variant file", "local publisher", localPublisher, 0, r.got(), "add", "README.md")
		},
		func() error {
			return r.run(r.localEnv, CaptureLoopback, "local-publisher-commit", "Commit the local-variant file", "local publisher", localPublisher, 0, r.got(), "commit", "-m", "local variant commit")
		},
	); err != nil {
		return err
	}
	publish, err := r.servePublish(r.localEnv, CaptureLoopback, "local-publisher-publish", "Publish confined to loopback with discovery off", "local publisher", localPublisher,
		"--listen", "127.0.0.1:0", "--offline", "--no-tracker", "--no-daemon")
	if err != nil {
		return err
	}
	// Offline mode cannot resolve a bare repository key through the DHT, so
	// this variant deliberately uses the printed immutable packed locator.
	packed := capturedLine(publish.output.String(), "packed ")
	beacon := capturedLine(publish.output.String(), "beacon ")
	peer := capturedLoopbackPeer(publish.output.String())
	if !strings.HasPrefix(packed, "gotp1:") || !strings.HasPrefix(beacon, "got1") || peer == "" {
		return fmt.Errorf("local publication did not produce a packed locator, beacon, and loopback peer:\n%s", publish.output.String())
	}
	localCheckout := filepath.Join(localConsumer, filepath.Base(localPublisher))
	if err := runTerminalSteps(
		func() error {
			return r.run(r.localEnv, CaptureLoopback, "local-consumer-clone", "Clone offline with an explicit loopback peer hint", "local consumer root", localConsumer, 0, r.got(), "clone", "--offline", "--no-tracker", "--peer", peer, packed)
		},
		func() error {
			return r.run(r.localEnv, CaptureLoopback, "local-consumer-pull", "Pull offline through explicit pointer and peer hints", "local consumer", localCheckout, 0, r.got(), "pull", "--pointer", filepath.Join(localPublisher, ".git", "got", "pointer.json"), "--peer", peer, "--offline", "--no-tracker")
		},
	); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(localCheckout, "README.md")); err != nil {
		return fmt.Errorf("local consumer checkout: %w", err)
	}
	return publish.stop(backgroundExitStatus())
}

func (r *terminalRecorder) recordExistingGitWorkflow() error {
	pointer := filepath.Join(r.existing, ".git", "got", "pointer.json")
	if err := runTerminalSteps(
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "existing-git-create", "Create a practice checkout with canonical Git", "work root", r.root, 0, "git", "init", "-b", "trunk", "existing")
		},
		func() error {
			return os.WriteFile(filepath.Join(r.existing, "README.md"), []byte("# existing Git repository\n"), 0o644)
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "existing-git-add", "Stage with canonical Git", "existing Git publisher", r.existing, 0, "git", "add", "README.md")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "existing-git-commit", "Commit with canonical Git", "existing Git publisher", r.existing, 0, "git", "commit", "-m", "initial Git commit")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "existing-git-init", "Add got to the existing Git checkout", "existing Git publisher", r.existing, 0, r.got(), "init")
		},
		func() error {
			return r.run(r.pubEnv, CapturePrivateDHT, "existing-git-init-again", "Repeat additive got initialisation", "existing Git publisher", r.existing, 0, r.got(), "init")
		},
	); err != nil {
		return err
	}
	publish, err := r.servePublish(r.pubEnv, CapturePrivateDHT, "existing-git-publish", "Publish the existing Git repository", "existing Git publisher", r.existing)
	if err != nil {
		return err
	}
	consumer := filepath.Join(r.root, "existing-consumer")
	if err := r.run(r.conEnv, CapturePrivateDHT, "existing-git-clone", "Clone the publication with canonical Git", "work root", r.root, 0, "git", "clone", "got::"+pointer, consumer); err != nil {
		return err
	}
	if err := publish.stop(backgroundExitStatus()); err != nil {
		return err
	}
	if err := r.run(r.conEnv, CapturePrivateDHT, "existing-git-fsck", "Verify the canonical Git clone", "existing Git consumer", consumer, 0, "git", "fsck", "--strict", "--no-dangling", "--no-progress"); err != nil {
		return err
	}
	outside, err := r.servePublish(r.pubEnv, CapturePrivateDHT, "existing-git-publish-outside", "Publish the existing Git checkout from outside with --repo", "work root", r.root, "--repo", r.existing)
	if err != nil {
		return err
	}
	return outside.stop(backgroundExitStatus())
}

// recordRelayWorkflow executes what a publisher that cannot accept inbound
// connections does: the optional got-relay addon runs on a reachable host,
// and the publisher names it with --relay so peer sessions arrive over the
// publisher's own outbound connection. The consumer command is the same one
// the direct publication uses, because a relay is a route rather than another
// kind of publication. The relay listens on loopback during the recording:
// a checked-in run must not depend on a third-party host, and the loopback
// endpoint it prints is what the publish line carries.
func (r *terminalRecorder) recordRelayWorkflow() error {
	server, endpoint, err := r.startRelayService()
	if err != nil {
		return err
	}
	// A daemon started before the relay was configured keeps its old settings,
	// and got refuses to change the relay under a running daemon. The publisher
	// behind a relay therefore has its own cache and daemon state: the daemon
	// that seeds it starts with the relay already named.
	publisherEnv := r.recordingEnvironment("relay-cache", "relay-state")
	keyFile := relayKeyFile(r.root)
	publish, err := r.servePublish(publisherEnv, CapturePrivateDHT, "relay-publish",
		"Publish through the relay", "publisher behind a relay", r.publisher,
		"--relay", endpoint, "--relay-key-file", keyFile)
	if err != nil {
		return err
	}
	if err := settlePublisher(publish); err != nil {
		return err
	}
	if err := r.recordRelayRegistration(publisherEnv); err != nil {
		return err
	}
	beacon := capturedLine(publish.output.String(), "beacon ")
	if beacon != r.beacon {
		return fmt.Errorf("relay publication printed beacon %q, want the recorded %q", beacon, r.beacon)
	}
	if err := r.cloneRelayPublication(beacon); err != nil {
		return err
	}
	return server.stop(backgroundExitStatus())
}

func relayKeyFile(root string) string { return filepath.Join(root, "relay", "publisher.key") }

// startRelayService creates the publisher key and runs the relay the publisher
// dials out to, returning the running service and the endpoint it printed.
func (r *terminalRecorder) startRelayService() (*recordedProcess, string, error) {
	relay := filepath.Join(r.root, "relay")
	if err := os.MkdirAll(relay, 0o755); err != nil {
		return nil, "", err
	}
	keyFile := relayKeyFile(r.root)
	if err := r.run(r.pubEnv, CapturePrivateDHT, "relay-keygen",
		"Create the key that authorises one publisher", "relay host", relay, 0, r.relay(), "-keygen", keyFile); err != nil {
		return nil, "", err
	}
	server, err := r.start(r.pubEnv, CapturePrivateDHT, "relay-serve",
		"Run the relay service the publisher dials out to", "relay host", relay, r.relay(), "-foreground", "-listen", "127.0.0.1:0", "-key-file", keyFile)
	if err != nil {
		return nil, "", err
	}
	if err := server.waitFor("listening on "); err != nil {
		return nil, "", err
	}
	endpoint := capturedLine(server.output.String(), "listening on ")
	if endpoint == "" {
		return nil, "", fmt.Errorf("relay service printed no listen address:\n%s", server.output.String())
	}
	return server, endpoint, nil
}

// recordRelayRegistration records what the daemon reports about the relay, and
// fails the recording if the publication never registered with it.
func (r *terminalRecorder) recordRelayRegistration(env []string) error {
	if err := r.run(env, CapturePrivateDHT, "relay-daemon-status",
		"Show the relay the daemon reports it registered with", "publisher behind a relay", r.publisher, 0, r.got(), "daemon", "status"); err != nil {
		return err
	}
	status, _ := TerminalRecording{Events: r.events}.Event("relay-daemon-status")
	if !strings.Contains(status.Stdout, "connected true") {
		return fmt.Errorf("the publication did not register with the relay:\n%s", status.Stdout)
	}
	return nil
}

// cloneRelayPublication clones the relay publication with the ordinary consumer
// command, from a consumer that has never cloned this beacon.
func (r *terminalRecorder) cloneRelayPublication(beacon string) error {
	cloneDir := filepath.Join(r.root, "relay-consumer-root")
	if err := os.MkdirAll(cloneDir, 0o755); err != nil {
		return err
	}
	cloneEnv := r.recordingEnvironment("relay-consumer-cache", "relay-consumer-state")
	return r.run(cloneEnv, CapturePrivateDHT, "relay-consumer-clone",
		"Clone the relay publication with the same beacon", "relay consumer root", cloneDir, 0, r.got(), "clone", beacon)
}

// settlePublisher lets a foreground publisher finish its upload reports and
// stops it. A publication that already handed off to the daemon has nothing to
// settle.
func settlePublisher(publish *recordedProcess) error {
	if publish.finished {
		return nil
	}
	if err := publish.waitForUploadReports(3*time.Second, 90*time.Second); err != nil {
		return err
	}
	return publish.stop(backgroundExitStatus())
}

func runTerminalSteps(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func capturedLine(output, prefix string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func capturedLoopbackPeer(status string) string {
	for _, line := range strings.Split(status, "\n") {
		const announced = "seeders ["
		const announcedAt = "swarm: announced at "
		const legacy = "swarm: listening on "
		var body string
		switch {
		case strings.Contains(line, announced):
			body = line[strings.Index(line, announced)+len(announced):]
			if i := strings.Index(body, "]"); i >= 0 {
				body = body[:i]
			}
		case strings.HasPrefix(line, announcedAt):
			body = strings.TrimPrefix(line, announcedAt)
		case strings.HasPrefix(line, legacy):
			body = strings.TrimPrefix(line, legacy)
		default:
			continue
		}
		for _, address := range strings.Split(body, ",") {
			// The current format labels every address with its reach scope:
			// `127.0.0.1:40000 (private)`. The scope suffix is display — the
			// address ends at the closing parenthesis's whitespace.
			address = strings.TrimSpace(address)
			if i := strings.Index(address, " ("); i >= 0 {
				address = address[:i]
			}
			if strings.HasPrefix(address, "127.0.0.1:") {
				return address
			}
		}
	}
	return ""
}

func (r *terminalRecorder) eventOutput(id string) string {
	for _, event := range r.events {
		if event.ID == id {
			return event.Output
		}
	}
	return ""
}

func backgroundExitStatus() int {
	if runtime.GOOS == "windows" {
		return -1
	}
	return 0
}
