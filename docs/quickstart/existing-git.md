# Publish an existing Git repository

Keep your existing checkout, history, branches, tags, remotes, and Git workflow. `got` adds signed
publication state; it does not replace the repository with another format.

## 1. Open an existing checkout

```console
$ cd existing-checkout
```

To create a realistic practice checkout with Git first, use this setup instead:

```console
$ git init -b trunk existing-checkout
$ cd existing-checkout
$ printf '# Public project\n' > README.md
$ git add README.md
$ git commit -m "initial Git commit"
```

## 2. Add got without replacing Git

```console
$ got init
```

<!-- GOT_TERMINAL:existing-git-init -->
<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">repository got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init` is additive and idempotent: running it again reuses the repository identity. It does not
rewrite refs, replace `.git/config`, clean the worktree, or create a commit. Your normal local or
global Git identity continues to supply later commit authorship. If you skip this step and run
`got publish`, the command offers to initialize the repository; the default answer is no.

Back up `.git/got/keys/` privately. The `got1` repository ID is safe to share; the ML-DSA-87 private
key is not.

## 3. Continue using Git, then publish

```console
$ printf '\nPublic release notes.\n' >> README.md
$ git add .
$ git commit -m "prepare public release"
$ got publish
```

<!-- GOT_TERMINAL:existing-git-publish -->
<div class="terminal" data-terminal-id="existing-git-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git repository</strong> · <code>existing-git-publish</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">share gotp1:Aaq-tocKSHtTKQmZilqvj3Mlsd3Eu7duXoSgkKdS6wxGSHmQfYtR7-fsF-btNvwS-GBUNfCzvb9CjjDLfdhmMjD5oWYOr64pr-mQnirRm9qXATpIGrDb_vDLhAZ8hL8zMBr2zOPfAQTAqACJ-_g</span>
<span class="terminal-line terminal-output">repository got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 3a481ab0dbfef0cb84067c84bf33301af6cce3df</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:3a481ab0dbfef0cb84067c84bf33301af6cce3df&amp;dn=got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux.1.snapshot.json&amp;xl=10438&amp;x.pe=192.168.0.137:64504&amp;tr=http%3A%2F%2F127.0.0.1%3A64220%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:64504]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:64220/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Leave `got publish` running while a consumer clones. It publishes the allowed `refs/heads/*` and
`refs/tags/*`, signs the snapshot, writes `.git/got/pointer.json`, and seeds in the foreground. The
default branch, other branches, and annotated tags remain ordinary Git refs. Ctrl-C hands seeding to
the publisher daemon.

For later updates, use Git exactly as usual and run `got publish` again. Publish inside the
checkout, or drive it from another directory with `--repo`:

<!-- GOT_TABS:publish-existing=Inside a repository@existing-git-publish | Outside a repository@existing-git-publish-outside -->
<div class="tabs" data-tabs="publish-existing"><div class="tablist" role="tablist" aria-label="publish-existing"><button type="button" class="tab" id="publish-existing-tab-1" role="tab" aria-selected="true" aria-controls="publish-existing-panel-1" tabindex="0">Inside a repository</button><button type="button" class="tab" id="publish-existing-tab-2" role="tab" aria-selected="false" aria-controls="publish-existing-panel-2" tabindex="-1">Outside a repository</button></div><div class="tabpanel" id="publish-existing-panel-1" role="tabpanel" aria-labelledby="publish-existing-tab-1" data-tab-label="Inside a repository"><div class="terminal" data-terminal-id="existing-git-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git repository</strong> · <code>existing-git-publish</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">share gotp1:Aaq-tocKSHtTKQmZilqvj3Mlsd3Eu7duXoSgkKdS6wxGSHmQfYtR7-fsF-btNvwS-GBUNfCzvb9CjjDLfdhmMjD5oWYOr64pr-mQnirRm9qXATpIGrDb_vDLhAZ8hL8zMBr2zOPfAQTAqACJ-_g</span>
<span class="terminal-line terminal-output">repository got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 3a481ab0dbfef0cb84067c84bf33301af6cce3df</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:3a481ab0dbfef0cb84067c84bf33301af6cce3df&amp;dn=got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux.1.snapshot.json&amp;xl=10438&amp;x.pe=192.168.0.137:64504&amp;tr=http%3A%2F%2F127.0.0.1%3A64220%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:64504]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:64220/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="publish-existing-panel-2" role="tabpanel" aria-labelledby="publish-existing-tab-2" data-tab-label="Outside a repository"><div class="terminal" data-terminal-id="existing-git-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git checkout from outside with --repo</strong> · <code>existing-git-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/existing</span></span>
<span class="terminal-line terminal-output">share gotp1:Aaq-tocKSHtTKQmZilqvj3Mlsd3Eu7duXoSgkKdS6wxGSHmQfYtR7-fsF-btNvwS-GBUNfCzvb9CjjDLfdhmMjD5oWYOr64pr-mQnirRm9qXAvoCGABTwErQq3o8rYQfno9HnV2OAQTAqACJ_Bk</span>
<span class="terminal-line terminal-output">repository got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash fa02180053c04ad0ab7a3cad841f9e8f479d5d8e</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:fa02180053c04ad0ab7a3cad841f9e8f479d5d8e&amp;dn=got1vk7lnbykjb5vgkijtgffvl4poms3dxoexo3w4xueucikouxlbrdeq6mqpwfvd37h5ql6n3jw7qjpqycugxylhpn7ikhdbs353btdemhzufta5l5ofgx6tee6flizxwux.2.snapshot.json&amp;xl=10500&amp;x.pe=192.168.0.137:64537&amp;tr=http%3A%2F%2F127.0.0.1%3A64220%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:64537]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:64220/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the line above starting with &#34;share&#34;</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

Existing consumers can pull the new sequence; new consumers need the current `share gotp1:` line.

## 4. Clone and update with canonical Git

On the same machine or shared filesystem, the default pointer provides a direct `got::` remote:

```console
$ git clone 'got::/absolute/path/to/existing-checkout/.git/got/pointer.json' consumer
$ cd consumer
$ git fetch origin
$ git pull --ff-only
$ git fsck --strict
```

Between machines, prefer the publisher's complete `share gotp1:` line and use
[`got clone`](consumer.md); a pointer file contains machine-local paths. A got clone is also an
ordinary Git repository, so `git fetch`, `git pull`, `git log`, and `git fsck` work after cloning.

A consumer has no publisher signing key. Anonymous reads are public; writes are accepted only by the
publisher's authenticated daemon. If you maintain another authorized checkout, follow the
[authenticated push guide](push.md). Do not run `got init` in a consumer to bypass that boundary—it
creates a separate fork identity.

See [Git interoperability](../git.md) for remote syntax and environment controls, and the
[publishing guide](../seeding.md) for advanced listener, discovery, and cache settings.
