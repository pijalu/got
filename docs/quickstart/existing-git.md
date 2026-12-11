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
<span class="terminal-line terminal-output">beacon got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

`got init` is additive and idempotent: running it again reuses the same beacon. It does not
rewrite refs, replace `.git/config`, clean the worktree, or create a commit. Your normal local or
global Git identity continues to supply later commit authorship. If you skip this step and run
`got publish` or `got serve`, the command initializes the publisher automatically without prompting.

Back up `.git/got/keys/` privately. The `got1` beacon is the stable, unique public repository key
and is safe to share; the ML-DSA-87 private key is not.

## 3. Continue using Git, then publish

```console
$ printf '\nPublic release notes.\n' >> README.md
$ git add .
$ git commit -m "prepare public release"
$ got publish
```

<!-- GOT_TERMINAL:existing-git-publish -->
<div class="terminal" data-terminal-id="existing-git-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git repository</strong> · <code>existing-git-publish</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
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
<span class="terminal-line terminal-output">beacon got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AWiPtregPhlAMNFYSf0SqmlgcEcjFB3_rDkcnDumYVXA2RNX7M6UFBcrce996mc1jCyugR7H41_EXyTRUgYZW-HbzGHkZpe6f4sTPw4xWPn0Af7YDh0KZrKCgYUh2OYm1Co3kElKAgYqAhgRLAvSACCkUyB_nW0d5hkEwKgAieYZ</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash fed80e1d0a66b282818521d8e626d42a3790494a</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:fed80e1d0a66b282818521d8e626d42a3790494a&amp;dn=got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu.1.snapshot.json&amp;xl=10460&amp;x.pe=[2001:db8::1]:58905&amp;x.pe=192.168.0.137:58905&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58905 192.168.0.137:58905]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->

Publication defaults to v1 for compatibility. To retain v1 while adding full BEP-52 SHA-256 identities,
run `got publish --torrent-version=hybrid` instead; v2-only publication is refused. The beacon and
consumer commands stay the same. See [hybrid publications](../bittorrent-v2.md).

`got publish` publishes the allowed `refs/heads/*` and `refs/tags/*`, signs the snapshot, writes
`.git/got/pointer.json`, and hands the verified seed to the publisher daemon before returning. The
default branch, other branches, and annotated tags remain ordinary Git refs. Progress lines identify
the actual current phase, including tracker-list downloads with received byte counts. Use
`got publish --no-daemon` when you intentionally want a foreground publisher; its peer-dependent
`upload <info-hash> <bytes>` lines report verified upload totals while it runs.

For later updates, use Git exactly as usual. The registered daemon automatically publishes changed
commits, branches, and tags; with `--no-daemon`, keep the foreground publisher running to watch them.

Existing consumers pull the new sequence, and new consumers use the same stable `beacon got1…` key.

## 4. Clone and update with canonical Git

On the same machine or shared filesystem, the default pointer provides a direct `got::` remote:

```console
$ git clone 'got::/absolute/path/to/existing-checkout/.git/got/pointer.json' consumer
$ cd consumer
$ git fetch origin
$ git pull --ff-only
$ git fsck --strict
```

Between machines, prefer the publisher's complete stable `beacon got1…` line and use
[`got clone`](consumer.md); a pointer file contains machine-local paths. A got clone is also an
ordinary Git repository, so `git fetch`, `git pull`, `git log`, and `git fsck` work after cloning.

A consumer has no publisher signing key. Anonymous reads are public; writes are accepted only by the
publisher's authenticated daemon. If you maintain another authorized checkout, follow the
[authenticated push guide](push.md). Do not run `got init` in a consumer to bypass that boundary—it
creates a separate fork identity.

See [Git interoperability](../git.md) for remote syntax and environment controls, and the
[publishing guide](../seeding.md) for advanced listener, discovery, and cache settings.

## Advanced: publish from another directory

To publish the existing checkout while working elsewhere, select it with
`got publish --repo /path/to/existing-checkout`:

<!-- GOT_TERMINAL:existing-git-publish-outside -->
<div class="terminal" data-terminal-id="existing-git-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git checkout from outside with --repo</strong> · <code>existing-git-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/existing</span></span>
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
<span class="terminal-line terminal-output">beacon got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AWiPtregPhlAMNFYSf0SqmlgcEcjFB3_rDkcnDumYVXA2RNX7M6UFBcrce996mc1jCyugR7H41_EXyTRUgYZW-HbzGHkZpe6f4sTPw4xWPn0Ap9sqp9zSlEf5lZOmNZcY4cp4nqbAgYqAhgRLAvSACCkUyB_nW0d5hkEwKgAieYZ</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 9f6caa9f734a511fe6564e98d65c638729e27a9b</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:9f6caa9f734a511fe6564e98d65c638729e27a9b&amp;dn=got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu.2.snapshot.json&amp;xl=10522&amp;x.pe=[2001:db8::1]:58905&amp;x.pe=192.168.0.137:58905&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58905 192.168.0.137:58905]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
<!-- /GOT_TERMINAL -->
