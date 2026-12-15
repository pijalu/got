# Clone and update a publication

Use this guide after a publisher sends you a complete `beacon got1…` line. A beacon is the stable,
unique public key identifying one repository. Copy the key without the word `beacon`, truncation, or
an ellipsis. It is not the publisher's private key, a peer address, or a packed one-publication pin.

## 1. Clone

```console
$ got clone 'got1…'
```

<!-- GOT_TERMINAL:consumer-clone -->
<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata a0fb16093c248b23c2eb74dbbce30f5f0cd64104</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-e0d712cdaf13e8c4bd755d3b8723adad4764b505c2e4adbf05446de1f074d3a7.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Like `git clone`, got chooses the destination when you omit it. It first resolves and verifies the
signed snapshot, then uses the publisher's source directory name (`publisher` in this recording). The locator,
pointer filename, and snapshot filename never become the checkout path. To choose your own destination and skip
name resolution, append it explicitly: `got clone 'got1…' consumer`. Clone reports the real resolution, artifact
transfer, verification, and checkout phases on stderr, including changing byte counts and active peers during a
network transfer. Verified cached artifacts report reuse rather than fabricated network activity.

The initial checkout is the newest signed publication the key resolves to. Its `origin` retains that
same stable key, so later updates need no replacement token. This is unchanged for v1 and hybrid
publications: the consumer needs no torrent-version flag, relay credential, or second checkout path.
Dual magnets retain v1 fallback while carrying the full v2 identity; see
[hybrid publications](../bittorrent-v2.md).

## 2. Clone after the daemon handoff

The publisher's daemon keeps the same beacon announced on the DHT after foreground seeding
stops. The clone command and key do not change — no replacement token, pointer, or explicit peer:

<!-- GOT_TERMINAL:consumer-clone-id -->
<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 330276f58d2c72e0af83c3468d008a9b2af976c7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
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

## 5. Turn a read-only clone into your own fork

The clone contains no upstream private key, but it is a complete Git repository. Run `got init` in that
read-only clone to create a **new** signing key and beacon. This does not request upstream write access,
replace the upstream `origin`, or reuse the upstream identity:

<!-- GOT_TERMINAL:consumer-fork-init -->
<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m</span>
<span class="terminal-line terminal-output">key /work/consumer-root/publisher/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Make and commit a fork-only change with the ordinary local commands:

<!-- GOT_TERMINAL:consumer-fork-add -->
<div class="terminal" data-terminal-id="consumer-fork-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage a fork-only change</strong> · <code>consumer-fork-add</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add fork-note.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

<!-- GOT_TERMINAL:consumer-fork-commit -->
<div class="terminal" data-terminal-id="consumer-fork-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit to the independent fork</strong> · <code>consumer-fork-commit</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;fork note&#39;</span></span>
<span class="terminal-line terminal-output">0ac57e8f7e684a0a27a9758de1ca7850d33bfe40</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Publish from the same checkout. Its sequence starts at 1 under the new beacon; the upstream beacon and
its private key remain with the upstream publisher. Keep this publisher running while another consumer
clones, or let its daemon handoff keep the fork available:

<!-- GOT_TERMINAL:consumer-fork-publish -->
<div class="terminal" data-terminal-id="consumer-fork-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the fork under its new beacon</strong> · <code>consumer-fork-publish</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">preparing publication</span>
<span class="terminal-line terminal-output">resolving trackers</span>
<span class="terminal-line terminal-output">reading repository refs</span>
<span class="terminal-line terminal-output">packing repository</span>
<span class="terminal-line terminal-output">verifying staged chunks</span>
<span class="terminal-line terminal-output">signing snapshot</span>
<span class="terminal-line terminal-output">staging snapshot</span>
<span class="terminal-line terminal-output">starting seeder</span>
<span class="terminal-line terminal-output">writing signed pointer</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
<span class="terminal-line terminal-output">reading daemon seed addresses</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZRN87yRJvC1gS7jSdc9V38KwVavDGTmurDDdNQWDYrWOVROL0W8YfNp00a9n4VkRkp4KM4Dlx7-3VDIaIbzApz5fHPQFwYCj3Pek2xbT7dMAUJhzdXj2G2nuG4sid8rxhf51pQ3AgYqAhgRLAvSADmCQMmuIS-r71UEwKgAie9V</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 4261cdd5e3d86da7b86e2c89df2bc617f9d69437</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:4261cdd5e3d86da7b86e2c89df2bc617f9d69437&amp;dn=got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json&amp;xl=10460&amp;x.pe=[2001:db8::1]:61269&amp;x.pe=192.168.0.137:61269&amp;tr=http%3A%2F%2F127.0.0.1%3A61210%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:61269 192.168.0.137:61269]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:61210/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Share the new `beacon got1…` line with collaborators who choose to follow the fork. They still verify
the fork's own signature and snapshot; following it is an explicit trust choice, not permission granted
by the upstream. To reconcile later upstream changes, use `got pull`, `got pull --merge`, or `got rebase`
as above. Those operations never grant write permission for either identity.

## 6. Retain and select another named beacon

A checkout can retain multiple related sources as named remotes. This recorded second reader first
clones the upstream again; no private publisher key is involved:

<!-- GOT_TERMINAL:consumer-fork-reader-clone -->
<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 03c32068fbc8aa38aaf70d6d8369d30e459a3ce2</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Add the fork's complete beacon with the `got::` remote prefix. The name `fork` is local to this checkout:

<!-- GOT_TERMINAL:consumer-fork-remote-add -->
<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Both relationships are now retained. `origin` still names upstream, and `fork` names the independent
publication identity:

<!-- GOT_TERMINAL:consumer-fork-remotes -->
<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m</span>
<span class="terminal-line terminal-output">origin	got::got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

With Git and `git-remote-got` installed, `git fetch fork` verifies and downloads that selected source
without moving the checked-out branch. Its heads arrive under `refs/remotes/fork/`; `origin/*` is not
overwritten:

<!-- GOT_TERMINAL:consumer-fork-fetch -->
<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 4261cdd5e3d86da7b86e2c89df2bc617f9d69437</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata fe352bb79e445f4a55b68209c1baac4ddcc6be93</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack (1.5KiB/1.5KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-b433f018ab457e11e2cb72a5f6cb64d8b098a03fdf4047bbef58458f5efd449f.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got1srg7hpere3yllajo4ne5opkxp4fmcvvpbrsonovqyn2nifqnrlldsvcof5c3yyptnhjunpm7qvsemstyfdhahfy673ovbsdiq3zqfhhzprz5afygakhxhxutnrnu7n2m</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use `got pull fork` to integrate the same selected source into the checked-out branch. This form needs
no `git` executable. It fast-forwards when possible and applies the same divergence safeguards as an
origin pull:

<!-- GOT_TERMINAL:consumer-fork-pull -->
<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from 2da5796</span>
<span class="terminal-line terminal-output">to 0ac57e8</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 2da5796..0ac57e8</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: fe352bb79e445f4a55b68209c1baac4ddcc6be93 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: fe352bb79e445f4a55b68209c1baac4ddcc6be93 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

With no remote argument, `got pull` still chooses `origin`. Unknown names, extra names, and a remote name
combined with an explicit locator are refused rather than silently selecting another source. Change the
first URL of a retained remote with `got remote set-url fork 'got::got1…'`, or remove it with `got remote
remove fork`. Remote names and source relationships are local configuration, not fields automatically
trusted from a signed snapshot.

This is the whole collaboration loop. When both sides have published, the upstream's `got pull fork`
reports divergence and records `refs/remotes/fork/main`; `got pull fork --merge` or `got rebase
refs/remotes/fork/main` reconciles the histories, and the next `got publish` signs the result under the
checkout's own beacon. Only the new chunks are published: every boundary is derived from the objects
themselves, so the chunks both beacons share keep their names and every clone that holds one already
holds the other's. A pull forgets heads the selected beacon stopped publishing, and it never moves a tag
that lies inside another remote's history — that pull is refused with `got tag -d NAME` as the remedy,
before any ref is written. [Collaborating through pull](../concepts.md#collaborating-through-pull) walks
through the exchange step by step.

## 7. Monitor or re-seed verified content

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
<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:61574 gotp1:AUsvXvxIwQvv0bBQ0Ay1yA8w3AYZMamxqVn3INW7T3weRX6x89MMTuDVD4d--9PyNrOwrTFt3QTIk4nvOKBhfhgdOg0_1FjmG7ytCBYa9tVDAXlmESOoTFg6zh92T8xD1v5gYsatAQR_AAAB8IY</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 79661123a84c583ace1f764fcc43d6fe6062c6ad</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1jmxv57ciyef67unqkdiaznoib4ynybqzggu3dkkz64qnlo2ppqpek7vr6pjqytxa2uhyo7x32pzdnm5qvuyw3xiezcjyt3zyubqx4ga5higt7vcy4yn3zliicynpnvkd.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata a8aab0510ec897a6423563eafafb9df51d4d41d4</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-4a7f58d807c093b61021631127957d67604eab9f3e59f734abf6644a4b3f91df.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AUsvXvxIwQvv0bBQ0Ay1yA8w3AYZMamxqVn3INW7T3weRX6x89MMTuDVD4d--9PyNrOwrTFt3QTIk4nvOKBhfhgdOg0_1FjmG7ytCBYa9tVDAXlmESOoTFg6zh92T8xD1v5gYsatAQR_AAAB8IY</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

A later `got pull` in that checkout cannot follow the repository name either, so pass the
publisher's pointer file (this variant only works on a shared filesystem, typically one machine or
a shared mount) and the same peer hint:

```console
$ got pull --pointer /path/to/publisher/.git/got/pointer.json --peer 127.0.0.1:63234 --offline --no-tracker
```

<!-- GOT_TERMINAL:local-consumer-pull -->
<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:61574 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use these variants to verify a got installation end to end without any network. They are not
Internet workflows: the loopback swarm dies with the machine, and no other host can join it. The
Internet-capable defaults in the sections above are the general path.
