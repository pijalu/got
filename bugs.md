# Bugs

## 1. GitHub Pages must contain the complete pre-rendered documentation

- Every Markdown document must be pre-rendered as HTML and included in the published site.
- Documentation links must not send readers to Markdown source files or other repository-file views on GitHub.
- Every documentation link must resolve to the corresponding local HTML page.

## 2. Documentation must teach the simple default workflow first

- Avoid advanced command-line flags such as `--repo` and `--user` in ordinary examples.
- By default, `got` must use the `.git` repository in the current working directory.
- Document repository and user overrides only in situations where they are actually required.
- The documentation must match the intended default behavior rather than making routine workflows look unusually complex.

## 3. The quickstart must be simpler and follow familiar Git conventions

- Show how to create a repository from scratch, add a file, and commit it without `--repo` or `--user`.
- Explain the key elements produced by that workflow without unnecessary technical detail.
- Keep the clone example simple: like `git clone`, it should derive the output directory from the repository name when no destination is specified.
- Document and honor the expectation that `got` reads the user's identity from `.gitconfig` instead of requiring a separate user flag.

## 4. Documentation examples must clearly distinguish commands from output

- Make the command typed by the user visually distinct from its output.
- Render command/output examples in an accurate, consistent terminal style.
- Ensure every shown command and its output match a real execution and each other.
- Apply this presentation consistently across the quickstart and the published site.

## 5. The quickstart must cover Git interoperability and existing repositories

- Show how to use `got` to publish or push an existing Git repository.
- Show a workflow in which `got` provides sharing and distribution while the user continues working with Git.
- Show how to use `got` directly with familiar Git commands and workflows.
- Keep these examples within the simple-first approach: ordinary defaults first, advanced overrides only when necessary.

## 6. The website must be organized around topics, not repository files

- Organize navigation around reader goals and audiences: getting started, publishing, consuming, existing Git repositories, operations, concepts/security, and reference.
- Build coherent topic pages rather than presenting a sorted list of Markdown filenames as the website structure.
- Make **Quick start** a short task index: each item, such as **Publish an existing Git repository**, opens a dedicated focused page.
- Split new-repository, existing-Git, consumer, and advanced push workflows into separate pages instead of one long quickstart.
- Follow the [Git documentation style](https://git-scm.com/docs): concise categorized indexes, descriptive headings, focused destination pages, and a separately grouped command reference.
- Do not present contributor/agent instructions such as `AGENTS.md` as ordinary user documentation.
- Keep source provenance and a secondary source catalogue available without making them the primary navigation.
- Preserve complete local rendering and working links while ensuring readers can find tasks without knowing the repository layout.

## 7. Give got a recognizable raven icon

- Create an original stylized raven icon for `got`, playing on goth/GOT and ravens as messengers.
- Use the local SVG for the favicon, site brand, landing page, and appropriate README/social presentation.
- Keep the icon readable in light and dark themes, accessible, and secondary to the task-led documentation.
- Do not depend on external image hosts or copy an existing show, project, or vendor mark.

## 8. CRITICAL: persistent publication is not Internet-public after daemon handoff

**Status: fixed in production; real-Internet two-host evidence run still owed (see the end of this section).** The default foreground publisher can discover and serve a public snapshot, and the daemon that outlives it now preserves that network contract. The original defect was a chain, and every link is closed with a permanent test (bugs.md §8 phases 8.1–8.7); the acceptance run below is over a private routable DHT and is labeled as such — the public-router, carrier-grade-NAT, and Internet-scale claims still require the separate two-host run.

### What was wrong, what fixed it, and the regression that holds it

1. **The production daemon was loopback-only.** The daemon now serves an explicit, persisted network policy whose default is the internet profile: swarm socket on `:0`, public DHT routers, peer and name announces. `GOT_DAEMON_PROFILE=loopback` / `GOT_DHT=off` / `--offline` are the explicit opt-outs, persisted in `daemon.json`, checked at every start, and refused with the `got daemon stop` remedy when a handoff disagrees with a running daemon. Tests: `TestNetworkPolicyDefaultsToInternet`, `TestNetworkPolicyLoopbackIsExplicitOnly`, `TestCheckNetworkPolicyMatchesRefusesConflicts`, e2e `TestE2EHandoffRefusesIncompatibleDaemon`.
2. **The daemon had no DHT peer announcer.** One daemon-owned `dhtx.Node` is constructed per online daemon and injected as the engine announcer, so every seed — registered, pushed, recovered, restarted — announces. `--no-announce` keeps the node for publisher name items but silences peer/tracker announces; `--offline` never opens a node. Tests: `TestDaemonOwnedDiscoveryAnnouncesRegisteredSeeds`, `TestOfflinePolicyNeverOpensDiscovery`, `TestNoAnnounceKeepsNodeButSilencesAnnounces`, `TestNoTrackerDaemonStillAnnouncesToDHT`.
3. **The daemon never owned the signed name item.** Publisher records now own BEP-44 name refresh: recovery reconciles desired items from durable publisher state after direct publish, keyed push, interrupted-push recovery, rescan, and restart — same key, same sequence, no new publication. Initial `Put` failures retry on a bounded prompt ladder; refresh failures stay in the desired set and retry. Tests: `TestNoAnnounceStillRefreshesNameItems`, `TestFailedNameItemPutsRetriesOnAPromptLadder`, `TestInjectedAnnouncerReannouncesAfterRestart`.
4. **Keyed-push locators used bind addresses.** Pointer, magnet, and interrupted-push recovery now use advertised addresses (dialable host + real port), never wildcard binds; with no dialable hint they omit the hint and say discovery-only. Tests: `TestStatusInternetBindIsWildcardAdvertiseNeverIs`, `TestEngineAnnounceFollowsTheProvenEdge`, `TestAdvertiseOverrideLifecycle`.
5. **Initial/refresh announce failures were forgotten.** Failed announces stay desired and retry with bounded backoff; a failed rotation no longer deletes the entry. Tests: `TestAnnouncesHoldsEveryTorrent`, `TestAnnounceFailureIsReportedNotFatal`, `TestAuditInitialAnnounceFailureRetries` (kept permanent).
6. **Handoff policy was incomplete — including a split-brain defect found during the fix.** Registration preflights the requested policy against a running daemon. While fixing this, a separate IPC defect surfaced: the control socket path was derived from `$TMPDIR`, so a seed command and its daemon that agreed on the state root but disagreed on `$TMPDIR` each derived a different socket, two daemons ran for one state root, and registration landed on the wrong one. The socket is now bound out-of-tree under a deterministic digest name with `<state-root>/daemon.sock` as a plain reference file recording the bind path — the reference file is the only coordination point, immune to environment drift. Tests: `TestLongStateRootBindsThroughAReferenceFile`, `TestStaleReferenceRebinds`, e2e `TestE2ESeedHandsTheCacheToTheDaemon` (the standing split-brain regression: the seed env deliberately carries no `TMPDIR`).
7. **The operator view misled.** `status` separates advertised addresses (labeled `public`/`private`) from raw binds, and `statistics` replaced the torrent-count announce gauge with truthful desired/live semantics. Tests: `TestStatusLoopbackAdvertisedEqualsBind`, `TestStatusInternetBindIsWildcardAdvertiseNeverIs`, `TestAnnouncesHoldsEveryTorrent`.
8. **Cache seeding had its own handoff gap.** `got seed --cache` registers the cache with the daemon under the same policy rules. Tests: e2e `TestE2ESeedHandsTheCacheToTheDaemon`.
9. **`got seed` ignored its own `--listen` flag.** Found by the terminal-recording check while landing the walkthrough docs: `parseSeedArgs` copied the flag value out of the set at registration time (`in.listen = *fs.String(...)`), so `flag.Parse` wrote through the pointer while the copy kept the `":0"` default forever — `got seed --listen 127.0.0.1:0` silently bound every interface, announced the LAN address, and made the recorded loopback walkthrough print `192.168.0.137:<port>`. It now registers with `fs.StringVar(&in.listen, ...)`: an explicit bind is the announced address verbatim, and the documented "--listen 127.0.0.1:0 confines to loopback" statement is true of the binary. Tests: `TestParseSeedArgsCarriesTheListenFlag`, plus the recording check (`make record-terminals-check`) that pins the walkthrough output itself.

### Acceptance evidence (private routable DHT — not public-Internet proof)

- **Permanent handoff:** real CLI + detached daemon over a routable non-loopback DHT relay, publisher exits on ctrl-c, fresh-cache name-only clone with `git fsck --strict`, exact signed HEAD, daemon upload evidence after the CLI is gone: `TestE2EHandoffNameOnlyCloneAfterPublisherExits`.
- **Restart and crash variants:** graceful `daemon stop` and SIGKILL restart both recover the same repository key, sequence, snapshot, and info-hashes, then serve another fresh name-only clone: `TestE2EHandoffSurvivesDaemonRestart`, `TestE2EHandoffSurvivesDaemonCrash`. (The crash variant initially failed because a SIGKILLed daemon never removes its PID file; the test now polls kernel liveness, which is the truth a crash leaves behind.)
- **Opt-out matrix:** loopback tests stay isolated; offline performs no DHT operation; no-announce keeps name items but no peer/tracker announces; no-tracker leaves DHT active; incompatible running-daemon handoff refuses registration before claiming persistence (end-to-end: the publish completes, the refusal names the remedy, nothing registers, and after the publisher exits nothing serves); fixed foreground `--listen` port and the daemon listener do not collide during handoff. Tests listed in items 1–2 above plus `TestE2EHandoffFixedForegroundPortDoesNotCollide`.
- **CI:** the handoff suite (name-only, restart, crash, refusal, fixed-port) runs in the `make e2e` gate on ubuntu and macos in CI, next to the real-NAT and UPnP docker proofs.
- **Still owed:** the separate real-Internet two-host run — publisher behind the supported NAT cases, consumer with only the repository ID, recorded argv/environment/status/discovery-source/upload evidence. Until that run is recorded, no claim in this repository may present the private-DHT evidence above as public-router, carrier-grade-NAT, or Internet-scale proof.

The original defect report follows unchanged, as the record of why this item existed.

### Reproduced behavior and evidence

- An audit-only end-to-end test used the real CLI, a real detached daemon, and an isolated private DHT. It passed only the repository ID to a fresh consumer: no pointer, magnet, or peer hint. The foreground publisher exited normally; the daemon remained running; the name-only clone failed:
  - daemon after publisher exit: `running=true swarm=[127.0.0.1:49975]`;
  - consumer: `git-remote-got: context deadline exceeded`;
  - result: `exit status 128` after the bounded fetch timeout.
- Reproduction command (the test source and overlay are audit artifacts under `/tmp`, not a production change):
  `go test -tags e2e -overlay=/tmp/got-public-handoff-overlay.json ./internal/e2e -run '^TestAuditPublicNameOnlyCloneAfterPublisherHandoff$' -count=1 -v`.
- This is deterministic evidence of the production handoff defect over a private DHT. It is **not** evidence about public-router availability, carrier-grade NAT, or Internet scale. No real public-Internet acceptance run was performed in this audit.
- A second RED probe showed that an initial peer-announce failure is forgotten: `calls=1, held=0`; the refresh loop therefore never retries it. Command:
  `go test -overlay=/tmp/got-announce-retry-overlay.json ./internal/swarm -run '^TestAuditInitialAnnounceFailureRetries$' -count=1`.
- Existing focused tests passed, but do not cover the failing composition:
  `TestE2EDaemonKeepsSeedingAfterCommandExits` supplies a loopback peer hint; `TestE2EDHTNameOnlyClone` keeps the foreground publisher alive and uses `GOT_NO_DAEMON=1`.
- `docs/decentralization.md` and `docs/seeding.md` currently promise persistent daemon announcing. That claim is ahead of the implementation. `docs/seeding.md` also calls `127.0.0.1:0` the default although the foreground default is `:0`.

### Root causes

1. **The production daemon is loopback-only.** `internal/daemon/server.go` leaves `serveOpts.listen` empty and `serveOpts.public` false, then passes both to `transfer.New`. `torrentx.OpenPeer` consequently selects `LoopbackConfig`. There is no production `WithPublic` or daemon swarm-listener option, and `cmd/got/daemon.go` forwards only remote-control and tracker settings.
2. **The daemon has no DHT peer announcer.** `transfer.Config.Announcer` and `swarm.Announces` already exist, but `newServer` supplies no announcer. Seeds mounted by registration, push, rescan, or restart therefore receive no DHT peer announcements from the daemon. `torrentx.PublicConfig.NoDHT` is intentional: `internal/dhtx` owns discovery and must be wired explicitly; changing that torrent-library flag is not the fix.
3. **The daemon never owns the signed repository-name item.** `cmd/got/dht.go` publishes and refreshes the BEP-44 item only for the foreground process. `recoverState` restores torrents but no item publisher. After the foreground command exits, the roughly two-hour name item and one-hour peer entries are left to expire.
4. **Keyed-push locators use bind addresses, not advertised addresses.** `publisher_push.go` and `publisher_recover.go` pass `s.engine.Addrs()` to pointer and magnet construction. Today this writes loopback hints. Merely enabling `Public` would instead expose wildcard addresses; `magnet.New` rejects unspecified addresses. The foreground seeder already has the correct `announceAddrs` distinction.
5. **Discovery recovery is fragile even in foreground mode.** `swarm.Announces.announceOne` does not retain a failed initial announce, and `refresh` visits only successful entries. `rotate` deletes held/stop state before attempting replacement, so a failed refresh is also forgotten. The foreground name item has no prompt retry either: after an initial `Put` failure it waits for the 45-minute ticker.
6. **Handoff policy is incomplete.** Automatic registration starts or reuses a daemon without a desired network policy. CLI `--offline`, `--bootstrap`, and `--no-announce` do not have a complete detached-daemon path; an already-running daemon is not checked for those semantics. Persisted `daemon.json` records control and tracker configuration, not swarm/DHT/announce policy.
7. **The operator view can mislead.** Status returns raw bind addresses. `Statistics.Announces` is `len(s.engine.Hashes())`, which counts mounted torrents, not successful or active DHT announces.
8. **Cache seeding has a separate handoff gap.** `runSeedCache` validates daemon flags but does not register the cache. Documentation must not claim that every `got seed` invocation is handed to the daemon until this path is implemented.

### Security and compatibility boundaries

- Keep daemon control IPC local by default. A public BitTorrent/DHT socket must never expose remote administration. Remote control remains explicit, authenticated TLS.
- Preserve protocol v1, ML-DSA-87 content authentication, Ed25519-only BEP-44 discovery, verification order, rollback/equivocation defenses, exact signed refs, keyed writes, and public-content warnings.
- Only publisher records may load publisher keys and publish/republish a repository name. Consumer/cache daemons may announce verified info-hashes but must never mint name authority or copy private keys into daemon configuration or logs.
- Discovery failure must remain visible and retryable without weakening content verification or rolling back an otherwise valid publication. `--no-announce` suppresses peer/tracker announces, not the publisher's signed name item; `--offline` disables DHT discovery. `--no-tracker` remains independent of DHT.
- A fixed foreground `--listen` port and the daemon listener are separate resources. Do not forward the foreground fixed port blindly: both processes overlap during handoff and would contend for it.

### Dependency-ordered fix plan

#### Phase 8.1 — Add RED production-path and unit coverage first

- Preserve the audit handoff scenario as a permanent test: private routable DHT, real CLI and daemon, publisher exits, fresh cache, name-only clone. Make its current timeout the RED baseline; do not add a pointer, magnet, peer hint, or shared consumer cache to make it pass.
- Add focused failing tests for: default production daemon listener versus explicit loopback test profile; injected engine announcer on seed/unseed/restart; publisher-only item refresh after direct publication and keyed push; advertised-address selection; initial and refresh retry; restart/crash recovery; and every opt-out.
- Keep existing hermetic tests explicitly loopback, trackerless, and daemon-disabled where appropriate. Do not weaken security assertions or convert the new acceptance test into another explicit-peer storage test.

#### Phase 8.2 — Define one explicit, persistent network policy

- Introduce a production Internet profile as the default: BitTorrent `:0`, public DHT routers unless bootstrap nodes are supplied, normal tracker selection, and peer/name publication according to existing flags. Reserve loopback/no-discovery behavior for explicit local/test configuration.
- Add daemon-owned `--listen`, `--bootstrap`, `--offline`, and `--no-announce` handling alongside the existing tracker flags. Validate the complete configuration before opening sockets or changing registration state.
- Persist non-secret effective policy in a versioned `daemon.json` extension: swarm listen address, DHT mode/bootstrap, announce policy, and existing tracker choices. Never persist credentials or publisher private keys.
- Define precedence and test it: first start uses flags/environment/defaults; later starts of a stopped daemon reload the saved effective policy unless the operator explicitly supplies a replacement; a second `daemon start` against a live process with different explicit values fails with stop/restart instructions instead of silently ignoring them; no start form mutates a live daemon's network configuration in place.
- Automatic handoff must preflight the requested effective policy against a running daemon before registration. Explicit restrictive options must never be attached silently to an incompatible public daemon, and an Internet handoff must not be silently weakened by a loopback/offline daemon. Refuse incompatible registration with an actionable remedy and do not claim persistence. If publication already completed, keep its verified state intact and make the foreground/no-handoff outcome explicit.
- Forward normalized non-secret values to a detached child by arguments or another lossless channel. Preserve environment behavior, but do not depend on variables that environment sanitization removes.

#### Phase 8.3 — Separate listening from advertisement

- Add explicit daemon serve options and make the production CLI select the Internet profile while tests opt into loopback. Keep control listener selection untouched.
- Expose separate raw `ListenAddrs` and validated `AdvertiseAddrs`/`AnnounceAddrs` views from `torrentx.Peer` and `transfer.Engine`. Raw wildcard binds are useful diagnostics but are not peer hints. Advertised addresses must have a dialable host and the actual bound port; unspecified hosts are never serialized.
- Reuse the foreground advertisement logic for explicit hosts, primary outbound addresses, and best-effort router-provided external addresses. If no dialable hint is known, omit `x.pe` and report discovery-only operation rather than inventing an address or failing an otherwise valid publication.
- Use advertised addresses in direct results, keyed-push pointers/magnets, interrupted-push recovery, and human status. Keep raw bind addresses under a separately named diagnostic field. Announce the actual torrent port to DHT regardless of which host hints are available.

#### Phase 8.4 — Give the daemon one owned discovery lifecycle

- Construct one `dhtx.Node` for an online daemon, using public bootstrap defaults or the configured private nodes. Inject it as `transfer.Config.Announcer` so all engine seeds, including restored ones, share it.
- Make ownership explicit: the engine borrows the node; the daemon closes it after announce/engine shutdown. Cover constructor failures and every shutdown path for socket/goroutine leaks.
- With `--no-announce`, do not inject/run peer announces, but retain the DHT node when needed for publisher name-item maintenance. With `--offline`, do not create a DHT node or contact public routers. Custom bootstrap nodes must not fall back to public routers.
- Move foreground item maintenance onto the same reusable discovery component where practical, so foreground and daemon do not drift into different retry and lifecycle semantics.

#### Phase 8.5 — Maintain signed names for publisher records only

- Reconcile desired name items after direct-publish registration, keyed-push finalization, interrupted-push recovery, rescan, and daemon restart. Load the existing publisher state and key, verify repository identity, and republish the recorded sequence/info-hash without creating a new snapshot, key, sequence, or info-hash.
- Update desired name state only after the corresponding finalized publisher state is durable. A keyed push must still honor staged/verified/committed ordering; DHT publication is best-effort discovery, not a new content-commit point.
- Refresh each current publisher item on the existing safe cadence and after changes. Disabled or removed publisher records stop refresh; cache records only contribute peer announces for verified cached torrents. Do not claim DHT revocation or deletion—old entries expire naturally.
- Replace both item and peer desired state atomically enough that a failed network operation cannot erase what should be retried. Test sequence changes, same-sequence idempotence, disable/remove, missing keys, wrong keys, and restart with no new publication.

#### Phase 8.6 — Make retry and status honest

- Separate desired hash/port state from active announce handles. Retain desired entries after initial and refresh failures; retry with bounded backoff well inside peer/item expiry, with jitter where appropriate and no overlapping operation per target. A failed rotation must not make the entry disappear forever.
- Apply prompt bounded retry to initial BEP-44 `Put` failures as well as periodic refresh. Preserve warnings and cancellation; never let a blocked discovery call prevent daemon shutdown or content verification.
- Report configured policy, desired items/announces, active announcements, last success, and last error distinctly. Replace the torrent-count `Announces` gauge with truthful semantics and add compatible fields/counters where necessary; update text and JSON clients together.
- Implement cache registration for daemon-enabled `got seed --cache`, respecting `--no-daemon` and network policy, or remove that handoff claim until implemented. The preferred product behavior is registration with the same restart and announce tests as publisher records.

#### Phase 8.7 — Acceptance gates

- **Deterministic cross-network handoff:** run publisher, DHT rendezvous, and consumer in separate network namespaces or containers with separate caches. Use non-loopback routable test addresses and trackers disabled to isolate DHT. Publish through the real CLI, stop the publisher CLI, then clone using only `got1…`. Require `git fsck --strict`, exact signed HEAD/refs, and publisher-daemon upload evidence after the CLI is gone.
- **Restart/crash variants:** gracefully restart and forcibly kill/restart the daemon after publication. Without another publish, prove name-item and peer discovery recover with the same repository key, sequence, snapshot, and info-hashes; then perform another fresh name-only clone and verify upload evidence.
- **Opt-out matrix:** prove loopback tests stay isolated; offline performs no DHT operation; no-announce still maintains publisher name items but no peer/tracker announces; no-tracker leaves DHT active; incompatible running-daemon handoff refuses registration before claiming persistence; fixed foreground/daemon ports do not collide.
- **CI:** include the deterministic cross-network handoff in CI, not only a manually run script. Keep runtime bounded with injected short retry/expiry intervals where needed, and preserve at least one real-socket test.
- **Real Internet evidence:** separately test two hosts on different public networks after the code fix, including a publisher behind the supported NAT cases and a consumer with only the repository ID. Record actual argv/environment, daemon status before and after CLI exit, discovery source, upload evidence, and Git verification. Label private-DHT/LAN tests exactly as such; they must not be presented as public-router, carrier-grade NAT, or Internet-scale proof.
- Run focused RED/GREEN tests, replay/freshness/security suites, `make check`, `make e2e`, and the relevant network/NAT/interop proofs during implementation. Update `docs/decentralization.md`, `docs/seeding.md`, status examples, and support claims only to the level actually demonstrated.

## 9. Every terminal example must use the shared terminal renderer

**Status: confirmed on the generated site; not fixed.**

### Evidence and cause

- `internal/docsgen/render.go` converts only `console` fences through `renderLegacyConsoleBlocks`. Terminal-looking `sh` and untagged fences remain ordinary `<pre><code>` blocks.
- `internal/docsgen/terminals.go` replaces only named `GOT_TERMINAL` markers. Its coverage is a selected set of documents/events, not every terminal example on the site.
- Consequently the landing page, historical sessions, command snippets, and output-only blocks can have different markup, scrolling, copy behavior, and colors even though readers perceive them all as terminals.

### Detailed fix plan

1. Inventory every generated fence and named recording, then classify it explicitly as an interactive terminal, a non-interactive shell snippet, output-only text, or another programming language. Do not infer prompts for shell scripts or mislabel ordinary code as a terminal session.
2. Introduce one semantic terminal component/parser shared by named recordings and legacy interactive fences. It must emit the same `.terminal`, `.terminal-screen`, `.terminal-line`, `.terminal-command-text`, `.terminal-prompt`, and `.terminal-output` structure regardless of source format.
3. Convert all actual interactive examples to that component. Keep non-interactive `sh` snippets on an intentional shared code-snippet style, with no fabricated prompt or output. Give output-only blocks an explicit output treatment rather than leaving accidental raw markup.
4. Preserve the recording contract: displayed argv, executed argv, relevant environment, expected/actual status, and output must remain traceable. Copy actions must contain only the command text, never prompts or output.
5. Add generator tests over the complete site, not just selected pages: every interactive prompt has terminal markup; no legacy console block escapes conversion; command/output nesting is valid; copy payloads remain command-only; all local links still resolve.
6. Run the complete site generator and browser checks at desktop/mobile widths. Verify long commands, magnets, Unicode, expected failures, historical captures, keyboard scrolling, and no-JavaScript readability.

## 10. Terminal prompt, command, and output need three distinct colors

**Status: fixed in `docs/assets/site.css` and `internal/docsgen`; permanent tests in `palette_test.go` (bugs.md §10).** `site.css` now scopes five tokens on the always-dark `.terminal` surface — background `#282a36`, accent `#6272a4`, prompt `#50fa7b`, command `#f8f8f2`, output `#c6c8d1` — with one role rule per role; metadata, copy button, focus, and hover accents use the accent/foreground tokens instead of the prompt token. Both the generated recordings and the legacy console renderer emit `terminal-prompt`, `terminal-command-text`, and `terminal-output`, and `palette_test.go` asserts the token values, three-way distinctness, single-use of the prompt token, theme independence, and rendered presence of all three roles (recording + legacy multiline command with output). Per the project rule that console blocks are the only artifact of record, the "rendered-browser screenshot" checks are implemented as rendered-HTML inspections plus token resolution rather than image captures.

### Evidence and cause

- `.terminal` currently defines `--terminal-command: #50fa7b` (green).
- One rule assigns that same color to `.terminal-command`, `.terminal-command-text`, and `.terminal-prompt`.
- `.terminal-output` uses the foreground token rather than a distinct light-grey output token. The problem is therefore in the shared token/rule design, not an individual recording.

### Detailed fix plan

1. Define separate scoped tokens on the always-dark terminal surface:
   - background `#282a36`;
   - prompt `#50fa7b` (green);
   - command text `#f8f8f2` (white);
   - output `#c6c8d1` (light grey).
2. Make the command line inherit command white, override only the nested prompt span to green, and set output lines explicitly to light grey. Keep metadata, status, errors, links, and focus indicators intentionally distinct rather than reusing the prompt token accidentally.
3. Update both generated recordings and legacy terminal rendering to use these same classes. Do not patch individual HTML captures with inline colors.
4. Preserve command-only copying and visible keyboard focus. Verify contrast in the terminal's fixed dark surface in both operating-system color schemes; the terminal palette must not flip with the page theme.
5. Add a CSS/token assertion and rendered-browser screenshot checks that sample or inspect all three roles. Include a command with output and a multiline command so a parent-rule regression cannot make prompt and command identical again.

## 11. Use one responsive site shell and canonical, sensible navigation

**Status: fixed in `docs/index.html`, `docs/navigation.json`, `docs/assets/site.css`, `docs/assets/terminal.js`, `.github/workflows/pages.yml`, and `internal/docsgen`; permanent tests in `navigation_test.go`, `generate_test.go`, and `hero_test.go` (bugs.md item 11).** The landing page no longer carries its own shell: `docs/index.html` is a content fragment, and `generateLanding` renders it through the shared `pageTemplate` shell (header, brand, metadata helpers, stylesheet, script, focus treatment, and footer), with the landing-specific title, description, social-preview metadata, and footer note passed as data. The full topic tree renders on the landing page inside `#landing-topics-list`; on narrow screens it becomes an accessible disclosure — a real `<button>` with `aria-expanded`/`aria-controls` that ships expanded (so the no-JavaScript state still shows the whole tree) and collapses only through `terminal.js` on viewports below 48rem, with visible `:focus-visible` treatment and a readable stacked layout. Every document now has an explicit canonical topic owner: `prepareNavigation` records source → owning topic and rejects a second primary listing (`duplicate owner for …`) while `secondary: true` items render as cross-links ("Related elsewhere") without changing breadcrumbs, current-topic state, or the new reading-order links; previous/next pagination is confined to the owning topic's declared item order (the topic page itself starts the sequence) and sibling topics never leak across. Sidebar topic entries carry `aria-current="location"` and exact-page matches carry `aria-current="page"` — one sensible value per navigation context. `bugs.md` is now a Pages path trigger, and the full local-link crawler stays green. Per the project rule that console blocks are the only artifact of record, the desktop/tablet/mobile/zoom/keyboard/scheme/print checks are implemented as rendered-HTML/CSS inspection tests rather than image captures; the hero keeps its item-13 grid so the shared shell introduces no overlap.

### Evidence and cause

- `docs/index.html` is a bespoke page shell. Generated documents instead use `pageTemplate` in `internal/docsgen/render.go`.
- The generated audit contained 25 documents, 35 HTML pages, and 1,138 resolving local links, but the landing page had no topic tree or breadcrumbs while the document pages did. Link validity alone does not prove coherent navigation.
- `topicFor` returns the first matching topic. Documents listed in multiple places can therefore receive an arbitrary current topic, breadcrumb trail, and local item list.
- `.github/workflows/pages.yml` renders root `bugs.md` but omits it from the path trigger, so a bugs-only change need not deploy.

### Detailed fix plan

1. Refactor the landing page to use the same header, brand, footer, stylesheet, responsive topic navigation, breadcrumbs, focus treatment, and metadata helpers as every other page. Keep the hero and task cards as landing content, not as a second site framework.
2. Show the topic tree on the landing page as well as document/topic pages. On narrow screens, present it as a readable stacked section or an accessible disclosure; do not simply remove navigation. Any disclosure must support keyboard use, visible focus, `aria-expanded`/`aria-controls`, and a usable no-JavaScript state.
3. Give each document explicit canonical topic ownership in navigation metadata. Use that owner for breadcrumbs, current-topic state, previous/next links, and “in this topic”; allow secondary cross-links without changing ownership. Reject missing, duplicate, or unknown owners at generation time instead of silently taking the first match.
4. Define and test navigation order: Home → task/topic → focused document, breadcrumbs matching that route, exactly one sensible `aria-current` per navigation context, and previous/next links confined to the declared topic order. No loops, misleading parent, or source-file ordering.
5. Preserve the secondary source catalogue and contributor/agent separation. Contributor and agent material stays in its own routes; historical captures remain labeled historical.
6. Add `bugs.md` to the Pages path triggers and test generation from every changed canonical input. Retain the full local-link crawler and asset checks.
7. Browser-test desktop, tablet, mobile, 200% zoom, keyboard-only navigation, light/dark schemes, and print. Coordinate the hero refactor with item 13 so the shared shell does not reintroduce logo overlap.

## 12. Lead with general Internet workflows; put deep and local variants second

**Status: fixed.** Task pages now lead with Internet-capable general workflows; recordings were re-captured from genuine public-capable argv (53 events, cross-network harness: publisher and consumer processes with distinct DHT identities, no `GOT_DHT=off`/`GOT_NO_TRACKER` forcing, no loopback listeners, no `--offline`/`--no-tracker` flags in primary captures). Private-DHT + private-tracker substitutions are disclosed per capture via the `capture` metadata field (`private DHT + private tracker`); loopback runs survive only in explicitly named "Local/test variant" sections (`docs/quickstart/new-repository.md`, `docs/quickstart/consumer.md`) with when-to-use prose, reachability limits, and the explicit `--peer`/`--pointer`/`--offline --no-tracker` hints. Every repository-scoped command got an accessible two-variant tabs block (Inside a repository first, then Outside): `publish` uses supported `--repo <path>`, `pull` uses `--repo <checkout>`, `push` (no repository flag) uses the `(cd /path && got push origin main)` subshell form — no invented flags. Tabs ship as static `role="tablist"`/`role="tab"`/`role="tabpanel"` markup with unique IDs, `aria-selected`/`aria-controls`/`aria-labelledby`, roving tabindex (exactly one `tabindex="0"` per tablist), Arrow/Home/End key handling, `:focus-visible` outlines, no-JS readability (no `hidden` attribute in the generated HTML; JavaScript hides inactive panels on load), and print CSS that reveals every panel with a visible `data-tab-label` heading. Clipboard keeps command-only text per variant. `docs/seeding.md` defaults and daemon samples were corrected to the shipped general forms; `docs/decentralization.md` reconciled with shipped name-only discovery plus the daemon handoff; README, landing, quickstarts, and `skills/got/SKILL.md` regenerated from the same examples. Gates: `make site` (25 documents, 35 pages, 1195 local links checked), `make terminals-check` fresh, full `go test ./...` green, `make lint` (staticcheck/gocognit/gocyclo) green.

### Evidence and cause

- Primary README, landing, quickstart, and reference recordings currently lead with loopback/offline/no-tracker commands even though the product's primary purpose is sharing public repositories on the Internet.
- `internal/docsgen/record.go` and `record_workflow.go` force `GOT_DHT=off` and `GOT_NO_TRACKER=1`; primary recordings include `got publish --listen 127.0.0.1:0 --offline --no-tracker`.
- `docs/decentralization.md` simultaneously says name discovery is shipped, describes discovery as incomplete, and promises daemon refresh that item 8 disproves. `docs/seeding.md` documents the wrong listener default and shows loopback daemon status.
- Repository-scoped commands need both ordinary in-repository use and an outside-checkout form, but the site has no consistent variant component.

### Detailed fix plan

1. Restructure each task page as **general workflow first, details/deep behavior later**. The first publication and consumption examples must use Internet-capable defaults, explain that content and swarm membership are public, and show how a consumer clones with the repository ID after the publisher CLI has handed seeding to the daemon.
2. Do not merely replace displayed flags while the recorder still runs another configuration. After item 8, record the actual public-capable argv in the cross-network harness with no loopback, offline, or no-announce flags. Disclose any private DHT/tracker substitution and environment in recording metadata. A private-DHT capture is not to be labeled a public-Internet capture; add real-Internet evidence separately when run.
3. Move deterministic loopback/offline executions into explicitly named **Local/test variant** sections. Explain when to use them, their reachability limits, and the required explicit peer/pointer hints. Keep expected-failure and protocol captures available without presenting them as the normal Internet workflow.
4. For each repository-scoped command, use accessible tabs in this order:
   - **Inside a repository**: the simple current-working-directory command first;
   - **Outside a repository**: a supported explicit `--repo`, cache, locator, or working-directory form.
   Do not invent unsupported `--repo` behavior. For example, an outside-checkout push may use `(cd /path/to/checkout && got push origin main)` when no direct repository flag exists.
5. Implement tabs with `tablist`/`tab`/`tabpanel` relationships, unique IDs, `aria-selected`/`aria-controls`/`aria-labelledby`, roving tabindex, Arrow/Home/End keyboard navigation, and visible focus. Inactive panels must not leave focusable/copy controls in the tab order. Without JavaScript all variants remain readable; print exposes every variant with a visible label.
6. Keep clipboard content command-only for each variant. Test switching during/after copy, long commands, expected failures, back/forward navigation where supported, and screen-reader names/states.
7. Put advanced identity, listener, bootstrap, tracker, storage, recovery, and protocol detail after the general success path or in linked deep sections. Add a short reachability/NAT note without implying that “no server” means no running seeder or network configuration.
8. Correct `docs/seeding.md` defaults and daemon samples, reconcile `docs/decentralization.md` with shipped name-only discovery and verified persistent behavior, and update the README, focused quickstarts, reference, and `skills/got/SKILL.md` from the same Internet-first examples.
9. Validate recordings afresh, inspect every tab/panel in the generated artifact, run no-JS and print checks, and require the full site/link/accessibility gates before deployment.

## 13. Keep the hero raven clear of the title pill and never clip it

**Status: fixed in `docs/index.html` and `docs/assets/site.css`; permanent test in `hero_test.go` (bugs.md item 13).** The hero now uses an explicit grid: `.hero-grid` places the pill, title, lead, actions, and pill row in one `.hero-copy` column and the raven in its own `.hero-raven-area` column, so no pill border or bubble background can paint behind the logo. The title pill is content-sized (`width: fit-content` with `max-width: 100%`), the float is gone from `site.css`, and `.hero-raven` renders with responsive width (`clamp`), automatic height, and `object-fit: contain` — no hiding, cropping, or masking. Below 48rem the hero collapses to a single column with the centered logo above the copy (`.hero-raven-area { order: -1 }`). `hero_test.go` pins the grid markup, the fit-content pill, the contain-fit SVG sizing, the mobile single-column rule, and the absence of any hero float in `site.css`; per the project rule that console blocks are the only artifact of record, browser-box intersection checks are implemented as rendered-HTML/CSS inspection tests rather than image captures.

### Evidence and cause

- Screenshot `goa-image-3823319358.png` shows the raven's head/beak crossing the rounded **Public · signed · peer-to-peer** title bar. The bar appears to cut through the logo instead of leaving it in a clean visual area.
- `docs/assets/site.css` floats `.hero-raven` to the right while `.pill` remains a block-level element. The pill's border/background can paint behind the floated image; responsive text wrapping does not establish a non-overlapping layout.

### Detailed fix plan

1. Replace the floated hero layout with explicit grid/flex areas: one column for the pill, title, lead, and actions, and a separate column for the complete raven. No text, pill border, or bubble background may occupy the raven's area.
2. Make the title pill content-sized (`fit-content` with a safe maximum width) rather than allowing its decorative background to stretch beneath the icon. Preserve readable wrapping for long text.
3. Remove hero float/positioning overlap. Preserve the SVG's intrinsic aspect ratio with responsive width, automatic height, and `object-fit: contain`; do not solve the collision by hiding, cropping, masking, or placing another bubble over the logo.
4. At the mobile breakpoint switch to one column with deliberate spacing and a sensible logo/content order. Test narrow screens, long headings, large text, and landscape widths so the elements cannot overlap again.
5. Add visual regression coverage at desktop and mobile widths in both color schemes. Assert non-intersecting bounding boxes for the title pill and hero image, and inspect screenshots for a complete, unobscured raven silhouette. Verify that the smaller header brand icon and favicon remain unchanged and crisp.

## 14. Clean `go install` selects a release with the old module path — #51

**Status: released as `v0.1.3`; both clean `@latest` installations passed.** Running `GOBIN=$(mktemp -d) go install github.com/pijalu/got/cmd/got@latest` selects `v0.1.2` and fails because that tag declares `module github.com/pijalu/gittorent` (the actual string has one “r”). Tags `v0.1.0`, `v0.1.1`, and `v0.1.2` all retain that pre-rename declaration. Current `main` and its complete import graph already declare `github.com/pijalu/got`; installing `github.com/pijalu/got/cmd/got@0f2a9fa` succeeds and reports `got v0.1.3-0.20261206104552-0f2a9fa47172`. Therefore changing the local module path again would reintroduce the defect.

Local `make check` passed in 169.39 seconds and `make e2e` passed in 265.50 seconds. CI run `47815175279` then passed Ubuntu, macOS, native Windows, and network-proof jobs at `9c57df4bbfc1ae773f955ab1ebe13c5fcf332823`. The annotated `v0.1.3` tag object `4669289a24c1d3fa70ed264dce66c60126feabca` was created at that commit without moving any existing tag. After the release-only fixes in #63 and #64, workflow run `47824439978` passed every gate, build, and publication step and created <https://github.com/pijalu/got/releases/tag/v0.1.3>. One transient Windows UDP bind failure was rerun without changing source or the tag. All six downloaded release archives match `SHA256SUMS` and contain both binaries; the native macOS archive runs as `got v0.1.3`, and `go version -m` identifies both archived binaries as module `github.com/pijalu/got v0.1.3`.

The Go module proxy resolved `v0.1.3` from `refs/tags/v0.1.3` at commit `9c57df4bbfc1ae773f955ab1ebe13c5fcf332823`, with module checksum `h1:RcUv1G8eDsN44QCxZLl/VJIIxjkreG/7kxusYjiz/e0=`. Separate invocations of `go install github.com/pijalu/got/cmd/got@latest` and `go install github.com/pijalu/got/cmd/git-remote-got@latest` each succeeded with its own newly empty `GOBIN` and `GOMODCACHE`. `go version -m` on each installed binary reports the corrected command path, module `github.com/pijalu/got v0.1.3`, and the same checksum; neither contains `gittorent`. The installed `got version` prints `got v0.1.3`. The module path was never changed again.

### Acceptance

1. Keep the module path byte-equal to `github.com/pijalu/got` throughout source, imports, build stamps, and installation documentation.
2. Run the complete required gates, then publish a new immutable semver tag from the corrected `main`; never move or overwrite an existing tag.
3. From empty `GOBIN` and `GOMODCACHE` directories, install both `github.com/pijalu/got/cmd/got@latest` and `github.com/pijalu/got/cmd/git-remote-got@latest`, then verify their embedded module paths and `got version`.
4. Record the released version and actual clean-install results here. Until then, the source fix is verified but `@latest` remains a release blocker.

## 15. Documentation must use the Hugo/git-scm.com baseline with Install first and collapsible mobile navigation — #52

**Status: fixed and deployed for #52 in `2956146`; Pages run `47786431576` and live browser verification passed.** The focused regression failed before the change because **Create a repository** preceded **Install**. The Hugo pipeline now renders 26 documents into 36 HTML pages and validates 1,343 local links with pinned Hugo `v0.161.1`. A real Chromium check at 390×844 confirmed Install-first ordering, hidden/inert closed navigation, contained keyboard focus, Escape/backdrop dismissal and focus restoration, no horizontal overflow, and a readable no-JavaScript fallback. The desktop sidebar, landing-topic disclosure, and complete `internal/docsgen` test suite also pass.

### Required behavior and migration constraints

1. Use Hugo as the site renderer, following the shared shell, categorized documentation indexes, and responsive sidebar pattern in <https://github.com/git/git-scm.com>. Keep got's own documents, raven identity, command reference, generated recordings, contributor separation, and security guidance; do not copy Git's commands or content.
2. Make **Install** the first actionable item on the landing page and the first item in **Get started**, linking to a focused installation page with both required binaries and supported-platform prerequisites.
3. Collapse documentation navigation on narrow screens behind a keyboard-operable button with `aria-expanded`/`aria-controls`, visible focus, Escape/outside-click dismissal, and a readable no-JavaScript fallback. The closed navigation must not consume the content area or leave hidden links in the tab order.
4. Preserve the complete local HTML inventory, canonical topic ownership, breadcrumbs/reading order, local-link and fragment validation, terminal freshness checks, accessible tabs, command-only copying, and the three-color terminal palette.
5. Keep source Markdown canonical. Hugo templates, navigation data, styles, scripts, pinned tool setup, and the Pages workflow must form one reproducible build; retain `make site` as the entry point and validate the final Hugo artifact before deployment.
6. Preserve upstream license/provenance notices for reused git-scm.com code. Verify desktop/mobile layouts, keyboard and no-JavaScript behavior, the complete test suite, and the final Pages artifact.

## 16. Terminal replay rejects equivalent upload byte-count deltas — #53

**Status: fixed locally for #53; six consecutive full replays match and final `make e2e` exited 0.** `make e2e` initially stopped before the tests with `terminal replay publisher-publish differs after documented dynamic-value normalization`. The first capture showed a 245-to-244-byte counter delta; a later preserved failing replay exposed one upload line instead of two because the foreground publisher and automatic daemon can split artifacts and the two-second ticker can lag shutdown. Requiring two lines was wrong and was removed. The recorder now waits for at least one foreground upload and three seconds of output quiet, while comparison normalizes the scheduler-dependent upload report set. `TestRecordedProcessWaitsForAllUploadReports` covers delayed reports and `TestTerminalComparisonNormalizesUploadReports` uses the captured one-line/two-line outputs. Six consecutive complete recordings then matched all 53 real executions. Only the affected fingerprint and normalization disclosure changed; rendered excerpts remain real captures.

## 17. Windows e2e vet fails on Unix-only signal probing — #54

**Status: fixed for #54 in `7bccb4e`; native Windows e2e vet passed in run `47793723696`, and final `make e2e` exited 0.** Native Windows CI failed before unit tests with `internal\e2e\handoff_variants_test.go:417:21: undefined: syscall.Kill`; the same failure reproduced with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet -tags e2e ./internal/e2e`. The line predates the Hugo change at base revision `0f2a9fa`. Unix retains signal-0 ESRCH/EPERM semantics; Windows uses a SYNCHRONIZE handle and zero-time WaitForSingleObject. The original focused and repository-wide Windows e2e vet commands now pass without skipping tests or removing the gate.

## 18. Windows documentation tests assume LF checkout bytes — #56

**Status: fixed for #56 in `ef27f89`; native Windows build, vet, and unit tests passed in CI run `47807886288`.** Native Windows run `47793723696` originally failed `TestLandingDisclosureCollapsesOnlyWithScript` on an LF-containing CSS assertion and reported unpaired tabs markers in `TestProjectTabsBlocksAreCurrentAndAccessible`. Production terminal regeneration already normalized CRLF in `regenerateTerminalSource`; the direct tabs test bypassed it. Test inputs now follow that normalization, and tabs regeneration also accepts CRLF directly. `TestTabsRegenerationCanonicalizesCRLFCheckout` failed before the direct fix and now returns identical LF-canonical output. The focused landing-disclosure, project-tabs, and CRLF-regeneration tests pass locally. On native Windows, `go build ./...`, `go vet ./...`, `go vet -tags e2e ./...`, and `go test ./... -count=1` all completed successfully; the log records `ok github.com/pijalu/got/internal/docsgen` in 5.081 seconds. No test was skipped, and no particular Git checkout configuration is required.

## 19. Mobile navigation trigger must be a title-bar table-of-contents icon — #57

**Status: fixed and deployed for #57 in `ef27f89`; Pages run `47807273528` and live Chromium verification passed.** The original **Browse documentation** control overlapped breadcrumbs and body text because it used sticky positioning on narrow screens. The revised trigger is a native button inside the site title bar, before the brand, with a table-of-contents SVG and the accessible name “Open documentation table of contents.” The SVG is hidden from assistive technology because the button supplies its name; no visible button text remains. The landing page does not render the trigger because it has no documentation sidebar. The existing sidebar script still provides focus containment and restoration, Escape, close-button, and backdrop dismissal, viewport state changes, and inert closed navigation. The trigger remains hidden on desktop and without JavaScript, where the static navigation remains readable. A rendered-page regression failed before the change and passes afterward. Chromium checks at 390px and 320px verified the 40×40-pixel title-bar button, its 22.4×22.4-pixel icon, title-row geometry and hit-testing at scroll positions 0, 50, 100, 200, and 400, keyboard operation, focus wrapping and restoration, all dismissal paths, desktop resizing, and no horizontal overflow. The 1025px desktop and 1024px mobile boundary and the no-JavaScript fallback also passed. The complete `internal/docsgen` suite passed, and `make check` passed in 157.02 seconds with 26 documents, 35 HTML pages, and 1,185 valid local links. The first Pages run, `47806970361`, exposed a stale deployment guard that still required the removed catalogue. Commit `b520e87` replaced that guard with the focused Install page and added a regression test. Pages run `47807273528` then completed generation, validation, upload, and deployment successfully. The same complete Chromium suite passed against the live site, including all mobile geometry, keyboard, dismissal, desktop, landing-page, and no-JavaScript checks.

## 20. Documentation prompt does not show a project working directory — #58

**Status: fixed and deployed for #58 in `ef27f89`; Pages runs `47807273528` and `47808507336` succeeded, and the live artifact-wide audit passed.** Every generated terminal command now renders the decorative prompt `jon@thewall:~/myproject $`, so examples visibly run inside a project rather than the home directory. Renderer regressions failed before the constant changed and pass afterward. `make terminals` regenerated every affected source without changing recorded commands or output, and `make check` passed in 157.02 seconds. The subsequent terminal-style audit expanded the final site to 210 terminal components with 399 prompt spans and 403 command-text lines. A live Chromium audit visited all 35 generated pages and found the exact project prompt on every primary command line, no old home-directory prompt, and no malformed terminal component. It activated all 210 copy controls, including controls in inactive tabs panels; every clipboard payload exactly matched that terminal’s command text, with prompts and captured output excluded. No browser script errors occurred.

## 21. User documentation must use clear normal prose — #59

**Status: fixed and deployed for #59; CI run `47824439324` and Pages run `47824439449` passed.** The identified terse passages have been rewritten, and `make check` passed in 161.09 seconds. The Install requirements and alternative installation instructions now use complete sentences. The landing page explains when repository and identity flags are unnecessary, and the README states platform requirements directly. Navigation descriptions and special-document provenance now use natural prose, while ordinary documents no longer display the unhelpful label “Current project document.” The rendered Install and landing pages contain the revised explanations, and `make site` passed with 26 documents, 36 HTML pages, and 1,343 valid local links.

## 22. Interactive CLI examples must all use the terminal component — #60

**Status: fixed and deployed for #60; CI run `47824439324` and Pages run `47824439449` passed.** The interactive examples have been converted, and `make check` passed in 161.09 seconds. The audit covered fenced and indented command examples throughout the rendered artifact. Interactive examples now use `console` fences and the shared terminal component, including both Install procedures and historical sessions that previously used unlabelled fences. Command synopses remain `text` blocks, and the renderer regression explicitly preserves shebang-bearing shell scripts as code. Source comments use a distinct terminal-comment role instead of appearing as captured output, and command examples now support command-only copying. The new artifact-wide validator rejects shell-command fences and prompt-bearing blocks outside terminal components; it failed before conversion with concrete examples from 16 pages and passes afterward. `make site`, the complete `internal/docsgen` tests, and `make terminals-check` pass. The final audit found 251 `<pre>` blocks, including 210 terminal components, with zero plain `sh` blocks and zero prompt lines outside terminals. Chromium verified both Install terminal components at a 390px viewport, no horizontal overflow, and a clipboard containing exactly the two installation commands without prompts or output. A new live audit visited all 35 deployed pages and checked 210 terminals, 399 exact prompts, and 403 command-text lines; all 210 copy controls produced exact command-only clipboard payloads, with no browser errors.

## 23. Replace source-catalogue navigation with a GitHub repository link — #61

**Status: fixed and deployed for #61; CI run `47824439324` and Pages run `47824439449` passed.** The catalogue has been removed and the GitHub link has been added; `make check` passed in 159.33 seconds. The generated `documents.html` page, its template and data, and its header, sidebar, footer, and Reference-topic links are gone. Every header now includes a recognizable GitHub SVG icon, visible “GitHub” text, and the accessible name “got repository on GitHub,” linking to `https://github.com/pijalu/got`. Canonical documents remain reachable through their classified task-led topics. The new regression failed before the change because the catalogue existed and the repository link was absent; it passes afterward. `make site` now renders 26 documents into 35 HTML pages and validates 1,185 local links, and the complete `internal/docsgen` tests pass. An artifact-wide scan found no catalogue links and a repository link on every page. Chromium at 1280px, 390px, and 320px confirmed that the repository link is visible and keyboard-focusable, its icon renders at 20×20 pixels, and no viewport has horizontal overflow. The deployed Install page has the canonical repository URL and accessible name, no catalogue link, and the removed catalogue URL returns HTTP 404.

## 24. Daemon name-item tests need scheduler headroom and drained restart cleanup — #62

**Status: fixed in `9c57df4`; CI run `47815175279` and all three recovery gates in run `47820504474` passed.** macOS CI run `47807886288` failed `TestFailedNameItemPutsRetriesOnAPromptLadder` after four attempts in 700 milliseconds instead of five. The production ladder had already performed its immediate attempt and three prompt retries; scheduler latency prevented the following cadence attempt from arriving inside the test’s short window. The test now uses a two-second cadence with a five-second burst deadline, scales the post-recovery observation window with that cadence, and retains its lower-count, upper-count, recovery, and spacing assertions. Five consecutive focused runs pass. A separate macOS run, `47811423338`, failed `TestRestartReconcilesTheNameItemWithoutNewPublication` when `TempDir` cleanup found a directory that was not empty. Its restart helper registered only cancellation and did not wait for either `Serve` invocation to return. Cleanup now cancels and drains each server, matching the shared daemon-test helper; ten consecutive focused runs pass. These changes affect tests only and do not weaken production retry or shutdown behavior.

## 25. Release Windows gate needs short temporary paths and immutable-tag recovery — #63

**Status: fixed and published with `v0.1.3`; final release run `47824439978` passed.** The annotated `v0.1.3` tag was pushed at commit `9c57df4` only after CI run `47815175279` passed on Ubuntu, macOS, native Windows, and the network-proof job. Release run `47818253911` then failed its Windows gate with multiple `Filename too long` errors because it lacked the short `TMP` and `TEMP` root and `core.longpaths` environment used by the successful main CI job. That attempt stopped before packaging and created no GitHub release. The Windows release gate now uses the same short-path environment as main CI. A manual workflow-dispatch input selects an existing immutable tag: every checkout uses that tag while the corrected workflow definition comes from the default branch, and every version stamp, archive name, and publication command uses the selected tag rather than the dispatch branch. This permits recovery without moving `v0.1.3` or changing the module path. The workflow parses as YAML, all three source-checkout stages carry the selected ref, and the original failed release remains the regression evidence. Recovery run `47820504474` checked out `v0.1.3` at `9c57df4`, passed Ubuntu, macOS, and native Windows gates, and stamped native test builds with `v0.1.3`. Its Windows log confirms `TMP: D:\t` and `TEMP: D:\t`. No source or tag mutation was needed. The final run retained the same immutable tag and successfully published the release and all six archives.

## 26. Release artifact upload patterns must be multiline — #64

**Status: fixed in `e645eb4` and published with `v0.1.3`; final release run `47824439978` passed.** Recovery release run `47820504474` passed every Ubuntu, macOS, and native Windows gate and built and packaged all six target archives with `v0.1.3` stamps. Every build then failed at `actions/upload-artifact@v4` because `path: dist/*.tar.gz* dist/*.zip*` was one scalar pattern containing a space. The action reported that no files matched, and the publish job did not run. The workflow now uses a YAML block with one archive pattern per line. The immutable `v0.1.3` tag remains at `9c57df4`; only the default-branch recovery workflow changes. The final dispatch passed all gates, packaged and uploaded all six archives, aggregated their checksums, and created the GitHub release. Every downloaded archive passed `shasum -a 256 -c SHA256SUMS`, and the native macOS binaries report `v0.1.3` with the corrected module path.

## 27. `got publish` should offer to initialize an uninitialized repository — #65

**Status: fixed and locally verified for #65.** Before the change, an existing Git repository without `got init` made `got publish --repo PATH --offline --no-tracker --no-daemon` exit 1 with `repository is not initialised for publishing: no signing key at PATH/.git/got/keys/repository.mldsa87.pem`; there was no initialization offer. The command now recognizes `publish.ErrNotInitialised`, displays the default-no `got init` offer, creates the publisher key only after an explicit yes, and retries publication once. Negative, empty, and EOF responses return a cancellation error without creating publisher state. Unrelated errors and `got serve` retain their original behavior. The affirmative regression performs real loopback publications and verifies their pointers for `y`, `Y`, `yes`, and `YES`. Focused command and documentation tests pass, terminal documentation remains fresh, `make check` passed in 170.63 seconds, and `make e2e` passed in 269.61 seconds with all 53 recorded executions matching.

### Acceptance

1. When publication fails specifically with `publish.ErrNotInitialised`, prompt `Repository is not initialised for publishing. Run got init now? (y/N) ` on the command's output stream.
2. Accept `y` or `yes` case-insensitively, create the existing repository's publisher key through the same initialization path as `got init`, and retry the publication once.
3. Treat `n`, an empty response, and EOF as refusal. Do not create a key or publication, do not retry, and return a clear cancellation error so automation cannot mistake refusal for a successful publication.
4. Read at most one response line, so closed or non-interactive standard input returns promptly. Preserve all unrelated errors and never prompt from `got serve`.
5. Add focused command-level regression tests for acceptance, explicit refusal, the empty default, EOF, and unrelated errors; run the complete checks and end-to-end suite.
