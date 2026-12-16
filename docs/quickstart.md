# Quick start

`got` turns a directory or a Git repository into a signed snapshot that anyone can clone from a single
`beacon got1…` line. Nothing needs a server: the machine that publishes keeps seeding, so the only
choice below is whether that machine can accept inbound connections.

## Publish a snapshot

Pick the setup your machine allows. Both tabs publish the same repository with the same command, and
a consumer clones either result with the same `got clone`.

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

- **Direct** is the default and needs nothing extra. `got publish` announces your address and seeds
  the snapshot while it runs; Ctrl-C hands seeding to the daemon.
- **Behind a relay** is for a publisher behind NAT, a firewall, or a host that forbids a listener. On
  a reachable host run `got-relay -listen :7443`: a relay is public by default, so any publisher may
  use it and no key has to be provisioned. Publish with `--relay relay.example:7443`. For a relay that
  admits only known publishers, run `got-relay -keygen /etc/got-relay/publisher.key` once, start the
  relay with `-key-file /etc/got-relay/publisher.key`, give that key file to the publisher at an
  owner-only path, and add `--relay-key-file /secure/publisher.key`. The publisher's leg is encrypted
  either way. Consumers pass no relay flag: the relay address travels inside the
  publication. See [relay exits and remote seedboxes](relay.md).

## Clone, fork, and update

| Task | Guide |
| --- | --- |
| Clone a stable `beacon got1…` key and follow later updates | [Clone and update](quickstart/consumer.md) |
| Publish a read-only clone under a new beacon and keep named sources | [Fork and select beacons](quickstart/consumer.md#5-turn-a-read-only-clone-into-your-own-fork) |
| Keep using canonical `git clone`, `fetch`, and `pull` | [Git interoperability](git.md) |

## Publish from your own work

| Task | Guide |
| --- | --- |
| Create a repository and make a first commit without Git | [Create a new repository](quickstart/new-repository.md) |
| Share a repository you already maintain with Git | [Publish an existing Git repository](quickstart/existing-git.md) |
| Publish updates through an authenticated `got push` | [Push from a publisher checkout](quickstart/push.md) |
| Every publisher command on one printable page | [Cheat sheet](cheat-sheet.md) |

## Before you start

- Install `got` and `git-remote-got` with the [installation instructions](install.md).
- Publish **public repositories only**. Torrents expose peer addresses and provide no access control.
- `got` reads `user.name` and `user.email` from local or global Git config. Set an explicit identity
  only when you need to override that configuration.
- Keep the publisher's `.git/got/keys/` private. A `got1` repository ID is public; its signing key is not.

Stuck? [Troubleshooting](troubleshooting.md) · [Command reference](reference.md) · [Recorded terminal
examples](quickstart-transcript.md)
