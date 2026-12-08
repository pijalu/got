# Clone and update a publication

Use this guide after a publisher sends you a complete `beacon got1…` line. A beacon is the stable,
unique public key identifying one repository. Copy the key without the word `beacon`, truncation, or
an ellipsis. It is not the publisher's private key, a peer address, or a packed one-publication pin.

## 1. Clone

```console
$ got clone 'got1…'
```

<!-- GOT_TERMINAL:consumer-clone -->
<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got17uwfddfbh36riicnuzzubuzg6otx6kzzd2kiczyfzz62322ugdurfmyjz5wwq74jgizdelvira3j4q2ilhhiu6gtdotykjhzng3net6qgz77mrfgofc2cr5c3ei7t5nt</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Like `git clone`, got chooses the destination when you omit it. It first resolves and verifies the
signed snapshot, then uses the publisher's source directory name (for example, `test`). The locator,
pointer filename, and snapshot filename never become the checkout path. To choose your own
destination and skip name resolution, append it explicitly: `got clone 'got1…' consumer`.

The initial checkout is the newest signed publication the key resolves to. Its `origin` retains that
same stable key, so later updates need no replacement token.

## 2. Clone after the daemon handoff

The publisher's daemon keeps the same beacon announced on the DHT after foreground seeding
stops. The clone command and key do not change — no replacement token, pointer, or explicit peer:

<!-- GOT_TERMINAL:consumer-clone-id -->
<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got17uwfddfbh36riicnuzzubuzg6otx6kzzd2kiczyfzz62322ugdurfmyjz5wwq74jgizdelvira3j4q2ilhhiu6gtdotykjhzng3net6qgz77mrfgofc2cr5c3ei7t5nt</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The beacon always resolves to the newest signed snapshot the publisher has released. Use the
publisher's separate `packed gotp1:…` diagnostic instead only when you deliberately want an exact
pinned publication or an offline locator with peer hints.

## 3. Enter and inspect the checkout

Change to the source directory printed by clone (or your explicit destination), then run:

```console
$ got remote
$ got log --oneline -1
```

With Git installed, `git status`, `git log`, and `git fsck --strict` work too. No publisher private
key is transferred, so this checkout cannot publish over the publisher's identity.

## 4. Pull later publications

From inside the checkout, run `got pull`:

<!-- GOT_TERMINAL:consumer-pull -->
<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`Already up to date.` is a successful no-op. Every pull also installs newly published branches under
`refs/remotes/origin/` and updates published tags, even when your checked-out branch does not move.
If your local commits and the publisher have diverged, `got pull` records all refs without
discarding your work. Choose one reconciliation:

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
Ctrl-C hands that work to the daemon. If no peer is reachable, ask the publisher to run `got serve`;
keep using the same stable key, or use a packed locator plus an explicit reachable peer offline.
Advanced peer, discovery, and tracker overrides are documented in the
[publishing guide](../seeding.md).

## Advanced: pull from another directory

To update this checkout while working elsewhere, select it with
`got pull --repo /path/to/checkout`:

<!-- GOT_TERMINAL:consumer-pull-outside -->
<div class="terminal" data-terminal-id="consumer-pull-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull from outside the checkout with --repo</strong> · <code>consumer-pull-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --repo /work/consumer-root/publisher</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

## Local test variant: cloning from a loopback publisher

If the publisher ran the loopback local test variant of the [new repository
guide](new-repository.md) on the same machine — a CI container, a classroom image, a laptop with no
routable network — clone and pull still work, but every hint must be supplied by hand: nothing was
announced to any tracker, no name item exists on any DHT, and the publisher listens only on
loopback. Clone with the publisher's separate `packed gotp1:…` token plus the loopback peer address
from its `seeders` line:

```console
$ got clone --offline --no-tracker --peer 127.0.0.1:63234 'gotp1:…'
```

<!-- GOT_TERMINAL:local-consumer-clone -->
<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:64731 gotp1:Ad0uezbshXYPIZXaT2zSorDzrBQyTAONZFKVInY6_zM4UCfbap83tKnE4J_keTtUEEixA9X6f82mNP7uR661DyfQgTJ6w5XM4lzpBLugBgN3AVF-b6fyj6dawJhfQHABY4G9kJXZAQR_AAAB_Ns</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:Ad0uezbshXYPIZXaT2zSorDzrBQyTAONZFKVInY6_zM4UCfbap83tKnE4J_keTtUEEixA9X6f82mNP7uR661DyfQgTJ6w5XM4lzpBLugBgN3AVF-b6fyj6dawJhfQHABY4G9kJXZAQR_AAAB_Ns</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

A later `got pull` in that checkout cannot follow the repository name either, so pass the
publisher's pointer file (this variant only works on a shared filesystem, typically one machine or
a shared mount) and the same peer hint:

```console
$ got pull --pointer /path/to/publisher/.git/got/pointer.json --peer 127.0.0.1:63234 --offline --no-tracker
```

<!-- GOT_TERMINAL:local-consumer-pull -->
<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:64731 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use these variants to verify a got installation end to end without any network. They are not
Internet workflows: the loopback swarm dies with the machine, and no other host can join it. The
Internet-capable defaults in the sections above are the general path.
