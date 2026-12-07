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
<span class="terminal-line terminal-output">repository got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr</span>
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

That setup command needs Git; the repository workflow below does not. `got init --user` and
`got commit --author` are optional overrides, not routine requirements.

## 2. Add and commit a file

```console
$ printf '# My public project\n' > README.md
$ got add README.md
$ got commit -m "first commit"
```

<!-- GOT_TERMINAL:publisher-commit -->
<div class="terminal" data-terminal-id="publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit with global Git identity</strong> · <code>publisher-commit</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;first commit&#39;</span></span>
<span class="terminal-line terminal-output">925f7dac61a7c6f9f3ddfe88aaffce291db1d9ad</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

The commit ID identifies this exact revision. `got status`, `got log --oneline`, and `got diff`
work in the same current directory.

## 3. Publish and share

Publish from inside the checkout — the ordinary form — or drive the same publish from another
directory with the supported `--repo` flag:

<!-- GOT_TABS:publish-context=Inside a repository@publisher-publish | Outside a repository@publisher-publish-outside -->
<div class="tabs" data-tabs="publish-context"><div class="tablist" role="tablist" aria-label="publish-context"><button type="button" class="tab" id="publish-context-tab-1" role="tab" aria-selected="true" aria-controls="publish-context-panel-1" tabindex="0">Inside a repository</button><button type="button" class="tab" id="publish-context-tab-2" role="tab" aria-selected="false" aria-controls="publish-context-panel-2" tabindex="-1">Outside a repository</button></div><div class="tabpanel" id="publish-context-panel-1" role="tabpanel" aria-labelledby="publish-context-tab-1" data-tab-label="Inside a repository"><div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish and share sequence 1</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">share gotp1:ARVd54GQcU0lI5DFJPZ7Ogl3H6BDoY_3NnGMjJ5sPBovsWnwaSVLKG5r8k6gGxHYzfzzkaxII375TkbeBX2p7noyMuOjKxy7Yi1UBISXCC3xAdz9zZQef1fmoYc6oQISxf8UIjKeAQTAqACJ-uA</span>
<span class="terminal-line terminal-output">repository got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash dcfdcd941e7f57e6a1873aa10212c5ff1422329e</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:dcfdcd941e7f57e6a1873aa10212c5ff1422329e&amp;dn=got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr.1.snapshot.json&amp;xl=10436&amp;x.pe=192.168.0.137:64224&amp;tr=http%3A%2F%2F127.0.0.1%3A64220%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:64224]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:64220/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
<span class="terminal-line terminal-output">upload ddcf2735d71039304534459b69aabb2c1d02064a 245</span>
<span class="terminal-line terminal-output">upload dcfdcd941e7f57e6a1873aa10212c5ff1422329e 10436</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="publish-context-panel-2" role="tabpanel" aria-labelledby="publish-context-tab-2" data-tab-label="Outside a repository"><div class="terminal" data-terminal-id="publisher-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish from outside the checkout with --repo</strong> · <code>publisher-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/publisher</span></span>
<span class="terminal-line terminal-output">share gotp1:ARVd54GQcU0lI5DFJPZ7Ogl3H6BDoY_3NnGMjJ5sPBovsWnwaSVLKG5r8k6gGxHYzfzzkaxII375TkbeBX2p7noyMuOjKxy7Yi1UBISXCC3xAqK2ZcxbNGB7L2CMUBfsKhC_6o15AQTAqACJ-yY</span>
<span class="terminal-line terminal-output">repository got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash a2b665cc5b34607b2f608c5017ec2a10bfea8d79</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:a2b665cc5b34607b2f608c5017ec2a10bfea8d79&amp;dn=got1cvo6pamqofgski4qyuspm6z2bf3r7icdugh7ontrrsgj43b4dix3c2pqnesuwkdonpze5ia3chmm37htsgweqi367fhenxqfpwu646rsglr2gky4xnrc2vaeqslqqlpr.2.snapshot.json&amp;xl=10498&amp;x.pe=192.168.0.137:64294&amp;tr=http%3A%2F%2F127.0.0.1%3A64220%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:64294]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:64220/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

Leave the serving publisher running while the first consumer clones. It verifies the Git objects,
signs snapshot sequence 1, writes `.git/got/pointer.json`, prints a `share gotp1:` line, and starts
seeding. On Ctrl-C, the automatically started daemon takes over availability.

Send the complete `share gotp1:` line to the consumer. They copy only its `gotp1:` token into
[the clone guide](consumer.md). The link pins this publication; the clone records an origin that can
follow later sequences. Do not send private keys or daemon credentials.

For another change, run `got add`, `got commit`, and `got publish` again from this directory. Use
`got daemon status` and `got daemon statistics` in a second terminal to inspect seeding. The
[publishing guide](../seeding.md) covers listeners, discovery, pointer overrides, recovery, and
troubleshooting when the defaults are not sufficient.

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
<span class="terminal-line terminal-output">share gotp1:AXfEs6ICVsjwn3_Oa-BqnNk6_rF_cVIRHYAybGUViN0mdex5Yebx5zL13iRpI1RMs613rpgajqUMLIZ4Lf7whqI6eg33PhamqTTviAaOYJ5EAcyrGRq4rTzJcN8gVRNeFNGghS76AQR_AAAB--Q</span>
<span class="terminal-line terminal-output">repository got1o7clhiqck3epbh37zzv6a2u43e5p5ml7ofjbchmagjwgkfmi3uthl3dzmhtpdzzs6xpci2jdkrglhllxv2mbvdvfbqwim6bn73yinir2pig7opqwu2utj34ia2hgbhse</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash ccab191ab8ad3cc970df2055135e14d1a0852efa</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:ccab191ab8ad3cc970df2055135e14d1a0852efa&amp;dn=got1o7clhiqck3epbh37zzv6a2u43e5p5ml7ofjbchmagjwgkfmi3uthl3dzmhtpdzzs6xpci2jdkrglhllxv2mbvdvfbqwim6bn73yinir2pig7opqwu2utj34ia2hgbhse.1.snapshot.json&amp;xl=10436&amp;x.pe=127.0.0.1:64484</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:64484]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`--offline` turns DHT discovery off completely — no lookup, no tracker announces, and no
repository name item is published — and `--listen 127.0.0.1:0` keeps the seeding listener on
loopback. Nothing leaves the machine: the only possible peer is on the same host, at the loopback
address in the `seeders` line, and because discovery is off it must be told that address explicitly
(see the [consumer guide's local test variant](consumer.md)). Use this variant for smoke tests and
demos. It never exercises Internet discovery, its share token resolves no peers beyond this host,
and `got pull` in a consumer checkout will need the explicit pointer and peer hints shown there.
