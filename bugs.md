# Bugs

# Fixed
Resolved items 1–41 are listed in the [bug archive](docs/bugs-archive.md), which points to the complete
original log at an immutable commit.

## 42. Tag ownership should be a recorded ref, not only an inference

**Status: fixed and locally verified.** The #84 refusal infers a tag's owner from history reachability,
which is correct but implicit: nothing in the repository records which remote published a tag, so a
consumer cannot answer "who published v2" without replaying the reachability check. A pull now also
mirrors every tag it records under the publishing remote's own namespace,
`refs/remotes/REMOTE/tags/NAME` (`internal/gitlocal/remote.go`, `RecordRemoteRefs`): the ordinary tag
stays where `git tag`, checkout and describe read it, and the mirror is a ref lookup for the owner. A
mirrored tag the remote stops publishing is forgotten with its heads (`pruneRemoteHeads`), and other
remotes' mirrors are never touched. Decision from the #84 review: keep the shared namespace and the
clobber refusal — that is Git's own model, and the namespaced copy is additive, not a replacement.
`TestRecordRemoteRefsMirrorsTagsUnderTheRemote` and
`TestRecordRemoteRefsPrunesMirroredTagsTheRemoteDropped` failed before the change.

### Acceptance

1. A beacon pull that records `refs/tags/NAME` also writes `refs/remotes/REMOTE/tags/NAME` with the same
   object id, and no other remote's namespace gains a tag.
2. A pull whose publication dropped a tag forgets that remote's mirrored copy; the ordinary tag stays.
3. `git fetch` through the helper keeps writing only Git's own refs; the mirror is got's bookkeeping.

## 43. `got pull` over an ordinary Git URL must work

**Status: fixed and locally verified.** `got remote add` accepts any URL (a repository got publishes can
keep an `https` origin), but `got pull NAME` handed that URL to the beacon resolver, which failed on a
web URL with "got has no pointer feed over HTTP" — a correct statement about beacons and a useless answer
for a remote Git can fetch. A remote whose URL is an ordinary Git URL — `https://`, `ssh://`, `git://`,
`file://` or `user@host:path` — now routes through canonical Git's own `git fetch --prune NAME`
(`cmd/got/pull_giturl.go`): tracking heads under `refs/remotes/NAME/`, tags auto-followed into the shared
tag namespace, deleted heads pruned, then the same fast-forward or `--merge` integration as a beacon pull.
The #42 tag mirror is written there too, from `ls-remote --tags`. Explicit `--pointer`/`--magnet`/…
flags keep the beacon path regardless of URL. Without a `git` binary the pull is refused with the beacon
remedy, because the no-Git guarantee belongs to the beacon path. Routing is pinned by
`TestPlainGitURLClassifiesLocators`; the end-to-end cases are `TestRunPullPlainGitURLFastForwards`,
`TestRunPullPlainGitURLMissingBranch` and `TestGitURLPullMirrorsTagsOnlyFromTheSelectedRemote`, all
failing before the change.

### Acceptance

1. `got pull` on a checkout whose remote URL is `file://`, `https://` or an ssh form fetches through git
   and integrates the checked-out branch, with `--merge` behaving as for beacons.
2. Beacon locators — including a bare pointer path — never take the plain-Git path.
3. Without git on PATH the error names both remedies: install Git, or re-point the remote at a beacon.

## 44. Nothing stops a misconfigured upstream from pushing to main — #88

**Status: fixed and locally verified.** #75 made pull requests mandatory with no direct commits or
pushes to `main`, but nothing enforced it in the clone: `branch.fix/X.merge=refs/heads/main` (set by
`git branch --set-upstream-to` or inherited) combined with `push.default=tracking` made
`git push -u origin fix/X` land the branch's commits on `main` directly — which is exactly how
d64ce68, 8f27451 and cc34b6e reached `main` without a pull request. The versioned hooks in
`.githooks/` now refuse it twice: `pre-commit` refuses a commit made on `main`, and `pre-push` refuses
any push updating `refs/heads/main` — checked on the **remote ref**, not the local branch name, so the
upstream misconfiguration cannot slip past. `--no-verify` stays as the visible, deliberate override.
`make hooks` installs them (`git config core.hooksPath .githooks`); GitHub Actions pushes tags and
merges server-side, unaffected. `internal/githooks` pins all three behaviours against throwaway
repositories, including the exact misconfigured-upstream push that caused the accident, and failed
before the hooks existed. Main remains unprotected server-side; the recommended complement is a
GitHub branch-protection rule requiring pull requests.

### Acceptance

1. `git commit` on `main` is refused with the branch remedy named; the same commit on a branch passes.
2. `git push` that updates `refs/heads/main` — from any local branch, including one whose upstream is
   `main` under `push.default=tracking` — is refused; the same branch pushed to its own name passes.
3. `--no-verify` bypasses both, visibly and deliberately.

## 45. `got publish` outside a Git repository exposes engine diagnostics

**Status: fixed and validated.** `gitx.Runner.Open` now translates Git's missing-repository failure into the
engine-independent `gitops.ErrNotARepository`; `gitlocal.ErrNotARepository` aliases the same error, so callers
can classify either backend consistently. The user-facing error says `not a git repository` and names `got init`
or `--repo` as the next action instead of exposing `rev-parse` and an exit status.
`TestPublishOutsideRepositoryHasInitRemedy` checks the classification, remedy, and absence of engine detail.

## 46. `got commit` rejects Git's attached `-mMESSAGE` spelling

**Status: fixed and validated.** The commit flag parser expands `-mMESSAGE` to `-m MESSAGE` before common flag
reordering, while leaving arguments after `--` literal. `TestCommitAcceptsAttachedMessage` reads the resulting
commit subject through canonical Git. The two-machine validation fixture also used
`got commit -mPublic-internet-validation`; the remote clone verified commit
`77ec1b79b5a85cc617e811c73a088c375399b743` with subject `Public-internet-validation`.

## 47. Beacon-only clone cannot discover a usable publisher address

**Status: fixed and validated on the reported two-machine topology.** The signed BEP-44 name item named only the
snapshot info-hash. Beacon consumers therefore depended on BEP-5/tracker discovery, which could return only an
unreachable NAT address even though the publisher had a dialable local address. Publishers now also sign an
auxiliary `got/v1/peers` record containing the live seeder addresses. Its sequence and snapshot hash must exactly
match the ordinary name item; hints affect availability, never content trust. Direct and daemon publishers refresh
it, consumers try it before ordinary peer discovery, and older publishers retain the BEP-5 fallback.
`--no-announce` publishes neither peer hints nor ordinary peer announces while continuing the signed name item.

`TestResolveUsesSignedPeerHints` performs a real snapshot torrent transfer through separate loopback DHT nodes
with no BEP-5 announce. `TestNameItemPublisherAddsCurrentPeerHints` checks daemon refreshes, and
`TestNoAnnounceStillRefreshesNameItems` pins the silence boundary. The end-to-end check used the default public
DHT, `--no-tracker`, fresh remote HOME/cache, no packed link, and no explicit peer flag. On
`muaddib@192.168.0.218`, beacon-only `got clone` exited 0 and verified the publisher's exact commit. Publisher
logs recorded snapshot and chunk uploads to `192.168.0.218`.

Validation boundary: both hosts report WAN address `81.164.148.85`, so this proves public-DHT discovery and the
reported LAN transfer, not an independent-WAN path. A forced public-IP-only TCP probe timed out and UPnP found no
usable gateway mapping; transfers from another network still require a reachable router forwarding or mapping.

## 48. Publish and clone can remain silent during slow network work

**Status: fixed and validated.** Both commands now report activity after 250 ms when preparation, resolution, or
fetching is still running; fast commands keep their existing output. Stopping the reporter is idempotent and
synchronized, preventing late writes after command completion. `TestPublishReportsSlowActivity` uses a delayed
tracker-list server and `TestCloneWithoutTargetReportsSlowResolution` uses an unreachable snapshot peer. The
real two-machine run also emitted `still preparing publication` on the publisher and
`still resolving repository or fetching snapshot` on the remote client before its successful clone.

## 49. Foreground `--advertise` does not reach the seeder

**Status: fixed and validated.** The public-endpoint validation exposed this additional wiring defect: direct
`got publish --advertise 81.164.148.85` still printed only `192.168.0.137`. The option now travels through
`publish.Options` and `seed.Options` into each torrent peer, with `GOT_ADVERTISE` as fallback and the explicit
flag taking precedence. `TestPublishHonoursAdvertise` checks the published address, and
`TestAdvertiseFromDHTFlags` checks precedence. A real foreground publication subsequently printed only
`seeders [81.164.148.85:62418]`. Reachability of that forced address remains subject to the router limitation
recorded in #47; the flag wiring itself is verified.

## 50. Terminal documentation can drift from current command output

**Status: fixed and validated.** The checked-in recording was stale after slow-work activity reporting:
`make record-terminals-check` rejected `publisher-publish` after documented dynamic-value normalization and
blocked the E2E suite before its tests ran. A fresh 62-execution recording and all generated excerpts now retain
the real publish/clone activity lines. The documentation audit also corrected the signed-source-directory clone
destination, the beacon handed to the recorded consumer, current publication/upload field explanations, and the
mapping of explicitly historical `repository`/`share` labels to `beacon`/`packed`.

Validation: `make record-terminals-check` replayed all 62 executions successfully; `make terminals-check`,
`make site` (27 documents, 36 HTML pages, 1,280 checked local links), `go test ./...`, and `go vet ./...` pass.
`make check` also passed vet (including E2E-tagged sources), static analysis, license/header checks, uncached
tests, release-tag checks, all six cross-build targets, terminal freshness, and site generation.
`go test -tags e2e ./internal/e2e -count=1 -v` passed in 328.168 seconds. A combined `make e2e` attempt exceeded
the 300-second command limit; the same terminal-replay and E2E-package steps passed when run separately.

### Acceptance

1. The defect and its documentation-wide scope are recorded here and in `docs/plan/documentation.md`.
2. Every generated terminal source and every user-facing console/text transcript is reviewed against the current
   recording; mismatched output and field explanations are corrected rather than normalized away.
3. `make record-terminals-check`, terminal-document generation in check mode, site generation, and `go test ./...`
   pass on the committed result, with any validation boundary stated explicitly.
