# gitd

The git daemon of [Dooservice](https://dooservice.sh) servers. It keeps one copy of each
repository a server works with and makes the working copies of its environments from it:
production, staging and development of a project share one download. The credential that
reads or pushes a private repository arrives with each request, lives in gitd's memory for
that request only, and is never written to disk or to a repository's configuration.

It runs on Linux, unprivileged, and answers only on a local Unix socket.

## What it does

| Call | What it does |
|---|---|
| `Prepare` | Makes a workspace of a repository at a branch or a commit, from its pool |
| `Update` | Brings a workspace to the tip of its branch, or merges another branch into it |
| `Checkout` | Moves a workspace to a commit, as a rollback does |
| `SyncSubmodules` | Checks out a workspace's submodules, each from its own pool |
| `Describe` | Says what a workspace is on disk, without the network |
| `Diff` | The unified diff of what changed in a workspace |
| `Publish` | Pushes what was committed in a workspace to a new branch and opens its pull request |
| `Adopt` | Takes an existing clone in, linking it to a pool |
| `Remove` | Deletes a workspace; its pool stays |
| `Probe` | Says whether a repository can be read, and its branches |
| `Info` | Which gitd answers, on which git, and the disk its pools take |
| `Retire` | Removes the pools nothing has used for a while |
| `SetSettings` | The rules every publish follows, per repository prefix |

The contract is [`proto/gitd/v1/gitd.proto`](proto/gitd/v1/gitd.proto), served with
ConnectRPC on the socket. The command line calls the same operations: `gitd --help`.

## How it works

A pool is a bare repository fetched with `--no-prune` and never garbage collected, so even
a commit lost to a force push is still there for a rollback. Each commit is checked out
once into a template, and a workspace is cloned from it block by block where the
filesystem allows (XFS, btrfs), or copied otherwise. A workspace is a plain repository
whose `objects/info/alternates` points at the pool: its own refs, index and config, on any
branch.

gitd runs the official `git` with a closed environment, no hooks and only HTTPS and SSH.
A publish is checked against the rules before anything is pushed: paths it may not change
or delete, how many files it may change and the branch prefix. Every publish, done or
refused, is written to an audit log.

## Run it

```sh
make build                       # bin/gitd
bin/gitd -config gitd.toml       # serves on the socket the file names
```

[`packaging/gitd.toml`](packaging/gitd.toml) shows every setting with its default, and
[`packaging/gitd.service`](packaging/gitd.service) is a systemd unit. Releases carry
`gitd-linux-amd64` and `gitd-linux-arm64`, each with its checksum. A Dooservice server
installs and updates gitd itself.

## Develop

```sh
make test       # go test
make lint       # buf lint, go vet, gofmt
make generate   # after changing proto/, then commit gen/ with it
```

See [CONTRIBUTING.md](CONTRIBUTING.md). To report a vulnerability, do not open an issue:
follow [SECURITY.md](SECURITY.md).

## License

[Apache License 2.0](LICENSE).

"Dooservice" and its logo are trademarks and are not covered by the license: see
[TRADEMARK.md](TRADEMARK.md). Contributions require the [Contributor License Agreement](CLA.md).
