# Quick start

Flat-pack assembly: four steps, no server. The numbers below match the sheet.

<p class="assembly-sheet"><img src="../assets/quickstart-assembly.png" width="1920" height="819" alt="Assembly sheet: 1 a git folder and an open box with the got raven logo, 2 put the folder in the box and take its dangling key-shaped got1 beacon tag, 3 transmit the public beacon, 4 computers exchange the beacon over peer-to-peer arrows"></p>

## 1 · Install

```console
$ go install github.com/pijalu/got/cmd/got@latest
$ go install github.com/pijalu/got/cmd/git-remote-got@latest
$ go install github.com/pijalu/got/cmd/got-relay@latest
```

Or from the release assets — newest release resolved below, linux-amd64 shown, so swap `linux`/`amd64`, `.zip` on Windows:

```console
$ VERSION=$(basename "$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/pijalu/got/releases/latest)")
$ wget https://github.com/pijalu/got/releases/download/$VERSION/SHA256SUMS
$ wget https://github.com/pijalu/got/releases/download/$VERSION/got-$VERSION-linux-amd64.tar.gz
$ sha256sum -c SHA256SUMS --ignore-missing
$ mkdir -p ~/.local/got && tar -xzf got-$VERSION-linux-amd64.tar.gz --strip-components=1 -C ~/.local/got
```

`got` publishes and clones; `git-remote-got` serves plain Git; `got-relay` is the optional exit. Put `~/.local/got` on `PATH`; [Install](install.md) has the other platforms.

## 2 · Have a repository

Start one here, or run `got init` inside an existing Git checkout:

```console
$ got init myproject && cd myproject
$ got add . && got commit -m "first commit"
```

## 3 · Share it

`got publish` prints one `beacon got1…` line — that is what you send. Behind NAT, route through a [relay exit](relay.md).

<!-- GOT_TABS:publish-route=Direct (default)@publisher-publish#beacon+sequence+chunks | Behind a relay@relay-publish#beacon+sequence+chunks -->
<div class="tabs" data-tabs="publish-route"><div class="tablist" role="tablist" aria-label="publish-route"><button type="button" class="tab" id="publish-route-tab-1" role="tab" aria-selected="true" aria-controls="publish-route-panel-1" tabindex="0">Direct (default)</button><button type="button" class="tab" id="publish-route-tab-2" role="tab" aria-selected="false" aria-controls="publish-route-panel-2" tabindex="-1">Behind a relay</button></div><div class="tabpanel" id="publish-route-panel-1" role="tabpanel" aria-labelledby="publish-route-tab-1" data-tab-label="Direct (default)"><div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish sequence 1 and print its beacon</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">beacon got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="publish-route-panel-2" role="tabpanel" aria-labelledby="publish-route-tab-2" data-tab-label="Behind a relay"><div class="terminal" data-terminal-id="relay-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish through the relay</strong> · <code>relay-publish</code> · publisher behind a relay · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for relay-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal relay-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --relay 127.0.0.1:61624 --relay-key-file /work/relay/publisher.key</span></span>
<span class="terminal-line terminal-output">beacon got1ddwaxdh25k4t44jhpz67fm4gpoyokjefrwcnwnzcwnvce2o3yg7xwyunhswbtvkldom3bxxxfoeq2ydm5caxyh7qdmy76smdb76ybcmln65szejubpeue6337i3avg3g</span>
<span class="terminal-line terminal-output">sequence 6</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

## 4 · Clone it

```console
$ got clone 'got1…'
```

Anyone holding the beacon clones it; `got pull` follows later sequences. Publish **public repositories only** and keep `.git/got/keys/` private.

## Go deeper

| Task | Guide |
| --- | --- |
| Create a repository without Git | [Create a new repository](quickstart/new-repository.md) |
| Publish a repository you already maintain with Git | [Publish an existing Git repository](quickstart/existing-git.md) |
| Clone, fork, and update | [Clone and update](quickstart/consumer.md) |
| Push from an authorized checkout | [Push from a publisher checkout](quickstart/push.md) |
| Something is stuck | [Troubleshooting](troubleshooting.md) |
