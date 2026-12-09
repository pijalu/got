// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// `got push` updates a publication through the daemon's authenticated
// receive-pack (§12.2). With canonical git on PATH the push rides Git's own
// send-pack through the remote helper, exactly like a plain `git push`:
// refspecs, --force, progress. Without git, the built-in engine runs the same
// conversation itself — read the advertisement, compute the missing objects,
// stream a pack, report per-ref results — so a machine with nothing but the
// got binary can still push to a got:: remote.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/helper"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/source"
)

// zeroOID marks a ref creation (and, for the daemon, a deletion).
const pushZeroOID = "0000000000000000000000000000000000000000"

// builtinCapabilities are the client capabilities the built-in push selects:
// per-ref results, and the SHA-1 object format the daemon enforces.
const builtinCapabilities = "report-status object-format=sha1"

func runPush(args []string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return builtinPush(args)
	}
	helperDir, err := helperInstallDir()
	if err != nil {
		return err
	}
	cmd := exec.Command("git", append([]string{"push"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = append(os.Environ(),
		"PATH="+helperDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		logx.Environment(),
	)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git push: %w", err)
	}
	return nil
}

// builtinPush is the gitless push: the built-in engine speaks receive-pack
// directly. It accepts the plain forms — `got push`, `got push origin`,
// `got push origin main`, `got push origin main:other` — plus --force.
func builtinPush(args []string) error {
	fs := newFlagSet("push")
	repoPath := fs.String("repo", ".", "path inside the repository")
	force := fs.Bool("force", false, "allow a non-fast-forward update")
	forceShort := fs.Bool("f", false, "allow a non-fast-forward update")
	var daemonPolicy daemonFlags
	daemonPolicy.register(fs)
	if err := fs.Parse(flagsBeforeArgs(fs, args)); err != nil {
		return err
	}
	settings, err := daemonPolicy.settings()
	if err != nil {
		return err
	}
	rest := fs.Args()
	ctx := context.Background()

	repo, err := gitlocal.Open(*repoPath)
	if err != nil {
		return err
	}
	remotes, err := repo.Remotes()
	if err != nil {
		return err
	}
	_, specs, err := splitRemoteAndSpecs(rest, remotes)
	if err != nil {
		return err
	}
	push, closePush, err := dialBuiltinPush(ctx, remotes, settings, rest)
	if err != nil {
		return err
	}
	defer closePush()
	return runBuiltinPush(ctx, push, *repoPath, specs, *force || *forceShort)
}

// dialBuiltinPush resolves the remote's pointer and opens the receive-pack
// session; the advertisement is read by the run half that plans against it.
func dialBuiltinPush(ctx context.Context, remotes []gitlocal.Remote, settings daemon.Settings, rest []string) (*helper.PushClient, func(), error) {
	remoteName, _, err := splitRemoteAndSpecs(rest, remotes)
	if err != nil {
		return nil, nil, err
	}
	pointerPath, err := gotPointerPath(remotes, remoteName)
	if err != nil {
		return nil, nil, err
	}
	repositoryID, err := helper.RepositoryIDOfPointer(pointerPath)
	if err != nil {
		return nil, nil, err
	}
	push, closePush, err := helper.DialPush(ctx, settings)
	if err != nil {
		return nil, nil, err
	}
	if err := push.ReceivePack(ctx, repositoryID); err != nil {
		closePush()
		return nil, nil, err
	}
	return push, closePush, nil
}

// runBuiltinPush plans the updates against the advertisement and drives the
// pack conversation: an empty plan closes the session as up-to-date, anything
// else streams commands, pack and report.
func runBuiltinPush(ctx context.Context, push *helper.PushClient, repoPath string,
	specs []string, force bool,
) error {
	engine, err := gitengine.Open(ctx)
	if err != nil {
		return err
	}
	local, err := engine.Ops.Open(ctx, repoPath)
	if err != nil {
		return err
	}
	refSet, err := local.PublicRefs(ctx)
	if err != nil {
		return err
	}
	advertised, _, err := push.Advertisement()
	if err != nil {
		return err
	}
	updates, err := planUpdates(ctx, engine, local, refSet, advertised, specs, force)
	if err != nil {
		return err
	}
	if len(updates) == 0 {
		return reportUpToDate(push)
	}
	if err := sendUpdates(push, updates); err != nil {
		return err
	}
	pack, err := missingPack(ctx, engine, local.Root(), advertised, updates)
	if err != nil {
		return err
	}
	if err := push.StreamPack(pack); err != nil {
		return err
	}
	results, err := push.Report()
	if err != nil {
		return err
	}
	return printPushResults(updates, results)
}

// splitRemoteAndSpecs separates the optional remote name from the refspecs:
// the first positional names a remote when one is configured under that name,
// otherwise every positional is a refspec against origin.
func splitRemoteAndSpecs(rest []string, remotes []gitlocal.Remote) (string, []string, error) {
	names := make(map[string]bool, len(remotes))
	for _, remote := range remotes {
		names[remote.Name] = true
	}
	remote := ""
	specs := rest
	if len(rest) > 0 && names[rest[0]] {
		remote = rest[0]
		specs = rest[1:]
	}
	if remote == "" {
		switch {
		case names["origin"]:
			remote = "origin"
		case len(remotes) == 1:
			remote = remotes[0].Name
		default:
			return "", nil, fmt.Errorf("no remote: name one of the configured remotes or add origin")
		}
	}
	return remote, specs, nil
}

// gotPointerPath resolves the remote's URL to the pointer file a push needs:
// the URL is the got:: locator of the repository's own pointer.
func gotPointerPath(remotes []gitlocal.Remote, name string) (string, error) {
	for _, remote := range remotes {
		if remote.Name != name {
			continue
		}
		if len(remote.URLs) == 0 {
			break
		}
		url := remote.URLs[0]
		if !strings.HasPrefix(url, source.Prefix) {
			return "", fmt.Errorf("pushing %s needs a git binary: %s is not a got:: remote", name, url)
		}
		path := strings.TrimPrefix(url, source.Prefix)
		path = strings.TrimPrefix(path, source.FollowPrefix)
		return path, nil
	}
	return "", fmt.Errorf("remote %s is not configured", name)
}

// pushUpdate is one planned ref update.
type pushUpdate struct {
	ref string
	old string
	new string
}

// planUpdates turns the refspecs into receive-pack commands against the
// advertisement: skip up-to-date refs, refuse a non-fast-forward update
// unless --force, create unknown refs from the zero OID.
func planUpdates(ctx context.Context, engine *gitengine.Engine, local gitops.Repo, refSet *gitops.RefSet,
	advertised map[string]string, specs []string, force bool,
) ([]pushUpdate, error) {
	updates := make([]pushUpdate, 0, len(specs))
	seen := make(map[string]string, len(specs))
	for _, spec := range specs {
		update, err := resolveSpec(refSet, spec, advertised)
		if err != nil {
			return nil, err
		}
		if update == nil {
			continue
		}
		if prev, dup := seen[update.ref]; dup {
			if prev != update.new {
				return nil, fmt.Errorf("refspec conflict: %s resolves to both %s and %s", update.ref, prev, update.new)
			}
			continue
		}
		seen[update.ref] = update.new
		if err := checkFastForward(ctx, engine, local.Root(), *update, force); err != nil {
			return nil, err
		}
		updates = append(updates, *update)
	}
	return updates, nil
}

// checkFastForward refuses a non-fast-forward update unless --force allows
// it; a create and an already-up-to-date ref pass through.
func checkFastForward(ctx context.Context, engine *gitengine.Engine, root string, update pushUpdate, force bool) error {
	if update.old == pushZeroOID || update.old == update.new || force {
		return nil
	}
	ff, err := engine.Ops.IsAncestor(ctx, root, update.old, update.new)
	if err != nil {
		return fmt.Errorf("check fast-forward for %s: %w", update.ref, err)
	}
	if !ff {
		return fmt.Errorf("non-fast-forward update to %s: the remote ref is not an ancestor of %s; use --force",
			update.ref, update.new)
	}
	return nil
}

// resolveSpec resolves one refspec into a receive-pack command, or nil when
// the ref is already up to date. The local side accepts a full ref name, a
// branch or tag name, or HEAD; the remote side defaults to refs/heads/<name>.
func resolveSpec(refSet *gitops.RefSet, spec string, advertised map[string]string) (*pushUpdate, error) {
	left, right, _ := strings.Cut(spec, ":")
	if left == "" {
		return nil, fmt.Errorf("empty refspec %q", spec)
	}
	if right == "" {
		right = left
	}
	oid, headRef, err := resolveLocalRef(refSet, left)
	if err != nil {
		return nil, err
	}
	remoteRef, err := resolveRemoteRef(left, right, headRef)
	if err != nil {
		return nil, err
	}
	old := advertised[remoteRef]
	if old == "" {
		old = pushZeroOID
	}
	if old == oid {
		return nil, nil // up to date
	}
	return &pushUpdate{ref: remoteRef, old: old, new: oid}, nil
}

// resolveLocalRef matches one refspec's local side against the published refs:
// HEAD, an exact ref name, a branch, or a tag.
func resolveLocalRef(refSet *gitops.RefSet, left string) (oid, headRef string, err error) {
	if strings.EqualFold(left, "HEAD") {
		return refSet.OID, refSet.Head, nil
	}
	for _, name := range []string{left, "refs/heads/" + left, "refs/tags/" + left} {
		if oid := refSet.Refs[name]; oid != "" {
			return oid, "", nil
		}
	}
	return "", "", fmt.Errorf("no local ref matches %q", left)
}

// resolveRemoteRef matches one refspec's remote side: a full ref name passes
// through, HEAD keeps its resolved head, a tag keeps the tag namespace, and a
// bare name is a branch.
func resolveRemoteRef(left, right, headRef string) (string, error) {
	if strings.HasPrefix(right, "refs/") {
		return right, nil
	}
	switch {
	case strings.HasPrefix(left, "refs/tags/"):
		return "refs/tags/" + strings.TrimPrefix(right, "refs/tags/"), nil
	case headRef != "":
		return headRef, nil
	case strings.EqualFold(left, "HEAD"):
		return headRef, nil
	default:
		return "refs/heads/" + strings.TrimPrefix(right, "heads/"), nil
	}
}

// reportUpToDate closes a session with nothing to send: the daemon answers
// its OK for zero commands, and the user sees git's familiar line.
func reportUpToDate(push *helper.PushClient) error {
	if err := push.StreamPack(bytes.NewReader(nil)); err != nil {
		return err
	}
	if _, err := push.Report(); err != nil {
		return err
	}
	fmt.Println("Everything up-to-date")
	return nil
}

// sendUpdates writes the command section: capabilities ride the first line,
// the flush ends it.
func sendUpdates(push *helper.PushClient, updates []pushUpdate) error {
	for i, update := range updates {
		caps := ""
		if i == 0 {
			caps = builtinCapabilities
		}
		line := fmt.Sprintf("%s %s %s", update.old, update.new, update.ref)
		if err := push.SendCommand(line, caps); err != nil {
			return err
		}
	}
	return push.FlushCommands()
}

// missingPack computes the self-contained pack a push needs: every object
// reachable from the proposed tips minus everything the daemon already holds
// that resolves locally. A tip the local repository cannot trace (an
// advertised base it never downloaded) contributes nothing, and the pack then
// carries the full history from the proposed tips.
func missingPack(ctx context.Context, engine *gitengine.Engine, root string,
	advertised map[string]string, updates []pushUpdate,
) (io.Reader, error) {
	tips := uniqueOIDs(updates, func(u pushUpdate) string { return u.new })
	wanted, err := engine.Ops.ReachableObjects(ctx, root, tips)
	if err != nil {
		return nil, fmt.Errorf("list local objects: %w", err)
	}
	have, err := reachableBases(ctx, engine, root, updates)
	if err != nil {
		return nil, err
	}
	missing := make([]string, 0, len(wanted))
	for _, oid := range wanted {
		if _, ok := have[oid]; !ok {
			missing = append(missing, oid)
		}
	}
	if len(missing) == 0 {
		// A forced rewind moves a ref without introducing objects, but the
		// receive-pack still expects a pack: send the tip objects, which the
		// daemon's strict checks re-verify.
		missing = tips
	}
	var buf bytes.Buffer
	if err := engine.Ops.PackObjects(ctx, root, &buf, missing); err != nil {
		return nil, fmt.Errorf("pack %d objects: %w", len(missing), err)
	}
	return &buf, nil
}

// reachableBases unions every object the daemon's current refs already
// account for, as far as the local repository can trace them. A base the
// local repository does not hold (it never downloaded that history) resolves
// to nothing: the pack then carries the full wanted set.
func reachableBases(ctx context.Context, engine *gitengine.Engine, root string, updates []pushUpdate) (map[string]struct{}, error) {
	bases := uniqueOIDs(updates, func(u pushUpdate) string { return u.old })
	have := make(map[string]struct{})
	for _, base := range bases {
		if base == pushZeroOID {
			continue
		}
		objs, err := engine.Ops.ReachableObjects(ctx, root, []string{base})
		if err != nil {
			continue // not resolvable locally: no known base history
		}
		for _, oid := range objs {
			have[oid] = struct{}{}
		}
	}
	return have, nil
}

// uniqueOIDs collects the distinct values of one update field.
func uniqueOIDs(updates []pushUpdate, pick func(pushUpdate) string) []string {
	seen := make(map[string]bool, len(updates))
	out := make([]string, 0, len(updates))
	for _, update := range updates {
		oid := pick(update)
		if oid == pushZeroOID || seen[oid] {
			continue
		}
		seen[oid] = true
		out = append(out, oid)
	}
	return out
}

// printPushResults reports the daemon's per-ref reply and fails the push when
// any ref was not updated.
func printPushResults(updates []pushUpdate, results []helper.RefReport) error {
	if len(results) == 0 {
		return fmt.Errorf("receive-pack returned no per-ref report")
	}
	var failures []string
	for _, result := range results {
		if result.OK {
			fmt.Printf("pushed %s\n", result.Ref)
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %s", result.Ref, result.Reason))
	}
	if len(failures) > 0 {
		return fmt.Errorf("push refused: %s", strings.Join(failures, "; "))
	}
	return nil
}
