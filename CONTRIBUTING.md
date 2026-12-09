# Contributing

## Before you start

- **Pull requests from outside contributors are not accepted for now.** Only maintainers
  push to this repository, and every change to `main` and to a release tag goes through
  them.
- **When contributions open**, every contributor signs the
  [Contributor License Agreement](CLA.md) before a pull request is reviewed. A pull request
  from someone who has not signed it is closed without review.
- **Bugs and ideas**: write to <support@dooservice.sh> with the version, what you did, what
  you expected and what happened.
- **Vulnerabilities**: see [SECURITY.md](SECURITY.md).
- **Scope**: gitd is the git daemon of Dooservice's servers. It does what they need and
  nothing else.

## Making a change

You need Go (the version in `go.mod`) and git. To change the API you also need `buf`,
`protoc-gen-go` and `protoc-gen-connect-go`.

```sh
make test       # go test
make lint       # buf lint, go vet, gofmt
make generate   # after changing proto/, then commit gen/ with it
```

- Keep each pull request to one change, with its tests.
- A change to `proto/` must stay backwards compatible: add fields and methods, never
  rename or reuse them.
- Credentials never go on a command line or into a log.

## Style

Code, comments and commit messages in English. Commit messages say what the change does,
in one line: `fix: a submodule on a moved branch is fetched by its commit`.

## Sign your commits

Every commit must carry a `Signed-off-by` line, which says you wrote the change or have
the right to submit it under this project's license, as the
[Developer Certificate of Origin](https://developercertificate.org) describes. Add it with
`git commit -s`.

## Code of conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md). Report unacceptable
behaviour to [support@dooservice.sh](mailto:support@dooservice.sh).

## License

Contributions are licensed under the [Apache License 2.0](LICENSE), like the rest of
the repository, and under the terms of the [Contributor License Agreement](CLA.md) their
author signed.
The Dooservice name and logo are not part of the license: see [TRADEMARK.md](TRADEMARK.md).
