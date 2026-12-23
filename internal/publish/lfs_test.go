// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package publish_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pijalu/got/internal/gitengine"
	"github.com/pijalu/got/internal/gitops"
	"github.com/pijalu/got/internal/gittest"
	"github.com/pijalu/got/internal/publish"
	"github.com/pijalu/got/internal/state"
)

func lfsCanonicalPointer() string {
	return "version https://git-lfs.github.com/spec/v1\n" +
		"oid sha256:" + strings.Repeat("0123456789abcdef", 4) + "\n" +
		"size 10485760\n"
}

func TestParseLFSv1Pointer(t *testing.T) {
	version := "version https://git-lfs.github.com/spec/v1"
	oidLine := "oid sha256:" + strings.Repeat("0123456789abcdef", 4)
	oidUpper := "oid sha256:" + strings.Repeat("0123456789ABCDEF", 4)
	shortOID := "oid sha256:" + strings.Repeat("a", 63)
	longOID := "oid sha256:" + strings.Repeat("a", 65)
	badHex := "oid sha256:" + strings.Repeat("g", 64)
	sha1Line := "oid sha1:" + strings.Repeat("a", 40)
	prefix := version + "\n" + oidLine + "\nsize 10485760\n"

	cases := []struct {
		name     string
		body     string
		wantSize int64
		wantOK   bool
	}{
		{"minimal lf", prefix, 10485760, true},
		{"minimal lf no trailing newline", strings.TrimSuffix(prefix, "\n"), 10485760, true},
		{"crlf", strings.ReplaceAll(prefix, "\n", "\r\n"), 10485760, true},
		{"crlf no trailing newline", strings.TrimSuffix(strings.ReplaceAll(prefix, "\n", "\r\n"), "\r\n"), 10485760, true},
		{"ext extension line", prefix + "ext-0-example value\n", 10485760, true},
		{"ext extension line no trailing newline", prefix + "ext-0-example", 10485760, true},
		{"multiple ext lines", prefix + "ext-0-a x\next-1-b y\n", 10485760, true},
		{"zero size", version + "\n" + oidLine + "\nsize 0\n", 0, true},
		{"size with leading zero", version + "\n" + oidLine + "\nsize 0042\n", 42, true},
		{"empty blob", "", 0, false},
		{"plain text", "hello world\nthis is not a pointer\n", 0, false},
		{"prose mentioning git-lfs", "about git-lfs\n" + prefix, 0, false},
		{"exact first line but prose after", version + "\nnot an oid\nsize ten\n", 0, false},
		{"version word only", "version 1\n" + oidLine + "\nsize 10\n", 0, false},
		{"wrong version url", "version https://git-lfs.github.com/spec/v2\n" + oidLine + "\nsize 10\n", 0, false},
		{"only version line", version + "\n", 0, false},
		{"truncated before size", version + "\n" + oidLine + "\n", 0, false},
		{"size missing digits", version + "\n" + oidLine + "\nsize \n", 0, false},
		{"negative size", version + "\n" + oidLine + "\nsize -1\n", 0, false},
		{"non-numeric size", version + "\n" + oidLine + "\nsize abc\n", 0, false},
		{"overflow size", version + "\n" + oidLine + "\nsize 99999999999999999999999999\n", 0, false},
		{"short hex", version + "\n" + shortOID + "\nsize 10\n", 0, false},
		{"long hex", version + "\n" + longOID + "\nsize 10\n", 0, false},
		{"non-hex character", version + "\n" + badHex + "\nsize 10\n", 0, false},
		{"uppercase hex rejected", version + "\n" + oidUpper + "\nsize 10\n", 0, false},
		{"sha1 algorithm rejected", version + "\n" + sha1Line + "\nsize 10\n", 0, false},
		{"bare hex without algorithm", version + "\noid " + strings.Repeat("a", 64) + "\nsize 10\n", 0, false},
		{"extra non-ext fourth line", prefix + "extra field\n", 0, false},
		{"bare ext prefix", prefix + "ext-\n", 0, false},
		{"double trailing newline", prefix + "\n", 0, false},
		{"lone cr line endings rejected", strings.ReplaceAll(prefix, "\n", "\r"), 0, false},
		{"exact 4096 bytes at cap", lfsPaddedPointer(prefix, publish.MaxLFSPointerBytes), 10485760, true},
		{"oversized 4097 bytes starting with header", lfsPaddedPointer(prefix, publish.MaxLFSPointerBytes+1), 0, false},
		{"10mb binary starting with header", lfsPaddedPointer(prefix, 10<<20), 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			size, ok := publish.ParsePointer([]byte(tc.body))
			if ok != tc.wantOK || (ok && size != tc.wantSize) {
				t.Fatalf("ParsePointer(%q... %d bytes) = (%d, %v), want (%d, %v)",
					[]byte(tc.body)[:min(len(tc.body), 40)], len(tc.body), size, ok, tc.wantSize, tc.wantOK)
			}
		})
	}
}

func lfsPaddedPointer(prefix string, n int) string {
	padLine := "ext-0-pad "
	if n < len(prefix)+len(padLine) {
		return prefix
	}
	return prefix + padLine + strings.Repeat("x", n-len(prefix)-len(padLine))
}

func lfsContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func lfsPublishOptions(repoDir, pointerPath, torrentPath string) publish.Options {
	return publish.Options{
		RepoPath:    repoDir,
		PointerPath: pointerPath,
		TorrentPath: torrentPath,
		ListenAddr:  "127.0.0.1:0",
		NoTrackers:  true,
		NoAnnounce:  true,
		Now:         func() time.Time { return time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC) },
	}
}

type lfsRepoFixture struct {
	repoDir     string
	gitDir      string
	pointerPath string
	torrentPath string
	statePath   string
}

func lfsNewRepo(t *testing.T, withPointer bool) *lfsRepoFixture {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	gittest.InitWorktree(t, repoDir, "main")
	gitDir := strings.TrimSpace(gittest.Git(t, repoDir, "rev-parse", "--absolute-git-dir"))
	if _, err := publish.Init(gitDir); err != nil {
		t.Fatalf("publish.Init: %v", err)
	}
	f := &lfsRepoFixture{
		repoDir:     repoDir,
		gitDir:      gitDir,
		pointerPath: filepath.Join(root, "pointer.json"),
		torrentPath: filepath.Join(root, "publication.torrent"),
		statePath:   publisherStateFile(gitDir),
	}
	if withPointer {
		lfsCommitPointerAt(t, repoDir, "big.bin")
	}
	return f
}

func lfsCommitPointerAt(t *testing.T, repoDir, relPath string) {
	t.Helper()
	attrs := "*.bin filter=lfs diff=lfs merge=lfs -text\n"
	p := filepath.Join(repoDir, ".gitattributes")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(attrs), 0o600); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(repoDir, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(lfsCanonicalPointer()), 0o600); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, repoDir, "add", "--", ".gitattributes", relPath)
	gittest.Git(t, repoDir, "commit", "-q", "-m", "track "+relPath+" with lfs")
	if got := gittest.Git(t, repoDir, "show", "HEAD:"+relPath); got != lfsCanonicalPointer() {
		t.Fatalf("fixture blob %s is not exact pointer bytes: %q", relPath, got)
	}
}

func lfsOptions(f *lfsRepoFixture) publish.Options {
	return lfsPublishOptions(f.repoDir, f.pointerPath, f.torrentPath)
}

func lfsRequireAbsent(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s not to exist after refused publish, stat err = %v", p, err)
		}
	}
}

func lfsAssertRefused(t *testing.T, ctx context.Context, opts publish.Options, wantPath string) {
	t.Helper()
	res, err := publish.Publish(ctx, opts)
	if res != nil {
		if res.Seeder != nil {
			res.Seeder.Close()
		}
		t.Fatalf("Publish returned result sequence %d alongside refusal", res.Sequence)
	}
	if !errors.Is(err, publish.ErrLFSPointers) {
		t.Fatalf("Publish error = %v, want errors.Is(err, publish.ErrLFSPointers)", err)
	}
	if !strings.Contains(err.Error(), wantPath) {
		t.Fatalf("refusal error %q does not name %q", err, wantPath)
	}
	if !strings.HasPrefix(err.Error(), "publish refused:") {
		t.Fatalf("refusal error %q should start with lowercase %q", err, "publish refused:")
	}
	if strings.Contains(err.Error(), "\n") || strings.HasSuffix(err.Error(), ".") {
		t.Fatalf("refusal error %q has newline or trailing period", err)
	}
	var lfsErr *publish.LFSPointerError
	if !errors.As(err, &lfsErr) {
		t.Fatalf("refusal error %v is not *publish.LFSPointerError via errors.As", err)
	}
	if lfsErr.Total < 1 || len(lfsErr.Paths) == 0 {
		t.Fatalf("LFSPointerError detail incomplete: %+v", lfsErr)
	}
}

func forEachLFSEngine(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	for _, tc := range []struct {
		name  string
		noGit string
	}{
		{"canonical-git", "0"},
		{"builtin-go-git", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOT_NO_GIT", tc.noGit)
			fn(t)
		})
	}
}

func TestPublishRefusesLFSPointersWithoutAdvancingState(t *testing.T) {
	forEachLFSEngine(t, func(t *testing.T) {
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		opts := lfsOptions(f)
		first := publishExpectOK(t, ctx, opts)
		stateBefore := readTestFile(t, f.statePath)
		pointerBefore := readTestFile(t, f.pointerPath)
		torrentBefore := readTestFile(t, f.torrentPath)

		lfsCommitPointerAt(t, f.repoDir, "assets/big.bin")
		lfsAssertRefused(t, ctx, opts, "assets/big.bin")
		requireFileBytes(t, f.statePath, stateBefore)
		requireFileBytes(t, f.pointerPath, pointerBefore)
		requireFileBytes(t, f.torrentPath, torrentBefore)
		prev, err := state.LoadPublisher(state.PublisherDir(f.gitDir))
		if err != nil || prev == nil || prev.Sequence != first.Sequence {
			t.Fatalf("publisher sequence changed after refusal: %+v err=%v (want %d)", prev, err, first.Sequence)
		}
	})
}

func TestPublishInitialLFSRefusalLeavesNoStateOrPointer(t *testing.T) {
	forEachLFSEngine(t, func(t *testing.T) {
		ctx := lfsContext(t)
		f := lfsNewRepo(t, true)
		lfsAssertRefused(t, ctx, lfsOptions(f), "big.bin")
		lfsRequireAbsent(t, f.statePath, f.pointerPath, f.torrentPath)
	})
}

func TestPublishPrepareCandidateRefusesLFSPointers(t *testing.T) {
	forEachLFSEngine(t, func(t *testing.T) {
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		publishExpectOK(t, ctx, lfsOptions(f))
		lfsCommitPointerAt(t, f.repoDir, "big.bin")
		prev, err := state.LoadPublisher(state.PublisherDir(f.gitDir))
		if err != nil || prev == nil {
			t.Fatalf("load previous publisher state: %v", err)
		}
		eng, err := gitengine.Open(ctx)
		if err != nil {
			t.Fatalf("gitengine.Open: %v", err)
		}
		repo, err := eng.Open(ctx, f.repoDir)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		refSet, err := repo.PublicRefs(ctx)
		if err != nil {
			t.Fatalf("PublicRefs: %v", err)
		}
		key, err := publish.LoadKey(f.gitDir)
		if err != nil {
			t.Fatalf("LoadKey: %v", err)
		}
		stateDir := state.PublisherDir(f.gitDir)
		stateBefore := readTestFile(t, f.statePath)
		pointerBefore := readTestFile(t, f.pointerPath)
		cand, err := publish.PrepareCandidate(ctx, lfsOptions(f), key, refSet, stateDir, prev, prev.Sequence+1, eng.Ops, repo)
		if cand != nil || !errors.Is(err, publish.ErrLFSPointers) || !strings.Contains(err.Error(), "big.bin") {
			t.Fatalf("PrepareCandidate = (cand=%v, err=%v), want ErrLFSPointers naming big.bin", cand != nil, err)
		}
		requireFileBytes(t, f.statePath, stateBefore)
		requireFileBytes(t, f.pointerPath, pointerBefore)
	})
}

func captureLFSPipe(t *testing.T, target **os.File) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	orig := *target
	*target = w
	return func() string {
		*target = orig
		_ = w.Close()
		data, readErr := io.ReadAll(r)
		_ = r.Close()
		if readErr != nil {
			t.Fatalf("read captured pipe: %v", readErr)
		}
		return string(data)
	}
}

func TestPublishAllowLFSPointersPublishesStubWithStderrWarning(t *testing.T) {
	forEachLFSEngine(t, func(t *testing.T) {
		ctx := lfsContext(t)
		f := lfsNewRepo(t, true)
		opts := lfsOptions(f)
		opts.AllowLFSPointers = true
		// Leave opts.Warn nil to prove the pipeline itself still emits a stderr warning.
		restoreErr := captureLFSPipe(t, &os.Stderr)
		res, err := publish.Publish(ctx, opts)
		stderr := restoreErr()
		if err != nil || res == nil {
			t.Fatalf("opt-in Publish failed: res=%v err=%v", res, err)
		}
		t.Cleanup(res.Seeder.Close)
		lowerErr := strings.ToLower(stderr)
		if !strings.Contains(lowerErr, "warning") || !strings.Contains(stderr, "LFS") || !strings.Contains(stderr, "big.bin") {
			t.Fatalf("opt-in stderr warning missing fields: %q", stderr)
		}

		// Materialize the published packs into a fresh bare mirror and verify with canonical git.
		eng, err := gitengine.Open(ctx)
		if err != nil {
			t.Fatalf("gitengine.Open: %v", err)
		}
		mirrorDir := filepath.Join(t.TempDir(), "mirror.git")
		requireMirrorFromResult(t, ctx, eng.Ops, mirrorDir, res)
		if got := gittest.Git(t, mirrorDir, "fsck", "--strict", "--no-dangling"); strings.Contains(got, "error") {
			t.Fatalf("mirror fsck reported errors: %s", got)
		}
		blob := gittest.Git(t, mirrorDir, "show", res.Snapshot.Head.OID+":big.bin")
		if blob != lfsCanonicalPointer() {
			t.Fatalf("published big.bin = %q, want exact pointer stub %q", blob, lfsCanonicalPointer())
		}
	})
}

func requireMirrorFromResult(t *testing.T, ctx context.Context, ops gitops.Ops, mirrorDir string, res *publish.Result) {
	t.Helper()
	if err := ops.InitMirror(ctx, mirrorDir); err != nil {
		t.Fatalf("InitMirror: %v", err)
	}
	for _, desc := range res.Chunks {
		if err := ops.IndexPack(ctx, mirrorDir, desc.Path); err != nil {
			t.Fatalf("IndexPack %s: %v", desc.Path, err)
		}
	}
	if err := ops.ReconcileRefs(ctx, mirrorDir, res.Snapshot.Head.Ref, res.Snapshot.Refs); err != nil {
		t.Fatalf("ReconcileRefs: %v", err)
	}
}

func TestPublishDoesNotConfuseNonPointerContentWithLFS(t *testing.T) {
	forEachLFSEngine(t, func(t *testing.T) {
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		if err := os.WriteFile(filepath.Join(f.repoDir, ".gitattributes"), []byte("*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(f.repoDir, "real.bin"), bytes.Repeat([]byte{0x00, 0x89, 0x42, 0xff}, 64))
		large := append([]byte(lfsCanonicalPointer()), bytes.Repeat([]byte{0x00, 0x01, 0x02}, 2000)...)
		writeTestFile(t, filepath.Join(f.repoDir, "large-prefixed.bin"), large)
		writeTestFile(t, filepath.Join(f.repoDir, "README.md"), []byte("Docs about git-lfs integration\nversion https://git-lfs.github.com/spec/v1 mentioned here\n"))
		writeTestFile(t, filepath.Join(f.repoDir, "version-notes.txt"), []byte("version https://git-lfs.github.com/spec/v1\nprose, not an oid\n"))
		gittest.Git(t, f.repoDir, "add", "-A")
		gittest.Git(t, f.repoDir, "commit", "-q", "-m", "non-pointer content matching attributes and header")

		res := publishExpectOK(t, ctx, lfsOptions(f))
		if res.Sequence != 1 {
			t.Fatalf("sequence = %d, want 1", res.Sequence)
		}
	})
}

func TestPublishLFSScanScopeMatchesPublishedObjects(t *testing.T) {
	t.Run("dangling unreachable lfs blob does not block", func(t *testing.T) {
		t.Setenv("GOT_NO_GIT", "1")
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		cmd := gittest.Command(t, f.repoDir, "hash-object", "-w", "--stdin")
		cmd.Stdin = strings.NewReader(lfsCanonicalPointer())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("hash-object: %v: %s", err, out)
		}
		publishExpectOK(t, ctx, lfsOptions(f))
	})

	t.Run("pointer on non-head branch is still published and refused", func(t *testing.T) {
		t.Setenv("GOT_NO_GIT", "1")
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		gittest.Git(t, f.repoDir, "checkout", "-q", "-b", "feature")
		lfsCommitPointerAt(t, f.repoDir, "sub/branch-only.bin")
		gittest.Git(t, f.repoDir, "tag", "-a", "v-lfs", "-m", "lfs tag")
		gittest.Git(t, f.repoDir, "checkout", "-q", "main")

		opts := lfsOptions(f)
		_, err := publish.Publish(ctx, opts)
		if !errors.Is(err, publish.ErrLFSPointers) || !strings.Contains(err.Error(), "sub/branch-only.bin") {
			t.Fatalf("non-HEAD ref LFS refusal = %v, want ErrLFSPointers naming sub/branch-only.bin", err)
		}
		lfsRequireAbsent(t, f.statePath, f.pointerPath)
	})

	t.Run("historical reachable lfs blob packed in chunks is refused by oid", func(t *testing.T) {
		t.Setenv("GOT_NO_GIT", "1")
		ctx := lfsContext(t)
		f := lfsNewRepo(t, false)
		lfsCommitPointerAt(t, f.repoDir, "old-pointer.bin")
		oldBlobOID := strings.TrimSpace(gittest.Git(t, f.repoDir, "rev-parse", "HEAD:old-pointer.bin"))
		gittest.Commit(t, f.repoDir, "old-pointer.bin", "replaced with real payload bytes\n", "replace pointer")

		_, err := publish.Publish(ctx, lfsOptions(f))
		if !errors.Is(err, publish.ErrLFSPointers) {
			t.Fatalf("historical reachable LFS refusal = %v, want ErrLFSPointers", err)
		}
		if !strings.Contains(err.Error(), oldBlobOID) {
			t.Fatalf("historical-only LFS refusal %q does not name blob oid %s", err, oldBlobOID)
		}
		lfsRequireAbsent(t, f.statePath, f.pointerPath)
	})
}
