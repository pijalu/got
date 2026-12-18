# Documentation audit

Every user-facing page was read against the code in this tree, and the mechanical part of that
reading is now a gate. This page records what was checked, how, what was wrong, and what still
depends on a human reading a diff.

## What was checked, and against what

| Documented surface | Compared with | Enforced by |
| --- | --- | --- |
| `got` commands and subcommands | the command dispatch table and the local Git vocabulary | `TestCommandReferenceIndexesEveryCommandExactlyOnce`, `TestAgentSkillCoversDispatchedCommands` |
| `got … --flag` inside a copyable command | the flag registrations in `cmd/` and `internal/` | `TestDocumentedGotFlagsAreRegistered` |
| `GOT_*` environment variables | string literals read by `cmd/` and `internal/` | `TestDocumentedEnvironmentVariablesExist` |
| progress and result lines a page tells a reader to expect | `progress.Report` phases, the transfer reporter, and the recorded runs | `TestDocumentedProgressPhasesAreReported`, `TestCurrentOutputDocumentationMatchesReplayedFields` |
| quoted error text, refusal wording, `--json` and status field names | the `fmt.Errorf`/`json:` declarations that produce them | manual review, recorded in this page |
| every console block on a published page | the checked-in terminal recording (`docs/terminal-recording.json`) | `make terminals-check`, `internal/docsgen` replay tests |
| every local link and fragment in the built site | the generated HTML in `dist/site` | `make site` |

The audited pages are the reader-facing set: `README.md`, `skills/got/SKILL.md`, `docs/hero.html`,
`docs/install.md`, `docs/quickstart.md` with its four focused guides, `docs/reference.md`,
`docs/cheat-sheet.md`, `docs/seeding.md`, `docs/git.md`, `docs/concepts.md`,
`docs/decentralization.md`, `docs/platforms.md`, `docs/bittorrent-v2.md`, `docs/relay.md`,
`docs/router-port-mapping.md`, `docs/production-readiness.md`, `docs/troubleshooting.md` and
`docs/licensing.md`.

`docs/archive/plan.md` and `docs/archive/plan/*.md` (retired plans), `docs/feasibility.md` and
`docs/bugs-archive.md` are design provenance: they quote decisions and measurements as they stood,
so they are deliberately outside the flag and variable checks and are not published. The generated
`docs/quickstart-transcript.md` is a rendering of the
recording, not an authored page.

## Method

The three gate checks read the same sources the compiler reads and the same pages a reader opens:

1. **Flags.** Every fenced console command line that starts with `got ` (with its `\`
   continuations joined) and every inline code span that begins with `got ` is collected, and each
   `--flag` in it must be a name registered by a `flag` package call or matched as a long-form
   literal somewhere under `cmd/` or `internal/`. Canonical Git's own flags (`git push --force`,
   `git config --global`, `git clone --depth`), the `got-relay` single-dash flags, and aria2c's
   flags are not part of a `got` invocation, so they are not judged by this rule.
2. **Environment variables.** Each `GOT_*` token on a page must be a literal that some non-test
   source reads. The generator's own HTML-comment directives (`GOT_TABS`, `GOT_TERMINAL`,
   `GOT_TOPIC_NAVIGATION`) are excluded because no binary consumes them, and a family glob such as
   `GOT_MAX_*` is accepted when a declared variable carries the prefix.
3. **Progress lines.** A page that quotes a progress line must quote a phase the binary reports, or
   the transfer reporter's `downloading artifact` line. Two "still preparing …"/"still resolving …"
   claims failed exactly here.

The single-dash `got-relay` flags were checked by hand against `got-relay -help`: `-keygen`,
`-listen`, `-key-file`, `-setup-timeout`, `-max-setup`, `-max-setup-per-ip`, `-max-idle`,
`-max-idle-per-publisher` and `-max-active` all exist with the documented meaning.

## Findings fixed

| Page | Stale claim | Corrected to |
| --- | --- | --- |
| `README.md`, `docs/quickstart.md` | slow publish/serve "can print `still preparing publication: resolving trackers or packing repository`", and a slow clone `still resolving repository or fetching snapshot`, after 250 ms | the phases the binary actually reports: `preparing publication`, `resolving trackers`, `packing repository`, `verifying staged chunks`, `publication ready`, and for a clone `preparing clone`, `downloading artifact <name> (<bytes>/<total>) peers=<n>`, `verifying artifact <name>`, `clone complete`. Phase lines print when the step starts; repeated transfer updates are throttled to one every 200 ms |
| `docs/seeding.md` | a consumer that never uploads is "a `--no-seed` download" | no such flag exists; a consumer that stops when its download finishes is a one-shot `got clone --no-daemon`, which exits instead of staying seeded |
| `internal/docsgen/terminal.go` | comparison normalizations that erased the two non-existent "still …" lines, with a comment describing a slow-activity reporter the CLI does not have | removed, together with the test that only proved those lines were erased |

Everything else the audit compared matched: the documented commands, flags, environment variables,
`--json` field names (`relayEndpoint`, `relayConnected`, `relayRegisteredHashes`, `swarmDiagnostic`,
`swarmReachability`), seeder header wording (`limits upload 500k/s, peers 20/torrent`,
`peers N total`, `peers N/torrent`), magnet and peer-address error wording, the resolve fields
(`beacon`, `sequence`, `digest`, `head`, `cached`), the `make` targets the guides name, and the
install and release-archive facts.

## The recorded relay workflow

The quick start's two tabs are recorded runs, not sketches: `docs/quickstart.md` carries the
`publish-route` tabs, whose panels are the `publisher-publish` and `relay-publish` events of
`docs/terminal-recording.json`. `make record-terminals` produces the relay events by running the
addon for real on loopback (`relay-keygen`, `relay-serve`), publishing the same repository through it
(`relay-publish`), reading back the registration the daemon reports (`relay-daemon-status`: endpoint,
connected, registered routes) and cloning that publication with the ordinary command
(`relay-consumer-clone`). `requiredTabsExamples` keeps the tabs on the page, and
`make terminals-check` keeps every panel equal to the recording it came from.

## Limits of this audit

- The three gate checks are textual: they prove a documented name exists, not that the sentence
  around it is true. Behaviour claims still need a reader, which is why every console block is
  replayed from a recording and why the output-field explanations are asserted against that replay.
- A flag that exists but belongs to a different command is not caught. A page that told readers to
  run `got clone --max-upload 500k` would pass the flag check, because `--max-upload` is registered
  somewhere in the tree. Judging that needs each command's flag set rather than the union of them,
  which the CLI does not expose today.
- The recorded runs use the disclosed substitutions (private DHT bootstrap node, private tracker,
  loopback listener) that `docs/quickstart-transcript.md` names. A capture made against them is not
  evidence about the public DHT routers or the public tracker list.
