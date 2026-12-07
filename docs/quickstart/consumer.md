# Clone and update a publication

Use this guide after a publisher sends you a complete `share gotp1:` line. Copy only the `gotp1:`
token, without the word `share`, truncation, or an ellipsis.

## 1. Clone

```console
$ got clone 'gotp1:…'
```

<!-- GOT_TERMINAL:consumer-clone -->
<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the exact shared token with an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone gotp1:ARVd54GQcU0lI5DFJPZ7Ogl3H6BDoY_3NnGMjJ5sPBovsWnwaSVLKG5r8k6gGxHYzfzzkaxII375TkbeBX2p7noyMuOjKxy7Yi1UBISXCC3xAdz9zZQef1fmoYc6oQISxf8UIjKeAQTAqACJ-uA</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr&#39;...</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:ARVd54GQcU0lI5DFJPZ7Ogl3H6BDoY_3NnGMjJ5sPBovsWnwaSVLKG5r8k6gGxHYzfzzkaxII375TkbeBX2p7noyMuOjKxy7Yi1UBISXCC3xAdz9zZQef1fmoYc6oQISxf8UIjKeAQTAqACJ-uA</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Like `git clone`, got chooses the destination when you omit it: the canonical `got1` repository ID.
The command prints that directory in its `Cloning into 'got1…'` line. This avoids using a display
name, pointer filename, or snapshot filename as an untrusted path. To choose your own destination,
append it explicitly: `got clone 'gotp1:…' consumer`.

The initial checkout is exactly the signed publication pinned by the link. Its `origin` includes a
`follow:` marker so later updates can discover a newer sequence and fall back to the original pin.

## 2. Clone by repository ID instead

The share token pins one publication. The publisher's daemon also keeps the repository's name
published on the DHT, so once the publisher's command-line seeding handed over to their daemon you
can clone from the `repository got1…` name alone — no token, no pointer, no explicit peer:

<!-- GOT_TERMINAL:consumer-clone-id -->
<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by repository ID alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The name resolves to the newest signed snapshot the publisher has released, and the checkout lands
in the same canonical `got1…` directory. Use the share token when you want the exact pinned
publication; use the repository ID when you just want the repository's current state.

## 3. Enter and inspect the checkout

Change to the repository-ID directory printed by clone (or your explicit destination), then run:

```console
$ got remote
$ got log --oneline -1
```

With Git installed, `git status`, `git log`, and `git fsck --strict` work too. No publisher private
key is transferred, so this checkout cannot publish over the publisher's identity.

## 4. Pull later publications

Pull from inside the checkout — the ordinary form — or from another directory with the supported
`--repo` flag:

<!-- GOT_TABS:pull-context=Inside a repository@consumer-pull | Outside a repository@consumer-pull-outside -->
<div class="tabs" data-tabs="pull-context"><div class="tablist" role="tablist" aria-label="pull-context"><button type="button" class="tab" id="pull-context-tab-1" role="tab" aria-selected="true" aria-controls="pull-context-panel-1" tabindex="0">Inside a repository</button><button type="button" class="tab" id="pull-context-tab-2" role="tab" aria-selected="false" aria-controls="pull-context-panel-2" tabindex="-1">Outside a repository</button></div><div class="tabpanel" id="pull-context-panel-1" role="tabpanel" aria-labelledby="pull-context-tab-1" data-tab-label="Inside a repository"><div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="pull-context-panel-2" role="tabpanel" aria-labelledby="pull-context-tab-2" data-tab-label="Outside a repository"><div class="terminal" data-terminal-id="consumer-pull-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull from outside the checkout with --repo</strong> · <code>consumer-pull-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --repo /work/consumer-root/got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

`Already up to date.` is a successful no-op. If your local commits and the publisher have diverged,
`got pull` records the new origin tip without discarding your work. Choose one reconciliation:

```console
$ got rebase
# Or retain both histories instead:
$ got pull --merge
```

<!-- GOT_TERMINAL:consumer-diverged -->
<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Rebase preserves authors and messages but creates new local commit IDs. Neither option grants write
permission for the upstream repository.

## 5. Monitor or re-seed verified content

Clone and pull register the verified cache with your local daemon. Useful checks are:

```console
$ got daemon status
$ got daemon statistics
$ got daemon jobs list
$ got cache info
```

Zero peers while idle is healthy. `got seed` explicitly serves everything in the selected cache;
Ctrl-C hands that work to the daemon. If no peer is reachable, ask the publisher to run `got serve`
and send a fresh share line. Advanced peer, discovery, and tracker overrides are documented in the
[publishing guide](../seeding.md).

## Local test variant: cloning from a loopback publisher

If the publisher ran the loopback local test variant of the [new repository
guide](new-repository.md) on the same machine — a CI container, a classroom image, a laptop with no
routable network — clone and pull still work, but every hint must be supplied by hand: nothing was
announced to any tracker, no name item exists on any DHT, and the publisher listens only on
loopback. Clone with the share token plus the loopback peer address from the publisher's `seeders`
line:

```console
$ got clone --offline --no-tracker --peer 127.0.0.1:63234 'gotp1:…'
```

<!-- GOT_TERMINAL:local-consumer-clone -->
<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:64484 gotp1:AXfEs6ICVsjwn3_Oa-BqnNk6_rF_cVIRHYAybGUViN0mdex5Yebx5zL13iRpI1RMs613rpgajqUMLIZ4Lf7whqI6eg33PhamqTTviAaOYJ5EAcyrGRq4rTzJcN8gVRNeFNGghS76AQR_AAAB--Q</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;got1o7clhiqck3epbh37zzv6a2u43e5p5ml7ofjbchmagjwgkfmi3uthl3dzmhtpdzzs6xpci2jdkrglhllxv2mbvdvfbqwim6bn73yinir2pig7opqwu2utj34ia2hgbhse&#39;...</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AXfEs6ICVsjwn3_Oa-BqnNk6_rF_cVIRHYAybGUViN0mdex5Yebx5zL13iRpI1RMs613rpgajqUMLIZ4Lf7whqI6eg33PhamqTTviAaOYJ5EAcyrGRq4rTzJcN8gVRNeFNGghS76AQR_AAAB--Q</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

A later `got pull` in that checkout cannot follow the repository name either, so pass the
publisher's pointer file (this variant only works on a shared filesystem, typically one machine or
a shared mount) and the same peer hint:

```console
$ got pull --pointer /path/to/publisher/.git/got/pointer.json --peer 127.0.0.1:63234 --offline --no-tracker
```

<!-- GOT_TERMINAL:local-consumer-pull -->
<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:64484 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use these variants to verify a got installation end to end without any network. They are not
Internet workflows: the loopback swarm dies with the machine, and no other host can join it. The
Internet-capable defaults in the sections above are the general path.
