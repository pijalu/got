// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// `got daemon jobs` is the operator's window into the daemon scheduler
// (docs/archive/plan/daemon.md §9): list, inspect, cancel, and follow daemon work. The
// rendering stays actionable: a non-terminal job names the command that
// follows it, and a failed job repeats the daemon's own cause.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pijalu/got/internal/daemon"
	gotdv1 "github.com/pijalu/got/internal/gotd/v1"
)

// jobsUsage is the one-line reminder both argument errors print.
const jobsUsage = "usage: got daemon jobs list|show ID|cancel ID|watch ID|submit pull LOCATOR|submit publish REPOSITORY\n"

// runDaemonJobs dispatches `got daemon jobs ...` against the daemon.
func runDaemonJobs(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, jobsUsage)
		return errors.New("no jobs command given")
	}
	fs := newFlagSet("daemon jobs")
	remote := registerRemoteClientFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprint(os.Stderr, jobsUsage)
		return errors.New("no jobs command given")
	}
	settings, err := daemon.Resolve(daemon.Options{})
	if err != nil {
		return err
	}
	ctx := context.Background()
	c, err := dialDaemon(ctx, settings, remote)
	if err != nil {
		return fmt.Errorf("connect to daemon (is it running? `got daemon start`): %w", err)
	}
	defer func() { _ = c.Close() }()

	sub := rest[0]
	subArgs := rest[1:]
	switch sub {
	case "list":
		return runDaemonJobsList(ctx, c, subArgs)
	case "show":
		return runDaemonJobsShow(ctx, c, subArgs)
	case "cancel":
		return runDaemonJobsCancel(ctx, c, subArgs)
	case "watch":
		return runDaemonJobsWatch(ctx, c, subArgs)
	case "submit":
		return runDaemonJobsSubmit(ctx, c, subArgs)
	default:
		return fmt.Errorf("unknown jobs command %q (want list, show, cancel, watch, submit)", sub)
	}
}

func runDaemonJobsList(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon jobs list")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reply, err := c.ListJobs(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reply.GetJobs())
	}
	if len(reply.GetJobs()) == 0 {
		fmt.Println("no jobs")
		return nil
	}
	for _, job := range reply.GetJobs() {
		fmt.Printf("%s\t%s%s\n", job.GetJobId(), jobStateWord(job.GetState()), jobMessageSuffix(job))
	}
	return nil
}

func runDaemonJobsShow(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon jobs show")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon jobs show JOB_ID")
	}
	job, err := c.GetJob(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(job)
	}
	fmt.Printf("job %s\n  state:   %s\n  code:    %s\n", job.GetJobId(), jobStateWord(job.GetState()), job.GetCode())
	if job.GetMessage() != "" {
		fmt.Printf("  message: %s\n", job.GetMessage())
	}
	if !daemon.JobIsTerminal(job.GetState()) {
		fmt.Printf("  follow:  got daemon jobs watch %s\n", job.GetJobId())
	}
	if job.GetState() == gotdv1.JobState_JOB_STATE_FAILED {
		return fmt.Errorf("job %s failed: %s", job.GetJobId(), job.GetMessage())
	}
	return nil
}

func runDaemonJobsCancel(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon jobs cancel")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon jobs cancel JOB_ID")
	}
	job, err := c.CancelJob(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	switch job.GetState() {
	case gotdv1.JobState_JOB_STATE_CANCELLED:
		fmt.Printf("cancelled %s (%s)\n", job.GetJobId(), job.GetMessage())
	case gotdv1.JobState_JOB_STATE_DONE:
		fmt.Printf("%s already finished (%s)\n", job.GetJobId(), jobStateWord(job.GetState()))
	default:
		fmt.Printf("%s is %s\n", job.GetJobId(), jobStateWord(job.GetState()))
	}
	return nil
}

// runDaemonJobsSubmit asks the daemon to do the work rather than describing it:
// `pull LOCATOR` resolves, fetches, verifies, and retains one publication for
// seeding on the daemon's own host, and `publish REPOSITORY` stages and resumes
// publication of a repository already registered there. Over a remote endpoint
// both need an administrator credential (default-deny remote policy); this is
// how an administrator on another machine makes a seedbox daemon seed without a
// checkout of its own, and it is the only CLI path to a remote Pull or Publish job.
func runDaemonJobsSubmit(ctx context.Context, c *daemon.Client, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: got daemon jobs submit pull LOCATOR | publish REPOSITORY")
	}
	kind, rest := args[0], args[1:]
	fs := newFlagSet("daemon jobs submit")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	// The kind is already peeled off, so `submit pull --json LOCATOR` and
	// `submit pull LOCATOR --json` have to mean the same thing.
	if err := fs.Parse(flagsBeforeArgs(fs, rest)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: got daemon jobs submit %s TARGET", kind)
	}
	reply, err := submitDaemonJob(ctx, c, kind, fs.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reply)
	}
	fmt.Printf("submitted %s job %s (%s)\n", kind, reply.GetJobId(), jobStateWord(reply.GetState()))
	if !daemon.JobIsTerminal(reply.GetState()) {
		fmt.Printf("  follow: got daemon jobs watch %s\n", reply.GetJobId())
	}
	return nil
}

// submitDaemonJob maps the two submit kinds onto the daemon RPCs. pointerOut
// stays empty for publish: regenerating a pointer belongs to `got publish` in
// the publisher's checkout, never to a job submitted from elsewhere.
func submitDaemonJob(ctx context.Context, c *daemon.Client, kind, target string) (*gotdv1.JobReply, error) {
	switch kind {
	case "pull":
		return c.Pull(ctx, target)
	case "publish":
		return c.Publish(ctx, target, "")
	default:
		return nil, fmt.Errorf("unknown submit kind %q (want pull, publish)", kind)
	}
}

func runDaemonJobsWatch(ctx context.Context, c *daemon.Client, args []string) error {
	fs := newFlagSet("daemon jobs watch")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: got daemon jobs watch JOB_ID")
	}
	stream, err := c.WatchJob(ctx, fs.Arg(0), 0)
	if err != nil {
		return err
	}
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Println(jobEventLine(ev))
		if daemon.JobIsTerminal(ev.GetState()) {
			// The stream ends right after the terminal event; draining it
			// keeps the connection clean for the server's EOF.
			if _, err := stream.Recv(); err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			return nil
		}
	}
}

// jobEventLine renders one progress event as one actionable line.
func jobEventLine(ev *gotdv1.JobEvent) string {
	line := fmt.Sprintf("[%d] %s", ev.GetSequence(), jobStateWord(ev.GetState()))
	if ev.GetPhase() != "" {
		line += ": " + ev.GetPhase()
	}
	if ev.GetTotalBytes() > 0 {
		line += fmt.Sprintf(" (%s/%s)", humanBytes(ev.GetVerifiedBytes()), humanBytes(ev.GetTotalBytes()))
	}
	if ev.GetPeerCount() > 0 {
		line += fmt.Sprintf(", %d peer(s)", ev.GetPeerCount())
	}
	if ev.GetMessage() != "" {
		line += " — " + ev.GetMessage()
	}
	return line
}

// jobMessageSuffix renders the failure/cancellation cause for list output.
func jobMessageSuffix(job *gotdv1.JobReply) string {
	if job.GetMessage() == "" {
		return ""
	}
	return " — " + job.GetMessage()
}

// jobStateWord renders a JobState as the short word the CLI prints.
func jobStateWord(state gotdv1.JobState) string {
	switch state {
	case gotdv1.JobState_JOB_STATE_QUEUED:
		return "queued"
	case gotdv1.JobState_JOB_STATE_RESOLVING:
		return "resolving"
	case gotdv1.JobState_JOB_STATE_DOWNLOADING:
		return "downloading"
	case gotdv1.JobState_JOB_STATE_VERIFYING:
		return "verifying"
	case gotdv1.JobState_JOB_STATE_MATERIALIZING:
		return "materializing"
	case gotdv1.JobState_JOB_STATE_DONE:
		return "done"
	case gotdv1.JobState_JOB_STATE_FAILED:
		return "failed"
	case gotdv1.JobState_JOB_STATE_CANCELLED:
		return "cancelled"
	default:
		return "unknown"
	}
}

// humanBytes renders a byte count the way status output does.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
