# Resolved bug archive

Items 1–27 have been moved out of the active `bugs.md` log. Their complete original text, including the
acceptance evidence and section references such as §8.5, is preserved verbatim at commit
`d69d2c6b4188fae2be50e8ef78a8e0486d84e514`.

From any clone containing that commit, read the original file with
`git show d69d2c6b4188fae2be50e8ef78a8e0486d84e514:bugs.md`.

Items 28–41 are likewise preserved verbatim, with their fixed statuses and evidence, at commit
`cc34b6e` (`git show cc34b6e:bugs.md`).

Items 42–50 are likewise preserved verbatim, with their fixed statuses and evidence, at commit
`b10f2ef7ce37d47d2bbe5a64f146d49480b1b11d`
(`git show b10f2ef7ce37d47d2bbe5a64f146d49480b1b11d:bugs.md`).

## Archived items

1. GitHub Pages must contain the complete pre-rendered documentation.
2. Documentation must teach the simple default workflow first.
3. The quickstart must be simpler and follow familiar Git conventions.
4. Documentation examples must clearly distinguish commands from output.
5. The quickstart must cover Git interoperability and existing repositories.
6. The website must be organized around topics, not repository files.
7. Give got a recognizable raven icon.
8. Persistent publication is not Internet-public after daemon handoff.
9. Every terminal example must use the shared terminal renderer.
10. Terminal prompt, command, and output need three distinct colors.
11. Use one responsive site shell and canonical, sensible navigation.
12. Lead with general Internet workflows; put deep and local variants second.
13. Keep the hero raven clear of the title pill and never clip it.
14. Clean `go install` selects a release with the old module path — #51.
15. Documentation must use the Hugo/git-scm.com baseline with Install first and collapsible mobile navigation — #52.
16. Terminal replay rejects equivalent upload byte-count deltas — #53.
17. Windows e2e vet fails on Unix-only signal probing — #54.
18. Windows documentation tests assume LF checkout bytes — #56.
19. Mobile navigation trigger must be a title-bar table-of-contents icon — #57.
20. Documentation prompt does not show a project working directory — #58.
21. User documentation must use clear normal prose — #59.
22. Interactive CLI examples must all use the terminal component — #60.
23. Replace source-catalogue navigation with a GitHub repository link — #61.
24. Daemon name-item tests need scheduler headroom and drained restart cleanup — #62.
25. Release Windows gate needs short temporary paths and immutable-tag recovery — #63.
26. Release artifact upload patterns must be multiline — #64.
27. `got publish` should offer to initialize an uninitialized repository — #65.
28. Lead documentation with tasks, then advanced modifiers — #66.
29. Clarify when `got` and `git-remote-got` are required — #67.
30. Replace the odd GitHub icon drawing — #68.
31. Split serial CI gates into parallel jobs — #69.
32. Resolve inferred clone names from the signed publication — #71.
33. Show both workflows and keep private endpoints off the landing page — #72.
34. Keep the isolated NAT E2E off public trackers — #73.
35. Restore the landing page to documentation sidebars — #77.
36. Select the named pull remote and preserve its refs — #82.
37. Never move a tag another remote's history holds — #84.
38. Forget the heads a beacon stopped publishing — #85.
39. Refuse an invalid remote name where git refuses it — #86.
40. `got remote set-url` keeps the remote's other URLs and push URLs — #87.
41. `--follow` help named origin for every remote.
42. Tag ownership should be a recorded ref, not only an inference.
43. `got pull` over an ordinary Git URL must work.
44. Nothing stops a misconfigured upstream from pushing to main — #88.
45. `got publish` outside a Git repository exposes engine diagnostics.
46. `got commit` rejects Git's attached `-mMESSAGE` spelling.
47. Beacon-only clone cannot discover a usable publisher address.
48. Publish and clone can remain silent during slow network work.
49. Foreground `--advertise` does not reach the seeder.
50. Terminal documentation can drift from current command output.
