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
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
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
<span class="terminal-line terminal-output">a29903e1d8400f0fc1e871e4645a78b1ce749e44</span>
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
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AeVMMYwXYdye3tcb0kwubgXgoc0f8CNMY72o7A_c14xx71gi3WGoOH_yLAEPidpLE9fi6bF6cH5oWmEAyj-va_lUuVxY3cBIaMydPjyW4G5QAQvfQqqtgfHweJY6eDJBB98zzyKZAgYqAhgRLAvSACCkUyB_nW0d5SAEwKgAieUg</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:0bdf42aaad81f1f078963a78324107df33cf2299&amp;dn=got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json&amp;xl=10459&amp;x.pe=[2001:db8::1]:58656&amp;x.pe=192.168.0.137:58656&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58656 192.168.0.137:58656]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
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
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AeVMMYwXYdye3tcb0kwubgXgoc0f8CNMY72o7A_c14xx71gi3WGoOH_yLAEPidpLE9fi6bF6cH5oWmEAyj-va_lUuVxY3cBIaMydPjyW4G5QAssoQGhwKuTLoDiczDs3N-MvZbbQAgYqAhgRLAvSACCkUyB_nW0d5SAEwKgAieUg</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash cb284068702ae4cba0389ccc3b3737e32f65b6d0</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:cb284068702ae4cba0389ccc3b3737e32f65b6d0&amp;dn=got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.2.snapshot.json&amp;xl=10521&amp;x.pe=[2001:db8::1]:58656&amp;x.pe=192.168.0.137:58656&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58656 192.168.0.137:58656]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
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
<span class="terminal-line terminal-output">got: daemon handoff could not refresh publication hints: daemon has no dialable seeder address; remaining in the foreground</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AUN5vJxtsWZjsmUNhywjbPkD2s_yDZbGCxoQFy4Z4r46BpRRxo6IP47KE8R-HzQSmPIAamoFuc3TgDRmohaBxrslL4xcu9xfYKRhAAp7eEiuASAfnSfNJuAUZ0fJhswgo-7xcYkQAQR_AAAB5n8</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 201f9d27cd26e0146747c986cc20a3eef1718910</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:201f9d27cd26e0146747c986cc20a3eef1718910&amp;dn=got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:59007</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:59007]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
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
