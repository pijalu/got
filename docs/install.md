# Install

`got` and `git-remote-got` are both required. The remote helper must be installed beside `got` or
elsewhere on `PATH`: `got clone` uses it to perform the verified transfer.

## Requirements

- **Go 1.27 or newer** when installing from source with `go install`.
- **macOS 13 or newer** on Apple platforms; release archives also cover Linux and Windows on
  amd64/arm64.
- Canonical **Git 2.40 or newer** is optional for ordinary `got` workflows. It is required for the
  test suite, `git clone got://…`, and the authenticated-push workflow.

Torrents and peer addresses are public. Install for **public repositories only**, not private
content.

## Install with Go

```sh
go install github.com/pijalu/got/cmd/got@latest
go install github.com/pijalu/got/cmd/git-remote-got@latest
```

Confirm that both binaries are available:

```sh
got version
command -v git-remote-got
```

Go installs into `GOBIN` when set, otherwise into the `bin` directory under `GOPATH`. Add that
directory to `PATH` if your shell cannot find either command.

## Other installation methods

Download a prebuilt archive and its `SHA256SUMS` from the
[got releases page](https://github.com/pijalu/got/releases), verify the archive checksum, and place
both binaries in the same directory on `PATH`.

From a source checkout, use `make build` to create `./bin/got` and `./bin/git-remote-got`, or
`make install` to install both through the Go toolchain.

## Next steps

- [Create a new repository](quickstart/new-repository.md).
- [Publish an existing Git repository](quickstart/existing-git.md).
- [Clone and update a publication](quickstart/consumer.md).
