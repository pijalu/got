# Bugs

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
