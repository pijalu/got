# Clone and update a publication

Use this guide after a publisher sends you a complete `beacon got1…` line. A beacon is the stable,
unique public key identifying one repository. Copy the key without the word `beacon`, truncation, or
an ellipsis. It is not the publisher's private key, a peer address, or a packed one-publication pin.

## 1. Clone

```console
$ got clone 'got1…'
```

<!-- GOT_TERMINAL:consumer-clone -->
<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 4a26ce939b234e134bf95e49cf446ecd2c5fca6e</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack (243B/243B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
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
same stable key, so later updates need no replacement token.

## 2. Clone after the daemon handoff

The publisher's daemon keeps the same beacon announced on the DHT after foreground seeding
stops. The clone command and key do not change — no replacement token, pointer, or explicit peer:

<!-- GOT_TERMINAL:consumer-clone-id -->
<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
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
<span class="terminal-line terminal-output">beacon got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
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
<span class="terminal-line terminal-output">37fb2da42632e73ee54a12fb2727677d0f39fcde</span>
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
<span class="terminal-line terminal-output">beacon got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AaXHq-fDSE3liK5O2e5hg7F7L993mNmrasig_3DU4eVs5haKaKQLTsAJzDaX4HsfD6yT2r5VfMDf-v5DbWzrgrgadJhirb1tAczAftMkubB2ARx9Sx_bxjTPnZZqEKsVTqa6gSggAQTAqACJ3tc</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 1c7d4b1fdbc634cf9d966a10ab154ea6ba812820</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:1c7d4b1fdbc634cf9d966a10ab154ea6ba812820&amp;dn=got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:57047&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57047]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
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
<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3 /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 235b652167a5d9f1dc23691ee46fabc3638a1ead</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Add the fork's complete beacon with the `got::` remote prefix. The name `fork` is local to this checkout:

<!-- GOT_TERMINAL:consumer-fork-remote-add -->
<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Both relationships are now retained. `origin` still names upstream, and `fork` names the independent
publication identity:

<!-- GOT_TERMINAL:consumer-fork-remotes -->
<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output">origin	got::got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

With Git and `git-remote-got` installed, `git fetch fork` verifies and downloads that selected source
without moving the checked-out branch. Its heads arrive under `refs/remotes/fork/`; `origin/*` is not
overwritten:

<!-- GOT_TERMINAL:consumer-fork-fetch -->
<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 1c7d4b1fdbc634cf9d966a10ab154ea6ba812820</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata caaae4406e1acf7f52f9a192e37e8421a664bdf5</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack (1.6KiB/1.6KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use `got pull fork` to integrate the same selected source into the checked-out branch. This form needs
no `git` executable. It fast-forwards when possible and applies the same divergence safeguards as an
origin pull:

<!-- GOT_TERMINAL:consumer-fork-pull -->
<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from 0340eab</span>
<span class="terminal-line terminal-output">to 37fb2da</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 0340eab..37fb2da</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: caaae4406e1acf7f52f9a192e37e8421a664bdf5 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: caaae4406e1acf7f52f9a192e37e8421a664bdf5 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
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
<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:57338 gotp1:AZzKwkBJx0lCWhctvlJVrKVbng_K7xDf9EwqscZB9cSMFEi_tR4e9esZIcut-HUDLx4uHcXJT5Ipdi7cVxjLezTp5AN_RafXq3LnQOYUsV-zATjjQkRCVx8u4QXRS0gxLLhzlCBrAQR_AAAB3_o</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 38e3424442571f2ee105d14b48312cb87394206b</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 276b9f87662e97a9032195aa88894ece3062a1fe</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AZzKwkBJx0lCWhctvlJVrKVbng_K7xDf9EwqscZB9cSMFEi_tR4e9esZIcut-HUDLx4uHcXJT5Ipdi7cVxjLezTp5AN_RafXq3LnQOYUsV-zATjjQkRCVx8u4QXRS0gxLLhzlCBrAQR_AAAB3_o</span>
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
<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:57338 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Use these variants to verify a got installation end to end without any network. They are not
Internet workflows: the loopback swarm dies with the machine, and no other host can join it. The
Internet-capable defaults in the sections above are the general path.
