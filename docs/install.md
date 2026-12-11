# Install

`got` is the main command-line interface for local repository work, publishing, seeding, and
transfers. `git-remote-got` is Git's remote helper for `got::` URLs; you normally do not run it
directly.

The Got CLI/helper pair is **not both required for every workflow**. Install matching versions of both
for complete Git interoperability, or use the matrix below. `got-proxy` is a separate optional addon
for operators of a public publisher-exit service; consumers never need it.

## Requirements

- Use **Go 1.27 or newer** when installing from source with `go install`.
- Use **macOS 13 or newer** on Apple platforms. Release archives are also available for Linux and
  Windows on amd64 and arm64.
- Canonical **Git 2.40 or newer** is optional for got-only workflows. You need Git to run the test
  suite, use plain Git with `got::` URLs, or follow the authenticated-push workflow.

### Workflow requirements

| Workflow | Programs required |
| --- | --- |
| Got-only local commands, `got publish`, `got serve`, `got seed`, `got resolve`, and `got pull` | `got` only; these commands use the built-in repository and transfer engines |
| `got clone` with no `git` on `PATH` | `got` only; its built-in engine verifies the transfer and creates the checkout |
| `got clone` when `git` is available | `got`; it uses Git 2.40+ and a usable `git-remote-got` when present, otherwise its built-in engine |
| `got push` | `got`, Git 2.40 or newer, and `git-remote-got`; the publisher daemon and key requirements are in the [push guide](quickstart/push.md) |
| Plain `git clone`, `fetch`, `pull`, or `ls-remote` with a `got::` URL | Git 2.40 or newer and `git-remote-got`; `got` is optional for this client |
| Run a community publisher-exit endpoint | `got-proxy` only; no Git, repository engine, or consumer credentials on the proxy host |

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

Proxy operators can install only the addon with `go install github.com/pijalu/got/cmd/got-proxy@latest`.

Go installs into `GOBIN` when set, otherwise into the `bin` directory under `GOPATH`. Add that
directory to `PATH` if your shell cannot find either command.

## Other installation methods

To use a prebuilt release, download the archive for your platform and its `SHA256SUMS` file from the
[got releases page](https://github.com/pijalu/got/releases). Verify the archive checksum, and then
place the Got binaries you use in the same directory on `PATH`; the archive also carries `got-proxy`
for proxy operators.

If you already have a source checkout, run `make build` to create `./bin/got`,
`./bin/git-remote-got`, and `./bin/got-proxy`. Alternatively, run `make install` to install all three
programs with the Go toolchain.

## Next steps

- [Create a new repository](quickstart/new-repository.md).
- [Publish an existing Git repository](quickstart/existing-git.md).
- [Clone and update a publication](quickstart/consumer.md).
- [Run an optional `got-proxy` exit endpoint](proxy.md).
