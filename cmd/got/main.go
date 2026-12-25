// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

// Command got publishes Git repositories as signed snapshots distributed over
// torrents, and clones them back through a Git remote helper.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/pijalu/got/internal/daemon"
	"github.com/pijalu/got/internal/dhtx"
	"github.com/pijalu/got/internal/fetch"
	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/gitlocal"
	"github.com/pijalu/got/internal/gitx"
	"github.com/pijalu/got/internal/logx"
	"github.com/pijalu/got/internal/progress"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/source"
	"github.com/pijalu/got/internal/swarm"
	"github.com/pijalu/got/internal/version"
)

const usage = `got - Git Over Torrent

Usage:
  got init    [--repo PATH] [--branch NAME] [--bare] create a repository here if needed
                [--user "Name <email>"]                  and its ML-DSA-87 signing key
  got publish [--repo PATH] [--pointer PATH]      publish a snapshot and seed it
              [--listen ADDR] [--torrent PATH] [--bootstrap NODES] [--no-announce] [--offline]
  got serve   [--repo PATH] [--pointer PATH]      re-seed every recorded publication
              [--listen ADDR] [--torrent PATH] [--bootstrap NODES] [--no-announce] [--offline]
  got seed    [--cache DIR]                       serve and announce everything
              [--listen ADDR] [--bootstrap NODES] [--no-announce] [--offline]
                                                  the cache holds (you become a peer)
  got resolve --pointer PATH [--id BEACON]        verify and print the current snapshot
  got resolve --magnet URI [--id BEACON]          same, resolving a magnet link
  got resolve --packed gotp1:…                    same, from a short shareable link
  got resolve --torrent FILE.torrent              same, from a .torrent file
  got resolve --id got1…                          same, resolving a repository beacon only
  got resolve … [--peer ADDRS]                    dial explicit peers instead of discovering
  got info    BEACON [--timeout 2m]               verify a beacon and report its live swarm:
                                                  seeders/leechers from its tracker, DHT peers,
                                                  plus head, refs and artifacts (BEACON is a
                                                  pointer path, magnet, gotp1 link, .torrent or got1… id)
  got clone   --pointer PATH [--] [DIRECTORY]     clone with Git or the built-in engine
  got clone   --magnet URI [--] [DIRECTORY]       same, from a magnet link
  got clone   gotp1:… [DIRECTORY]                 same, from a short link (paste-friendly)
  got clone   --torrent FILE.torrent [DIRECTORY]  same, from a .torrent file
  got clone   --id got1… [--] [DIRECTORY]         same, from the name alone (DHT)
  got clone   got1… [DIRECTORY]                   same, with the name as the first argument
                                                  DIRECTORY defaults to the signed source directory name
  got pull    [REMOTE] [--repo PATH]              update from origin or one named source beacon
  got pull    [--pointer PATH | --magnet URI | --packed gotp1:… | --torrent FILE | --id got1…]
                                                  update from an explicit locator
  got pull    --follow                            follow the newest publication of the origin
  got push    [REMOTE] [REFSPEC…] [--force]       push through the daemon's receive-pack
                                                  without git, the built-in engine speaks receive-pack itself;
                                                  with git on PATH it rides git push through the helper
  got cache   info | prune [--keep N] [--dry-run] inspect the cache, drop unreferenced packs
  got daemon  start [--foreground]                 seed everything got knows
              stop | status [--json] | statistics [--json]
              repo add/list/show/remove/rescan     manage what the daemon seeds
              jobs list/show/cancel/watch          follow the daemon's work
              remote cert|user                     provision an ML-DSA-87 TLS pair and a Basic credential for a remote endpoint
  got version                                     print the build version

Daemon policy flags (--daemon, --no-daemon, --daemon-endpoint,
--daemon-state-dir) apply to init, clone, pull, publish, serve, and seed:
--no-daemon runs the command directly, without starting or contacting a daemon.

Tracker flags (--tracker, --tracker-list, --no-tracker) apply to resolve, clone,
pull, publish, serve, seed, and daemon start. The default is a daily-refreshed
public trackers_best list with cached and embedded fallbacks.

Diagnostics:
  got -v    COMMAND [ARGS…]                         info: connections, transfers, daemon starts
  got -vv   COMMAND [ARGS…]                         debug: endpoints and lifecycle detail
  got -vvv  COMMAND [ARGS…]                         trace: fine-grained client/protocol detail
  got --verbose --verbose COMMAND [ARGS…]            long flags are cumulative too

Local Git commands (in-process through go-git, no git binary needed):
` + localUsage + `
Help:
  got help                this text
  got help COMMAND        what one command does, its flags and its arguments
  got COMMAND --help      the same, without the help subcommand

Most got workflows need only this binary and your existing Git identity.
Set GOT_NO_GIT=1 to forbid canonical Git subprocesses and force built-in clone/push paths.
Git-backed clone uses git-remote-got when usable, otherwise its built-in clone. Git-backed push needs the helper; built-in push does not:
  got init
  got add . && got commit -m "first commit"
  got branch topic && got checkout topic && got log --oneline && got diff
  got tag -m "release" v1 && got publish
  got clone gotp1:…                                  # use the complete printed packed token
  cd PROJECT                                         # the signed source directory clone prints
  got pull                                            # in the clone; --merge if it diverged
  got pull upstream                                   # or select another retained beacon
  got rebase                                          # replay your commits onto the snapshot

Use --user only for an explicit repository-local identity override. Pointer, torrent,
repository, discovery, and listener overrides are documented in the command help.
Diagnostics default to errors/warnings. Repeat -v or --verbose for info, debug, then trace.
For got push, put diagnostics flags before push; flags after it belong to canonical Git.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "got: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	logx.ResetVerbosity()
	args = consumeLeadingVerbosity(args)
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("no command given")
	}
	command, rest := args[0], args[1:]
	// `got COMMAND --help` and `got COMMAND -h` answer with that command's topic
	// instead of letting the flag package print a bare list of flag defaults.
	if wantsHelp(rest) {
		return printCommandHelp(os.Stdout, command)
	}
	return dispatch(command, rest)
}

// newFlagSet is the flag set every got command parses with. ContinueOnError
// keeps the error in our hands, and the output is silenced so a single failure
// prints one message: the flag package's own "Usage of add:" dump is a second,
// louder error that says less. `got help COMMAND` is where the flags live.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	registerVerbosityFlags(fs)
	return fs
}

// dispatch routes one command name to its implementation. Most commands sit
// in a name-to-handler table; the multi-name families (local Git plumbing,
// version/help aliases) stay switch-based so their aliases read as a list.
func dispatch(command string, rest []string) error {
	if run, ok := dispatchTable()[command]; ok {
		return run(rest)
	}
	switch command {
	case "add", "status", "commit", "log", "diff", "show", "branch", "checkout", "switch", "tag", "merge", "rebase", "remote":
		return runLocal(command, rest)
	case "version", "--version":
		return runVersion(os.Stdout)
	case "help", "-h", "--help":
		return runHelp(rest)
	default:
		fmt.Fprint(os.Stderr, usage)
		return errorfNoSuchCommand(command)
	}
}

// dispatchTable maps one command name to its runner.
func dispatchTable() map[string]func([]string) error {
	return map[string]func([]string) error{
		"init": runInit,
		"publish": func(args []string) error {
			return runSeedCommand(args, "publish", func(ctx context.Context, opts publish.Options) (*publish.Result, error) {
				return runPublishWithInit(ctx, opts, publish.Publish, os.Stdin, os.Stdout)
			})
		},
		"serve": func(args []string) error {
			return runSeedCommand(args, "serve", func(ctx context.Context, opts publish.Options) (*publish.Result, error) {
				return runServeWithInit(ctx, opts, os.Stdin, os.Stdout)
			})
		},
		"seed":    runSeedCache,
		"resolve": runResolve,
		"info":    runInfo,
		"clone":   runClone,
		"pull":    runPull,
		"push":    runPush,
		"cache":   runCache,
		"daemon":  runDaemon,
	}
}

// runVersion prints the build version reported by internal/version.
func runVersion(w io.Writer) error {
	_, err := fmt.Fprintf(w, "got %s\n", version.String())
	return err
}

// seedFlags are shared by publish and serve.
type seedFlags struct {
	repo       string
	pointer    string
	listen     string
	torrent    string
	chunkBytes string
	allowLFS   bool
	limits     limitFlags
	dht        dhtFlags
	daemon     daemonFlags
	trackers   trackerFlags
	encryption encryptionFlags
}

func parseSeedFlags(fs *flag.FlagSet, args []string) (seedFlags, error) {
	var f seedFlags
	fs.StringVar(&f.repo, "repo", ".", "path inside the repository to publish")
	fs.StringVar(&f.pointer, "pointer", "", "pointer file location (default <git-dir>/got/pointer.json)")
	fs.StringVar(&f.listen, "listen", ":0", "torrent listen address (empty host accepts every interface)")
	fs.StringVar(&f.torrent, "torrent", "", "also write the publication as a .torrent file at this path")
	fs.StringVar(&f.chunkBytes, "chunk-bytes", "",
		"chunk size to aim for, e.g. 256k or 2M (default 512k, or GOT_CHUNK_BYTES)")
	fs.BoolVar(&f.allowLFS, "allow-lfs-pointers", false, "publish Git LFS pointer stubs without their LFS payloads")
	f.limits.register(fs)
	f.dht.register(fs, true)
	f.trackers.register(fs)
	f.daemon.register(fs)
	f.encryption.register(fs)
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	return f, nil
}

// seedCommandDaemonSettings resolves the daemon policy the publish/serve flag
// set carries, so both commands reject a forbidden combination up front.
func seedCommandDaemonSettings(flags seedFlags) (daemon.Settings, error) {
	settings, err := flags.daemon.settings()
	if err != nil {
		return settings, err
	}
	if err := validateForegroundRelayAuto(&flags.dht); err != nil {
		return daemon.Settings{}, err
	}
	return settings, nil
}

func runInit(args []string) error {
	fs := newFlagSet("init")
	repo := fs.String("repo", ".", "path to initialise")
	branch := fs.String("branch", "main", "default branch when a repository is created here")
	bare := fs.Bool("bare", false, "create a bare repository (no worktree)")
	user := fs.String("user", "", "identity to record in the repository, as \"Name <email>\"")
	var daemonPolicy daemonFlags
	daemonPolicy.register(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	// Validate the daemon policy before anything is created: a combination
	// the control plane forbids is a usage error, not a half-done init.
	settings, err := daemonPolicy.settings()
	if err != nil {
		return err
	}
	// init is the one command that has to work on a directory that is not a
	// repository yet: create it through the go-git backend when it is missing, and
	// leave the publisher key setup below as the second half of the same command.
	created, err := gitlocal.CreateIfMissing(*repo, gitlocal.InitOptions{Bare: *bare, DefaultBranch: *branch})
	if err != nil {
		return err
	}
	if err := recordIdentity(created, *user); err != nil {
		return err
	}
	gitDir, err := initPublisherKey(created.Path())
	if err != nil {
		return err
	}
	// init registers only: the repository joins the daemon's registry so a
	// later publish seeds without re-registering, but nothing is signed or
	// published by init itself. The registered source is the git dir, where
	// got's records live — a working copy's path holds none of them.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = withPhaseActivity(ctx, os.Stderr)
	registerWithDaemonStatus(ctx, settings, gitDir, "init", daemon.OverridesFromEnv())
	return nil
}

// recordIdentity writes the --user identity into the repository config, which is
// what makes the next `got commit` attributable without an environment variable.
func recordIdentity(repo *gitlocal.Repo, user string) error {
	sig, err := parseSignature(user)
	if err != nil || sig == nil {
		return err
	}
	return repo.SetIdentity(sig.Name, sig.Email)
}

// initPublisherKey mints the repository signing key `got publish` needs, and
// reports both its stable public beacon and where the private key lives. The selected engine
// resolves the git dir, because that is the path the key's location is defined
// against — the same answer whether git is installed or not. The git dir is
// also what the daemon must register: it is where got's records live.
func initPublisherKey(repoPath string) (string, error) {
	ctx := context.Background()
	runner, err := gitengine.Open(ctx)
	if err != nil {
		return "", err
	}
	opened, err := runner.Open(ctx, repoPath)
	if err != nil {
		return "", err
	}
	id, err := publish.Init(opened.GitDir())
	if err != nil {
		return "", err
	}
	fmt.Printf("beacon %s\nkey %s\n", id, publish.KeyFilePath(opened.GitDir()))
	return opened.GitDir(), nil
}

// runPublishWithInit gives publish and serve one non-interactive recovery from
// a missing publisher key. Other key and repository errors pass through unchanged.
func runPublishWithInit(ctx context.Context, opts publish.Options, run func(context.Context, publish.Options) (*publish.Result, error), _ io.Reader, out io.Writer) (*publish.Result, error) {
	result, err := run(ctx, opts)
	if !errors.Is(err, publish.ErrNotInitialised) {
		return result, err
	}
	fmt.Fprintln(out, "Repository is not initialised for publishing; initializing automatically.")
	progress.Report(ctx, "initializing publisher key", "")
	if _, err := initPublisherKey(opts.RepoPath); err != nil {
		return nil, fmt.Errorf("initialize publisher: %w", err)
	}
	return run(ctx, opts)
}

// runServeWithInit resumes existing publications normally. An uninitialized
// repository has none to resume, so its first automatic initialization continues
// into a first publication instead of stopping at the empty archive.
func runServeWithInit(ctx context.Context, opts publish.Options, in io.Reader, out io.Writer) (*publish.Result, error) {
	result, err := publish.Resume(ctx, opts)
	if !errors.Is(err, publish.ErrNotInitialised) {
		return result, err
	}
	return runPublishWithInit(ctx, opts, publish.Publish, in, out)
}

// registerWithDaemon runs the automatic registration hook for one finished
// got command, under the policy the command's daemon flags resolved to, and
// with the network desires the command itself carries: a
// publishing command's --offline/--no-announce/--bootstrap are the daemon's
// preflight contract, and transfer commands contribute their environment's
// discovery settings. Registration failure never fails the command: the
// transfer or publication already succeeded, and the CLI must only avoid
// claiming a seed it does not have — so it warns, loudly and with the cause,
// instead.
func registerWithDaemon(settings daemon.Settings, path, command string, network daemon.PolicyOverrides) {
	_ = registerWithDaemonStatus(context.Background(), settings, path, command, network)
}

func registerWithDaemonStatus(ctx context.Context, settings daemon.Settings, path, command string, network daemon.PolicyOverrides) bool {
	err := daemon.RegisterAfterCommandWithPolicyContext(ctx, settings, path, func(msg string) { warnf("daemon registration after %s: %s", command, msg) }, network)
	if err != nil {
		warnf("daemon registration after %s failed: %v", command, err)
		return false
	}
	return true
}

// registerWithDaemonPeers returns the live addresses of the daemon that
// accepted the publication, rather than the closing foreground seeder's peers.
func registerWithDaemonPeers(ctx context.Context, settings daemon.Settings, path, command string, network daemon.PolicyOverrides) (bool, []string) {
	peers, err := daemon.RegisterForPublish(ctx, settings, path, func(msg string) { warnf("daemon registration after %s: %s", command, msg) }, network)
	if err != nil {
		warnf("daemon registration after %s failed: %v", command, err)
		return false, nil
	}
	return true, peers
}

// resolvePublishTrackers is the publish-side tracker resolution: the tier set
// the publication carries and the flat list the output line prints. Both come
// from the same flags, so a bad URL fails once, before any staging starts.
func resolvePublishTrackers(ctx context.Context, trackers *trackerFlags, cacheRoot string) ([][]string, []string, bool, error) {
	selection, err := trackers.selection(ctx, cacheRoot)
	if err != nil {
		return nil, nil, false, err
	}
	if selection.Warning != nil {
		warnf("%v; using %s", selection.Warning, selection.Source)
	}
	return selection.Tiers, flattenTrackerTiers(selection.Tiers), selection.Disabled, nil
}

func resolveSeedTrackers(ctx context.Context, trackers *trackerFlags) ([][]string, []string, bool, error) {
	cacheRoot, err := fetch.DefaultCacheRoot()
	if err != nil {
		return nil, nil, false, err
	}
	tiers, list, disabled, err := resolvePublishTrackers(ctx, trackers, cacheRoot)
	if err != nil {
		return nil, nil, false, err
	}
	// The automatic daemon handoff must inherit the same explicit choice.
	if err := trackers.applyEnv(); err != nil {
		return nil, nil, false, fmt.Errorf("apply tracker flags: %w", err)
	}
	return tiers, list, disabled, nil
}

// reportPublishResult prints what a finished publication produced. The
// beacon line comes first, before discovery even starts dialing: it is the
// answer to "how do I let someone else clone and follow this?". A beacon is
// the stable, unique got1 key that identifies the repository, not the private
// signing key or a peer address. The immutable packed, magnet, and pointer
// locators remain diagnostic, one `key value` line at a time.
func reportPublishResult(result *publish.Result, trackerList []string) {
	// A ref this publication rewrites (a rebase, an amend) is the one move an
	// existing clone cannot fast-forward to; say so before anything else, so
	// the publisher knows to tell consumers about `got pull --merge`.
	for _, ref := range result.RewrittenRefs {
		warnf("ref %s moved without a fast-forward in sequence %d: clones that hold the previous publication cannot fast-forward to this one; they will need 'got pull --merge' (or a re-clone)",
			ref, result.Sequence)
	}
	peerHints := result.PeerHints
	if len(peerHints) == 0 {
		peerHints = result.Seeder.Addrs()
	}
	fmt.Printf("beacon %s\nsequence %d\npacked %s\nchunks %d (new %d, already staged %d)\ninfohash %s\nmagnet %s\npointer %s\nseeders %v\n",
		result.Repository, result.Sequence, result.Packed, len(result.Chunks), result.NewChunkCount(),
		result.ReusedChunks, result.SnapshotArtifact.InfoHash, result.Magnet, result.PointerPath,
		peerHints)
	if result.MagnetV2 != "" {
		fmt.Printf("magnet-v2 %s\n", result.MagnetV2)
	}
	// One line per tracker the publication names, parseable like every other
	// `key value` line — a publisher confirms at a glance where the swarm
	// also lives (docs/archive/plan/tracker.md §5).
	for _, url := range trackerList {
		fmt.Printf("tracker %s\n", url)
	}
}

func registerPublication(ctx context.Context, command string, settings daemon.Settings, result *publish.Result, flags *seedFlags) bool {
	network := mergeOverrides(daemon.OverridesFromEnv(), networkOverridesFromDHTFlags(&flags.dht))
	// The daemon that takes over seeding keeps the posture this publication ran
	// with: the policy outlives the foreground process.
	encryptionOverride(&network, flags.encryption)
	if command != "publish" {
		return registerWithDaemonStatus(ctx, settings, result.GitDir, command, network)
	}
	registered, peers := registerWithDaemonPeers(ctx, settings, result.GitDir, command, network)
	if !registered {
		return false
	}
	if err := publish.RefreshDaemonHandoff(result, peers); err != nil {
		warnf("daemon handoff could not refresh publication hints: %v; remaining in the foreground", err)
		return false
	}
	return true
}

func resolveSeedFormats(chunkValue, versionValue string) (int64, string, error) {
	version, err := publish.NormalizeTorrentVersion(versionValue)
	if err != nil {
		return 0, "", err
	}
	chunkBytes, err := resolveChunkBytes(chunkValue)
	if err != nil {
		return 0, "", err
	}
	return chunkBytes, version, nil
}

func publishHandsOffToLocalDaemon(command string, settings daemon.Settings) bool {
	return command == "publish" && settings.UseDaemon && !settings.IsRemote()
}

// publishSeedOptions strips the relay settings from the foreground seeder when
// a local `got publish` hands off to the daemon: the daemon's single publisher
// session owns the relay routes instead of two competing local sessions.
func publishSeedOptions(opts publish.Options, handoffToDaemon bool) publish.Options {
	if handoffToDaemon {
		opts.RelayEndpoint = ""
		opts.RelayKeyFile = ""
		opts.RelayCertPin = ""
		opts.RelayAuto = false
	}
	return opts
}

// restoreForegroundRelayFallback reattaches the relay listener to the
// foreground seeder when local daemon handoff failed so fallback serving still
// includes the relay route.
func restoreForegroundRelayFallback(ctx context.Context, result *publish.Result, endpoint, keyFile, certPin string, handoff, registered, relayAuto bool, relayBootstrap []string) {
	if !handoff || registered || result == nil || result.Seeder == nil {
		return
	}
	if endpoint != "" {
		if err := result.Seeder.AttachRelay(ctx, endpoint, keyFile, certPin); err != nil {
			warnf("foreground relay fallback could not attach got-relay: %v", err)
		}
	}
	if relayAuto {
		if err := result.Seeder.AttachRelayAuto(relayBootstrap); err != nil {
			warnf("foreground relay fallback could not attach auto-relay: %v", err)
		}
	}
}

func runSeedCommand(args []string, command string, run func(context.Context, publish.Options) (*publish.Result, error)) error {
	fs := newFlagSet("publish")
	torrentVersion := ""
	if command == "publish" {
		fs.StringVar(&torrentVersion, "torrent-version", publish.TorrentVersionV1, "torrent metainfo version: v1 or hybrid")
	}
	flags, err := parseSeedFlags(fs, args)
	if err != nil {
		return err
	}
	// The daemon policy validates before any staging starts: a bypass with a
	// remote endpoint, or any other forbidden combination, is a usage error
	// rather than a half-published repository.
	daemonSettings, err := seedCommandDaemonSettings(flags)
	if err != nil {
		return err
	}
	limits, err := flags.limits.resolve()
	if err != nil {
		return err
	}
	// A mistyped encryption posture is a usage error here, before anything is
	// staged or seeded: the policy decides what every handshake may look like,
	// so it must not fall back to a default the operator did not ask for.
	encryption, err := flags.encryption.resolve()
	if err != nil {
		return err
	}
	chunkBytes, torrentVersion, err := resolveSeedFormats(flags.chunkBytes, torrentVersion)
	if err != nil {
		return err
	}
	// Trackers resolve before any staging starts: a bad URL or explicit list is
	// a usage error, never a half-published repository. The default list's
	// refresh is bounded and falls back to cache/embedded data.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = withPhaseActivity(ctx, os.Stderr)
	progress.Report(ctx, "preparing publication", "")
	progress.Report(ctx, "resolving trackers", "")
	trackerTiers, trackerList, noTrackers, err := resolveSeedTrackers(ctx, &flags.trackers)
	if err != nil {
		return err
	}

	relayEndpoint, relayKeyFile := relayFromDHTFlags(&flags.dht)
	relayCertPin := relayCertPinFromDHTFlags(&flags.dht)
	opts := publish.Options{
		RepoPath:         flags.repo,
		PointerPath:      flags.pointer,
		ListenAddr:       flags.listen,
		TorrentPath:      flags.torrent,
		Limits:           limits,
		ChunkBytes:       chunkBytes,
		TorrentVersion:   torrentVersion,
		Trackers:         trackerTiers,
		NoTrackers:       noTrackers,
		NoAnnounce:       !flags.dht.announcing(),
		Encryption:       encryption,
		Advertise:        advertiseFromDHTFlags(&flags.dht),
		RelayEndpoint:    relayEndpoint,
		RelayKeyFile:     relayKeyFile,
		RelayCertPin:     relayCertPin,
		RelayAuto:        relayAutoFromDHTFlags(&flags.dht),
		RelayBootstrap:   relayBootstrapFromDHTFlags(&flags.dht),
		Warn:             warn,
		AllowLFSPointers: flags.allowLFS,
	}
	handoffToDaemon := publishHandsOffToLocalDaemon(command, daemonSettings)
	opts = publishSeedOptions(opts, handoffToDaemon)
	result, err := run(ctx, opts)
	if err != nil {
		return err
	}
	defer result.Seeder.Close()
	// The publication's data is staged and verified: the daemon now holds a
	// durable seed for it, so it keeps serving after this command exits.
	// The foreground seeder below stays until Ctrl-C; the ordering
	// stage → verify → seed → pointer-last is publish's own and unchanged.
	// The daemon registers the git dir — where the staged bytes live — not
	// the working-copy path the command was given.
	registered := registerPublication(ctx, command, daemonSettings, result, &flags)
	restoreForegroundRelayFallback(ctx, result, relayEndpoint, relayKeyFile, relayCertPin, handoffToDaemon, registered,
		relayAutoFromDHTFlags(&flags.dht), relayBootstrapFromDHTFlags(&flags.dht))
	reportPublishResult(result, trackerList)
	// A resume that revived more than the newest publication says so: each of
	// these sequences answers the pinned links that name it.
	if len(result.Seeded) > 1 {
		fmt.Printf("publications %v\n", result.Seeded)
	}
	if result.TorrentPath != "" {
		fmt.Printf("torrent %s\n", result.TorrentPath)
	}
	if !limits.Unlimited() {
		fmt.Printf("limits %s\n", limits)
	}
	progress.Report(ctx, "publication ready", "")
	return servePublished(ctx, opts, result, trackerList, flags.repo, &flags.dht, daemonSettings, registered, command == "publish")
}

func servePublished(ctx context.Context, opts publish.Options, result *publish.Result, trackerList []string,
	repoPath string, flags *dhtFlags, daemonSettings daemon.Settings, registered, returnAfterHandoff bool,
) error {
	if returnAfterHandoff && daemonSettings.UseDaemon && !daemonSettings.IsRemote() && registered {
		fmt.Println("daemon is seeding repository; publish complete")
		return nil
	}
	stopDiscovery, updateDiscovery, err := startDiscovery(ctx, result, repoPath, flags)
	if err != nil {
		return err
	}
	defer stopDiscovery()
	// A successful local handoff makes the daemon the sole automatic publisher.
	// Disabled, remote, or failed handoffs keep this foreground process current.
	if !daemonSettings.UseDaemon || daemonSettings.IsRemote() || !registered {
		go watchSourceChanges(ctx, opts, result, trackerList, updateDiscovery)
	}
	fmt.Println("serving; press ctrl-c to stop")
	if flags.offline || dhtx.Off() {
		fmt.Println("discovery is off; send the packed line above and provide a reachable seeder with --peer")
	} else {
		fmt.Println("to let someone else clone this repository, send them the beacon line above")
	}
	watchUploads(ctx, []uploads{result.Seeder})
	<-ctx.Done()
	return nil
}

func watchSourceChanges(ctx context.Context, opts publish.Options, current *publish.Result,
	trackerList []string, update func(*publish.Result),
) {
	ticker := time.NewTicker(publish.SourcePollInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			opts.Seeder = current.Seeder
			next, changed, err := publish.PublishCurrent(ctx, opts)
			if err != nil {
				if ctx.Err() == nil {
					warnf("automatic publication failed; will retry: %v", err)
				}
				continue
			}
			if !changed {
				continue
			}
			current = next
			reportPublishResult(current, trackerList)
			update(current)
		}
	}
}

func runResolve(args []string) error {
	fs := newFlagSet("resolve")
	var loc locators
	loc.register(fs)
	timeout := fs.Duration("timeout", 0, "bound on a magnet resolution (default 2m)")
	var flags dhtFlags
	flags.register(fs, false)
	var trackers trackerFlags
	trackers.register(fs)
	allowStale := fs.Bool("allow-stale", false, "use the last verified cached snapshot on beacon sequence rollback (never bypasses integrity checks)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := trackers.applyEnv(); err != nil {
		return fmt.Errorf("apply tracker flags: %w", err)
	}
	if *timeout == 0 {
		*timeout = fetch.TimeoutFromEnv(0)
	}
	// With a pointer or magnet, --id is an identity pin rather than a second
	// locator. On its own it remains the repository-name DHT locator.
	wantRepository := loc.repoID
	if loc.repoID != "" && (loc.pointer != "" || loc.magnet != "") {
		loc.repoID = ""
	}
	source, err := resolverFor(loc, &flags, *timeout)
	if err != nil {
		return err
	}
	defer fetch.CloseSource(source)
	fetch.EnableStaleCache(source, *allowStale)
	resolved, err := fetch.Resolve(context.Background(), source, wantRepository)
	if err != nil {
		return err
	}
	snap, digest := resolved.Snapshot, resolved.Digest
	fmt.Printf("beacon %s\nsequence %d\ndigest %s\nhead %s %s\ncached %t\n",
		snap.Repository, snap.Sequence, digest, snap.Head.Ref, snap.Head.OID, resolved.Cached)
	for _, name := range sortedRefNames(snap.Refs) {
		fmt.Printf("ref %s %s\n", name, snap.Refs[name])
	}
	for _, artifact := range snap.Artifacts {
		fmt.Printf("artifact %s %s %d bytes\n", artifact.InfoHash, artifact.SHA256, artifact.Size)
	}
	return nil
}

// canonicalGitAvailable keeps the direct clone/push routes behind the same
// opt-out as engine selection. An installed git is deliberately invisible when
// GOT_NO_GIT is enabled.
func canonicalGitAvailable() bool {
	if gitx.Disabled() {
		return false
	}
	_, err := exec.LookPath("git")
	return err == nil
}

func runClone(args []string) error {
	fs := newFlagSet("clone")
	var loc locators
	loc.register(fs)
	var flags dhtFlags
	flags.register(fs, false)
	var trackers trackerFlags
	trackers.register(fs)
	var webseeds webseedFlags
	webseeds.register(fs)
	var daemonPolicy daemonFlags
	daemonPolicy.register(fs)
	var encryption encryptionFlags
	encryption.register(fs)
	allowStale := fs.Bool("allow-stale", false, "use the last verified cached snapshot on beacon sequence rollback (never bypasses integrity checks)")
	if err := fs.Parse(flagsBeforeArgs(fs, args)); err != nil {
		return err
	}
	// A mistyped obfuscation posture is a usage error before any transfer
	// starts, not a silent fallback to the default one: it decides what every
	// handshake this clone sends and accepts may look like.
	encryptionPolicy, err := encryption.resolve()
	if err != nil {
		return err
	}
	if err := webseeds.validate(); err != nil {
		return err
	}
	if err := webseeds.apply(); err != nil {
		return err
	}
	if err := trackers.applyEnv(); err != nil {
		return fmt.Errorf("apply tracker flags: %w", err)
	}
	location, target, err := cloneLocation(loc, fs.Args())
	if err != nil {
		return err
	}
	// The daemon policy validates before any transfer starts: the bypass and
	// a remote endpoint cannot be combined, and a bad policy is a usage
	// error rather than a silent direct fallback.
	daemonSettings, err := daemonPolicy.settings()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = withPhaseActivity(ctx, os.Stderr)
	progress.Report(ctx, "preparing clone", "")
	target, cacheRoot, err := prepareCloneTarget(ctx, location, target, &flags, *allowStale)
	if err != nil {
		return err
	}
	logx.Infof("clone requested; destination=%s", target)
	logx.Debugf("clone cache=%s", cacheRoot)
	help := encryptionPolicy
	helperDir, builtIn, err := cloneWithAvailableHelper(ctx, location, target, cacheRoot, &flags, daemonSettings, help, *allowStale)
	if builtIn {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "clone", "got::"+location, target)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = helperEnv(helperDir, cacheRoot, &flags, &webseeds, &daemonPolicy, encryption, *allowStale)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone got::%s: %w", location, err)
	}
	// The helper fetched into the shared cache: the daemon takes over the
	// persistent seeding when the helper's process goes away, under the posture
	// this clone ran with.
	network := daemon.OverridesFromEnv()
	encryptionOverride(&network, encryption)
	registerWithDaemon(daemonSettings, cacheRoot, "clone", network)
	if err := recordFollowOrigin(target, location); err != nil {
		return err
	}
	progress.Report(ctx, "clone complete", "")
	return nil
}

// helperEnv is the environment the git remote helper (a child process) runs with:
// the built helper on PATH, the shared cache root, and every discovery and daemon
// switch the user passed, so the child resolves the same policy the starter
// promised. Command-line flags win over whatever the shell exported.
func helperEnv(helperDir, cacheRoot string, flags *dhtFlags, webseeds *webseedFlags, daemonPolicy *daemonFlags, encryption encryptionFlags, allowStale bool) []string {
	env := append(os.Environ(),
		"PATH="+helperDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GOT_CACHE="+cacheRoot,
		"GIT_TERMINAL_PROMPT=0",
		logx.Environment(),
	)
	env = append(env, flags.env()...)
	// The helper has no flags of its own, so the obfuscation posture travels in
	// GOT_ENCRYPTION the way the discovery switches do.
	env = append(env, encryption.childEnv()...)
	// The helper fetches, so the origins an operator named travel in its
	// environment for the same reason peer hints do.
	if value, given := webseeds.env(); given {
		env = append(env, value)
	}
	// git-remote-got is a child process, so its daemon policy travels in its
	// environment too (docs/archive/plan/daemon.md §8).
	if allowStale {
		env = append(env, "GOT_ALLOW_STALE=1")
	}
	return applyDaemonFlagsToEnv(env, daemonPolicy)
}

// env renders the discovery switches as child-process variables: an offline flag
// toggles the DHT, an explicit bootstrap list is passed when the DHT stays on, and
// peer hints always travel — a hint is how an offline clone reaches its seeder,
// which is exactly the NAT case (--offline with --peer and no DHT).
func (f *dhtFlags) env() []string {
	var env []string
	if f.offline {
		env = append(env, "GOT_DHT=off")
	} else if f.bootstrap != "" {
		env = append(env, "GOT_DHT_BOOTSTRAP="+f.bootstrap)
	}
	if hints := f.peerHints(); len(hints) > 0 {
		env = append(env, swarm.EnvPeers+"="+strings.Join(hints, ","))
	}
	return env
}

// recordFollowOrigin points the clone's origin at the locator it came from, marked to
// follow the newest publication when that locator pins one.
//
// The clone itself used the pin, so the checkout is exactly the publication that was
// shared; only later fetches follow. That is what "clone this line, then pull
// updates" means, and it is why the marker is recorded rather than applied: a pinned
// clone must stay reproducible.
func recordFollowOrigin(target, location string) error {
	origin := followOrigin(location)
	if origin == location {
		return nil
	}
	cmd := exec.Command("git", "-C", target, "remote", "set-url", "origin", source.Prefix+origin)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("record origin %s: %w", source.Prefix+origin, err)
	}
	fmt.Printf("remote origin %s%s\n", source.Prefix, origin)
	return nil
}

// followOrigin marks a locator that pins one publication so later fetches follow the
// newest one. A locator that already names the repository and no publication — a bare
// repository ID — is left alone, and so is a locator that names no repository at all
// (a pointer file), because there is nothing to follow by name.
func followOrigin(location string) string {
	target := strings.TrimPrefix(location, source.Prefix)
	if strings.HasPrefix(target, source.FollowPrefix) || source.IsRepoID(target) {
		return location
	}
	if source.RepositoryOf(target) == "" {
		return location
	}
	return source.FollowPrefix + location
}

// helperBinaryNames lists the helper's file name per platform build, so the
// beside-the-executable lookup works on Windows where Go appends .exe.
func helperBinaryNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"git-remote-got.exe", "git-remote-got"}
	}
	return []string{"git-remote-got"}
}

// helperDirBeside returns the directory holding the helper next to this
// executable, or "" when it is not there.
func helperDirBeside() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(self)
	for _, name := range helperBinaryNames() {
		if _, statErr := os.Stat(filepath.Join(dir, name)); statErr == nil {
			return dir
		}
	}
	return ""
}

// helperInstallDir finds the directory holding git-remote-got so a clone works
// without a global install. The binary sitting next to this `got` wins: got and
// its helper are one protocol implementation, and picking a stale copy from PATH
// would silently mix two versions of it.
func helperInstallDir() (string, error) {
	if dir := helperDirBeside(); dir != "" {
		return dir, nil
	}
	if path, lookErr := exec.LookPath("git-remote-got"); lookErr == nil {
		return filepath.Dir(path), nil
	}
	dir := filepath.Dir(os.Args[0])
	return "", fmt.Errorf("%w next to got in %s or on PATH; run `make build` or `make install` first", errRemoteHelperNotFound, dir)
}

func sortedRefNames(refs map[string]string) []string {
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// flagsBeforeArgs reorders a command line so the flag package sees every flag.
//
// The flag package stops at the first positional argument, so the natural
// `got clone <repoID> DIR --peer ADDR` would silently ignore --peer — "silently"
// being the problem, because the user asked for something and got a different
// transfer. this moves flag tokens (and their values, when the flag takes one)
// ahead of the positionals, leaving the order of positionals untouched.
func flagsBeforeArgs(fs *flag.FlagSet, args []string) []string {
	flags := make([]string, 0, len(args))
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			// Keep a separator in the reordered argv too. Otherwise a literal
			// -vvv would be parsed again after moving ahead of positionals.
			positional = append(positional, args[i+1:]...)
			return append(append(flags, "--"), positional...)
		}
		if !isFlagToken(arg) {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		if takesValue(fs, arg) && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}

// isFlagToken reports whether an argument is a flag rather than a value.
func isFlagToken(arg string) bool {
	return len(arg) > 1 && arg[0] == '-' && arg != "--"
}

// takesValue reports whether a flag token needs the following argument, which is
// exactly the non-boolean flags without an inline "=value".
func takesValue(fs *flag.FlagSet, token string) bool {
	if strings.Contains(token, "=") {
		return false
	}
	name := strings.TrimLeft(token, "-")
	defined := fs.Lookup(name)
	if defined == nil {
		return false
	}
	boolean, ok := defined.Value.(interface{ IsBoolFlag() bool })
	return !ok || !boolean.IsBoolFlag()
}
