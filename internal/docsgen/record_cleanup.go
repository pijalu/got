// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package docsgen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The recorder starts daemons both explicitly and implicitly (`got init`,
// `got clone`, `got publish` handoff). It must stop every state root under its
// own temporary work root — never the operator's default daemon state root.

func recorderEnvValue(env []string, key string) string {
	prefix := key + "="
	val := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			val = strings.TrimPrefix(entry, prefix)
		}
	}
	return val
}

// daemonStopEnv builds a clean local-stop environment: GOT_DAEMON_ENDPOINT
// would make `got daemon stop` refuse (and GOT_NO_DAEMON / GOT_DAEMON=off
// change policy resolution), so drop them and pin GOT_DAEMON_STATE_DIR last.
func daemonStopEnv(base []string, stateDir string) []string {
	drop := map[string]bool{
		"GOT_DAEMON_ENDPOINT":  true,
		"GOT_DAEMON":           true,
		"GOT_NO_DAEMON":        true,
		"GOT_DAEMON_STATE_DIR": true,
	}
	out := make([]string, 0, len(base)+1)
	for _, entry := range base {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || drop[name] {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "GOT_DAEMON_STATE_DIR="+stateDir)
}

func withinDir(root, child string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func absClean(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func (r *terminalRecorder) ownsDaemonStateDir(stateDir string) bool {
	if stateDir == "" || r.root == "" {
		return false
	}
	rootAbs := absClean(r.root)
	sdAbs := absClean(stateDir)
	if withinDir(rootAbs, sdAbs) {
		return true
	}
	// On macOS /var and /private/var spell the same tree differently.
	rootResolved, rootErr := filepath.EvalSymlinks(rootAbs)
	sdResolved, sdErr := filepath.EvalSymlinks(sdAbs)
	if rootErr == nil && sdErr == nil && withinDir(rootResolved, sdResolved) {
		return true
	}
	return false
}

func (r *terminalRecorder) trackDaemonStateDir(stateDir string) {
	if !r.ownsDaemonStateDir(stateDir) {
		return
	}
	clean := absClean(stateDir)
	r.mu.Lock()
	if r.daemonStateDirs == nil {
		r.daemonStateDirs = make(map[string]bool)
	}
	r.daemonStateDirs[clean] = true
	r.mu.Unlock()
}

func (r *terminalRecorder) trackEnvDaemonState(env []string) {
	if env == nil {
		env = os.Environ()
	}
	r.trackDaemonStateDir(recorderEnvValue(env, "GOT_DAEMON_STATE_DIR"))
}

// cleanup is idempotent and reports any daemon that could not be stopped.
func (r *terminalRecorder) cleanup() error {
	r.cleanupOnce.Do(func() {
		r.cleanupErr = r.runCleanup()
	})
	return r.cleanupErr
}

func (r *terminalRecorder) runCleanup() error {
	r.stopForegroundProcesses()
	var problems []error
	for _, sd := range r.trackedStateDirs() {
		if err := r.stopDaemonStateDir(sd); err != nil {
			problems = append(problems, err)
		}
	}
	// Stop daemons before tearing down the private DHT/tracker they talk to.
	r.closePrivateNetwork()
	return errors.Join(problems...)
}

func (r *terminalRecorder) stopForegroundProcesses() {
	r.mu.Lock()
	procs := make([]*recordedProcess, 0, len(r.running))
	for p := range r.running {
		procs = append(procs, p)
	}
	r.mu.Unlock()
	for _, p := range procs {
		if p.finished || p.command == nil || p.command.Process == nil {
			continue
		}
		if runtime.GOOS == "windows" {
			_ = p.command.Process.Kill()
		} else {
			_ = p.command.Process.Signal(os.Interrupt)
		}
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
			_ = p.command.Process.Kill()
			select {
			case <-p.done:
			case <-time.After(5 * time.Second):
			}
		}
		p.finished = true
		r.mu.Lock()
		delete(r.running, p)
		r.mu.Unlock()
	}
}

func (r *terminalRecorder) trackedStateDirs() []string {
	seen := make(map[string]bool)
	r.mu.Lock()
	for sd := range r.daemonStateDirs {
		seen[sd] = true
	}
	r.mu.Unlock()
	for _, env := range [][]string{r.pubEnv, r.conEnv, r.localEnv} {
		if sd := recorderEnvValue(env, "GOT_DAEMON_STATE_DIR"); sd != "" {
			seen[absClean(sd)] = true
		}
	}
	var dirs []string
	for sd := range seen {
		if r.ownsDaemonStateDir(sd) {
			dirs = append(dirs, sd)
		}
	}
	sort.Strings(dirs)
	return dirs
}

func (r *terminalRecorder) stopDaemonStateDir(sd string) error {
	pid := readDaemonPIDFile(sd)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, r.got(), "daemon", "stop")
	if r.root != "" {
		command.Dir = r.root
	}
	command.Env = daemonStopEnv(os.Environ(), sd)
	out, stopErr := command.CombinedOutput()

	errs := r.ensureDaemonPIDsDead(sd, pid)
	// Also check any PID file that appeared or changed during the drain.
	if after := readDaemonPIDFile(sd); after != pid {
		errs = append(errs, r.ensureDaemonPIDsDead(sd, after)...)
	}
	if len(errs) == 0 && stopErr != nil && pid == 0 && localSocketFileExists(sd) {
		errs = append(errs, fmt.Errorf("daemon stop failed at %s: %w: %s", sd, stopErr, strings.TrimSpace(string(out))))
	}
	return errors.Join(errs...)
}

func (r *terminalRecorder) ensureDaemonPIDsDead(sd string, pid int) []error {
	if pid <= 0 || !daemonProcAlive(pid) {
		return nil
	}
	_ = signalDaemonPIDTerm(pid)
	waitDaemonPIDGone(pid, 3*time.Second)
	if daemonProcAlive(pid) {
		_ = signalDaemonPIDKill(pid)
		waitDaemonPIDGone(pid, 5*time.Second)
	}
	if daemonProcAlive(pid) {
		return []error{fmt.Errorf("daemon pid %d at state dir %s still running after cleanup", pid, sd)}
	}
	return nil
}

func waitDaemonPIDGone(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for daemonProcAlive(pid) {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func readDaemonPIDFile(stateDir string) int {
	data, err := os.ReadFile(filepath.Join(stateDir, "daemon.pid"))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}
