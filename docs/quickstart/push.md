# Push from a publisher checkout

This is an advanced publisher workflow, not a requirement for ordinary publication. The simpler
path is to commit in the registered source checkout and run `got publish` there.

Authenticated push requires all of the following:

- a running publisher daemon registered with the source checkout, running on a host with canonical
  Git 2.40 or newer (its receive-pack plumbing runs Git's quarantine and `index-pack` and refuses with
  `receive-pack requires canonical git; this host has only the built-in engine` otherwise);
- the repository's ML-DSA-87 private key in that registered source, never in the consumer checkout;
- on the pushing machine, nothing but `got` for `got push` when git is absent (or `GOT_NO_GIT=1` is set):
  `got push` then runs the receive-pack conversation itself — the built-in engine accepts the plain
  forms (`got push origin main`, `--force`) and needs nothing but the `got` binary. With canonical Git
  2.40+ on `PATH`, `got push` drives `git push` through `git-remote-got` beside `got` or on `PATH` on the
  pushing machine. Plain `git push` to a `got::` remote instead always needs Git 2.40 or newer and
  `git-remote-got` on `PATH`.

From a directory containing the publisher's pointer file, create a second checkout and configure its
push remote once:

```console
$ got clone --pointer /absolute/path/to/pointer.json publisher-checkout
$ cd publisher-checkout
$ git remote set-url origin 'got::/absolute/path/to/pointer.json'
```

Use your normal local or global Git identity, make a commit, and push the current branch. `got push`
runs inside the checkout it publishes — from elsewhere, change directory in a subshell:

<!-- GOT_TABS:push-context=Inside a repository@publisher-push | Outside a repository@publisher-push-outside -->
<div class="tabs" data-tabs="push-context"><div class="tablist" role="tablist" aria-label="push-context"><button type="button" class="tab" id="push-context-tab-1" role="tab" aria-selected="true" aria-controls="push-context-panel-1" tabindex="0">Inside a repository</button><button type="button" class="tab" id="push-context-tab-2" role="tab" aria-selected="false" aria-controls="push-context-panel-2" tabindex="-1">Outside a repository</button></div><div class="tabpanel" id="push-context-panel-1" role="tabpanel" aria-labelledby="push-context-tab-1" data-tab-label="Inside a repository"><div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   471ede3..598dda5  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="push-context-panel-2" role="tabpanel" aria-labelledby="push-context-tab-2" data-tab-label="Outside a repository"><div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   598dda5..524c743  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

The daemon checks the update, signs the next sequence, rewrites the pointer, and seeds the new
publication. Consumers then run `got pull` or `git pull`. Push has no `--torrent-version` flag and its
daemon-driven publication uses the default v1 format. To explicitly create a hybrid sequence instead,
run `got publish --torrent-version=hybrid` in the registered source; the beacon, signed-ref checks, and
consumer workflow do not change. See [hybrid publications](../bittorrent-v2.md).

Push refuses committed Git LFS pointer blobs by default because LFS payloads live outside Git
and got never transfers them. The candidate is rejected before refs or the publication state
commit, and the push fails with a reason naming the offending paths and the remedy. To opt into
publishing pointer stubs, run `got publish --allow-lfs-pointers` in the registered source: it
prints a warning on stderr and clones receive pointer files, not LFS payloads. Daemon
auto-publication and push keep refusing LFS pointers, so repeat that explicit publish for later
updates that still contain pointers.

A stranger's checkout receives a read-only refusal. Deleting refs and non-fast-forward updates are
denied by default. `got init` in that checkout creates a different fork identity; it does not grant
permission. See [Git interoperability](../git.md) and the
[daemon operations guide](../seeding.md#advanced-the-seeding-daemon) for
remote administration and explicit policy overrides.
