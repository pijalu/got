# Quickstart: real terminal recording

Every example below is generated from `docs/terminal-recording.json`. Each event records its stable
ID, working-directory role, argv, exit status, stdout, stderr, and combined output in one execution
wrapper. Commands are never paired with output from a different run. Expected failures are labeled
with their asserted nonzero status.

The workflow uses an isolated global Git identity, caches, and daemon state. The general workflows
run the public-capable default argv: no loopback listener, no offline flag, no tracker opt-out —
discovery and announces resolve through a private in-process DHT bootstrap node and a private HTTP
tracker, which are disclosed test-only substitutions for the public routers and tracker lists. The
loopback/offline executions appear in the explicitly named loopback (local test) section. Ordinary
commands otherwise use the current directory and inferred clone destination. The recorder replaces
only the temporary filesystem root with `/work` in displayed commands and output. Dynamic values
remain the actual captured values; comparison fingerprints apply the documented normalization rules
in the JSON recording. The consumer clone receives the exact `got1` beacon printed by the
`publisher-publish` event.

Rebuild and re-execute the recording, then regenerate all excerpts, with:

```console
$ make record-terminals
```

Check every generated excerpt against the checked-in recording without changing the documents:

```console
$ make terminals-check
```

Re-execute all 62 workflows and compare their normalized fingerprints without changing the checked-in
recording (this also runs automatically as part of `make e2e`):

```console
$ make record-terminals-check
```

Slow publish/serve and clone executions include their real one-line activity reports after 250 ms:
`still preparing publication: resolving trackers or packing repository` and `still resolving repository or
fetching snapshot`. These stderr progress lines are expected, are absent from fast executions, and do not replace
the commands' final results. Upload report lines likewise depend on actual peer activity.

The final Git integrity checks intentionally produce no output on success. The decorative
`jon@thewall:~$` prompt is not captured output and is excluded when copying a command.

<!-- GOT_TERMINAL_TRANSCRIPT -->


## Captures: private DHT + private tracker

Recorded with the public-capable default argv while discovery and announces resolved through a private in-process DHT bootstrap node and a private HTTP tracker — disclosed test-only substitutions for the public routers and tracker lists. This is not a public-Internet capture; swarm addresses are the recording host's LAN address.

### Print the got version

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-version" data-expected-status="0"><div class="terminal-meta"><span><strong>Print the got version</strong> · <code>publisher-version</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-version">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-version"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got version</span></span>
<span class="terminal-line terminal-output">got v0.1.33-8-gfa7a758-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Initialise a new repository

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">key /work/publisher/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the first file

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the first file</strong> · <code>publisher-add</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add README.md</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit with global Git identity

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit with global Git identity</strong> · <code>publisher-commit</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;first commit&#39;</span></span>
<span class="terminal-line terminal-output">4b530430989ab325a4a83e0fa2ee03ab5c97edff</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Discover the repository from a nested directory

Working-directory role: `publisher/docs/guide`.

<div class="terminal" data-terminal-id="publisher-status-nested" data-expected-status="0"><div class="terminal-meta"><span><strong>Discover the repository from a nested directory</strong> · <code>publisher-status-nested</code> · publisher/docs/guide · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-status-nested">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-status-nested"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got status</span></span>
<span class="terminal-line terminal-output">nothing to commit, working tree clean</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish sequence 1 and print its beacon

Working-directory role: `publisher`.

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

### Clone with the stable beacon and an inferred destination

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span></span>
<span class="terminal-line terminal-output">still resolving repository or fetching snapshot</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the follow origin

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-remote" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the follow origin</strong> · <code>consumer-remote</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-remote">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-remote"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">origin	got::got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull in the inferred current checkout

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect daemon seeding after foreground handoff

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-status" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect daemon seeding after foreground handoff</strong> · <code>publisher-daemon-status</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-status">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-status"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon status</span></span>
<span class="terminal-line terminal-output">daemon running: pid 52726, version v0.1.33-8-gfa7a758-dirty, protocol 1, uptime 13s</span>
<span class="terminal-line terminal-output">trackers: http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">swarm: announced at 192.168.0.137:49383 (private)</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect verified consumer transfer totals

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-daemon-statistics" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect verified consumer transfer totals</strong> · <code>consumer-daemon-statistics</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-daemon-statistics">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-daemon-statistics"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon statistics</span></span>
<span class="terminal-line terminal-output">verified downloaded 0 B, uploaded 0 B; repositories 1, torrents 1, peers 0, announces 1 (live 1), tracker_announcing 1</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the verified cache

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-cache-info" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the verified cache</strong> · <code>consumer-cache-info</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-cache-info">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-cache-info"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got cache info</span></span>
<span class="terminal-line terminal-output">cache /work/consumer-cache</span>
<span class="terminal-line terminal-output">chunks 1 packs 244 bytes</span>
<span class="terminal-line terminal-output">repositories 1 total 39817 bytes</span>
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">  sequence 1</span>
<span class="terminal-line terminal-output">  snapshots 1 1</span>
<span class="terminal-line terminal-output">  bytes 39573</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone by beacon alone after the daemon handoff

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span></span>
<span class="terminal-line terminal-output">still resolving repository or fetching snapshot</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish from outside the checkout with --repo

Working-directory role: `work root`.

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

### Create an authorized second publisher checkout

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-second-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an authorized second publisher checkout</strong> · <code>publisher-second-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-second-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-second-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --pointer /work/publisher/.git/got/pointer.json /work/publisher-checkout</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/publisher-checkout&#39;...</span>
<span class="terminal-line terminal-output">remote origin got::follow:/work/publisher/.git/got/pointer.json</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Configure the publisher push remote

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-configure-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Configure the publisher push remote</strong> · <code>publisher-configure-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-configure-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-configure-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git remote set-url origin got::/work/publisher/.git/got/pointer.json</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage a publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage a publisher update</strong> · <code>publisher-add-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the publisher update</strong> · <code>publisher-commit-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">f1b9241f3693802115e516353037cf36742f9175</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push through the authenticated publisher daemon

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   4b53043..f1b9241  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the next update for the outside push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the next update for the outside push</strong> · <code>publisher-add-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add outside.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the outside-checkout update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the outside-checkout update</strong> · <code>publisher-commit-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;outside commit&#39;</span></span>
<span class="terminal-line terminal-output">fb89597daa08957460ae94a10bb1881972af7a7b</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push from outside the checkout in a subshell

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   f1b9241..fb89597  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the newest sequence through discovery

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull-update" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the newest sequence through discovery</strong> · <code>consumer-pull-update</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-update">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-update"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">from 4b53043</span>
<span class="terminal-line terminal-output">to fb89597</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 4b53043..fb89597</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull from outside the checkout with --repo

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="consumer-pull-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull from outside the checkout with --repo</strong> · <code>consumer-pull-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --repo /work/consumer-root/publisher</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Set a consumer-local commit name

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-config-name" data-expected-status="0"><div class="terminal-meta"><span><strong>Set a consumer-local commit name</strong> · <code>consumer-config-name</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-config-name">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-config-name"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git config user.name &#39;Documentation Consumer&#39;</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Set a consumer-local commit email

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-config-email" data-expected-status="0"><div class="terminal-meta"><span><strong>Set a consumer-local commit email</strong> · <code>consumer-config-email</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-config-email">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-config-email"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git config user.email consumer@example.com</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage a consumer-local commit

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-add-local" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage a consumer-local commit</strong> · <code>consumer-add-local</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-add-local">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-add-local"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add local-note.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit consumer-local work

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-commit-local" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit consumer-local work</strong> · <code>consumer-commit-local</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-commit-local">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-commit-local"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;consumer note&#39;</span></span>
<span class="terminal-line terminal-output">25c69dd94ddb2030b75043304efd59432fcae048</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage another publisher update</strong> · <code>publisher-add-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed-again.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit another publisher update</strong> · <code>publisher-commit-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;second pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">c091b929dc530a60537411de9e6e343f091570de</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the newest sequence by authenticated push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the newest sequence by authenticated push</strong> · <code>publisher-push-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   fb89597..c091b92  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect a diverged pull to preserve local work

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Replay the local commit onto the publisher tip

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-rebase" data-expected-status="0"><div class="terminal-meta"><span><strong>Replay the local commit onto the publisher tip</strong> · <code>consumer-rebase</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-rebase">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-rebase"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got rebase</span></span>
<span class="terminal-line terminal-output">rebased 1 commit(s) onto a48babe</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect an anonymous publisher write to fail

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-read-only" data-expected-status="128"><div class="terminal-meta"><span><strong>Expect an anonymous publisher write to fail</strong> · <code>consumer-read-only</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-read-only">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-read-only"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git push got::/work/publisher/.git/got/pointer.json main</span></span>
<span class="terminal-line terminal-output">git-remote-got: rpc error: code = PermissionDenied desc = remote is read-only: the daemon serving this pointer does not accept pushes</span>
<span class="terminal-line terminal-output">fatal: Could not read from remote repository.</span>
<span class="terminal-line terminal-output"></span>
<span class="terminal-line terminal-output">Please make sure you have the correct access rights</span>
<span class="terminal-line terminal-output">and the repository exists.</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 128; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Verify the rebased Git repository

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fsck" data-expected-status="0"><div class="terminal-meta"><span><strong>Verify the rebased Git repository</strong> · <code>consumer-fsck</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fsck">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fsck"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fsck --strict --no-dangling --no-progress</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Seed the verified cache explicitly

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-seed" data-expected-status="0"><div class="terminal-meta"><span><strong>Seed the verified cache explicitly</strong> · <code>consumer-seed</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-seed">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-seed"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got seed</span></span>
<span class="terminal-line terminal-output">cache /work/consumer-cache</span>
<span class="terminal-line terminal-output">torrents 6</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49561 192.168.0.137:49576]</span>
<span class="terminal-line terminal-output">torrent 0afbfb0c490e74bb544824e9c860a67c371b3493</span>
<span class="terminal-line terminal-output">torrent 1daa4b7ac8d6018a425e5bad08c07b94b0d753d5</span>
<span class="terminal-line terminal-output">torrent 573b2d93c57a523b4674f4b2e0e46ff87e41d601</span>
<span class="terminal-line terminal-output">torrent 73383f71d7166c20cbc6481d04e84eb13024fa6e</span>
<span class="terminal-line terminal-output">torrent 954561e625c68ea8775fc0ec87a01ff726487045</span>
<span class="terminal-line terminal-output">torrent d432d58bd7ff1ef790243873d3deb050aad56e6b</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stop publisher daemon seeding deliberately

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-stop" data-expected-status="0"><div class="terminal-meta"><span><strong>Stop publisher daemon seeding deliberately</strong> · <code>publisher-daemon-stop</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-stop">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-stop"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon stop</span></span>
<span class="terminal-line terminal-output">daemon stopped</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Recover recorded publications with got serve

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-serve" data-expected-status="0"><div class="terminal-meta"><span><strong>Recover recorded publications with got serve</strong> · <code>publisher-serve</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-serve">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-serve"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got serve</span></span>
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
<span class="terminal-line terminal-output">sequence 5</span>
<span class="terminal-line terminal-output">packed gotp1:AZc38oGhu0rbMkHcobtCwH94vnww3dnPNfZkouJTw42Mzj9NlLNoeKMJutqov-HbsjQIaJlDFivTR3L7vapyP-twahUwmvhpLwvFAEoeLC9QBXM4P3HXFmwgy8ZIHQToTrEwJPpuAQTAqACJwbQ</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 73383f71d7166c20cbc6481d04e84eb13024fa6e</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:73383f71d7166c20cbc6481d04e84eb13024fa6e&amp;dn=got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q.5.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:49588&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49588]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">publications [1 2 3 4 5]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an independent beacon in the read-only clone

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu</span>
<span class="terminal-line terminal-output">key /work/consumer-root/publisher/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage a fork-only change

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage a fork-only change</strong> · <code>consumer-fork-add</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add fork-note.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit to the independent fork

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit to the independent fork</strong> · <code>consumer-fork-commit</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;fork note&#39;</span></span>
<span class="terminal-line terminal-output">3cbeaf1a3dc6134b16bfee6bb7674d80296f7597</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the fork under its new beacon

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the fork under its new beacon</strong> · <code>consumer-fork-publish</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AeC44scJqyNfNVZ6mBgP6xpFmEXIMIK95TYJxgPnXM5Mtkx3Nxu-4fmmGYfBAd5MvLqs_oAeHVGTDPjnSWrJJxMdagi22V5ik8W_Z3W1Xgb0AU3oQzwdjwnpQR5ma0NL31gosHE5AQTAqACJwgA</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 4de8433c1d8f09e9411e666b434bdf5828b07139</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:4de8433c1d8f09e9411e666b434bdf5828b07139&amp;dn=got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:49664&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49664]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create another read-only upstream clone

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">still resolving repository or fetching snapshot</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Retain the fork as a named source beacon

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### List the upstream and fork beacons

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu</span>
<span class="terminal-line terminal-output">origin	got::got1s437fanbxnfnwmsb3sq3wqwap54l47bq3xm46npwmsroeu6drwgm4p2nsszwq6fdbg5nvkf74hn3enaincmugfrl2ndxf655vjzd723qniktbgxynexqxriajipcyl2q</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Fetch only the named fork through Git

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">From got::got14c4ofryjvmrv6nkwpkmbqd7ldjczqroigcbl3zjwbhdahz24zzglmtdxg4n35ypzuymypqib3zglzovm72ab4hkrsmgprz2jnlesoey5nielnwk6mkj4lp3how2v4bxu</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the named fork without an explicit locator

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from c091b92</span>
<span class="terminal-line terminal-output">to 3cbeaf1</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward c091b92..3cbeaf1</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: loopback (local test)

Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.

### Initialise the local-variant repository

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise the local-variant repository</strong> · <code>local-publisher-init</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1w32q76mc6vllsb3vzqofpnf3gysbk5yobf3kn442n5k44xjz57ckxv3zzsigwmnt742tzolanesb3qm2n6sjhwvhjulyvprhyyahro6lkcyv62objmmcge7k5a7qi5rq</span>
<span class="terminal-line terminal-output">key /work/local-publisher/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the local-variant file

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the local-variant file</strong> · <code>local-publisher-add</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add README.md</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the local-variant file

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the local-variant file</strong> · <code>local-publisher-commit</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;local variant commit&#39;</span></span>
<span class="terminal-line terminal-output">62816e51a2581e838bc3c8a39218ff5b618fe159</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish confined to loopback with discovery off

Working-directory role: `local publisher`.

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

### Clone offline with an explicit loopback peer hint

Working-directory role: `local consumer root`.

<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:49727 gotp1:Abb1D_mC9Va5B3XMHFe0uzYkFXcOCXam85pvVc5dOe_Eq9d5zJBrMbP_NTy5YGkkHcGab6ST2qdNF4q-J8YAeLvLULFfacFLGCMT6ug_BHYwAcE5RFrgEO05_JxWhDCdFGpKS2QDAQR_AAABwj8</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:Abb1D_mC9Va5B3XMHFe0uzYkFXcOCXam85pvVc5dOe_Eq9d5zJBrMbP_NTy5YGkkHcGab6ST2qdNF4q-J8YAeLvLULFfacFLGCMT6ug_BHYwAcE5RFrgEO05_JxWhDCdFGpKS2QDAQR_AAABwj8</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull offline through explicit pointer and peer hints

Working-directory role: `local consumer`.

<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:49727 --offline --no-tracker</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: private DHT + private tracker

Recorded with the public-capable default argv while discovery and announces resolved through a private in-process DHT bootstrap node and a private HTTP tracker — disclosed test-only substitutions for the public routers and tracker lists. This is not a public-Internet capture; swarm addresses are the recording host's LAN address.

### Create a practice checkout with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-create" data-expected-status="0"><div class="terminal-meta"><span><strong>Create a practice checkout with canonical Git</strong> · <code>existing-git-create</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-create">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-create"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git init -b trunk existing</span></span>
<span class="terminal-line terminal-output">Initialized empty Git repository in /work/existing/.git/</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage with canonical Git

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage with canonical Git</strong> · <code>existing-git-add</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git add README.md</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit with canonical Git

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit with canonical Git</strong> · <code>existing-git-commit</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git commit -m &#39;initial Git commit&#39;</span></span>
<span class="terminal-line terminal-output">[trunk (root-commit) aad3d75] initial Git commit</span>
<span class="terminal-line terminal-output"> 1 file changed, 1 insertion(+)</span>
<span class="terminal-line terminal-output"> create mode 100644 README.md</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Add got to the existing Git checkout

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Repeat additive got initialisation

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init-again" data-expected-status="0"><div class="terminal-meta"><span><strong>Repeat additive got initialisation</strong> · <code>existing-git-init-again</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init-again">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init-again"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the existing Git repository

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git repository</strong> · <code>existing-git-publish</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AUilHAM5eqPPrwVYMCu3n-rqn_UixnH7gzo7pJSHz4OeLacbPjm593x2mbetebgmBPR4MBnuVJRenHJlMPCN7valMXMmYAISOp4-GEoTOcPBAeDLMEwgvbzM5sUdKqlhagK0GlqzAQTAqACJwk4</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash e0cb304c20bdbccce6c51d2aa9616a02b41a5ab3</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:e0cb304c20bdbccce6c51d2aa9616a02b41a5ab3&amp;dn=got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:49742&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49742]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone the publication with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the publication with canonical Git</strong> · <code>existing-git-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git clone got::/work/existing/.git/got/pointer.json /work/existing-consumer</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/existing-consumer&#39;...</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Verify the canonical Git clone

Working-directory role: `existing Git consumer`.

<div class="terminal" data-terminal-id="existing-git-fsck" data-expected-status="0"><div class="terminal-meta"><span><strong>Verify the canonical Git clone</strong> · <code>existing-git-fsck</code> · existing Git consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-fsck">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-fsck"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fsck --strict --no-dangling --no-progress</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the existing Git checkout from outside with --repo

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the existing Git checkout from outside with --repo</strong> · <code>existing-git-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/existing</span></span>
<span class="terminal-line terminal-output">still preparing publication: resolving trackers or packing repository</span>
<span class="terminal-line terminal-output">beacon got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AUilHAM5eqPPrwVYMCu3n-rqn_UixnH7gzo7pJSHz4OeLacbPjm593x2mbetebgmBPR4MBnuVJRenHJlMPCN7valMXMmYAISOp4-GEoTOcPBAlD27YNJEeh_YwCLYnjKUPqZywVrAQTAqACJwmY</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 50f6ed834911e87f63008b6278ca50fa99cb056b</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:50f6ed834911e87f63008b6278ca50fa99cb056b&amp;dn=got1jcsryazzpkr47lyflaycxn475lvj75jcyzy7xaz2hosjjb6pqopc3jy3hy43t534o2m3pllzxataj5dygam64veul2ohezjq6cg655vfgfzsmyacci5j4pqyjijttq6b.2.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:49766&amp;tr=http%3A%2F%2F127.0.0.1%3A49380%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49766]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49380/announce</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


<!-- /GOT_TERMINAL_TRANSCRIPT -->
