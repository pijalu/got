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
<span class="terminal-line terminal-output">got v0.1.129-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Initialise a new repository

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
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
<span class="terminal-line terminal-output">ddd64e5a37e55908941ece85daea5863f7b26dad</span>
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
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AfE0Y5_vjX8hlnrDbD7a0m5xwScMB6LoDWIgSP7FTO38x1czgboUGc6AofyTD0T-D6OfpIxjrhtzlrN3v73p773yIHx0mIAFOgemsBKMOdoYAZaWSuv6_p4_rRKOJUaEOqCv_nGJAgYqAhgRLAvSACSgZIQ0he5-5K0EwKgAieSt</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:96964aebfafe9e3fad128e2546843aa0affe7189&amp;dn=got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json&amp;xl=10459&amp;x.pe=[2001:db8::1]:58541&amp;x.pe=192.168.0.137:58541&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58541 192.168.0.137:58541]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone with the stable beacon and an inferred destination

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata f8b63aeaf34c03ef596495f200b69645ba59d63e</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the follow origin

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-remote" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the follow origin</strong> · <code>consumer-remote</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-remote">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-remote"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">origin	got::got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull in the inferred current checkout

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect daemon seeding after foreground handoff

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-status" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect daemon seeding after foreground handoff</strong> · <code>publisher-daemon-status</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-status">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-status"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon status</span></span>
<span class="terminal-line terminal-output">daemon running: pid 66762, version v0.1.129-dirty, protocol 1, uptime 14s</span>
<span class="terminal-line terminal-output">trackers: http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">swarm: announced at [2001:db8::1]:58541 (public), 192.168.0.137:58541 (private)</span>
<span class="terminal-line terminal-output">lsd: off</span>
<span class="terminal-line terminal-output">super-seed: off</span>
<span class="terminal-line terminal-output">webseed: off</span>
<span class="terminal-line terminal-output">metrics: off</span>
<span class="terminal-line terminal-output">torrents: 2 mounted</span>
<span class="terminal-line terminal-output">  f8b63ae chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack: 1/1 pieces verified, 244/244 bytes, complete, seeding; 0 peers (0 seeders); up 244 B, down 0 B</span>
<span class="terminal-line terminal-output">  96964ae got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json: 1/1 pieces verified, 10459/10459 bytes, complete, seeding; 0 peers (0 seeders); up 10459 B, down 0 B</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect verified consumer transfer totals

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-daemon-statistics" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect verified consumer transfer totals</strong> · <code>consumer-daemon-statistics</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-daemon-statistics">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-daemon-statistics"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon statistics</span></span>
<span class="terminal-line terminal-output">verified downloaded 0 B, uploaded 0 B; repositories 1, torrents 1, peers 0, announces 1 (live 1), tracker_announcing 1</span>
<span class="terminal-line terminal-output">repositories 1 registered, 1 serving; mounted 1 (snapshots 0, chunks 1, other 0)</span>
<span class="terminal-line terminal-output">DHT announcements 1 desired, 1 live; tracker announcements: 1 torrents</span>
<span class="terminal-line terminal-output">pieces 1/1 verified (a piece counts once its hash matched)</span>
<span class="terminal-line terminal-output">repository cache-67b61028090e531a (cache): serving</span>
<span class="terminal-line terminal-output">  repositories [got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy]</span>
<span class="terminal-line terminal-output">  source cache-67b61028090e531a</span>
<span class="terminal-line terminal-output">  mounted 1 (snapshots 0, chunks 1, other 0); active peers 0</span>
<span class="terminal-line terminal-output">  verified downloaded 0 bytes, uploaded 0 bytes</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the verified cache

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-cache-info" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the verified cache</strong> · <code>consumer-cache-info</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-cache-info">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-cache-info"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got cache info</span></span>
<span class="terminal-line terminal-output">cache /work/consumer-cache</span>
<span class="terminal-line terminal-output">chunks 1 packs 244 bytes</span>
<span class="terminal-line terminal-output">repositories 1 total 39817 bytes</span>
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">  sequence 1</span>
<span class="terminal-line terminal-output">  snapshots 1 1</span>
<span class="terminal-line terminal-output">  bytes 39573</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone by beacon alone after the daemon handoff

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.1.snapshot.json</span>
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
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AfE0Y5_vjX8hlnrDbD7a0m5xwScMB6LoDWIgSP7FTO38x1czgboUGc6AofyTD0T-D6OfpIxjrhtzlrN3v73p773yIHx0mIAFOgemsBKMOdoYAshveqLLRKHd1Praz48Lv0tBvBHRAgYqAhgRLAvSACSgZIQ0he5-5K0EwKgAieSt</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash c86f7aa2cb44a1ddd4fadacf8f0bbf4b41bc11d1</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:c86f7aa2cb44a1ddd4fadacf8f0bbf4b41bc11d1&amp;dn=got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.2.snapshot.json&amp;xl=10521&amp;x.pe=[2001:db8::1]:58541&amp;x.pe=192.168.0.137:58541&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58541 192.168.0.137:58541]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an authorized second publisher checkout

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-second-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an authorized second publisher checkout</strong> · <code>publisher-second-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-second-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-second-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --pointer /work/publisher/.git/got/pointer.json /work/publisher-checkout</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/publisher-checkout&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-2f42049a1b44b323b0154057b0820c6adadb5d59ef3e6c4f0b8ac6ca17b75f87.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">got: daemon registration after clone: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: f8b63aeaf34c03ef596495f200b69645ba59d63e is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after clone failed: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: f8b63aeaf34c03ef596495f200b69645ba59d63e is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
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
<span class="terminal-line terminal-output">2953958af039e03b92c3b3bc17eebc5aad6dba0b</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push through the authenticated publisher daemon

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   ddd64e5..2953958  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the next update for the outside push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the next update for the outside push</strong> · <code>publisher-add-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add outside.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the outside-checkout update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the outside-checkout update</strong> · <code>publisher-commit-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;outside commit&#39;</span></span>
<span class="terminal-line terminal-output">2210ecf555c9e70b56aea57ae092f3eb1a10d6b1</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push from outside the checkout in a subshell

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   2953958..2210ecf  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the newest sequence through discovery

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull-update" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the newest sequence through discovery</strong> · <code>consumer-pull-update</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-update">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-update"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">from ddd64e5</span>
<span class="terminal-line terminal-output">to 2210ecf</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward ddd64e5..2210ecf</span>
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
<span class="terminal-line terminal-output">f3877028abdd8b4481f01dd1ab43b8b21a89ca4d</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage another publisher update</strong> · <code>publisher-add-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed-again.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit another publisher update</strong> · <code>publisher-commit-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;second pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">4d8130433f66bc549ad3ea6d480a199f339333ff</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the newest sequence by authenticated push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the newest sequence by authenticated push</strong> · <code>publisher-push-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   2210ecf..4d81304  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect a diverged pull to preserve local work

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Replay the local commit onto the publisher tip

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-rebase" data-expected-status="0"><div class="terminal-meta"><span><strong>Replay the local commit onto the publisher tip</strong> · <code>consumer-rebase</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-rebase">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-rebase"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got rebase</span></span>
<span class="terminal-line terminal-output">rebased 1 commit(s) onto fddbb33</span>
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
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58727 192.168.0.137:58727]</span>
<span class="terminal-line terminal-output">torrent 0075e9700ed7becf31c366fd3957b95237d55ef8</span>
<span class="terminal-line terminal-output">torrent 42bd80d832cc6664064a76884112abce1464b35c</span>
<span class="terminal-line terminal-output">torrent 5c8534ae2aafc503383de97ab685570502b86c19</span>
<span class="terminal-line terminal-output">torrent 6e72891ae4cdb6ffd3f14538df834838aec7f442</span>
<span class="terminal-line terminal-output">torrent 96964aebfafe9e3fad128e2546843aa0affe7189</span>
<span class="terminal-line terminal-output">torrent f8b63aeaf34c03ef596495f200b69645ba59d63e</span>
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
<span class="terminal-line terminal-output">got: daemon registration after serve: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: f8b63aeaf34c03ef596495f200b69645ba59d63e is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">got: daemon registration after serve failed: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: f8b63aeaf34c03ef596495f200b69645ba59d63e is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
<span class="terminal-line terminal-output">sequence 5</span>
<span class="terminal-line terminal-output">packed gotp1:AfE0Y5_vjX8hlnrDbD7a0m5xwScMB6LoDWIgSP7FTO38x1czgboUGc6AofyTD0T-D6OfpIxjrhtzlrN3v73p773yIHx0mIAFOgemsBKMOdoYBUK9gNgyzGZkBkp2iEESq84UZLNcAgYqAhgRLAvSACSgZIQ0he5-5X8EwKgAieV_</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 42bd80d832cc6664064a76884112abce1464b35c</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:42bd80d832cc6664064a76884112abce1464b35c&amp;dn=got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.5.snapshot.json&amp;xl=10522&amp;x.pe=[2001:db8::1]:58751&amp;x.pe=192.168.0.137:58751&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58751 192.168.0.137:58751]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">publications [1 2 3 4 5]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an independent beacon in the read-only clone

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2</span>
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
<span class="terminal-line terminal-output">0a159e00543a11cbeb6a93440b1dd5057f7b144f</span>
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
<span class="terminal-line terminal-output">beacon got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AfXgaUQzoAwzxEYEqxt9Pi9PYxgubq4LpfYi7NAMlUgKa2mqG12LxUTnUOzEZWSO6I2Xqfe5OuDp6UWrwBdFApUSL7z5yeVyhg9nNz4prqlaAX0wtOZQ_O0grjLN7_G_9PSzkSRbAgYqAhgRLAvSACSgZIQ0he5-5N0EwKgAieTd</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 7d30b4e650fced20ae32cdeff1bff4f4b391245b</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:7d30b4e650fced20ae32cdeff1bff4f4b391245b&amp;dn=got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json&amp;xl=10460&amp;x.pe=[2001:db8::1]:58589&amp;x.pe=192.168.0.137:58589&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58589 192.168.0.137:58589]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create another read-only upstream clone

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 42bd80d832cc6664064a76884112abce1464b35c</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Retain the fork as a named source beacon

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### List the upstream and fork beacons

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2</span>
<span class="terminal-line terminal-output">origin	got::got16e2ghh7prv7sdft2ynwd5wwsnzy4cjyma6roqdlcebep5rkm5x6movztqg5bigooqcq7zeypit7a7i47usgghlq3oollg557xxu67ppseb6hjgeaau5apjvqckgdtwqy</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Fetch only the named fork through Git

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 7d30b4e650fced20ae32cdeff1bff4f4b391245b</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json peers=2</span>
<span class="terminal-line terminal-output">downloading artifact got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata f4fd4ae9f08b5970a17d42a1f32ba5e840cd0fb4</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack (1.6KiB/1.6KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-b7d212bb4b66dce1693b04ef3c9fc82248bd98692b09165b7d590e2b9159d3c3.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got16xqgsrbtuagdhrcgasvrw7j6f5hwggbon2xaxjpwelwnadevjafgw2nkdnoyxrke45iozrdfmshordmxvh33soxa5huulk6ac5cqffisf66ptspfokda6zzxhyu25kk2</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the named fork without an explicit locator

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from 4d81304</span>
<span class="terminal-line terminal-output">to 0a159e0</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward 4d81304..0a159e0</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: f4fd4ae9f08b5970a17d42a1f32ba5e840cd0fb4 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: f4fd4ae9f08b5970a17d42a1f32ba5e840cd0fb4 is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: loopback (local test)

Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.

### Initialise the local-variant repository

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise the local-variant repository</strong> · <code>local-publisher-init</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr</span>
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
<span class="terminal-line terminal-output">89e399dfdda4d639ef60abf6ae13aad2d5734f37</span>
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
<span class="terminal-line terminal-output">beacon got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZGLmOyMZviYxDAxwbZrjjox-8R5PqzZHhiVbJfUdIwgh5BArYJjRszfOGkQH1CS1KY49A_cu3TGY6eHz_9D0iPcEKaMjuEfS1fbhPFTREmxARwK3AFCAB5qlSaCc7I7zbt3POhTAQR_AAAB5fs</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 1c0adc0142001e6a95268273b23bcdbb773ce853</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:1c0adc0142001e6a95268273b23bcdbb773ce853&amp;dn=got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:58875</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:58875]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">got: daemon handoff could not refresh publication hints: daemon has no dialable seeder address; remaining in the foreground</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone offline with an explicit loopback peer hint

Working-directory role: `local consumer root`.

<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:58875 gotp1:AZGLmOyMZviYxDAxwbZrjjox-8R5PqzZHhiVbJfUdIwgh5BArYJjRszfOGkQH1CS1KY49A_cu3TGY6eHz_9D0iPcEKaMjuEfS1fbhPFTREmxARwK3AFCAB5qlSaCc7I7zbt3POhTAQR_AAAB5fs</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 1c0adc0142001e6a95268273b23bcdbb773ce853</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1sgfzr3emm34jrrbqgha3m24ohiy7xrdzh2wnshqysvwjpvdurqqipecavwbggrwm344gsea7kcjnjjry6qh5zo3uyzr2pb6p75b5ei64cctizdxbd5fvpw4e6fjuisnr.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata ca61819641b833332c0e73ee0134f4244fd31a59</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-f63918edde41e84bd2defd7b3596a843a56457658a49ab6049ff4df23c5df96a.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AZGLmOyMZviYxDAxwbZrjjox-8R5PqzZHhiVbJfUdIwgh5BArYJjRszfOGkQH1CS1KY49A_cu3TGY6eHz_9D0iPcEKaMjuEfS1fbhPFTREmxARwK3AFCAB5qlSaCc7I7zbt3POhTAQR_AAAB5fs</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull offline through explicit pointer and peer hints

Working-directory role: `local consumer`.

<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:58875 --offline --no-tracker</span></span>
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
<span class="terminal-line terminal-output">[trunk (root-commit) 19c28c1] initial Git commit</span>
<span class="terminal-line terminal-output"> 1 file changed, 1 insertion(+)</span>
<span class="terminal-line terminal-output"> create mode 100644 README.md</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Add got to the existing Git checkout

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Repeat additive got initialisation

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init-again" data-expected-status="0"><div class="terminal-meta"><span><strong>Repeat additive got initialisation</strong> · <code>existing-git-init-again</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init-again">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init-again"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs</span>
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
<span class="terminal-line terminal-output">beacon got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AcwqQBh48N3Ldl5fRO4HqpSFoIqU537O6M5cEULlvbJ4swvHCcmYsSukGfUJRdMNsvHCTc2HpDc0EB39MSEH55J72i6p0iY8yvF8q3GlPCDSAbT9HOqIih-QXkTcA8ArzmmqQsYeAgYqAhgRLAvSACSgZIQ0he5-5Z0EwKgAieWd</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash b4fd1cea888a1f905e44dc03c02bce69aa42c61e</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:b4fd1cea888a1f905e44dc03c02bce69aa42c61e&amp;dn=got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs.1.snapshot.json&amp;xl=10460&amp;x.pe=[2001:db8::1]:58781&amp;x.pe=192.168.0.137:58781&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58781 192.168.0.137:58781]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone the publication with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the publication with canonical Git</strong> · <code>existing-git-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git clone got::/work/existing/.git/got/pointer.json /work/existing-consumer</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/existing-consumer&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack (254B/254B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-d1570ce300a0805f5e9adf82ec6e81e7bdc721ffad31788398a02d24350a4e40.pack</span>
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
<span class="terminal-line terminal-output">beacon got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AcwqQBh48N3Ldl5fRO4HqpSFoIqU537O6M5cEULlvbJ4swvHCcmYsSukGfUJRdMNsvHCTc2HpDc0EB39MSEH55J72i6p0iY8yvF8q3GlPCDSAuxRzAIm1LAv5zBuz2amOGpdC2_ZAgYqAhgRLAvSACSgZIQ0he5-5Z0EwKgAieWd</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash ec51cc0226d4b02fe7306ecf66a6386a5d0b6fd9</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:ec51cc0226d4b02fe7306ecf66a6386a5d0b6fd9&amp;dn=got1zqveagdy6do4w5s6l5co4b5kssc2bcuu457m52golqiufzn5wj4lgc6hbhezrmjluqm7kckf2mg3f4ocjxgypjbxgqib37jreed6pet33ixkturghtfpc7flogstyigs.2.snapshot.json&amp;xl=10522&amp;x.pe=[2001:db8::1]:58781&amp;x.pe=192.168.0.137:58781&amp;tr=http%3A%2F%2F127.0.0.1%3A58538%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [[2001:db8::1]:58781 192.168.0.137:58781]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:58538/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


<!-- /GOT_TERMINAL_TRANSCRIPT -->
