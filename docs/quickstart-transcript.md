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
<span class="terminal-line terminal-output">got v0.1.57-2-g37c9a29-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Initialise a new repository

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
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
<span class="terminal-line terminal-output">793500ed17daefb74fcaadc4e03288408f5e7ac6</span>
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
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AecdroMcYH-t9NImHy-fUeMiIuupOB2xFN3fOTiROVEfmdX7cU9lGfqfDQ0BfPpXUoQwS6taf8g3vlwSl42qqV4WWzYW9XssJm7Aed--MuA7AVkf-M2I8yHDUoSwcbxjZAr80EKBAQTAqACJ3rA</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:591ff8cd88f321c35284b071bc63640afcd04281&amp;dn=got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json&amp;xl=10459&amp;x.pe=192.168.0.137:57008&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57008]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone with the stable beacon and an inferred destination

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 4a26ce939b234e134bf95e49cf446ecd2c5fca6e</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack (243B/243B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the follow origin

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-remote" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the follow origin</strong> · <code>consumer-remote</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-remote">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-remote"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">origin	got::got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull in the inferred current checkout

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect daemon seeding after foreground handoff

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-status" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect daemon seeding after foreground handoff</strong> · <code>publisher-daemon-status</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-status">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-status"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon status</span></span>
<span class="terminal-line terminal-output">daemon running: pid 62167, version v0.1.57-2-g37c9a29-dirty, protocol 1, uptime 9s</span>
<span class="terminal-line terminal-output">trackers: http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">swarm: announced at 192.168.0.137:57008 (private)</span>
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
<span class="terminal-line terminal-output">chunks 1 packs 243 bytes</span>
<span class="terminal-line terminal-output">repositories 1 total 39815 bytes</span>
<span class="terminal-line terminal-output">beacon got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
<span class="terminal-line terminal-output">  sequence 1</span>
<span class="terminal-line terminal-output">  snapshots 1 1</span>
<span class="terminal-line terminal-output">  bytes 39572</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone by beacon alone after the daemon handoff

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.1.snapshot.json</span>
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
<span class="terminal-line terminal-output">beacon got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AecdroMcYH-t9NImHy-fUeMiIuupOB2xFN3fOTiROVEfmdX7cU9lGfqfDQ0BfPpXUoQwS6taf8g3vlwSl42qqV4WWzYW9XssJm7Aed--MuA7AmhpBjQRCb8XQjgz5j52Q4Yx3CgUAQTAqACJ3rA</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 686906341109bf17423833e63e76438631dc2814</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:686906341109bf17423833e63e76438631dc2814&amp;dn=got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.2.snapshot.json&amp;xl=10521&amp;x.pe=192.168.0.137:57008&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57008]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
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
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack (243B/243B) peers=1</span>
<span class="terminal-line terminal-output">verifying artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-2d9cecde8088021ce5f2e1d778484e2789c756783d4e5699f447ec3230d96431.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">got: daemon registration after clone: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 4a26ce939b234e134bf95e49cf446ecd2c5fca6e is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after clone failed: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 4a26ce939b234e134bf95e49cf446ecd2c5fca6e is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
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
<span class="terminal-line terminal-output">a059c43df8348ba0cd6b07c51e100ab6c9a894a6</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push through the authenticated publisher daemon

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   793500e..a059c43  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the next update for the outside push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the next update for the outside push</strong> · <code>publisher-add-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add outside.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the outside-checkout update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the outside-checkout update</strong> · <code>publisher-commit-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;outside commit&#39;</span></span>
<span class="terminal-line terminal-output">9ebb5eaa8cd9ac6b11c77c64489a09324460a7ea</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push from outside the checkout in a subshell

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   a059c43..9ebb5ea  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the newest sequence through discovery

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull-update" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the newest sequence through discovery</strong> · <code>consumer-pull-update</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-update">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-update"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">from 793500e</span>
<span class="terminal-line terminal-output">to 9ebb5ea</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 793500e..9ebb5ea</span>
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
<span class="terminal-line terminal-output">158826b7091bda8458088b2099a02c8c9fd377d0</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage another publisher update</strong> · <code>publisher-add-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed-again.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit another publisher update</strong> · <code>publisher-commit-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;second pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">0340eabbbe6b7ee461759cd327a6e5b8fbbe8035</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the newest sequence by authenticated push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the newest sequence by authenticated push</strong> · <code>publisher-push-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   9ebb5ea..0340eab  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect a diverged pull to preserve local work

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Replay the local commit onto the publisher tip

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-rebase" data-expected-status="0"><div class="terminal-meta"><span><strong>Replay the local commit onto the publisher tip</strong> · <code>consumer-rebase</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-rebase">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-rebase"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got rebase</span></span>
<span class="terminal-line terminal-output">rebased 1 commit(s) onto f03bfa2</span>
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
<span class="terminal-line terminal-output">seeders [192.168.0.137:57171 192.168.0.137:57186]</span>
<span class="terminal-line terminal-output">torrent 235b652167a5d9f1dc23691ee46fabc3638a1ead</span>
<span class="terminal-line terminal-output">torrent 4a26ce939b234e134bf95e49cf446ecd2c5fca6e</span>
<span class="terminal-line terminal-output">torrent 591ff8cd88f321c35284b071bc63640afcd04281</span>
<span class="terminal-line terminal-output">torrent 649e4b14eb69d702669add6b28b568724f98e078</span>
<span class="terminal-line terminal-output">torrent aa643c929a5bc8f617b0f7d1cc1627913a546389</span>
<span class="terminal-line terminal-output">torrent fd774a3bac885cc1e2106d444ece4501934ae8fc</span>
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
<span class="terminal-line terminal-output">got: daemon registration after serve: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 4a26ce939b234e134bf95e49cf446ecd2c5fca6e is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">got: daemon registration after serve failed: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 4a26ce939b234e134bf95e49cf446ecd2c5fca6e is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
<span class="terminal-line terminal-output">sequence 5</span>
<span class="terminal-line terminal-output">packed gotp1:AecdroMcYH-t9NImHy-fUeMiIuupOB2xFN3fOTiROVEfmdX7cU9lGfqfDQ0BfPpXUoQwS6taf8g3vlwSl42qqV4WWzYW9XssJm7Aed--MuA7BSNbZSFnpdnx3CNpHuRvq8Njih6tAQTAqACJ328</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 235b652167a5d9f1dc23691ee46fabc3638a1ead</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:235b652167a5d9f1dc23691ee46fabc3638a1ead&amp;dn=got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:57199&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57199]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">publications [1 2 3 4 5]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an independent beacon in the read-only clone

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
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
<span class="terminal-line terminal-output">37fb2da42632e73ee54a12fb2727677d0f39fcde</span>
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
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AaXHq-fDSE3liK5O2e5hg7F7L993mNmrasig_3DU4eVs5haKaKQLTsAJzDaX4HsfD6yT2r5VfMDf-v5DbWzrgrgadJhirb1tAczAftMkubB2ARx9Sx_bxjTPnZZqEKsVTqa6gSggAQTAqACJ3tc</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 1c7d4b1fdbc634cf9d966a10ab154ea6ba812820</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:1c7d4b1fdbc634cf9d966a10ab154ea6ba812820&amp;dn=got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:57047&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57047]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create another read-only upstream clone

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3 /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 235b652167a5d9f1dc23691ee46fabc3638a1ead</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Retain the fork as a named source beacon

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### List the upstream and fork beacons

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output">origin	got::got144o25ay4mb7235gseyps7h2r4mrcf25jhao3cfg5344trejzkepztvp3ofhwkgp2t4gq2al47jlvfbbqjovvu76ig67fyeuxrwvksxqwlm3bn5l3fqtg5qdz367dfyb3</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Fetch only the named fork through Git

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 1c7d4b1fdbc634cf9d966a10ab154ea6ba812820</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata caaae4406e1acf7f52f9a192e37e8421a664bdf5</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack (1.6KiB/1.6KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-f9ac5e877cd8fc0a69108673281a29937c647a7a35a664dcf2dd8c77a9160bd3.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got1uxd2xz6djbg6lcfoj3m64ymdwf5s7x3xtdm2w2wiud7xbvhb4vwomfukncsawtwabhgdnf7apmpq7let3k7fk7ga375p4q3nntvyfoa2osmgfln5nua4zqd62msltmdw</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the named fork without an explicit locator

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from 0340eab</span>
<span class="terminal-line terminal-output">to 37fb2da</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 0340eab..37fb2da</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: caaae4406e1acf7f52f9a192e37e8421a664bdf5 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: caaae4406e1acf7f52f9a192e37e8421a664bdf5 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: loopback (local test)

Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.

### Initialise the local-variant repository

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise the local-variant repository</strong> · <code>local-publisher-init</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t</span>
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
<span class="terminal-line terminal-output">d291f9b754199010f8e88127908e8712fa7db188</span>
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
<span class="terminal-line terminal-output">beacon got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZzKwkBJx0lCWhctvlJVrKVbng_K7xDf9EwqscZB9cSMFEi_tR4e9esZIcut-HUDLx4uHcXJT5Ipdi7cVxjLezTp5AN_RafXq3LnQOYUsV-zATjjQkRCVx8u4QXRS0gxLLhzlCBrAQR_AAAB3_o</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 38e3424442571f2ee105d14b48312cb87394206b</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:38e3424442571f2ee105d14b48312cb87394206b&amp;dn=got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:57338</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:57338]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone offline with an explicit loopback peer hint

Working-directory role: `local consumer root`.

<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:57338 gotp1:AZzKwkBJx0lCWhctvlJVrKVbng_K7xDf9EwqscZB9cSMFEi_tR4e9esZIcut-HUDLx4uHcXJT5Ipdi7cVxjLezTp5AN_RafXq3LnQOYUsV-zATjjQkRCVx8u4QXRS0gxLLhzlCBrAQR_AAAB3_o</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 38e3424442571f2ee105d14b48312cb87394206b</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1ttfmeqcjy5euewqxfw7fevnmuvnz4d6k54in75cmfky4mqpvysgbisf7wupb55pldeq4xlpyoubs6hrodxc4st4sff3c5xcxddfxwnhj4qbx6rnh26vxfz2a4yklcx5t.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 276b9f87662e97a9032195aa88894ece3062a1fe</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-22072f879c09accebea6992d888591cc8c9280c34c39e2396ada684c4b6a5d9a.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AZzKwkBJx0lCWhctvlJVrKVbng_K7xDf9EwqscZB9cSMFEi_tR4e9esZIcut-HUDLx4uHcXJT5Ipdi7cVxjLezTp5AN_RafXq3LnQOYUsV-zATjjQkRCVx8u4QXRS0gxLLhzlCBrAQR_AAAB3_o</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull offline through explicit pointer and peer hints

Working-directory role: `local consumer`.

<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:57338 --offline --no-tracker</span></span>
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
<span class="terminal-line terminal-output">[trunk (root-commit) 24c5037] initial Git commit</span>
<span class="terminal-line terminal-output"> 1 file changed, 1 insertion(+)</span>
<span class="terminal-line terminal-output"> create mode 100644 README.md</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Add got to the existing Git checkout

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Repeat additive got initialisation

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init-again" data-expected-status="0"><div class="terminal-meta"><span><strong>Repeat additive got initialisation</strong> · <code>existing-git-init-again</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init-again">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init-again"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs</span>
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
<span class="terminal-line terminal-output">beacon got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AYj28-iem1oQZ7bq1NIHzX1RjDX-5JLMlnKS82a43LIt0MvLTUbugwK-CSICRoDuMZRjeix4U7SzZhyVXvtALAHhABVPtxmV9Ux0ErXagRcyAdwqLMqEaLjslfgIY-EXUqPymxEPAQTAqACJ35c</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash dc2a2cca8468b8ec95f80863e11752a3f29b110f</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:dc2a2cca8468b8ec95f80863e11752a3f29b110f&amp;dn=got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:57239&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57239]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone the publication with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the publication with canonical Git</strong> · <code>existing-git-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git clone got::/work/existing/.git/got/pointer.json /work/existing-consumer</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/existing-consumer&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack (253B/253B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-112f805cd799bc7eb2768c329bf274e8f962b414b9980016c802b3800f2c3b4d.pack</span>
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
<span class="terminal-line terminal-output">beacon got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AYj28-iem1oQZ7bq1NIHzX1RjDX-5JLMlnKS82a43LIt0MvLTUbugwK-CSICRoDuMZRjeix4U7SzZhyVXvtALAHhABVPtxmV9Ux0ErXagRcyAmweA3pxtLxresiajiKOSWMCZTAHAQTAqACJ35c</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 6c1e037a71b4bc6b7ac89a8e228e496302653007</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:6c1e037a71b4bc6b7ac89a8e228e496302653007&amp;dn=got1rd3ph2e6tnnbaz5w5lkneb6npviyynp64sjmzftsslzwnog4wiw5bs6ljvdo5aycxyeseasgqdxddfddpiwhqu5uwntbzfk67nacyapbaaku7nyzsx2uy5aswxnicfzs.2.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:57239&amp;tr=http%3A%2F%2F127.0.0.1%3A57005%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:57239]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:57005/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


<!-- /GOT_TERMINAL_TRANSCRIPT -->
