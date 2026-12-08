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
<span class="terminal-line terminal-output">repository got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy</span>
<span class="terminal-line terminal-output">key /work/publisher/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init` creates an ordinary `.git` repository and got's signing keys. Its `repository got1…`
line is the public repository identity. The private key stays under `.git/got/keys/`; back it up
privately and never commit or share it.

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
<span class="terminal-line terminal-output">44160a34c91024df6b17657524606bb3d69953b6</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The commit ID identifies this exact revision. `got status`, `got log --oneline`, and `got diff`
work in the same current directory.

## 3. Publish and share

Run `got publish` from the checkout:

<!-- GOT_TERMINAL:publisher-publish -->
<div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish and share sequence 1</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">share got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy</span>
<span class="terminal-line terminal-output">repository got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AaxJzQ3I8oVQjShbx5SsXhBWkkHZrQWh5YpZZ9DOIXE5f1HWrJxy0PlrV4Z9ZPsRs3ANcHTBIq3hy8fhZ_V60RigmeUaG-n2pqzpl3u1s5MYAaJyf1W5bT4Kxs8rOvPX7mYMPqsqAQTAqACJx-8</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash a2727f55b96d3e0ac6cf2b3af3d7ee660c3eab2a</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:a2727f55b96d3e0ac6cf2b3af3d7ee660c3eab2a&amp;dn=got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy.1.snapshot.json&amp;xl=10459&amp;x.pe=192.168.0.137:51183&amp;tr=http%3A%2F%2F127.0.0.1%3A51179%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:51183]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:51179/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
<span class="terminal-line terminal-output">upload 3657dbbe97013193239ee5538390cd57617f1620 244</span>
<span class="terminal-line terminal-output">upload a2727f55b96d3e0ac6cf2b3af3d7ee660c3eab2a 10459</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Leave the serving publisher running while the first consumer clones. It verifies the Git objects,
signs snapshot sequence 1, writes `.git/got/pointer.json`, prints a stable `share got1…` line, and
starts seeding. On Ctrl-C, the automatically started daemon takes over availability.

Send the complete `share got1…` line to the consumer. They copy its repository key into
[the clone guide](consumer.md). The same key clones and follows every later sequence. Do not send
private keys or daemon credentials.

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
<span class="terminal-line terminal-output">share got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy</span>
<span class="terminal-line terminal-output">repository got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AaxJzQ3I8oVQjShbx5SsXhBWkkHZrQWh5YpZZ9DOIXE5f1HWrJxy0PlrV4Z9ZPsRs3ANcHTBIq3hy8fhZ_V60RigmeUaG-n2pqzpl3u1s5MYAtz1ByBeQ2lRLH0FARkYhd9rk1roAQTAqACJyEU</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash dcf507205e4369512c7d0501191885df6b935ae8</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:dcf507205e4369512c7d0501191885df6b935ae8&amp;dn=got1vre42doi6kcvbdjilpdzjlc6cbljeqozvuc2dzmklft5btrboe4x6uowvsohfuhznnlym7le7mi3g4anob2mcivn4hf4pylh6v5ncgfathsrug7j62tkz2mxpo23heyy.2.snapshot.json&amp;xl=10521&amp;x.pe=192.168.0.137:51269&amp;tr=http%3A%2F%2F127.0.0.1%3A51179%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:51269]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:51179/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init --user "Your Name <you@example.com>"` writes an identity override to repository-local Git
config. `got commit --author "Your Name <you@example.com>"` overrides the author for one commit.
Without these options, commits use the existing identity configuration described above.

## Local test variant: one machine, no network

The publish above uses Internet defaults: DHT discovery and tracker announces introduce peers, and
the printed share token works for anyone who can reach your listener. To rehearse the publisher
side on a single machine with no usable network — an air-gapped laptop, a CI container, a classroom
image — repeat the same `got init`, `got add`, and `got commit` steps, then confine the publish to
loopback:

```console
$ got publish --listen 127.0.0.1:0 --offline --no-tracker
```

<!-- GOT_TERMINAL:local-publisher-publish -->
<div class="terminal" data-terminal-id="local-publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish confined to loopback with discovery off</strong> · <code>local-publisher-publish</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --listen 127.0.0.1:0 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">share got1fncq5q24bs2lgfwde3d2vydk3rj5f3fchkvwvmmgyxcqpsmzwadqtgjq6maocmlwjh36xvqr3wrmcbavcwnedoxz2gbqtjv4cs7fb4zhsgddotzaxlpvrya7jgggfv6z</span>
<span class="terminal-line terminal-output">repository got1fncq5q24bs2lgfwde3d2vydk3rj5f3fchkvwvmmgyxcqpsmzwadqtgjq6maocmlwjh36xvqr3wrmcbavcwnedoxz2gbqtjv4cs7fb4zhsgddotzaxlpvrya7jgggfv6z</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AStFDsNcDLSzFsMmx6rgatxT0uyiOqtqsYbFxQfJmbAHCZkw8wDhMXZJ9-vWEd2iwQQVFZpBuvnRgwmmvBS-UPMnkYY3TyC631jgH0mMYtfZAUzdMI8yQexsQvkPhZf-au78rw_GAQR_AAAByPc</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 4cdd308f3241ec6c42f90f8597fe6aeefcaf0fc6</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:4cdd308f3241ec6c42f90f8597fe6aeefcaf0fc6&amp;dn=got1fncq5q24bs2lgfwde3d2vydk3rj5f3fchkvwvmmgyxcqpsmzwadqtgjq6maocmlwjh36xvqr3wrmcbavcwnedoxz2gbqtjv4cs7fb4zhsgddotzaxlpvrya7jgggfv6z.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:51447</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:51447]</span>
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
