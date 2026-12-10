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
<span class="terminal-line terminal-output">got v0.1.57-6-ga6ef502-dirty</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Initialise a new repository

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise a new repository</strong> · <code>publisher-init</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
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
<span class="terminal-line terminal-output">de5f15ee587e5c0f7e7c58af9ad2278e3cba906d</span>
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
<span class="terminal-line terminal-output">beacon got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:ARGzu9EtEJGdNC8YxZBpjYa5xjBCjgMaDdNTS0s7XgcExUjuHBanM7NGcBCBy6Lz56UofuyCZOHp_heqD6z8bV0amxMvWby_dGcuI70IxW8cAQzGNrNzSoPve44IjyEM-LR1MCvuAQTAqACJwN8</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:0cc636b3734a83ef7b8e088f210cf8b475302bee&amp;dn=got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json&amp;xl=10459&amp;x.pe=192.168.0.137:49375&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49375]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
<span class="terminal-line terminal-output">publication ready</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone with the stable beacon and an inferred destination

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone with the stable beacon and an inferred destination</strong> · <code>consumer-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 8131ae2bc4d65e910f837620389233272156bcc1</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the follow origin

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-remote" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the follow origin</strong> · <code>consumer-remote</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-remote">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-remote"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">origin	got::got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull in the inferred current checkout

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull in the inferred current checkout</strong> · <code>consumer-pull</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">Already up to date.</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect daemon seeding after foreground handoff

Working-directory role: `publisher`.

<div class="terminal" data-terminal-id="publisher-daemon-status" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect daemon seeding after foreground handoff</strong> · <code>publisher-daemon-status</code> · publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-daemon-status">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-daemon-status"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon status</span></span>
<span class="terminal-line terminal-output">daemon running: pid 65911, version v0.1.57-6-ga6ef502-dirty, protocol 1, uptime 9s</span>
<span class="terminal-line terminal-output">trackers: http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">swarm: announced at 192.168.0.137:49375 (private)</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect verified consumer transfer totals

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-daemon-statistics" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect verified consumer transfer totals</strong> · <code>consumer-daemon-statistics</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-daemon-statistics">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-daemon-statistics"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got daemon statistics</span></span>
<span class="terminal-line terminal-output">verified downloaded 0 B, uploaded 0 B; repositories 1, torrents 1, peers 0, announces 1 (live 1), tracker_announcing 1</span>
<span class="terminal-line terminal-output">repositories 1 registered, 1 serving; mounted 1 (snapshots 0, chunks 1, other 0)</span>
<span class="terminal-line terminal-output">DHT announcements 1 desired, 1 live; tracker announcements: 1 torrents</span>
<span class="terminal-line terminal-output">repository cache-3b070d72a39a306d (cache): serving</span>
<span class="terminal-line terminal-output">  repositories [got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4]</span>
<span class="terminal-line terminal-output">  source cache-3b070d72a39a306d</span>
<span class="terminal-line terminal-output">  mounted 1 (snapshots 0, chunks 1, other 0); active peers 0</span>
<span class="terminal-line terminal-output">  verified downloaded 0 bytes, uploaded 0 bytes</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Inspect the verified cache

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-cache-info" data-expected-status="0"><div class="terminal-meta"><span><strong>Inspect the verified cache</strong> · <code>consumer-cache-info</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-cache-info">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-cache-info"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got cache info</span></span>
<span class="terminal-line terminal-output">cache /work/consumer-cache</span>
<span class="terminal-line terminal-output">chunks 1 packs 244 bytes</span>
<span class="terminal-line terminal-output">repositories 1 total 39817 bytes</span>
<span class="terminal-line terminal-output">beacon got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
<span class="terminal-line terminal-output">  sequence 1</span>
<span class="terminal-line terminal-output">  snapshots 1 1</span>
<span class="terminal-line terminal-output">  bytes 39573</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone by beacon alone after the daemon handoff

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-clone-id" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone by beacon alone after the daemon handoff</strong> · <code>consumer-clone-id</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-clone-id">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-clone-id"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.1.snapshot.json</span>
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
<span class="terminal-line terminal-output">beacon got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:ARGzu9EtEJGdNC8YxZBpjYa5xjBCjgMaDdNTS0s7XgcExUjuHBanM7NGcBCBy6Lz56UofuyCZOHp_heqD6z8bV0amxMvWby_dGcuI70IxW8cAlz4lwxsGnCawXnl5EkiusiAzya1AQTAqACJwN8</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash 5cf8970c6c1a709ac179e5e44922bac880cf26b5</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:5cf8970c6c1a709ac179e5e44922bac880cf26b5&amp;dn=got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.2.snapshot.json&amp;xl=10521&amp;x.pe=192.168.0.137:49375&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49375]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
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
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack (244B/244B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-67250a1aea551234db8c057db987b048b711054ff234a45ba232cf25df7043c6.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">got: daemon registration after clone: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 8131ae2bc4d65e910f837620389233272156bcc1 is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after clone failed: daemon did not accept verified seeding for /work/publisher-cache: seed from /work/publisher-cache/chunks: info-hash already bound to a different root: 8131ae2bc4d65e910f837620389233272156bcc1 is seeded from /work/publisher/.git/got/data, not /work/publisher-cache/chunks</span>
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
<span class="terminal-line terminal-output">0ecf84dd004038ca89c877775f7a80a99c36ad56</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push through the authenticated publisher daemon

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push" data-expected-status="0"><div class="terminal-meta"><span><strong>Push through the authenticated publisher daemon</strong> · <code>publisher-push</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   de5f15e..0ecf84d  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage the next update for the outside push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage the next update for the outside push</strong> · <code>publisher-add-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add outside.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit the outside-checkout update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit the outside-checkout update</strong> · <code>publisher-commit-outside</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;outside commit&#39;</span></span>
<span class="terminal-line terminal-output">3e974edaafc01ee78c748a344aa70abe4546c0bf</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Push from outside the checkout in a subshell

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="publisher-push-outside" data-expected-status="0"><div class="terminal-meta"><span><strong>Push from outside the checkout in a subshell</strong> · <code>publisher-push-outside</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-outside">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-outside"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">sh -c &#39;(cd /work/publisher-checkout &amp;&amp; got push origin main)&#39;</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   0ecf84d..3e974ed  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the newest sequence through discovery

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-pull-update" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the newest sequence through discovery</strong> · <code>consumer-pull-update</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-pull-update">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-pull-update"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">from de5f15e</span>
<span class="terminal-line terminal-output">to 3e974ed</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward de5f15e..3e974ed</span>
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
<span class="terminal-line terminal-output">c248f2b8dd3e0a3ce8d6f7860b5c5f3aae9f283d</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Stage another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-add-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Stage another publisher update</strong> · <code>publisher-add-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-add-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-add-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got add pushed-again.txt</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Commit another publisher update

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-commit-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Commit another publisher update</strong> · <code>publisher-commit-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-commit-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-commit-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got commit -m &#39;second pushed commit&#39;</span></span>
<span class="terminal-line terminal-output">abbb6e4e942684b21928177409479daf47bc039c</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Publish the newest sequence by authenticated push

Working-directory role: `second publisher`.

<div class="terminal" data-terminal-id="publisher-push-second" data-expected-status="0"><div class="terminal-meta"><span><strong>Publish the newest sequence by authenticated push</strong> · <code>publisher-push-second</code> · second publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for publisher-push-second">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal publisher-push-second"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got push origin main</span></span>
<span class="terminal-line terminal-output">To got::/work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">   3e974ed..abbb6e4  main -&gt; main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Expect a diverged pull to preserve local work

Working-directory role: `consumer`.

<div class="terminal expected-failure" data-terminal-id="consumer-diverged" data-expected-status="1"><div class="terminal-meta"><span><strong>Expect a diverged pull to preserve local work</strong> · <code>consumer-diverged</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-diverged">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-diverged"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull</span></span>
<span class="terminal-line terminal-output">got: main and the snapshot have diverged; run &#39;got pull --merge&#39; to create a merge commit, or &#39;got rebase&#39; to replay main onto it</span>
</code></pre><p class="terminal-status">Expected failure; actual exit status: 1; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Replay the local commit onto the publisher tip

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-rebase" data-expected-status="0"><div class="terminal-meta"><span><strong>Replay the local commit onto the publisher tip</strong> · <code>consumer-rebase</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-rebase">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-rebase"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got rebase</span></span>
<span class="terminal-line terminal-output">rebased 1 commit(s) onto 3639c40</span>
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
<span class="terminal-line terminal-output">seeders [192.168.0.137:49540 192.168.0.137:49555]</span>
<span class="terminal-line terminal-output">torrent 0c61ba9e7de228e43ed42183e2cdc94c26479b9b</span>
<span class="terminal-line terminal-output">torrent 0cc636b3734a83ef7b8e088f210cf8b475302bee</span>
<span class="terminal-line terminal-output">torrent 8131ae2bc4d65e910f837620389233272156bcc1</span>
<span class="terminal-line terminal-output">torrent 9a81a297ef92d204664cb055352fd276cea74730</span>
<span class="terminal-line terminal-output">torrent a649099e53cae1857bcbfca78e1a8b83b81d2a18</span>
<span class="terminal-line terminal-output">torrent cf64a99aa25c7505078ce276cf0f15ed0617b631</span>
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
<span class="terminal-line terminal-output">got: daemon registration after serve: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 8131ae2bc4d65e910f837620389233272156bcc1 is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">got: daemon registration after serve failed: daemon did not accept verified seeding for /work/publisher/.git: seed from /work/publisher/.git/got/data: info-hash already bound to a different root: 8131ae2bc4d65e910f837620389233272156bcc1 is seeded from /work/publisher-cache/chunks, not /work/publisher/.git/got/data</span>
<span class="terminal-line terminal-output">publication ready</span>
<span class="terminal-line terminal-output">beacon got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
<span class="terminal-line terminal-output">sequence 5</span>
<span class="terminal-line terminal-output">packed gotp1:ARGzu9EtEJGdNC8YxZBpjYa5xjBCjgMaDdNTS0s7XgcExUjuHBanM7NGcBCBy6Lz56UofuyCZOHp_heqD6z8bV0amxMvWby_dGcuI70IxW8cBaZJCZ5TyuGFe8v8p44ai4O4HSoYAQTAqACJwaA</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash a649099e53cae1857bcbfca78e1a8b83b81d2a18</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:a649099e53cae1857bcbfca78e1a8b83b81d2a18&amp;dn=got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.5.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:49568&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49568]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">publications [1 2 3 4 5]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">to let someone else clone this repository, send them the beacon line above</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create an independent beacon in the read-only clone

Working-directory role: `consumer`.

<div class="terminal" data-terminal-id="consumer-fork-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Create an independent beacon in the read-only clone</strong> · <code>consumer-fork-init</code> · consumer · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh</span>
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
<span class="terminal-line terminal-output">fe5bae71b3f20e636d039af3df822a60261d99e3</span>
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
<span class="terminal-line terminal-output">beacon got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AYWhQU5-_m0lx1y94gtp_BLs_HMytp6cwE3m8ygWOmXSrND3bgGwGRbSTkto1ZtlHGL7h8UUBJSTDB8eHTYpXkshNQF3quQ7boOqbyOaIfmHAVK3T4XwKYlNJ0-sFV3z5JQCUWdiAQTAqACJwQc</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 52b74f85f029894d274fac155df3e49402516762</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:52b74f85f029894d274fac155df3e49402516762&amp;dn=got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:49415&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/consumer-root/publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49415]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Create another read-only upstream clone

Working-directory role: `consumer root`.

<div class="terminal" data-terminal-id="consumer-fork-reader-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Create another read-only upstream clone</strong> · <code>consumer-fork-reader-clone</code> · consumer root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-reader-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-reader-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4 /work/consumer-root/fork-reader</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/consumer-root/fork-reader&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata a649099e53cae1857bcbfca78e1a8b83b81d2a18</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.5.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.5.snapshot.json</span>
<span class="terminal-line terminal-output">using cached artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.5.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4.5.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">verifying cached publication</span>
<span class="terminal-line terminal-output">verified snapshot already cached</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Retain the fork as a named source beacon

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remote-add" data-expected-status="0"><div class="terminal-meta"><span><strong>Retain the fork as a named source beacon</strong> · <code>consumer-fork-remote-add</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remote-add">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remote-add"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote add fork got::got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh</span></span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### List the upstream and fork beacons

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-remotes" data-expected-status="0"><div class="terminal-meta"><span><strong>List the upstream and fork beacons</strong> · <code>consumer-fork-remotes</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-remotes">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-remotes"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got remote</span></span>
<span class="terminal-line terminal-output">fork	got::got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh</span>
<span class="terminal-line terminal-output">origin	got::got1cgz3xujncciz2nbpddcza2mnq244mmccrybrudotknfuwo26a4cmkshodqlkom5tizybbaolulz6pjjip3wiezhb5h7bpkqpvt6g2xi2tmjs6wn4x52golrdxuemk3y4</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Fetch only the named fork through Git

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-fetch" data-expected-status="0"><div class="terminal-meta"><span><strong>Fetch only the named fork through Git</strong> · <code>consumer-fork-fetch</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-fetch">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-fetch"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git fetch fork</span></span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 52b74f85f029894d274fac155df3e49402516762</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh.1.snapshot.json</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 41b197d431319627df8fef3a686926619a641b0a</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack (1.5KiB/1.5KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-6d77ddcf95aaf814160c22c2d9e257d7ad5e3417a891b636954d5d571b43bd16.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">From got::got1qwquctt67zwslr24xxraw2p4clwpy4zsw2pjzqcn43zsqfr2mxjkzuhxnya3agiw2jhew2gvtnsryyx3q7cribeusmgb6hq5gyuv4szbguaxpkxehnxihktpeoncd6mh</span>
<span class="terminal-line terminal-output"> * [new branch]      main       -&gt; fork/main</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull the named fork without an explicit locator

Working-directory role: `fork reader`.

<div class="terminal" data-terminal-id="consumer-fork-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull the named fork without an explicit locator</strong> · <code>consumer-fork-pull</code> · fork reader · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for consumer-fork-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal consumer-fork-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull fork</span></span>
<span class="terminal-line terminal-output">from abbb6e4</span>
<span class="terminal-line terminal-output">to fe5bae7</span>
<span class="terminal-line terminal-output">ref refs/heads/main</span>
<span class="terminal-line terminal-output">fast-forward abbb6e4..fe5bae7</span>
<span class="terminal-line terminal-output">got: daemon registration after pull: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: 41b197d431319627df8fef3a686926619a641b0a is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
<span class="terminal-line terminal-output">got: daemon registration after pull failed: daemon did not accept verified seeding for /work/consumer-cache: seed from /work/consumer-cache/chunks: info-hash already bound to a different root: 41b197d431319627df8fef3a686926619a641b0a is seeded from /work/consumer-root/publisher/.git/got/data, not /work/consumer-cache/chunks</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


## Captures: loopback (local test)

Recorded on one machine with the listener confined to loopback, discovery off, and trackers off. These are the deterministic local/test variants; they are not Internet workflows.

### Initialise the local-variant repository

Working-directory role: `local publisher`.

<div class="terminal" data-terminal-id="local-publisher-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Initialise the local-variant repository</strong> · <code>local-publisher-init</code> · local publisher · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-publisher-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-publisher-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb</span>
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
<span class="terminal-line terminal-output">c06939e3a437521114b9b84833a3d4a266b0e467</span>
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
<span class="terminal-line terminal-output">beacon got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AcbiyWAzS0EhBt7pCRqRRhHxjEdyTOgoyEDVTXZ15WymGc8wSotAB8zSostE9yp8_QcY6Kt8qp6uTcLTx6oCZMAVQ_XabHd0HO1jpwtK7GkhAWSn1sSv7aJUvZFfPOYJoZ_R1zfnAQR_AAABwic</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 64a7d6c4afeda254bd915f3ce609a19fd1d737e7</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:64a7d6c4afeda254bd915f3ce609a19fd1d737e7&amp;dn=got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json&amp;xl=10465&amp;x.pe=127.0.0.1:49703</span>
<span class="terminal-line terminal-output">pointer /work/local-publisher/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [127.0.0.1:49703]</span>
<span class="terminal-line terminal-output">serving; press ctrl-c to stop</span>
<span class="terminal-line terminal-output">discovery is off; send the packed line above and provide a reachable seeder with --peer</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone offline with an explicit loopback peer hint

Working-directory role: `local consumer root`.

<div class="terminal" data-terminal-id="local-consumer-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone offline with an explicit loopback peer hint</strong> · <code>local-consumer-clone</code> · local consumer root · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got clone --offline --no-tracker --peer 127.0.0.1:49703 gotp1:AcbiyWAzS0EhBt7pCRqRRhHxjEdyTOgoyEDVTXZ15WymGc8wSotAB8zSostE9yp8_QcY6Kt8qp6uTcLTx6oCZMAVQ_XabHd0HO1jpwtK7GkhAWSn1sSv7aJUvZFfPOYJoZ_R1zfnAQR_AAABwic</span></span>
<span class="terminal-line terminal-output">preparing clone</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 64a7d6c4afeda254bd915f3ce609a19fd1d737e7</span>
<span class="terminal-line terminal-output">waiting for artifact metadata got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json</span>
<span class="terminal-line terminal-output">checking cached artifact got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json</span>
<span class="terminal-line terminal-output">downloading artifact got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json peers=1</span>
<span class="terminal-line terminal-output">downloading artifact got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json (10.2KiB/10.2KiB) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json</span>
<span class="terminal-line terminal-output">verified artifact got1y3rmsybtjnascbw65eervekgchyyyr3sjtucrsca2vgxm5pfnstbttzqjkfuab6m2krmwrhxfj6p2byy5cvxzku6vzg4fu6hvibgjqavip25u3dxoqoo2y5hbnfoy2jb.1.snapshot.json</span>
<span class="terminal-line terminal-output">Cloning into &#39;local-publisher&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata 1af44823a8cbda8c0d72fd719a8cf34bb8afc759</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack (245B/245B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-fbf5ce28392cedac7394b453685c2272099e5be209a52c5a76d57e1a871754d5.pack</span>
<span class="terminal-line terminal-output">verifying repository mirror</span>
<span class="terminal-line terminal-output">recording verified snapshot</span>
<span class="terminal-line terminal-output">remote origin got::follow:gotp1:AcbiyWAzS0EhBt7pCRqRRhHxjEdyTOgoyEDVTXZ15WymGc8wSotAB8zSostE9yp8_QcY6Kt8qp6uTcLTx6oCZMAVQ_XabHd0HO1jpwtK7GkhAWSn1sSv7aJUvZFfPOYJoZ_R1zfnAQR_AAABwic</span>
<span class="terminal-line terminal-output">clone complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Pull offline through explicit pointer and peer hints

Working-directory role: `local consumer`.

<div class="terminal" data-terminal-id="local-consumer-pull" data-expected-status="0"><div class="terminal-meta"><span><strong>Pull offline through explicit pointer and peer hints</strong> · <code>local-consumer-pull</code> · local consumer · <span class="terminal-capture">capture: loopback (local test)</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for local-consumer-pull">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal local-consumer-pull"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got pull --pointer /work/local-publisher/.git/got/pointer.json --peer 127.0.0.1:49703 --offline --no-tracker</span></span>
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
<span class="terminal-line terminal-output">[trunk (root-commit) c096b13] initial Git commit</span>
<span class="terminal-line terminal-output"> 1 file changed, 1 insertion(+)</span>
<span class="terminal-line terminal-output"> create mode 100644 README.md</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Add got to the existing Git checkout

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init" data-expected-status="0"><div class="terminal-meta"><span><strong>Add got to the existing Git checkout</strong> · <code>existing-git-init</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf</span>
<span class="terminal-line terminal-output">key /work/existing/.git/got/keys/repository.mldsa87.pem</span>
<span class="terminal-line terminal-output">contacting daemon</span>
<span class="terminal-line terminal-output">connecting to daemon</span>
<span class="terminal-line terminal-output">registering repository</span>
<span class="terminal-line terminal-output">daemon registration complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Repeat additive got initialisation

Working-directory role: `existing Git publisher`.

<div class="terminal" data-terminal-id="existing-git-init-again" data-expected-status="0"><div class="terminal-meta"><span><strong>Repeat additive got initialisation</strong> · <code>existing-git-init-again</code> · existing Git publisher · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-init-again">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-init-again"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">got init</span></span>
<span class="terminal-line terminal-output">beacon got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf</span>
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
<span class="terminal-line terminal-output">beacon got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf</span>
<span class="terminal-line terminal-output">sequence 1</span>
<span class="terminal-line terminal-output">packed gotp1:AZr9_b_Y7z10U9Fov8YYilbFjVQOU3vOHgOXOWm7eiD2oNn6_YJFtzuhxmyZ6myiStbU4BpqOkFoV3Cr2YXPwoOr84YUD5eHyPhuCakyR5mFATxwJL3CsQi0g1vNu2wgxFAyEeRbAQTAqACJwck</span>
<span class="terminal-line terminal-output">chunks 1 (new 1, already staged 0)</span>
<span class="terminal-line terminal-output">infohash 3c7024bdc2b108b4835bcdbb6c20c4503211e45b</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:3c7024bdc2b108b4835bcdbb6c20c4503211e45b&amp;dn=got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf.1.snapshot.json&amp;xl=10460&amp;x.pe=192.168.0.137:49609&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49609]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>

### Clone the publication with canonical Git

Working-directory role: `work root`.

<div class="terminal" data-terminal-id="existing-git-clone" data-expected-status="0"><div class="terminal-meta"><span><strong>Clone the publication with canonical Git</strong> · <code>existing-git-clone</code> · work root · <span class="terminal-capture">capture: private DHT + private tracker</span></span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy command for existing-git-clone">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Recorded terminal existing-git-clone"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">jon@thewall:~/myproject $</span> <span class="terminal-command-text">git clone got::/work/existing/.git/got/pointer.json /work/existing-consumer</span></span>
<span class="terminal-line terminal-output">Cloning into &#39;/work/existing-consumer&#39;...</span>
<span class="terminal-line terminal-output">resolving repository</span>
<span class="terminal-line terminal-output">starting local transfer peer</span>
<span class="terminal-line terminal-output">fetching signed artifacts</span>
<span class="terminal-line terminal-output">waiting for artifact metadata chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack</span>
<span class="terminal-line terminal-output">checking cached artifact chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack</span>
<span class="terminal-line terminal-output">downloading artifact chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack peers=0</span>
<span class="terminal-line terminal-output">downloading artifact chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack (253B/253B) peers=0</span>
<span class="terminal-line terminal-output">verifying artifact chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack</span>
<span class="terminal-line terminal-output">verified artifact chunk-0b07b07b74d22a4f23bb5eceb3eb3dd36f9666b3bfb314932f0fd17edbea2dc7.pack</span>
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
<span class="terminal-line terminal-output">beacon got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf</span>
<span class="terminal-line terminal-output">sequence 2</span>
<span class="terminal-line terminal-output">packed gotp1:AZr9_b_Y7z10U9Fov8YYilbFjVQOU3vOHgOXOWm7eiD2oNn6_YJFtzuhxmyZ6myiStbU4BpqOkFoV3Cr2YXPwoOr84YUD5eHyPhuCakyR5mFArmpXaAv0kbt7m4xPSemuj_IZxOKAQTAqACJwck</span>
<span class="terminal-line terminal-output">chunks 1 (new 0, already staged 1)</span>
<span class="terminal-line terminal-output">infohash b9a95da02fd246edee6e313d27a6ba3fc867138a</span>
<span class="terminal-line terminal-output">magnet magnet:?xt=urn:btih:b9a95da02fd246edee6e313d27a6ba3fc867138a&amp;dn=got1tl673p6y546xiu6rnc74mgekk3cy2vaokn544hqds44wto32ed3kbwp27wbelnz3uhdgzgpknsrevvwu4anguosbnblxbk6zqxh4fa5l6odbid4xq7epq3qjvezepgmf.2.snapshot.json&amp;xl=10522&amp;x.pe=192.168.0.137:49609&amp;tr=http%3A%2F%2F127.0.0.1%3A49372%2Fannounce</span>
<span class="terminal-line terminal-output">pointer /work/existing/.git/got/pointer.json</span>
<span class="terminal-line terminal-output">seeders [192.168.0.137:49609]</span>
<span class="terminal-line terminal-output">tracker http://127.0.0.1:49372/announce</span>
<span class="terminal-line terminal-output">daemon is seeding repository; publish complete</span>
</code></pre><p class="terminal-status">Expected and actual exit status: 0; <span class="terminal-copy-status" aria-live="polite"></span></p></div>


<!-- /GOT_TERMINAL_TRANSCRIPT -->
