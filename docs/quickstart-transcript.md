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

Publish/serve executions include their real phase reports, beginning with `preparing publication` and advancing
through the actual tracker, packing, verification, seeding, and pointer operations. Clone reports its actual
resolution, artifact transfer, verification, and checkout phases, with changing bytes and active peers for real
network transfers. Tracker-list downloads include byte counts. These stderr progress lines are expected and do not
replace the commands' final results. Upload report lines likewise depend on actual peer activity.

The final Git integrity checks intentionally produce no output on success. The decorative
`jon@thewall:~$` prompt is not captured output and is excluded when copying a command.

<!-- GOT_TERMINAL_TRANSCRIPT -->


## Captures: private DHT + private tracker

Recorded with the public-capable default argv while discovery and announces resolved through a private in-process DHT bootstrap node and a private HTTP tracker — disclosed test-only substitutions for the public routers and tracker lists. This is not a public-Internet capture; swarm addresses are the recording host's LAN address.

### Print the got version

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-version" data-expected-status="0"><div class="terminal-meta"><span><strong>Print the got version</strong> · <code>publisher-version</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-version">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-version"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got version</span></span>
<span class="terminal-line terminal-output">got v0.1.57-8-gbea8e3f-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Initialise a new repository

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">key /work/publisher/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">waiting for daemon readiness</span>
<span class="terminal-line terminal-output">starting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the first file

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the first file</strong> · <code>publisher-add</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add README.md</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit with global Git identity

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit with global Git identity</strong> · <code>publisher-commit</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;first commit&#39;</span></span>
<span class="terminal-line terminal-output">a29903e1d8400f0fc1e871e4645a78b1ce749e44</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Discover the repository from a nested directory

Working-directory role: `publisher/docs/guide`.

<div class="terminal" data-terminal-id="publisher-status-nested" data-expected-status="0"><div class="terminal-meta"><span><strong>Discover the repository from a nested directory</strong> · <code>publisher-status-nested</code> · publisher/docs/guide · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-status-nested">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-status-nested"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got status</span></span>
<span class="terminal-line terminal-output">nothing to commit, working tree clean</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish sequence 1 and print its beacon

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish sequence 1 and print its beacon</strong> · <code>publisher-publish</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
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
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AeVMMYwXYdye3tcb0kwubgXgoc0f8CNMY72o7A_c14xx71gi3WGoOH_yLAEPidpLE9fi6bF6cH5oWmEAyj-va_lUuVxY3cBIaMydPjyW4G5QAQvfQqqtgfHweJY6eDJBB98zzyKZAgYqAhgRLAvSACCkUyB_nW0d5SAEwKgAieUg</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:0bdf42aaad81f1f078963a78324107df33cf2299&amp;dn=got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json&amp;xl=10459&amp;x.pe=[2001:db8::1]:58656&amp;x.pe=192.168.0.137:58656&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58656 192.168.0.137:58656]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone with the stable beacon and an inferred destination

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 59b78fd02c10256ae5cd154406c09b1fbc8c7334</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the follow origin

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-remote" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the follow origin</strong> · <code>consumer-remote</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-remote">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-remote"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">origin	got::got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull in the inferred current checkout

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect daemon seeding after foreground handoff

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-status" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect daemon seeding after foreground handoff</strong> · <code>publisher-daemon-status</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-status">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-status"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon status</span></span>
<span class="terminal-line terminal-output">daemon running: pid 28474, version v0.1.57-8-gbea8e3f-dirty, protocol 1, uptime 9s</span>
<span class="terminal-line terminal-output">trackers: http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">swarm: announced at [2001:db8::1]:58656 (public), 192.168.0.137:58656 (private)</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect verified consumer transfer totals

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-daemon-statistics" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect verified consumer transfer totals</strong> · <code>consumer-daemon-statistics</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-daemon-statistics">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-daemon-statistics"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon statistics</span></span>
<span class="terminal-line terminal-output">verified downloaded 0 B, uploaded 0 B; repositories 1, torrents 1, peers 0, announces 1 (live 1), tracker_announcing 1</span>
<span class="terminal-line terminal-output">repositories 1 registered, 1 serving; mounted 1 (snapshots 0, chunks 1, other 0)</span>
<span class="terminal-line terminal-output">DHT announcements 1 desired, 1 live; tracker announcements: 1 torrents</span>
<span class="terminal-line terminal-output">repository cache-08589326e9c7f1b8 (cache): serving</span>
<span class="terminal-line terminal-output">  repositories [got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq]</span>
<span class="terminal-line terminal-output">  source cache-08589326e9c7f1b8</span>
<span class="terminal-line terminal-output">  mounted 1 (snapshots 0, chunks 1, other 0); active peers 0</span>
<span class="terminal-line terminal-output">  verified downloaded 0 bytes, uploaded 0 bytes</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the verified cache

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-cache-info" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the verified cache</strong> · <code>consumer-cache-info</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-cache-info">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-cache-info"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got cache info</span></span>
<span class="terminal-line terminal-output">cache /work/consumer-cache</span>
<span class="terminal-line terminal-output">chunks 1 packs 244 bytes</span>
<span class="terminal-line terminal-output">repositories 1 total 39817 bytes</span>
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">  sequence 1</span>
<span class="terminal-line terminal-output">  snapshots 1 1</span>
<span class="terminal-line terminal-output">  bytes 39573</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone by beacon alone after the daemon handoff

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish from outside the checkout with --repo

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-publish-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish from outside the checkout with --repo</strong> · <code>publisher-publish-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-publish-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-publish-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --repo /work/publisher</span></span>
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
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AeVMMYwXYdye3tcb0kwubgXgoc0f8CNMY72o7A_c14xx71gi3WGoOH_yLAEPidpLE9fi6bF6cH5oWmEAyj-va_lUuVxY3cBIaMydPjyW4G5QAssoQGhwKuTLoDiczDs3N-MvZbbQAgYqAhgRLAvSACCkUyB_nW0d5SAEwKgAieUg</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash cb284068702ae4cba0389ccc3b3737e32f65b6d0</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:cb284068702ae4cba0389ccc3b3737e32f65b6d0&amp;dn=got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.2.snapshot.json&amp;xl=10521&amp;x.pe=[2001:db8::1]:58656&amp;x.pe=192.168.0.137:58656&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58656 192.168.0.137:58656]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an authorized second publisher checkout

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-second-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an authorized second publisher checkout</strong> · <code>publisher-second-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-second-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-second-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --pointer /work/publisher/.git/got/pointer.json /work/publisher-checkout</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/publisher-checkout&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-ee2e078e02b0eff9e9f65d089a35e8857f91af75d519e25ab308353fd4f2d9eb.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">got: daemon registration after clone: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 59b78fd02c10256ae5cd154406c09b1fbc8c7334 is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after clone failed: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 59b78fd02c10256ae5cd154406c09b1fbc8c7334 is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
<span class="terminal-line terminal-output">remote origin got::follow:/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">clone complete</span>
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
<span class="terminal-line terminal-output">40ebb78bfc62eaf1beb0e477db26f713287ca0e4</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push through the authenticated publisher daemon

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   a29903e..40ebb78  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the next update for the outside push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the next update for the outside push</strong> · <code>publisher-add-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add outside.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the outside-checkout update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the outside-checkout update</strong> · <code>publisher-commit-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;outside commit&#39;</span></span>
<span class="terminal-line terminal-output">8b3c13c958f3ababc53e7ef9683bb5cd19d9194d</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push from outside the checkout in a subshell

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   40ebb78..8b3c13c  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the newest sequence through discovery

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull-update" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the newest sequence through discovery</strong> · <code>consumer-pull-update</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-update">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-update"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">from a29903e</span>
<span class="terminal-line terminal-output">to 8b3c13c</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward a29903e..8b3c13c</span>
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
<span class="terminal-line terminal-output">5aa320a838aecaaf12d2d87ffb7f7145e4d7b670</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage another publisher update</strong> · <code>publisher-add-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed-again.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit another publisher update</strong> · <code>publisher-commit-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;second pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">66edefef1dc6fff28923a87bf759e218ea305fbc</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the newest sequence by authenticated push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the newest sequence by authenticated push</strong> · <code>publisher-push-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   8b3c13c..66edefe  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect a diverged pull to preserve local work

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Replay the local commit onto the publisher tip

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-rebase" data-expected-status="0"><div class="terminal-meta"><span><strong>Replay the local commit onto the publisher tip</strong> · <code>consumer-rebase</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-rebase">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-rebase"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got rebase</span></span>
<span class="terminal-line terminal-output">rebased 1 commit(s) onto 6b2cc2e</span>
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
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58836 192.168.0.137:58836 [2001:db8::1]:58851 192.168.0.137:58851]</span>
<span class="terminal-line terminal-output">torrent 01ac404947a29a0ec4e4c6ee2d73d101e12c448e</span>
<span class="terminal-line terminal-output">torrent 0bdf42aaad81f1f078963a78324107df33cf2299</span>
<span class="terminal-line terminal-output">torrent 5078cf8108387861efbb20ddcff2c323dd8e6a67</span>
<span class="terminal-line terminal-output">torrent 59b78fd02c10256ae5cd154406c09b1fbc8c7334</span>
<span class="terminal-line terminal-output">torrent 76b5952c08f9b975506b981564836392732a1515</span>
<span class="terminal-line terminal-output">torrent fea40d39bf3abe1222a74fa5d7ab96ee4b2f229b</span>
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
<span class="terminal-line terminal-output">preparing publication</span>
<span class="terminal-line terminal-output">resolving trackers</span>
<span class="terminal-line terminal-output">loading recorded publications</span>
<span class="terminal-line terminal-output">starting seeder</span>
<span class="terminal-line terminal-output">writing signed pointer</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">waiting for daemon readiness</span>
<span class="terminal-line terminal-output">starting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">got: daemon registration after serve: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 59b78fd02c10256ae5cd154406c09b1fbc8c7334 is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">got: daemon registration after serve failed: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 59b78fd02c10256ae5cd154406c09b1fbc8c7334 is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">beacon got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
<span class="terminal-line terminal-output">sequence 5</span>
<span class="terminal-line terminal-output">packed gotp1:AeVMMYwXYdye3tcb0kwubgXgoc0f8CNMY72o7A_c14xx71gi3WGoOH_yLAEPidpLE9fi6bF6cH5oWmEAyj-va_lUuVxY3cBIaMydPjyW4G5QBXa1lSwI-bl1UGuYFWSDY5JzKhUVAgYqAhgRLAvSACCkUyB_nW0d5fEEwKgAieXx</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 76b5952c08f9b975506b981564836392732a1515</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:76b5952c08f9b975506b981564836392732a1515&amp;dn=got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.5.snapshot.json&amp;xl=10522&amp;x.pe=[2001:db8::1]:58865&amp;x.pe=192.168.0.137:58865&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58865 192.168.0.137:58865]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">publications [1 2 3 4 5]</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an independent beacon in the read-only clone

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3</span>
<span class="terminal-line terminal-output">key /work/consumer-root/publisher/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage a fork-only change

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage a fork-only change</strong> · <code>consumer-fork-add</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add fork-note.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit to the independent fork

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit to the independent fork</strong> · <code>consumer-fork-commit</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;fork note&#39;</span></span>
<span class="terminal-line terminal-output">8f407f11b5fac47a180d332730e5cbcf14ae47e6</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the fork under its new beacon

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the fork under its new beacon</strong> · <code>consumer-fork-publish</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish</span></span>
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
<span class="terminal-line terminal-output">beacon got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZ9aw2d-mP4danh8lo4Shv0pfUw2pDwptRht6eTtfxvgNoPEFjds_YdLXZ7oUc6Ok2bK_hKMu3W15jsNTADPqIYsim8owT2hKUr_CFAcderbAV7h-8qjt7kG9nKIwTHEazFHr0cUAgYqAhgRLAvSACCkUyB_nW0d5U4EwKgAieVO</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 5ee1fbcaa3b7b906f67288c131c46b3147af4714</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:5ee1fbcaa3b7b906f67288c131c46b3147af4714&amp;dn=got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json&amp;xl=10460&amp;x.pe=[2001:db8::1]:58702&amp;x.pe=192.168.0.137:58702&amp;tr=http%3A%2F%2F127.0.0.1%3A58652%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58702 192.168.0.137:58702]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58652/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create another read-only upstream clone

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 76b5952c08f9b975506b981564836392732a1515</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Retain the fork as a named source beacon

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### List the upstream and fork beacons

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3</span>
<span class="terminal-line terminal-output">origin	got::got14vgdddaxmhoj5xwxdpjeyltoaxqkdti76aruyy55vdwa7xgxrry66wbc3vq2qod76iwacd4j3jfrhv7c5gyxu4d6nbngcagkh6xwx6kuxfofrxoajbumzhj6hsloa3sq</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Fetch only the named fork through Git

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 5ee1fbcaa3b7b906f67288c131c46b3147af4714</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata a697db193fa9f9f0f3841bfc97c5e9aa191daa87</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack (1.5KiB/1.5KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-47ca5d0ce7853b20c40af48ba9c63acd74642b6af94bbb98f06d63b2b0e296c6.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got1t5nmgz36td7b22typsli4eug7uux2tbwuq6ctniynxu6j3l7dpqdna6ecy3wz7mhjnoz52crz2hjgzwk7yjizo3vwxtdwdkmadh2rbrmrjxsrqj5ueuuv7yikaohl2w3</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the named fork without an explicit locator

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from 66edefe</span>
<span class="terminal-line terminal-output">to 8f407f1</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 66edefe..8f407f1</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: a697db193fa9f9f0f3841bfc97c5e9aa191daa87 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: a697db193fa9f9f0f3841bfc97c5e9aa191daa87 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: loopback (local test)

Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.

### Initialise the local-variant repository

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise the local-variant repository</strong> · <code>local-publisher-init</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo</span>
<span class="terminal-line terminal-output">key /work/local-publisher/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">waiting for daemon readiness</span>
<span class="terminal-line terminal-output">starting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the local-variant file

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the local-variant file</strong> · <code>local-publisher-add</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add README.md</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the local-variant file

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-commit" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the local-variant file</strong> · <code>local-publisher-commit</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-commit">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-commit"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;local variant commit&#39;</span></span>
<span class="terminal-line terminal-output">04a5d1f8b7f4d6e1553c2d30ea1357d510f20d55</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish confined to loopback with discovery off

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-publish" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish confined to loopback with discovery off</strong> · <code>local-publisher-publish</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-publish">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-publish"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got publish --listen 127.0.0.1:0 --offline --no-tracker --no-daemon</span></span>
<span class="terminal-line terminal-output">preparing publication</span>
<span class="terminal-line terminal-output">resolving trackers</span>
<span class="terminal-line terminal-output">reading repository refs</span>
<span class="terminal-line terminal-output">packing repository</span>
<span class="terminal-line terminal-output">verifying staged chunks</span>
<span class="terminal-line terminal-output">signing snapshot</span>
<span class="terminal-line terminal-output">staging snapshot</span>
<span class="terminal-line terminal-output">starting seeder</span>
<span class="terminal-line terminal-output">writing signed pointer</span>
<span class="terminal-line terminal-output">got: daemon handoff could not refresh publication hints: daemon has no dialable seeder address; remaining in the foreground</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AUN5vJxtsWZjsmUNhywjbPkD2s_yDZbGCxoQFy4Z4r46BpRRxo6IP47KE8R-HzQSmPIAamoFuc3TgDRmohaBxrslL4xcu9xfYKRhAAp7eEiuASAfnSfNJuAUZ0fJhswgo-7xcYkQAQR_AAAB5n8</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 201f9d27cd26e0146747c986cc20a3eef1718910</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:201f9d27cd26e0146747c986cc20a3eef1718910&amp;dn=got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:59007</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:59007]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone offline with an explicit loopback peer hint

Working-directory role: `local consumer root`.

<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:59007 gotp1:AUN5vJxtsWZjsmUNhywjbPkD2s_yDZbGCxoQFy4Z4r46BpRRxo6IP47KE8R-HzQSmPIAamoFuc3TgDRmohaBxrslL4xcu9xfYKRhAAp7eEiuASAfnSfNJuAUZ0fJhswgo-7xcYkQAQR_AAAB5n8</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 201f9d27cd26e0146747c986cc20a3eef1718910</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1in43zhdnwftghmtfbwdsyi3m7eb5vt7sbwlmmcy2cals4gpcxy5anfcry2hiqp4ozij4i7q7gqjjr4qanjvaloon2oadizvcc2a4nozff6gfzo64l5qkiyiabj5xqsfo.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 9298adc4e5b2cc3af184736e639ed8626ef6e646</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-81be689bd1bda339c5d57f08ae789748a166f33b6dfb4a4273a136746f2c680d.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AUN5vJxtsWZjsmUNhywjbPkD2s_yDZbGCxoQFy4Z4r46BpRRxo6IP47KE8R-HzQSmPIAamoFuc3TgDRmohaBxrslL4xcu9xfYKRhAAp7eEiuASAfnSfNJuAUZ0fJhswgo-7xcYkQAQR_AAAB5n8</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull offline through explicit pointer and peer hints

Working-directory role: `local consumer`.

<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:59007 --offline --no-tracker</span></span>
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
<span class="terminal-line terminal-output">[trunk (root-commit) 7579cd1] initial Git commit</span>
<span class="terminal-line terminal-output"> 1 file changed, 1 insertion(+)</span>
<span class="terminal-line terminal-output"> create mode 100644 README.md</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Add got to the existing Git checkout

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Repeat additive got initialisation

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init-again" data-expected-status="0"><div class="terminal-meta"><span><strong>Repeat additive got initialisation</strong> · <code>existing-git-init-again</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init-again">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init-again"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1nch3nn5ahymuamgrlbe72evknfqharzdcqo77lbzdsodxjtbkxanse2x5thjifaxfny667pkm42yylfoqepmpy27yrpsjuksaymvxyo3zrq6izuxxj7ywez7byyvr6pu</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the existing Git repository

Working-directory role: `existing Git publisher`.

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

### Clone the publication with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the publication with canonical Git</strong> · <code>existing-git-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git clone got::/work/existing/.git/got/pointer.json /work/existing-consumer</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/existing-consumer&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack (253B/253B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-b392f3fa77926d57d7f6ed3897bbff5199a002cddfaf673e3b08e5f29e7e9160.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Verify the canonical Git clone

Working-directory role: `existing Git consumer`.

<div class="terminal" data-terminal-id="existing-git-fsck" data-expected-status="0"><div class="terminal-meta"><span><strong>Verify the canonical Git clone</strong> · <code>existing-git-fsck</code> · existing Git consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-fsck">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-fsck"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fsck --strict --no-dangling --no-progress</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the existing Git checkout from outside with --repo

Working-directory role: `work root`.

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


<!-- /GOT_TERMINAL_TRANSCRIPT -->
