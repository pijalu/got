# Install

Install both `got` and `git-remote-got` before you begin. The `got clone` command uses the remote
helper to perform the verified transfer, so the helper must be installed beside `got` or elsewhere
on `PATH`.

## Requirements

- Use **Go 1.27 or newer** when installing from source with `go install`.
- Use **macOS 13 or newer** on Apple platforms. Release archives are also available for Linux and
  Windows on amd64 and arm64.
- Canonical **Git 2.40 or newer** is optional for ordinary `got` workflows. You need Git to run the
  test suite, use `git clone got://…`, or follow the authenticated-push workflow.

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

Go installs into `GOBIN` when set, otherwise into the `bin` directory under `GOPATH`. Add that
directory to `PATH` if your shell cannot find either command.

## Other installation methods

To use a prebuilt release, download the archive for your platform and its `SHA256SUMS` file from the
[got releases page](https://github.com/pijalu/got/releases). Verify the archive checksum, and then
place both binaries in the same directory on `PATH`.

If you already have a source checkout, run `make build` to create `./bin/got` and
`./bin/git-remote-got`. Alternatively, run `make install` to install both programs with the Go
toolchain.

## Next steps

- [Create a new repository](quickstart/new-repository.md).
- [Publish an existing Git repository](quickstart/existing-git.md).
- [Clone and update a publication](quickstart/consumer.md).
