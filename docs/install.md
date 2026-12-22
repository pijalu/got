# Install

`got` is the main command-line interface for local repository work, publishing, seeding, and
transfers. `git-remote-got` is Git's remote helper for `got::` URLs; you normally do not run it
directly.

The Got CLI/helper pair is **not both required for every workflow**. Install matching versions of both
for complete Git interoperability, or use the matrix below. `got-relay` is a separate optional addon
for operators of a public publisher-exit service; consumers never need it.

## Requirements

- Use **Go 1.27 or newer** when installing from source with `go install`.
- Use **macOS 13 or newer** on Apple platforms. Release archives are also available for Linux and
  Windows on amd64 and arm64.
- Canonical **Git 2.40 or newer** is optional for got-only workflows, including `got push` on a
  pushing client without Git. You need Git to run the test suite, use plain Git with `got::` URLs,
  or drive `git push` through the helper — and on the publisher daemon host, whose `receive-pack`
  always needs canonical Git 2.40+.

### Workflow requirements

| Workflow | Programs required |
| --- | --- |
| Got-only local commands, `got publish`, `got serve`, `got seed`, `got resolve`, and `got pull` | `got` only; these commands use the built-in repository and transfer engines |
| `got clone` with no `git` on `PATH` | `got` only; its built-in engine verifies the transfer and creates the checkout |
| `got clone` when `git` is available | `got`; it uses Git 2.40+ and a usable `git-remote-got` when present, otherwise its built-in engine |
| `got push` | Client: `got` only by default (built-in receive-pack engine without `git`); client needs Git 2.40+ and `git-remote-got` only when `got push` drives Git's `git push`. Publisher daemon host: `got`, canonical Git 2.40+, and the daemon holding the signing key ([push guide](quickstart/push.md)) |
| Plain `git push` to a `got::` remote | Client: Git 2.40 or newer and `git-remote-got` on `PATH`; publisher daemon host: `got`, canonical Git 2.40+, and the daemon holding the signing key |
| Plain `git clone`, `fetch`, `pull`, or `ls-remote` with a `got::` URL | Git 2.40 or newer and `git-remote-got`; `got` is optional for this client |
| Run a community publisher-exit endpoint | `got-relay` only; no Git, repository engine, or consumer credentials on the relay host |

For Git-backed `got clone` and `got push`, got looks for `git-remote-got` beside `got` first, then on
`PATH`; plain Git finds the helper only on `PATH`. Keep both programs from the same version rather
than mixing a CLI and helper from different builds.

Got is intended for **public repositories only**. Torrents and peer addresses are public, so do not
use got to distribute private content.

## Install with Go

```console
$ go install github.com/pijalu/got/cmd/got@latest
$ go install github.com/pijalu/got/cmd/git-remote-got@latest
```

Confirm that both binaries are available:

```console
$ got version
$ command -v git-remote-got
```

Relay operators can install only the addon with `go install github.com/pijalu/got/cmd/got-relay@latest`.

Go installs into `GOBIN` when set, otherwise into the `bin` directory under `GOPATH`. Add that
directory to `PATH` if your shell cannot find either command.

## Install a prebuilt release

Every [release](https://github.com/pijalu/got/releases) publishes one archive per platform plus a
`SHA256SUMS` file that lists their SHA-256 digests. The archive carries `got`, `git-remote-got`,
`got-relay`, `LICENSE`, and `README.md`. `VERSION` below resolves the newest release; substitute a
tag to install an older one. Pick your platform: `linux-amd64`, `linux-arm64`, `darwin-amd64`,
`darwin-arm64` (`.tar.gz`), or `windows-amd64`, `windows-arm64` (`.zip`).

### One-line installer

<!-- GOT_TABS:installer=macOS and Linux@=$ curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh \| bash | Windows@=PS> irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 \| iex -->
<div class="tabs" data-tabs="installer"><div class="tablist" role="tablist" aria-label="installer"><button type="button" class="tab" id="installer-tab-1" role="tab" aria-selected="true" aria-controls="installer-panel-1" tabindex="0">macOS and Linux</button><button type="button" class="tab" id="installer-tab-2" role="tab" aria-selected="false" aria-controls="installer-panel-2" tabindex="-1">Windows</button></div><div class="tabpanel" id="installer-panel-1" role="tabpanel" aria-labelledby="installer-tab-1" data-tab-label="macOS and Linux"><div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Terminal command example"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">$</span> <span class="terminal-command-text">curl -fsSL https://raw.githubusercontent.com/pijalu/got/main/install.sh | bash</span></span>
</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div><div class="tabpanel" id="installer-panel-2" role="tabpanel" aria-labelledby="installer-tab-2" data-tab-label="Windows"><div class="terminal historical"><div class="terminal-meta"><span>Terminal command example</span><button class="terminal-copy" type="button" data-terminal-copy aria-label="Copy commands from terminal example">Copy command</button></div><pre class="terminal-screen" tabindex="0" aria-label="Terminal command example"><code><span class="terminal-line terminal-command"><span class="terminal-prompt" aria-hidden="true">PS&gt;</span> <span class="terminal-command-text">irm https://raw.githubusercontent.com/pijalu/got/main/install.ps1 | iex</span></span>
</code></pre><p class="terminal-status"><span class="terminal-copy-status" aria-live="polite"></span></p></div>
</div></div>
<!-- /GOT_TABS -->

Both installers select the host's amd64/arm64 architecture, download the release archive and
`SHA256SUMS`, refuse a checksum mismatch before executing anything from the archive, install all
three programs, and verify the installed `got version`. Neither needs sudo or an administrator
shell.

The Bash installer puts programs in `~/.local/bin` and license notices in `~/.local/share/got`. It
prints an `export PATH=...` line when that binary directory is not already on `PATH`. The PowerShell
installer uses `%LOCALAPPDATA%\Programs\got\bin` and `%LOCALAPPDATA%\Programs\got\share`, and adds
the binary directory to the current and persistent user `PATH` when absent.

Set `GOT_VERSION` to a release tag to pin that version, or `GOT_INSTALL_DIR` and `GOT_DATA_DIR` to
change the destinations (`GOT_RELEASE_BASE_URL` overrides the default GitHub releases base URL).
PowerShell also accepts `-Version`, `-InstallDir`, `-DataDir`, and `-ReleaseBaseUrl` when run as a
downloaded script. Set `GOT_NO_PATH_UPDATE=1`, or pass `-NoPathUpdate`, to leave the Windows `PATH`
unchanged. The Bash installer never modifies shell profiles or the persistent `PATH`.

The checksum check proves that the archive matches the release's `SHA256SUMS`; it is not an
independent signature or a substitute for reviewing a downloaded installer. Releases that emit SLSA
build provenance can also be verified independently with `gh attestation verify` (see
[Verifying build provenance](#verifying-build-provenance)).

### Tag-pinned installer (pin script and binary to the same tag)

The one-liners above fetch `install.sh` or `install.ps1` from the mutable `main` branch. Even when
you set `GOT_VERSION`, the installer script itself still comes from `main`, so a later change to
`main` can alter what an old-tag install runs. To pin **both** the installer script URL and the
release binary to one tag — and inspect the script before executing it — download the script from
`https://raw.githubusercontent.com/pijalu/got/<tag>/install.sh` (or `install.ps1`) and pass `<tag>`
in `GOT_VERSION`.

macOS and Linux (using real tag `v0.1.145`; substitute any `vX.Y.Z` release tag):

```console
$ TAG=v0.1.145
$ curl -fsSLO "https://raw.githubusercontent.com/pijalu/got/$TAG/install.sh"
$ less install.sh
$ GOT_VERSION="$TAG" bash install.sh
```

In `install.sh`, `version=${GOT_VERSION:-}` reads `GOT_VERSION` directly (it only queries `/latest`
when `GOT_VERSION` is unset) and validates the `vX.Y.Z` form. To skip `less` once you have reviewed
it, run `GOT_VERSION="$TAG" bash install.sh` non-interactively.

Windows PowerShell (`install.ps1` defaults `-Version` from `$env:GOT_VERSION`, or accepts `-Version`
explicitly when run as a file):

```console
PS> $Tag = "v0.1.145"
PS> Invoke-WebRequest -Uri "https://raw.githubusercontent.com/pijalu/got/$Tag/install.ps1" -OutFile "install.ps1"
PS> Get-Content .\install.ps1
PS> $env:GOT_VERSION = $Tag
PS> powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1
```

Alternatively, with script execution allowed in your session, run `& .\install.ps1 -Version $Tag`
directly after inspecting the file.

### Verifying build provenance

Releases published with provenance attestation run `actions/attest-build-provenance` (pinned to a full
commit SHA) in `.github/workflows/release.yml` after the final `SHA256SUMS` is assembled and before
the release assets are uploaded. Each archive digest listed in `SHA256SUMS` is attested with SLSA
provenance signed by a short-lived Sigstore certificate bound to this repository's GitHub Actions
OIDC identity and recorded in the public Sigstore transparency log. That ties an archive to the
repository and release workflow that built it, instead of trusting only a checksum file hosted in
the same place as the binaries.

`gh attestation verify` (GitHub CLI) is an independent check performed by you on a downloaded archive:

```console
$ VERSION=vX.Y.Z
$ curl -fsSLO "https://github.com/pijalu/got/releases/download/$VERSION/got-$VERSION-darwin-arm64.tar.gz"
$ gh attestation verify "got-$VERSION-darwin-arm64.tar.gz" --repo pijalu/got
```

Or directly with an archive filename (`<file>` is the local `.tar.gz` or `.zip` path):
`gh attestation verify got-vX.Y.Z-darwin-arm64.tar.gz --repo pijalu/got`.
For Linux use `got-vX.Y.Z-linux-amd64.tar.gz` (or `linux-arm64`); on Windows PowerShell:

```console
PS> gh attestation verify got-vX.Y.Z-windows-amd64.zip --repo pijalu/got
```

What it proves on success: the local archive's SHA-256 digest matches a verified attestation whose
signer identity is GitHub Actions in `pijalu/got` (specifically the release workflow when you also
pass `--signer-workflow pijalu/got/.github/workflows/release.yml`), and its predicate attests
`https://slsa.dev/provenance/v1` build provenance.

Prerequisites and boundaries:

- Requires the GitHub CLI `gh` (`gh auth login` / `GH_TOKEN`) and network access to GitHub's
  attestation API and Sigstore's transparency log / TUF root endpoints. It is an online check.
- `install.sh` and `install.ps1` intentionally keep their offline-compatible `SHA256SUMS` verification
  and do not require `gh` or network attestation lookups; run `gh attestation verify` yourself when
  you want the independent provenance check.
- Releases published before provenance attestation was enabled have only `SHA256SUMS`, so
  `gh attestation verify` finds no attestations for those older tags.

### Manual archive installation

On macOS — a recorded run, so the checksum line is what you should see too (your own version):

```console
$ VERSION=$(basename "$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/pijalu/got/releases/latest)")
$ curl -fsSLO https://github.com/pijalu/got/releases/download/$VERSION/got-$VERSION-darwin-arm64.tar.gz
$ curl -fsSLO https://github.com/pijalu/got/releases/download/$VERSION/SHA256SUMS
$ shasum -a 256 -c SHA256SUMS --ignore-missing
got-v0.1.138-darwin-arm64.tar.gz: OK
$ mkdir -p ~/.local/got
$ tar -xzf got-$VERSION-darwin-arm64.tar.gz --strip-components=1 -C ~/.local/got
```

Linux is the same with `wget` and `sha256sum -c SHA256SUMS --ignore-missing`, then put
`~/.local/got` on `PATH`. `--strip-components=1` is what makes the one command
work for every archive: the members are `got-vX.Y.Z-<os>-<arch>/got` and friends, so the flag drops
the leading directory rather than relying on its name.

On Windows the archive is a `.zip` that unpacks into its own directory, and the binaries carry
`.exe`:

```console
PS> $VERSION = (Invoke-RestMethod https://api.github.com/repos/pijalu/got/releases/latest).tag_name
PS> Invoke-WebRequest -Uri "https://github.com/pijalu/got/releases/download/$VERSION/got-$VERSION-windows-amd64.zip" -OutFile "got-$VERSION-windows-amd64.zip"
PS> Expand-Archive "got-$VERSION-windows-amd64.zip" -DestinationPath "$HOME\local"
```

Compare `(Get-FileHash "got-$VERSION-windows-amd64.zip").Hash` with the matching line in `SHA256SUMS`
before you run anything, then put the unpacked `got-$VERSION-windows-amd64` directory on `PATH`.
That `Invoke-RestMethod` call is the PowerShell equivalent of the shell `VERSION=` line above: both
resolve the newest release, and in both you set `VERSION` to a tag when you want an older one.

If you already have a source checkout, run `make build` to create `./bin/got`,
`./bin/git-remote-got`, and `./bin/got-relay`. Alternatively, run `make install` to install all three
programs with the Go toolchain.

## Next steps

- [Create a new repository](quickstart/new-repository.md).
- [Publish an existing Git repository](quickstart/existing-git.md).
- [Clone and update a publication](quickstart/consumer.md).
- [Run an optional `got-relay` exit endpoint](relay.md).
