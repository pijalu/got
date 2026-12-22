// Copyright (C) 2026 Pierre Poissenger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/testtracker"
)

// The recorder executes the documented workflows with real got and Git
// binaries. The general workflow uses the public-capable default argv — no
// --listen, --offline, or --no-tracker flags — while discovery and announces
// run against an in-process private DHT bootstrap node and a private HTTP
// tracker. Those substitutions are test-only stand-ins for the public routers
// and tracker lists; they are disclosed in the recording metadata, and every
// event recorded against them is labeled CapturePrivateDHT. A private-DHT
// capture is not a public-Internet capture (bugs.md item 12). The loopback
// local/test variants run in a second, fully offline configuration and are
// labeled CaptureLoopback.
type terminalRecorder struct {
	root      string
	bin       string
	home      string
	global    string
	publisher string
	author    string
	consumer  string
	checkout  string
	existing  string
	pubEnv    []string
	conEnv    []string
	localEnv  []string
	events    []TerminalEvent
	running   map[*recordedProcess]bool
	beacon    string

	dhtNode    *dhtx.Node
	tracker    *testtracker.Recorder
	trackerURL string
	trackerCtx context.CancelFunc

	mu              sync.Mutex
	daemonStateDirs map[string]bool
	cleanupOnce     sync.Once
	cleanupErr      error
	netCloseOnce    sync.Once
}

type terminalBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *terminalBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *terminalBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

type recordedProcess struct {
	recorder *terminalRecorder
	command  *exec.Cmd
	event    TerminalEvent
	stdout   *terminalBuffer
	stderr   *terminalBuffer
	output   *terminalBuffer
	done     chan error
	index    int
	finished bool
}

func newTerminalRecorder(workDir, binDir string) (*terminalRecorder, error) {
	root, err := filepath.Abs(workDir)
	if err != nil {
		return nil, err
	}
	bin, err := filepath.Abs(binDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	if len(entries) != 0 {
		return nil, fmt.Errorf("terminal recording work directory %s is not empty", root)
	}
	r := &terminalRecorder{
		root: root, bin: bin, home: filepath.Join(root, "home"), global: filepath.Join(root, "gitconfig"),
		publisher: filepath.Join(root, "publisher"), author: filepath.Join(root, "publisher-checkout"),
		consumer: filepath.Join(root, "consumer-root"), existing: filepath.Join(root, "existing"),
		running: make(map[*recordedProcess]bool), daemonStateDirs: make(map[string]bool),
	}
	for _, directory := range []string{r.home, r.publisher, r.consumer, r.existing} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return nil, err
		}
	}
	config := "[user]\n\tname = Documentation Publisher\n\temail = publisher@example.com\n"
	if err := os.WriteFile(r.global, []byte(config), 0o600); err != nil {
		return nil, err
	}
	if err := r.startPrivateNetwork(); err != nil {
		return nil, err
	}
	r.pubEnv = r.recordingEnvironment("publisher-cache", "publisher-state")
	r.conEnv = r.recordingEnvironment("consumer-cache", "consumer-state")
	r.localEnv = r.localLoopbackEnvironment("local")
	return r, nil
}

// startPrivateNetwork brings up the disclosed substitutions: one private DHT
// bootstrap node that answers lookups for both recorded roles, and one private
// HTTP tracker that answers their announces. Neither is reachable beyond this
// host, which is exactly why every capture made against them is labeled.
func (r *terminalRecorder) startPrivateNetwork() error {
	ctx, cancel := context.WithCancel(context.Background())
	recorder, err := testtracker.NewRecorder()
	if err != nil {
		cancel()
		return fmt.Errorf("private tracker: %w", err)
	}
	announce := recorder.URL()
	go func() {
		<-ctx.Done()
		recorder.Close()
	}()
	// The private DHT bootstrap node answers on a routable host address (the
	// same choice the e2e handoff suite makes): a node bound to loopback can
	// only exchange datagrams that carry a loopback source, which no other
	// node answers, so discovery would look enabled and silently find nobody.
	host := primaryRoutableHost()
	if host == "" {
		host = "127.0.0.1"
	}
	node, err := dhtx.New(dhtx.Config{ListenAddr: net.JoinHostPort(host, "0")})
	if err != nil {
		cancel()
		return fmt.Errorf("private dht bootstrap node: %w", err)
	}
	r.dhtNode = node
	r.tracker = recorder
	r.trackerURL = announce
	r.trackerCtx = cancel
	return nil
}

func (r *terminalRecorder) closePrivateNetwork() {
	r.netCloseOnce.Do(func() {
		if r.trackerCtx != nil {
			r.trackerCtx()
		}
		if r.dhtNode != nil {
			_ = r.dhtNode.Close()
		}
	})
}

// disclosedEnvironment is the environment disclosure recorded alongside the
// captures: the substitution variables every recorded command ran with. Paths
// are normalized to /work; the loopback addresses are the substitutions
// themselves.
func (r *terminalRecorder) disclosedEnvironment() []string {
	return []string{
		"GOT_DHT_BOOTSTRAP=" + r.normalizePaths(r.dhtNode.Addr()),
		"GOT_TRACKERS=" + r.trackerURL,
		"GOT_FETCH_TIMEOUT=120s",
		"GOT_CACHE=/work/<role>-cache",
		"GOT_DAEMON_STATE_DIR=/work/<role>-state",
	}
}

func (r *terminalRecorder) recordingEnvironment(cache, state string) []string {
	env := baseRecordingEnvironment(r.bin, r.global, r.home)
	return append(env,
		// Disclosed substitution: discovery and announces target the private
		// bootstrap node and tracker, never the public routers or trackers.
		"GOT_DHT_BOOTSTRAP="+r.dhtNode.Addr(),
		"GOT_TRACKERS="+r.trackerURL,
		"GOT_FETCH_TIMEOUT=120s",
		"GOT_CACHE="+filepath.Join(r.root, cache),
		"GOT_DAEMON_STATE_DIR="+filepath.Join(r.root, state),
	)
}

func (r *terminalRecorder) localLoopbackEnvironment(prefix string) []string {
	env := baseRecordingEnvironment(r.bin, r.global, r.home)
	return append(env,
		// The local/test variant: loopback-only listener, discovery off,
		// trackers off, separate caches and daemon state from the general
		// captures. Every argv recorded against this environment carries the
		// explicit flags that confine it.
		"GOT_DHT=off", "GOT_NO_TRACKER=1", "GOT_DAEMON_PROFILE=loopback",
		"GOT_FETCH_TIMEOUT=90s",
		"GOT_CACHE="+filepath.Join(r.root, prefix+"-cache"),
		"GOT_DAEMON_STATE_DIR="+filepath.Join(r.root, prefix+"-state"),
	)
}

// baseRecordingEnvironment drops the host's identity and got configuration so
// every recorded command starts from the documented defaults.
func baseRecordingEnvironment(bin, global, home string) []string {
	drop := []string{"GIT_AUTHOR_NAME=", "GIT_AUTHOR_EMAIL=", "GIT_COMMITTER_NAME=", "GIT_COMMITTER_EMAIL=", "GIT_CONFIG_GLOBAL=", "GIT_CONFIG_SYSTEM=", "HOME=", "GOT_CACHE=", "GOT_DAEMON_STATE_DIR=", "GOT_NO_GIT=", "GOT_DHT=", "GOT_DHT_BOOTSTRAP=", "GOT_TRACKERS=", "GOT_NO_TRACKER=", "GOT_DAEMON_PROFILE=", "GOT_ADVERTISE=", "GOT_DAEMON_ENDPOINT=", "GOT_DAEMON=", "GOT_NO_DAEMON="}
	var base []string
	for _, entry := range os.Environ() {
		replaced := false
		for _, prefix := range drop {
			replaced = replaced || strings.HasPrefix(entry, prefix)
		}
		if !replaced {
			base = append(base, entry)
		}
	}
	path := bin + string(os.PathListSeparator) + os.Getenv("PATH")
	return append(base,
		"PATH="+path, "HOME="+home, "GIT_CONFIG_GLOBAL="+global, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
	)
}

// primaryRoutableHost reports a non-loopback IPv4 address of this host, the
// way the kernel would source traffic bound for the internet. No packet is
// sent. Empty means the host has no route that names a machine.
func primaryRoutableHost() string {
	conn, err := net.DialTimeout("udp4", "203.0.113.1:9", 2*time.Second)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	udp, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || udp.IP == nil || udp.IP.IsLoopback() || udp.IP.IsUnspecified() {
		return ""
	}
	return udp.IP.String()
}

func (r *terminalRecorder) got() string { return filepath.Join(r.bin, executableName("got")) }

// relay is the optional got-relay addon binary the relay workflow runs. It is
// built beside got, and only that workflow needs it.
func (r *terminalRecorder) relay() string { return filepath.Join(r.bin, executableName("got-relay")) }

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (r *terminalRecorder) run(env []string, capture, id, title, role, directory string, expected int, name string, args ...string) error {
	argv := r.normalizeArgv(append([]string{executableBase(name)}, args...))
	event := TerminalEvent{ID: id, Title: title, Directory: role, Argv: argv, ExpectedStatus: expected, Capture: capture}
	r.trackEnvDaemonState(env)
	command := exec.Command(name, args...)
	command.Dir = directory
	command.Env = env
	var stdout, stderr, output bytes.Buffer
	command.Stdout = io.MultiWriter(&stdout, &output)
	command.Stderr = io.MultiWriter(&stderr, &output)
	err := command.Run()
	event.ExitStatus = command.ProcessState.ExitCode()
	event.Stdout = r.normalizePaths(stdout.String())
	event.Stderr = r.normalizePaths(stderr.String())
	event.Output = r.normalizePaths(output.String())
	r.events = append(r.events, event)
	if event.ExitStatus != expected {
		return fmt.Errorf("%s exited %d, expected %d:\n%s", id, event.ExitStatus, expected, event.Output)
	}
	if err != nil && expected == 0 {
		return fmt.Errorf("%s: %w", id, err)
	}
	return nil
}

func executableBase(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".exe")
}

func (r *terminalRecorder) start(env []string, capture, id, title, role, directory string, name string, args ...string) (*recordedProcess, error) {
	p := &recordedProcess{
		recorder: r,
		event:    TerminalEvent{ID: id, Title: title, Directory: role, Argv: r.normalizeArgv(append([]string{executableBase(name)}, args...)), Capture: capture},
		stdout:   &terminalBuffer{}, stderr: &terminalBuffer{}, output: &terminalBuffer{}, done: make(chan error, 1),
	}
	r.trackEnvDaemonState(env)
	p.command = exec.Command(name, args...)
	p.command.Dir = directory
	p.command.Env = env
	p.command.Stdout = io.MultiWriter(p.stdout, p.output)
	p.command.Stderr = io.MultiWriter(p.stderr, p.output)
	if err := p.command.Start(); err != nil {
		return nil, err
	}
	p.index = len(r.events)
	r.events = append(r.events, TerminalEvent{})
	r.mu.Lock()
	r.running[p] = true
	r.mu.Unlock()
	go func() { p.done <- p.command.Wait() }()
	return p, nil
}

func (p *recordedProcess) waitFor(text string) error {
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(p.output.String(), text) {
			return nil
		}
		select {
		case err := <-p.done:
			return fmt.Errorf("%s exited before printing %q: %v\n%s", p.event.ID, text, err, p.output.String())
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("%s never printed %q\n%s", p.event.ID, text, p.output.String())
}

// waitForUploadReports waits through a quiet period longer than the two-second
// reporting ticker. The foreground publisher and its automatically registered
// daemon may split the artifacts, and the daemon may serve all of them. Clone
// completion proves the transfer; zero or more foreground reports are valid.
func (p *recordedProcess) waitForUploadReports(quiet, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	previous := p.output.String()
	quietSince := time.Now()
	for time.Now().Before(deadline) {
		output := p.output.String()
		if output != previous {
			previous = output
			quietSince = time.Now()
		}
		if time.Since(quietSince) >= quiet {
			return nil
		}
		select {
		case err := <-p.done:
			return fmt.Errorf("%s exited before upload reports settled: %v\n%s", p.event.ID, err, output)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("%s upload reports did not settle\n%s", p.event.ID, previous)
}

func (p *recordedProcess) stop(expected int) error {
	return p.finish(expected, true)
}

// finish records a process exit, interrupting only foreground servers. A
// daemon-backed publish has already promised to return, so its completion line
// must be followed by a bounded natural wait rather than a signal during exit.
func (p *recordedProcess) finish(expected int, interrupt bool) error {
	if p.finished {
		return nil
	}
	if interrupt {
		if runtime.GOOS == "windows" {
			_ = p.command.Process.Kill()
		} else {
			_ = p.command.Process.Signal(os.Interrupt)
		}
	}
	var waitErr error
	timedOut := false
	select {
	case waitErr = <-p.done:
	case <-time.After(30 * time.Second):
		_ = p.command.Process.Kill()
		<-p.done
		timedOut = true
	}
	p.finished = true
	p.recorder.mu.Lock()
	delete(p.recorder.running, p)
	p.recorder.mu.Unlock()
	p.event.ExitStatus = p.command.ProcessState.ExitCode()
	p.event.ExpectedStatus = expected
	p.event.Stdout = p.recorder.normalizePaths(p.stdout.String())
	p.event.Stderr = p.recorder.normalizePaths(p.stderr.String())
	p.event.Output = p.recorder.normalizePaths(p.output.String())
	p.recorder.events[p.index] = p.event
	if timedOut {
		return fmt.Errorf("stop %s timed out", p.event.ID)
	}
	if waitErr != nil && expected == 0 {
		return fmt.Errorf("stop %s: %w\n%s", p.event.ID, waitErr, p.event.Output)
	}
	if p.event.ExitStatus != expected {
		return fmt.Errorf("%s exited %d, expected %d", p.event.ID, p.event.ExitStatus, p.event.ExpectedStatus)
	}
	return nil
}

// announceCount reports how many announces the daemon wants or serves, or -1
// when statistics cannot be read. The recorder uses it as the beat between a
// push and a plain consumer pull: the pushed sequence must be findable through
// the private DHT before the pull's discovery round starts.
func (r *terminalRecorder) announceCount(env []string) int {
	command := exec.Command(r.got(), "daemon", "statistics")
	command.Dir = r.root
	command.Env = env
	output, err := command.Output()
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(output), "\n") {
		const field = "announces "
		i := strings.Index(line, field)
		if i < 0 {
			continue
		}
		number := line[i+len(field):]
		if j := strings.IndexAny(number, " \t"); j >= 0 {
			number = number[:j]
		}
		if n, err := strconv.Atoi(number); err == nil && n > 0 {
			return n
		}
	}
	return -1
}

// waitForAnnounces polls daemon statistics until the daemon reports a nonzero
// announce count. It is harness synchronization, not a recorded step: the
// recorded commands stay exactly the documented public-capable argv.
func (r *terminalRecorder) waitForAnnounces(env []string) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if n := r.announceCount(env); n > 0 {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("daemon never reported a nonzero announce count")
}

func (r *terminalRecorder) normalizeArgv(argv []string) []string {
	normalized := make([]string, len(argv))
	for i, argument := range argv {
		normalized[i] = r.normalizePaths(argument)
	}
	return normalized
}

func (r *terminalRecorder) normalizePaths(text string) string {
	variants := []string{r.root}
	if resolved, err := filepath.EvalSymlinks(r.root); err == nil && resolved != r.root {
		variants = append(variants, resolved)
	}
	if strings.HasPrefix(r.root, "/tmp/") {
		variants = append(variants, "/private"+r.root)
	}
	sort.Slice(variants, func(i, j int) bool { return len(variants[i]) > len(variants[j]) })
	for _, root := range variants {
		text = strings.ReplaceAll(text, root, "/work")
	}
	return filepath.ToSlash(text)
}
