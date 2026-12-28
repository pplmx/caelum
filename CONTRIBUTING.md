# Contribution guidelines

First off, thank you for considering contributing to Caelum.

If your contribution is not straightforward, please first discuss the change you
wish to make by creating a new issue before making the change.

## Reporting issues

Before reporting an issue on the
[issue tracker](https://github.com/pplmx/caelum/issues),
please check that it has not already been reported by searching for some related
keywords.

## Pull requests

Try to do one pull request per change.

### Updating the changelog

Update the changes you have made in
[CHANGELOG](https://github.com/pplmx/caelum/blob/main/CHANGELOG.md)
file under the **Unreleased** section.

Add the changes of your pull request to one of the following subsections,
depending on the types of changes defined by
[Keep a changelog](https://keepachangelog.com/en/1.0.0/):

- `Added` for new features.
- `Changed` for changes in existing functionality.
- `Deprecated` for soon-to-be removed features.
- `Removed` for now removed features.
- `Fixed` for any bug fixes.
- `Security` in case of vulnerabilities.

If the required subsection does not exist yet under **Unreleased**, create it!

## Developing

### Set up

This is no different from other Go projects.

```shell
git clone https://github.com/pplmx/caelum
cd caelum
make init
make test
```

Project layout and design decisions are documented in
[docs/architecture.md](docs/architecture.md). Code comments and documentation are
written in English; keep domain rules and validation in `internal/biz`, storage
details in `internal/data`, and transport concerns in `internal/server` and
`internal/service`.

### Useful commands

- `make run` runs the HTTP and gRPC servers with the default config.
- `make test` runs the test suite with the race detector and shuffled order.
- `make vet` runs `go vet`.
- `make lint` runs golangci-lint v2, including modernize and slog checks.
- `make fmt` formats Go code with golangci-lint.
- `make vuln` runs `govulncheck`.
- `make migrate` applies database schema migrations and exits.
- `make proto-tools` installs Buf and the Kratos HTTP protobuf plugin.
- `make proto` updates dependencies, formats, lints, and regenerates `api/caelum/v1`.
- `make proto-check` verifies protobuf formatting and lint rules.
- `make proto-breaking` checks protobuf compatibility against `main`.
- `make md-check` runs rumdl over repository Markdown files.
- `make md-fmt` formats Markdown files with rumdl.
- Dependency wiring is explicit in `cmd/caelum/app.go`; update it when adding or
  changing constructors.
- `make build` builds `bin/caelum` from `cmd/caelum`.
