# Quick start

<p class="assembly-sheet"><img src="../assets/quickstart-assembly.png" width="1920" height="819" alt="Assembly sheet: 1 a git folder and an open box with the got raven logo, 2 put the folder in the box and take its dangling key-shaped got1 beacon tag, 3 transmit the public beacon, 4 computers exchange the beacon over peer-to-peer arrows"></p>

Flat-pack assembly: four steps, no server. The numbers below match the sheet.

## What is got

`got` publishes a Git repository once and lets everyone clone it from each other over BitTorrent instead of from one host. What a consumer downloads is not trusted because of where it came from: the publisher signs a snapshot with ML-DSA-87, and every clone verifies that signature, the chunk checksums, and a full Git integrity check before one object reaches the working copy. The mirror keeps working when the origin, the DNS name, or the hosting provider does not — as long as someone, anywhere, still seeds. No index, account, official seeder, or tracker sits in the path.

- **One repository, one beacon.** A `got1…` key names the repository. Send it; anyone can clone it. The beacon is public and is not the private signing key.
- **Read-only swarm, keyed writes.** Anonymous peers can only read. A push publishes through the daemon that holds the repository's signing key.
- **Public by design.** Torrents carry no access control and expose peer addresses. Publish public repositories only, and keep `.git/got/keys/` private.
- **Keep using Git.** Publish an existing checkout without rewriting its refs or config; canonical `git clone`, `fetch`, `pull`, and `fsck` interoperate through `git-remote-got`.

## 1 · Install

<!-- GOT_TABS:installer=macOS and Linux@=$ curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh \| bash | Windows@=PS> irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 \| iex -->
<div class="tabs" data-tabs="installer"><div class="tablist" role="tablist" aria-label="installer"><button type="button" class="tab" id="installer-tab-1" role="tab" aria-selected="true" aria-controls="installer-panel-1" tabindex="0">macOS and Linux</button><button type="button" class="tab" id="installer-tab-2" role="tab" aria-selected="false" aria-controls="installer-panel-2" tabindex="-1">Windows</button></div><div class="tabpanel" id="installer-panel-1" role="tabpanel" aria-labelledby="installer-tab-1" data-tab-label="macOS and Linux"><div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Terminal command example"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">$</span> <span class="terminal-command-text">curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh | bash</span></span>
</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="installer-panel-2" role="tabpanel" aria-labelledby="installer-tab-2" data-tab-label="Windows"><div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Terminal command example"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">PS&gt;</span> <span class="terminal-command-text">irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 | iex</span></span>
</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

Both installers verify `SHA256SUMS` before installing `got`, `git-remote-got`, and `got-relay` for the current user. Follow the printed PATH guidance. `got` publishes and clones; `git-remote-got` serves plain Git; `got-relay` is the optional exit. [Install](install.md) covers pinned versions, destinations, Go installation, and manual archive verification.

## 2 · Have a repository

Start one here, or run `got init` inside an existing Git checkout:

```console
$ got init myproject && cd myproject
$ got add . && got commit -m "first commit"
```

## 3 · Share it

`got publish` prints one `beacon got1…` line — that is what you send. Peers fetch it from you directly when they can dial your machine; when they cannot, start a relay on any host with a public TCP port (`got-relay -listen :7443`), point the daemon that seeds your repository at it (`got daemon stop`, then `got daemon start --relay HOST:7443`), and publish — the beacon does not change, and `got daemon status` then reports `got-relay: HOST:7443; connected true; registered routes 2`. [Share through a relay](quickstart/relay.md) has the complete recipe, private relays included.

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

<details>
<summary>Note</summary>
<p>These recordings ran on a <strong>private test network</strong> so the documentation can be replayed deterministically. The excerpts keep only the publication fields and omit the magnet, seeder, and tracker lines: those captured endpoints are valid only in that test setup, not as public-Internet examples. The <a href="quickstart-transcript.md">complete recording and network disclosure</a> remain available separately.</p>
</details>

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
| Share from behind NAT | [Share through a relay](quickstart/relay.md) |
| Seed from an always-on host you control | [A daemon on a dedicated host](quickstart/remote-daemon.md) |
| Something is stuck | [Troubleshooting](troubleshooting.md) |
