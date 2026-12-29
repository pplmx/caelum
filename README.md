# Caelum

[![CI](https://github.com/pplmx/caelum/workflows/CI/badge.svg)](https://github.com/pplmx/caelum/actions)

Caelum — *crafted writing under the sky*. The name comes from Latin
*caelum* (engraving chisel) and the southern constellation; it is a blog
backend written in Go.

## Brand Stack

| Layer | Value |
| --- | --- |
| Project | Caelum |
| Go module | `github.com/pplmx/caelum` |
| CLI / binary | `caelum` |
| Environment prefix | `CAELUM_*` |
| Service / Kratos app name | `caelum` |
| Protobuf namespace | `caelum.v1` |
| Config directory | `~/.config/caelum` |
| Container image | `ghcr.io/pplmx/caelum` |
| Compose service | `caelum` |
| Default SQLite DSN | `caelum.db` |

Technologies used:

- [Go](https://go.dev/) 1.27.5+
- [Kratos](https://go-kratos.dev/) v3 for the service framework (HTTP + gRPC)
- [log/slog](https://pkg.go.dev/log/slog) for structured logging
- [OpenTelemetry](https://opentelemetry.io/) for optional OTLP trace export
- [Prometheus](https://prometheus.io/) for metrics at `/metrics`
- [protovalidate](https://github.com/bufbuild/protovalidate) for request validation
- [GORM](https://gorm.io/) for ORM
- [goose](https://github.com/pressly/goose) for embedded versioned SQL migrations
- [pgx](https://github.com/jackc/pgx) for PostgreSQL
- [glebarez/sqlite](https://github.com/glebarez/sqlite) for pure-Go SQLite
- [Cobra](https://github.com/spf13/cobra) for CLI
- [Viper](https://github.com/spf13/viper) for configuration
- [Buf](https://buf.build/) for protobuf linting and code generation

See [docs/architecture.md](docs/architecture.md) for project layout, request
lifecycle, configuration behavior, codec choices, logging, persistence,
observability, and testing strategy.

## Configuration

Defaults live in `configs/config.yaml` and can be overridden with a `--config`
file, `CAELUM_*` environment variables, or bound CLI flags. Precedence is CLI
flags > environment > config file > defaults. See
[docs/architecture.md](docs/architecture.md#configuration) for validation rules
and setting behavior.

## API

The protobuf contract and generated Go code live together in `api/caelum/v1`.
All API HTTP routes use the `/api/v1` prefix and the same services are served
over gRPC on port `9000`:

- Posts: `/api/v1/posts`, `/api/v1/posts/{id}`, `/api/v1/posts/slug/{slug}`
- Categories: `/api/v1/categories`, `/api/v1/categories/{id}`
- Tags: `/api/v1/tags`, `/api/v1/tags/{id}`
- Comments: `/api/v1/comments`, `/api/v1/comments/{id}/thread`,
  `/api/v1/posts/{post_id}/comments`
- Health: `GET /healthz` (liveness), `GET /readyz` (database readiness), and
  the gRPC health service
- Metrics: `GET /metrics` (Prometheus text format, when `metrics.enabled` is true)

See
[docs/architecture.md](docs/architecture.md#api-contract-and-code-generation)
for pagination, validation, JSON codecs, comment privacy, request limits,
security headers, metrics, and gRPC health behavior.

## Usage

```bash
# download dependencies
make init

# install protobuf tooling once
make proto-tools

# after editing api/caelum/v1/*.proto
make proto
make proto-check
make proto-breaking

# run the server
make run

# or run directly with explicit config and flag overrides
go run ./cmd/caelum --config ./configs/config.yaml --http-addr :9090 --log-level debug

# validate the effective configuration without exposing secrets
go run ./cmd/caelum config validate
go run ./cmd/caelum config validate --json --log-level debug

# inspect migration status, gate deployments, or preview pending migrations
go run ./cmd/caelum migrate status
go run ./cmd/caelum migrate status --json --check
go run ./cmd/caelum migrate --dry-run

# generate shell completion
go run ./cmd/caelum completion bash

# apply database schema migrations (for externally managed migrations)
make migrate

# build the binary
make build

# run tests, vet, linter, Markdown lint, and vulnerability scan
make test
make vet
make lint
make md-check
make vuln

# run integration tests against PostgreSQL
CAELUM_TEST_POSTGRES_DSN='postgres://user:pass@localhost:5432/caelum_test?sslmode=disable' \
  go test -race -shuffle=on -count=1 ./test/...

# build and run the container
make image
docker run --rm -p 8080:8080 -p 9000:9000 caelum
```

With Docker Compose:

```bash
docker compose up --build
```

## Contribution

Unless you explicitly state otherwise, any contribution intentionally submitted
for inclusion in the work by you, as defined in the Apache-2.0 license, shall be
dually licensed as above, without any additional terms or conditions.

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Licensed under either of

- Apache License, Version 2.0
  ([LICENSE-APACHE](LICENSE-APACHE) or <http://www.apache.org/licenses/LICENSE-2.0>)
- MIT license
  ([LICENSE-MIT](LICENSE-MIT) or <http://opensource.org/licenses/MIT>)

at your option.
