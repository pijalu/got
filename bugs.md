# Bugs

Resolved items 1–27 are listed in the [bug archive](docs/bugs-archive.md), which points to the complete
original log at an immutable commit.

## 28. Lead documentation with tasks, then advanced modifiers — #66

**Status: fixed and locally verified for #66.** The landing page's first publication section explained that `--repo` and `--user` were unnecessary before it showed the basic `got publish` task. Outside-checkout tabs also competed with the ordinary publish and pull procedures, and identity overrides appeared in opening publisher instructions. The landing page, focused guides, README, and agent manual now lead with the basic task and place explicit repository and identity modifiers after it in labelled advanced sections. The original recorded commands and output are unchanged. Resolved items 1–27 now have an archive index pointing to their complete original log at immutable commit `d69d2c6`.

The reading-order regression failed before the change on all six affected sources and now passes from `internal/docsgen/reading_order_test.go`. The complete `internal/docsgen` suite, terminal freshness check, and site generation pass with 27 documents, 36 HTML pages, and 1,229 validated local links. `make check` passed in 170.77 seconds after the new test was split into a focused file to satisfy the complexity gate; `make e2e` passed in 265.00 seconds with all 53 recorded executions matching. Chromium verified the reading order on every affected page, followed the landing page's advanced-section link, found no console errors, and found no horizontal overflow at 320px or 390px in light and dark schemes.

### Acceptance

1. Lead the landing page and publisher/consumer workflows with the basic current-checkout commands and their results.
2. Move outside-checkout `--repo` examples and optional identity overrides into explicitly labelled advanced sections after the ordinary workflow; retain required identity setup in the basic path.
3. Apply the same reading order to the README and agent manual without removing advanced/reference material, real recordings, links, or security guidance.
4. Add reading-order regressions and require documentation checks, full gates, browser review, green CI/Pages, and live-site verification.

## 29. Clarify when `got` and `git-remote-got` are required — #67

**Status: fixed for #67; see the GitHub issue for commit, CI, Pages, and live-deployment evidence.** The Install page and agent manual said both binaries were required unconditionally, while the Git integration guide said even plain Git needed both. The implementation instead uses `got` alone for got-only local/publish/pull operations and no-Git clones. `git-remote-got` is the remote helper for plain Git `got::` operations, Git-backed `got clone`, and `got push`; plain Git does not invoke the `got` CLI.

The documentation now defines both roles, recommends matching versions for complete interoperability, and provides a five-row workflow matrix. The agent manual, Git guide, publishing guide/troubleshooting, push prerequisites, and command help now use the same workflow-specific requirements. New documentation and CLI-help regressions passed, as did got-only/no-Git command tests, site generation (27 documents, 36 pages, 1,231 local links), and terminal freshness. Desktop and 390/320-pixel browser checks found all five matrix rows and the role/prerequisite text, with no page overflow or console errors. `make check` passed in 173.07s; `make e2e` passed in 266.12s with all 53 terminal recordings matching and the loopback E2E package passing.

### Acceptance

1. Recommend installing matching versions of both for complete interoperability, but state that both are not required for every workflow.
2. Explain the main-CLI and remote-helper roles and provide a concise workflow/requirements matrix, including plain Git without the `got` CLI.
3. Document helper discovery accurately and correct the agent manual, Git guide, publishing guide/troubleshooting, and push prerequisites.
4. Add documentation regressions and complete local, browser, CI, Pages, and live verification.

## 30. Replace the odd GitHub icon drawing — #68

**Status: fixed and locally verified for #68.** The header's accessible repository link used an unexpected filled 16×16 drawing in `docs/layouts/partials/github-repository.html`. The canonical partial now uses the exact maintainer-supplied `<path>` with its required 24×24 viewBox. The repository URL, accessible name/title, visible GitHub label, decorative-SVG semantics, 20×20 dimensions, current-color fill, and responsive header CSS are unchanged.

The focused generated-site regression failed before the change on the landing page, README, Install page, and reference topic, reporting both the old viewBox and old path on each page. It now passes, as do the complete `internal/docsgen` suite and site generation with 27 documents, 36 HTML pages, and 1,231 validated local links. `make check` passed in 168.22 seconds; `make e2e` passed in 263.25 seconds with all 53 recorded executions matching and the loopback E2E package passing in 218.973 seconds. Chromium verified exact path equality, one fully in-bounds vector, the canonical link and accessible name, hidden/non-focusable SVG semantics, and a 20×20 rendered icon at 1440px, 390px, and 320px in light and dark schemes. Desktop/mobile screenshots showed the new mark without clipping; no horizontal document overflow or console errors/warnings occurred.

### Acceptance

1. Use the exact maintainer-supplied path in the canonical GitHub-link partial and update its incompatible viewBox to 24×24.
2. Preserve the repository link, accessible name, visible label, hidden decorative SVG, and existing responsive sizing.
3. Add focused rendering regressions for the exact vector and link semantics, then pass the required full gates and desktop/mobile browser checks.
4. Commit and push the fix, require green CI/Pages, verify the live deployment, and close #68 with evidence.

## 31. Split serial CI gates into parallel jobs — #69

**Status: implemented for #69; final pushed timing, Pages, deployment, and live evidence are recorded on the GitHub issue.** CI run [47872341828](https://github.com/pijalu/got/actions/runs/47872341828) executed Ubuntu validation for 14m27s: `make check` took 9m50s and `make e2e` then took 4m11s. Run [47860366804](https://github.com/pijalu/got/actions/runs/47860366804) confirmed the same serial critical path on Ubuntu and macOS. The icon run's macOS job separately waited in the external runner queue and was cancelled without checkout; that wait was not executable test time.

The Unix matrix now expands both `check` and `e2e` on both Ubuntu and macOS, creating four independent jobs without removing either command or platform. Only `check` installs the pinned lint/documentation toolchain because `make e2e` does not depend on it. Native Windows build/vet/unit tests, Docker NAT/UPnP/independent-client network proofs, and the Pages workflow remain unchanged. The issue records the baseline, rejected coverage-reducing alternative, local validation, and queue-separated pushed-run measurements.

### Acceptance

1. Run `make check` and `make e2e` independently on both Ubuntu and macOS, preserving every existing Unix gate.
2. Preserve native Windows, Docker network, and Pages coverage without weakening any test or timeout.
3. Pass actionlint, local `make check`, and local `make e2e` before committing and pushing with `Fixes #69`.
4. Measure executing jobs separately from pre-checkout runner waits; require a green sub-14-minute executing critical path, green Pages, and live deployment evidence before closing #69 and updating #68.

## 32. Resolve inferred clone names from the signed publication — #71

**Status: fixed and locally verified; pushed CI evidence pending.** `cloneLocation` copied locator text into the omitted checkout directory, so a repository published from `test` and shared as `gotp1:…` cloned into a `got1…` directory. Snapshot v1 now signs a required top-level `name` containing the source directory basename. Both clone engines resolve and verify the snapshot before choosing an omitted destination; an explicit DIRECTORY still skips that step. No temporary checkout is allocated, and resolver closure covers success, verification failure, and cancellation.

The packed-link regression initially failed because `clones/test` did not exist and canonical Git reported `Cloning into 'got1…'`. It now passes, as do the no-Git packed-link clone, name tamper/safety checks, and the original explicit-destination coverage. The source name is a required part of the default signed message, not an extension or compatibility fallback. All 53 terminal recordings were regenerated and replayed; `make check` passed in 190.38s and the full `make e2e` passed in 259.15s.

### Acceptance

1. Clone a repository named `test` from only its packed link into `test`, with canonical Git and with no Git executable on PATH.
2. Sign and require a safe source directory name in snapshot v1; reject tampering and path traversal.
3. Preserve explicit destinations, close resolution resources on cancellation, and avoid temporary checkout cleanup hazards.
4. Refresh recorded examples, pass `make check` and `make e2e`, push with `Fixes #71`, and require green pushed CI.

## 33. Show both workflows and keep private endpoints off the landing page — #72

**Status: fixed and locally verified for #72; pushed deployment evidence pending.** The landing page featured only a publisher recording, including its private test tracker's loopback URL and the recording host's LAN seeder in the magnet and `seeders` output. It had no consumer workflow or explanation of which publication fields mattered. The page now has adjacent publish and consume sections, a recorded clone, explanations of the share token, repository identity, sequence, seeders, trackers, chunks, and pointer, and explicit public-DHT/default-tracker and reachable-seeder guidance. Its publisher terminal is an exact-line excerpt of the real recording; private endpoint lines are omitted rather than replaced with invented output. The complete disclosed recording remains on the transcript page.

The landing and terminal-excerpt regressions failed before the change, including on all four private-endpoint forms. Focused and complete `internal/docsgen` tests, terminal freshness, and generated-site link validation now pass. A live zero-override smoke selected public trackers and resolved the public repository item; an independent public DHT probe then returned both externally observed peer addresses (`81.164.148.85:57877` and `:57885`). This host had no proven NAT mapping, so its public-address-only clone could not connect; that is the documented reachability prerequisite, not evidence for replacing the address with an unverified public IP. The real NAT/UPnP share-token clone passed after the separate #73 harness correction.

### Acceptance

1. Show real publish and consume workflows on the landing page and explain the important output fields and consumer verification/update results.
2. Keep loopback/LAN capture endpoints out of the landing example without fabricating terminal output; disclose the private recording and distinguish production defaults from reachability requirements.
3. Verify public DHT/default tracker behavior directly and prove mapped public-style seeding across the real NAT E2E.
4. Pass documentation and full project gates, review the generated site, push with `Fixes #72`, and verify CI/Pages/live deployment.

## 34. Keep the isolated NAT E2E off public trackers — #73

**Status: fixed and locally verified for #73.** The network-namespace scenario has no Internet route, but its offline publisher and consumers still resolved and announced to the public default tracker list. Both initial runs timed out after five minutes; the manual-forward clone finished, while the UPnP share-token clone remained blocked with unrelated public tracker-list refresh warnings. The isolated scenario now exports `GOT_NO_TRACKER=1` to every process, including daemon handoffs, leaving its production binaries, packed share token, UPnP mapping, and transfer assertions unchanged.

With that explicit isolation, `make e2e-nat` passed in 39 seconds. The manually forwarded clone verified and crossed the router's packet counter; the second consumer cloned using only the share token through the gateway-created UPnP mapping and verified the same HEAD. No public tracker refresh warning occurred. Public-default behavior remains covered independently by configuration tests and the live public DHT/tracker smoke in #72.

### Acceptance

1. Reproduce the public tracker dependency in the otherwise isolated NAT scenario before changing it.
2. Disable trackers for the whole namespace test without weakening its direct-forward, UPnP, share-token, or integrity assertions.
3. Pass `sh -n scripts/e2e-nat.sh` and the complete `make e2e-nat` scenario, then run the full project gates and pushed CI.

## 35. Restore the landing page to documentation sidebars — #77

**Status: fixed and locally verified for #77.** The shared documentation table of contents had no link to the [project landing page](https://pijalu.github.io/got/index.html): a live HTML check restricted to `<aside id="documentation-sidebar">` found no `href="../index.html"` on Install, Quick start, or Command reference, and the generated site reproduced it on every page that renders the sidebar. The separate header brand/Home and breadcrumb links still reached the landing page, but they were outside the sidebar.

The fix lives in the shared sidebar partial, `docs/layouts/partials/sidebar.html`, which now leads its topic list with one `Project home` link to the landing page (the same relative URL the header brand uses on that page), with a `.nav-landing` rule in `docs/assets/site.css`. No documentation page or navigation data changed, so topic ordering, current-topic/current-page marks, the responsive sidebar, and the header and breadcrumb links are untouched. The regression `TestDocumentationSidebarLinksLandingPage` in `internal/docsgen/navigation_test.go` covers Install, Quick start, Command reference, the README page and the Agents topic route: it requires exactly one landing link ahead of the first topic in each sidebar and none on the landing page itself. It failed before the change on all five pages and passes now; the complete `internal/docsgen` suite passes.

### Acceptance

1. Add one clearly labelled landing-page link to the shared sidebar on Install and every other documentation page.
2. Preserve topic ordering, current-topic/current-page behavior, responsive sidebar behavior, and the existing header and breadcrumb links.
3. Add a generated-site regression covering Install and at least one other documentation page, then pass the required project gates and verify the deployed Pages site.

## 36. Select the named pull remote and preserve its refs — #82

**Status: fixed and locally verified for #82.** `got remote add` could retain multiple sources, but
`got pull upstream` ignored `upstream`, read `origin`, and accepted extra positional names. The apply
path also hard-coded `refs/remotes/origin/*`. A two-remote reproduction asked for upstream but failed
with `stat …/missing-origin.json: no such file or directory` instead of contacting that source. The
regression failed before the change and now covers explicit
selection, ambiguous arguments, per-remote ref isolation, and named-remote divergence remedies.

The fix selects origin only by default, refuses unknown or ambiguous selections, records heads under
the chosen remote, and adds the previously recommended `got remote set-url`. Multi-process E2E covers
Git fetch and no-Git pull from a second beacon after upstream stops, plus a read-only beacon clone
initializing and publishing a distinct fork identity. Cross-beacon upload counters prove both the
upstream and fork-only seeders contribute verified chunks.

## 37. Never move a tag another remote's history holds — #84

**Status: fixed and locally verified for #84.** `got pull fork` recorded the selected remote's heads
under `refs/remotes/fork/*` but wrote every published tag into the shared `refs/tags/*` namespace
unconditionally, so a fork publishing `v1` with another target silently rewrote the tag the upstream
signed. Canonical `git fetch` refuses to clobber a tag. The regression (`TestRecordRemoteRefsRefusesTag
OwnedByAnotherRemote`, `TestApplyMirrorRefusesTagOwnedByAnotherRemote`) moved `v1` before the change and
now requires the refusal before any ref is written, with `got tag -d v1` named as the remedy, while a
remote may still move a tag inside its own history. Review location at 95bd4bd: `internal/gitlocal/remote.go:68`
(`RecordRemoteRefs` wrote every tag with `SetReference`, no ownership check).

The fix checks every tag the publication would move against the commits recorded under the other
remotes' `refs/remotes/*`: a target reachable from one of them is refused, everything else is recorded as
before. With a single remote the check never fires. Help, troubleshooting, the Git guide, the agent
manual and plan.md state the rule.

### Acceptance

1. A pull from REMOTE never moves a tag whose current target is a commit inside another remote's recorded history; it fails before writing any ref and names the tag and the remedy.
2. A tag inside REMOTE's own history, a new tag, and a local tag no other remote reaches are recorded as before; single-origin behaviour is unchanged.
3. The rule is documented in the command help, the troubleshooting guide and the normative plan.

## 38. Forget the heads a beacon stopped publishing — #85

**Status: fixed and locally verified for #85.** `RecordRemoteRefs` never removed `refs/remotes/REMOTE/*`
entries for heads absent from the new snapshot, so a branch the fork deleted stayed selectable for `got
merge` and `got rebase` forever. The regression (`TestRecordRemoteRefsPrunesHeadsTheRemoteStopped
Publishing`) kept `origin/main` after origin published only `topic`, and now requires it gone, `topic`
recorded, the symbolic `origin/HEAD` and every other remote untouched. Review location at 95bd4bd:
`internal/gitlocal/remote.go:72` (`RecordRemoteRefs` returned without pruning `refs/remotes/REMOTE/*`).

### Acceptance

1. After `got pull REMOTE`, `refs/remotes/REMOTE/*` holds exactly the heads the snapshot publishes.
2. `refs/remotes/REMOTE/HEAD` and other remotes' refs are never removed.

## 39. Refuse an invalid remote name where git refuses it — #86

**Status: fixed and locally verified for #86.** `got remote add .. got::got1…` was accepted (`git
remote add ..` refuses), and a name that cannot form a ref, such as `bad name`, failed only inside the
pull after the download. `ValidateRemoteName` now applies git's nickname rules — not empty, `.`, `..`, a
leading `-`, and a valid `refs/remotes/NAME/HEAD` — at `got remote add`, and `got pull NAME` refuses a
hand-edited name before resolving anything. `TestAddRemoteRefusesNamesGitRefuses`,
`TestRemoteAddRefusesInvalidRemoteName` and `TestRunPullRejectsInvalidRemoteNameBeforeResolving` cover
both paths. Review location at 95bd4bd: `internal/gitlocal/remote.go:77` (`AddRemote` wrote any
name) and `cmd/got/pull.go:201-203` (`pullLocator` resolved a configured name before any check).

### Acceptance

1. `got remote add` refuses every name `git remote add` refuses, before writing configuration.
2. `got pull NAME` refuses such a name from an existing configuration before any discovery or transfer.

## 40. `got remote set-url` keeps the remote's other URLs and push URLs — #87

**Status: fixed and locally verified for #87.** `SetRemoteURL` replaced the remote's whole URL list, so a
remote with a second fetch URL lost it. Rewriting through go-git's remote list turned out to be wrong
for two further reasons, found while fixing: the list folds push URLs into fetch URLs (a round trip
copies every push URL into a fetch URL), and the list setter keeps surviving values in place and
appends the changed one last, so the old first URL stayed first for go-git's own reader — the one a
pull uses. `SetRemoteURL` now rewrites the first `url` option of `[remote "NAME"]` in the config
document in place, in one atomic write, exactly as `git remote set-url` does without `--all`.
`TestSetRemoteURLReplacesOnlyTheFirstURL` checks the file order, the untouched push URL, go-git's reading
order and `git fsck --strict`. Review location at 95bd4bd: `internal/gitlocal/remote.go:101`
(`SetRemoteURL` replaced the whole `URLs` list).

### Acceptance

1. Only the first fetch URL changes; later fetch URLs, push URLs and the fetch refspec stay in place.
2. go-git and canonical Git read the same first URL afterwards; the config is rewritten atomically.

## 41. `--follow` help named origin for every remote

**Status: fixed and locally verified.** `got pull upstream --follow` follows the selected remote's newest
publication, but the flag's help in `cmd/got/help.go:351` and `cmd/got/pull.go:52` (95bd4bd) said "the origin
repository", contradicting the named-remote model the same help topic describes. Both now say "the selected
remote". `TestPullFollowHelpNamesTheSelectedRemote` checks both spellings and failed before the change.

### Acceptance

1. `got help pull` and `got pull --help` describe `--follow` in terms of the selected remote.
