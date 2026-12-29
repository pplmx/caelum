# Contributing

For non-trivial changes, open an issue before starting work and keep each pull
request focused on one change.

Update [CHANGELOG.md](CHANGELOG.md) under `Unreleased` using the categories from
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/): `Added`, `Changed`,
`Deprecated`, `Removed`, `Fixed`, and `Security`.

Before submitting, run:

```shell
make test
make vet
make lint
make md-check
make proto-check
```

Project layout and design decisions are documented in
[docs/architecture.md](docs/architecture.md). Keep domain rules and validation in
`internal/biz`, storage details in `internal/data`, and transport concerns in
`internal/server` and `internal/service`. Dependency wiring is explicit in
`cmd/caelum/app.go`; update it when adding or changing constructors.
