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
