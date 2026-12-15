# Create a new repository

Use this path when starting a public project from scratch. These commands need `got`, but not a
`git` executable. Run them in order from an empty project directory.

## 1. Create the checkout

```console
$ mkdir demo
$ cd demo
$ got init
```

<!-- GOT_TERMINAL:publisher-init -->
<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">key /work/publisher/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">waiting for daemon readiness</span>
<span class="terminal-line terminal-output">starting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init` creates an ordinary `.git` repository and got's signing keys. Its `beacon got1…`
line is the stable, unique, public key identifying this repository. The private key stays under
`.git/got/keys/`; back it up privately and never commit or share it.

A commit uses `user.name` and `user.email` from repository-local or global Git config. If Git has
never been configured on this machine, set your normal global identity once:

```console
$ git config --global user.name "Your Name"
$ git config --global user.email "you@example.com"
```

That setup command needs Git; the repository workflow below does not.

## 2. Add and commit a file

```console
$ printf '# My public project\n' > README.md
$ got add README.md
$ got commit -m "first commit"
```

<!-- GOT_TERMINAL:publisher-commit -->
<div class="terminal" data-terminal-id="publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit with global Git identity</strong> · <code>publisher-commit</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;first commit&#39;</span></span>
<span class="terminal-line terminal-output">ddd64e5a37e55908941ece85daea5863f7b26dad</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The commit ID identifies this exact revision. `got status`, `got log --oneline`, and `got diff`
work in the same current directory.

## 3. Publish and share

Run `got publish` from the checkout:

<!-- GOT_TERMINAL:publisher-publish -->
<div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish sequence 1 and print its beacon</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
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
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AfE0Y5_vjX8hlnrDbD7a0m5xwScMB6LoDWIgSP7FTO38x1czgboUGc6AofyTD0T-D6OfpIxjrhtzlrN3v73p773yIHx0mIAFOgemsBKMOdoYAZaWSuv6_p4_rRKOJUaEOqCv_nGJAgYqAhgRLAvSACSgZIQ0he5-5K0EwKgAieSt</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:96964aebfafe9e3fad128e2546843aa0affe7189&amp;dn=got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json&amp;xl=10459&amp;x.pe=[2001:db8::1]:58541&amp;x.pe=192.168.0.137:58541&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58541 192.168.0.137:58541]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The default publication is v1. Use `got publish --torrent-version=hybrid` when you want full BEP-52
SHA-256 identities with v1 fallback; v2-only publication is refused and consumer commands stay the
same. See [hybrid publications](../bittorrent-v2.md).

The command verifies the Git objects, signs snapshot sequence 1, writes `.git/got/pointer.json`,
prints the same stable `beacon got1…` line, and hands the verified seed to the automatically started
daemon before returning. Its phase lines identify the current operation as it starts, including real
tracker-list downloads and byte counts. With `--no-daemon`, publish instead stays in the foreground;
`upload <info-hash> <bytes>` lines appear only as peers actually fetch from that foreground seeder.

Send the complete `beacon got1…` line to the consumer. They copy its key without the word `beacon`
into [the clone guide](consumer.md). The same beacon clones and follows every later sequence through
its signed DHT announcement. Do not send private keys or daemon credentials.

For another change, run `got add` and `got commit` as usual. The registered daemon automatically
publishes changed commits, branches, and tags; with `--no-daemon`, keep the foreground publisher
running to watch the same changes. Use `got daemon status` and `got daemon statistics` in a second
terminal to inspect seeding. The [publishing guide](../seeding.md) covers listeners, discovery,
pointer overrides, recovery, and troubleshooting when the defaults are not sufficient.

## Advanced: repository and identity overrides

To publish this checkout while working in another directory, select it with
`got publish --repo /path/to/checkout`:

<!-- GOT_TERMINAL:publisher-publish-outside -->
<div class="terminal" data-terminal-id="publisher-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish from outside the checkout with --repo</strong> · <code>publisher-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/publisher</span></span>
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
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AfE0Y5_vjX8hlnrDbD7a0m5xwScMB6LoDWIgSP7FTO38x1czgboUGc6AofyTD0T-D6OfpIxjrhtzlrN3v73p773yIHx0mIAFOgemsBKMOdoYAshveqLLRKHd1Praz48Lv0tBvBHRAgYqAhgRLAvSACSgZIQ0he5-5K0EwKgAieSt</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash c86f7aa2cb44a1ddd4fadacf8f0bbf4b41bc11d1</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:c86f7aa2cb44a1ddd4fadacf8f0bbf4b41bc11d1&amp;dn=got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.2.snapshot.json&amp;xl=10521&amp;x.pe=[2001:db8::1]:58541&amp;x.pe=192.168.0.137:58541&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58541 192.168.0.137:58541]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init --user "Your Name <you@example.com>"` writes an identity override to repository-local Git
config. `got commit --author "Your Name <you@example.com>"` overrides the author for one commit.
Without these options, commits use the existing identity configuration described above.

## Local test variant: one machine, no network

The publish above uses Internet defaults: DHT discovery and tracker announces introduce peers, and
the printed beacon works for anyone who can reach a seeder. To rehearse the publisher
side on a single machine with no usable network — an air-gapped laptop, a CI container, a classroom
image — repeat the same `got init`, `got add`, and `got commit` steps, then confine the publish to
loopback:

```console
$ got publish --listen 127.0.0.1:0 --offline --no-tracker --no-daemon
```

<!-- GOT_TERMINAL:local-publisher-publish -->
<div class="terminal" data-terminal-id="local-publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish confined to loopback with discovery off</strong> · <code>local-publisher-publish</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --listen 127.0.0.1:0 --offline --no-tracker --no-daemon</span></span>
<span class="terminal-line terminal-output">preparing publication</span>
<span class="terminal-line terminal-output">resolving trackers</span>
<span class="terminal-line terminal-output">reading repository refs</span>
<span class="terminal-line terminal-output">packing repository</span>
<span class="terminal-line terminal-output">verifying staged chunks</span>
<span class="terminal-line terminal-output">signing snapshot</span>
<span class="terminal-line terminal-output">staging snapshot</span>
<span class="terminal-line terminal-output">starting seeder</span>
<span class="terminal-line terminal-output">writing signed pointer</span>
<span class="terminal-line terminal-output">beacon got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZGLmOyMZviYxDAxwbZrjjox-8R5PqzZHhiVbJfUdIwgh5BArYJjRszfOGkQH1CS1KY49A_cu3TGY6eHz_9D0iPcEKaMjuEfS1fbhPFTREmxARwK3AFCAB5qlSaCc7I7zbt3POhTAQR_AAAB5fs</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 1c0adc0142001e6a95268273b23bcdbb773ce853</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:1c0adc0142001e6a95268273b23bcdbb773ce853&amp;dn=got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:58875</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:58875]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">got: daemon handoff could not refresh publication hints: daemon has no dialable seeder address; remaining in the foreground</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`--offline` turns DHT discovery off completely — no lookup, no tracker announces, and no
repository name item is published — `--listen 127.0.0.1:0` keeps the seeding listener on
loopback, while `--no-daemon` keeps publish in the foreground so its printed peer address remains valid.
Nothing leaves the machine: the only possible peer is on the same host, at the loopback
address in the `seeders` line. Because discovery is off, clone from the separate `packed gotp1:…`
line and pass that address explicitly (see the [consumer guide's local test variant](consumer.md));
a bare stable key cannot resolve without the DHT. Use this variant for smoke tests and demos. It
never exercises Internet discovery, its packed token reaches no peers beyond this host,
and `got pull` in a consumer checkout will need the explicit pointer and peer hints shown there.
