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
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">key /work/publisher/.git/got/keys/repository.mldsa87.pem</span>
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
<span class="terminal-line terminal-output">4b530430989ab325a4a83e0fa2ee03ab5c97edff</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The commit ID identifies this exact revision. `got status`, `got log --oneline`, and `got diff`
work in the same current directory.

## 3. Publish and share

Run `got publish` from the checkout:

<!-- GOT_TERMINAL:publisher-publish -->
<div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish sequence 1 and print its beacon</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZc38oGhu0rbMkHcobtCwH94vnww3dnPNfZkouJTw42Mzj9NlLNoeKMJutqov-HbsjQIaJlDFivTR3L7vapyP-twahUwmvhpLwvFAEoeLC9QAVc7LZPFelI7RnT0suDkb_h-QdYBAQTAqACJwOg</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 573b2d93c57a523b4674f4b2e0e46ff87e41d601</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:573b2d93c57a523b4674f4b2e0e46ff87e41d601&amp;dn=got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q.1.snapshot.json&amp;xl=10459&amp;x.pe=192.168.0.137:49384&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49384]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
<span class="terminal-line terminal-output">upload 954561e625c68ea8775fc0ec87a01ff726487045 244</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Leave the serving publisher running while the first consumer clones. It verifies the Git objects,
signs snapshot sequence 1, writes `.git/got/pointer.json`, prints the same stable `beacon got1…` line, and
starts seeding. On Ctrl-C, the automatically started daemon takes over availability. A slow publication can first
print `still preparing publication: resolving trackers or packing repository` after 250 ms; this is progress, not
an error. `upload <info-hash> <bytes>` lines appear only as peers actually fetch from the seeder.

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
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AZc38oGhu0rbMkHcobtCwH94vnww3dnPNfZkouJTw42Mzj9NlLNoeKMJutqov-HbsjQIaJlDFivTR3L7vapyP-twahUwmvhpLwvFAEoeLC9QAvCCJDHaDHfq6Ir-OJqaGpFC0B4TAQTAqACJwT8</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash f0822431da0c77eae88afe389a9a1a9142d01e13</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:f0822431da0c77eae88afe389a9a1a9142d01e13&amp;dn=got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q.2.snapshot.json&amp;xl=10521&amp;x.pe=192.168.0.137:49471&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49471]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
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
$ got publish --listen 127.0.0.1:0 --offline --no-tracker
```

<!-- GOT_TERMINAL:local-publisher-publish -->
<div class="terminal" data-terminal-id="local-publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish confined to loopback with discovery off</strong> · <code>local-publisher-publish</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --listen 127.0.0.1:0 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">beacon got1w32q76mc6vllsb3vzqofpnf3gysbk5yobf3kn442n5k44xjz57ckxv3zzsigwmnt742tzolanesb3qm2n6sjhwvhjulyvprhyyahro6lkcyv62objmmcge7k5a7qi5rq</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:Abb1D_mC9Va5B3XMHFe0uzYkFXcOCXam85pvVc5dOe_Eq9d5zJBrMbP_NTy5YGkkHcGab6ST2qdNF4q-J8YAeLvLULFfacFLGCMT6ug_BHYwAcE5RFrgEO05_JxWhDCdFGpKS2QDAQR_AAABwj8</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash c139445ae010ed39fc9c5684309d146a4a4b6403</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:c139445ae010ed39fc9c5684309d146a4a4b6403&amp;dn=got1w32q76mc6vllsb3vzqofpnf3gysbk5yobf3kn442n5k44xjz57ckxv3zzsigwmnt742tzolanesb3qm2n6sjhwvhjulyvprhyyahro6lkcyv62objmmcge7k5a7qi5rq.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:49727</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:49727]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`--offline` turns DHT discovery off completely — no lookup, no tracker announces, and no
repository name item is published — and `--listen 127.0.0.1:0` keeps the seeding listener on
loopback. Nothing leaves the machine: the only possible peer is on the same host, at the loopback
address in the `seeders` line. Because discovery is off, clone from the separate `packed gotp1:…`
line and pass that address explicitly (see the [consumer guide's local test variant](consumer.md));
a bare stable key cannot resolve without the DHT. Use this variant for smoke tests and demos. It
never exercises Internet discovery, its packed token reaches no peers beyond this host,
and `got pull` in a consumer checkout will need the explicit pointer and peer hints shown there.
