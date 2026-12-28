# Architecture

## Overview

Caelum is a Go 1.27 service exposing REST and gRPC APIs for posts, categories,
tags, and comments. Its name combines Latin *caelum* (engraving chisel) with the
southern constellation — crafted writing under the sky. It uses Kratos v3 as the
transport and application lifecycle framework, protovalidate for request
validation, GORM for persistence, goose for embedded versioned SQL migrations,
the standard library `log/slog` for structured logging, Prometheus for metrics,
and optional OpenTelemetry OTLP trace export.

```mermaid
flowchart TB
    Client[HTTP / gRPC client] --> Server[internal/server<br/>request ID, tracing, logging, recovery, validation]
    Server --> Service[internal/service<br/>transport adapters]
    Service --> Biz[internal/biz<br/>domain rules and use cases]
    Biz --> Data[internal/data<br/>repository implementations]
    Data --> DB[(SQLite / PostgreSQL)]
    Proto[api/caelum/v1<br/>protobuf contract] -.generated handlers.-> Server
    Config[internal/config] --> App[internal/app + cmd/caelum]
    Logging[internal/logging] --> App
    Tracing[internal/tracing] --> App
    Metrics[internal/metrics] --> Server
    App --> Server
    App --> Data
```

## Repository layout

```text
api/caelum/v1/          Protobuf sources and generated Go HTTP/gRPC bindings
cmd/caelum/          CLI entry point, logging/tracing setup, and Wire injector
configs/              Default runtime configuration
docs/                 Architecture and design documentation
internal/app/         Kratos application lifecycle and version metadata
internal/biz/         Domain entities, errors, validation, repository interfaces, use cases
internal/config/      Typed configuration loading, validation, and defaults
internal/data/        Database setup, versioned migrations, GORM repositories, query logging, readiness checker
internal/data/migrations/  Embedded goose SQL migrations for SQLite and PostgreSQL
internal/data/model/  GORM persistence models
internal/health/      Readiness checker port shared by servers and adapters
internal/logging/     slog handler configuration
internal/metrics/     Prometheus registry, request middleware, and HTTP handler
internal/reqctx/      Request-scoped request ID and trace log attributes
internal/server/      HTTP/gRPC servers, middleware, protobuf-aware JSON codec
internal/service/     Handlers adapting use cases to the protobuf contract
internal/tracing/     Optional OpenTelemetry OTLP tracer provider setup
test/                 End-to-end HTTP/gRPC integration tests against SQLite
```

Dependencies point inward: `service` depends on `biz` interfaces, `data`
implements those interfaces, and `server` wires transports and middleware.
Persistence models stay isolated in `internal/data/model` and are mapped to
domain entities in the data package. `biz` owns domain invariants and
cross-aggregate rules; `data` stays focused on persistence. Each package owns
its Wire `ProviderSet`, keeping `cmd/caelum/wire.go` as a small composition
root. Wire assembles the dependency graph and propagates database cleanup to the
CLI entry point.

## Request lifecycle

```mermaid
sequenceDiagram
    participant C as Client
    participant S as HTTP/gRPC server
    participant M as Middleware
    participant V as Service
    participant U as Use case
    participant D as Data
    participant DB as Database

    C->>S: request
    S->>M: request ID, tracing, logging, recovery, validation
    M->>V: decoded request
    V->>U: domain command
    U->>D: repository call
    D->>DB: GORM query
    DB-->>D: rows
    D-->>U: domain entity or sentinel error
    U-->>V: domain entity or sentinel error
    V-->>M: protobuf response or Kratos error
    M-->>C: encoded response with request ID and security headers
```

HTTP request flow includes two layers:

1. **HTTP filters**: security headers (`X-Content-Type-Options`,
   `X-Frame-Options`, `Referrer-Policy`, `Content-Security-Policy`) and body
   size limiting (`http.max_body_bytes`). Both declared and chunked oversized
   bodies return HTTP 413 `PAYLOAD_TOO_LARGE`. Unknown routes and unsupported
   methods return JSON Kratos errors instead of plain-text defaults.
2. **Service middleware** (HTTP and gRPC):
   1. Request ID generation/propagation (`X-Request-ID`) with validation of
      incoming IDs.
   2. Optional OpenTelemetry server span when `tracing.enabled` is true.
   3. Prometheus request metrics when `metrics.enabled` is true: request
      count by kind/operation/code/reason, latency histogram, and in-flight
      gauge.
   4. Structured request logging with operation, code, reason, latency, error,
      request ID, and trace/span IDs. Request payloads are intentionally not
      logged.
   5. Panic recovery using the application logger.
   6. `validate.Validator` calling `protovalidate.Validate` for protobuf
      messages. Invalid requests map to HTTP 400 / gRPC InvalidArgument.

## API contract and code generation

The protobuf contract lives in `api/caelum/v1` and is generated in-place with Buf.
Plugins are pinned in `buf.gen.yaml`:

- `buf.build/protocolbuffers/go` v1.36.12
- `buf.build/grpc/go` v1.6.2
- local `protoc-gen-go-http` v3 matching Kratos v3

Typical workflow:

```shell
make proto-tools   # install Buf and protoc-gen-go-http once
make proto         # update deps, format, lint, and generate
make proto-check   # formatting and lint verification (used in CI)
```

All HTTP routes use the `/api/v1` prefix. List endpoints accept optional
`page`/`page_size` parameters with defaults of 1 and 10 and a maximum page size
of 100. List responses include `total_count`. Posts reference an optional
category by ID and an optional set of tags by ID; responses embed the resolved
category and tags. `PUT /api/v1/posts/{id}` is a full replacement of the mutable
post fields and tag links, while the slug remains stable. Post lists can filter
by `author`, `category_id`, `tag_id`, and `status`.

### JSON codecs

Kratos v3 separates standard Go JSON (`application/json`) from protobuf JSON
(`application/protojson`). This service exposes protobuf messages over REST, so
`internal/server/codec.go` registers a proto-aware `json` codec after Kratos
transport initialization. Clients can use `application/json` with normal
protobuf JSON field names, enum strings, and timestamps, or explicitly request
`application/protojson`. gRPC uses protobuf encoding.

## Configuration

`internal/config` loads configuration from CLI `--config`, the default paths
`./configs`, `$HOME/.config/caelum`, and `.`, then applies `CAELUM_*`
environment overrides. Defaults are documented in `configs/config.yaml`:

| Setting | Default | Environment variable |
| --- | --- | --- |
| `db.driver` | `sqlite` | `CAELUM_DB_DRIVER` |
| `db.dsn` | `caelum.db` | `CAELUM_DB_DSN` |
| `db.auto_migrate` | `true` | `CAELUM_DB_AUTO_MIGRATE` |
| `db.max_open_conns` | `25` | `CAELUM_DB_MAX_OPEN_CONNS` |
| `db.max_idle_conns` | `5` | `CAELUM_DB_MAX_IDLE_CONNS` |
| `db.conn_max_lifetime` | `5m` | `CAELUM_DB_CONN_MAX_LIFETIME` |
| `db.conn_max_idle_time` | `1m` | `CAELUM_DB_CONN_MAX_IDLE_TIME` |
| `http.addr` | `:8080` | `CAELUM_HTTP_ADDR` |
| `http.timeout` | `5s` | `CAELUM_HTTP_TIMEOUT` |
| `http.read_header_timeout` | `5s` | `CAELUM_HTTP_READ_HEADER_TIMEOUT` |
| `http.read_timeout` | `15s` | `CAELUM_HTTP_READ_TIMEOUT` |
| `http.write_timeout` | `15s` | `CAELUM_HTTP_WRITE_TIMEOUT` |
| `http.idle_timeout` | `60s` | `CAELUM_HTTP_IDLE_TIMEOUT` |
| `http.max_body_bytes` | `1048576` | `CAELUM_HTTP_MAX_BODY_BYTES` |
| `grpc.addr` | `:9000` | `CAELUM_GRPC_ADDR` |
| `grpc.timeout` | `5s` | `CAELUM_GRPC_TIMEOUT` |
| `grpc.reflection` | `false` | `CAELUM_GRPC_REFLECTION` |
| `log.level` | `info` | `CAELUM_LOG_LEVEL` |
| `log.format` | `text` | `CAELUM_LOG_FORMAT` |
| `log.add_source` | `false` | `CAELUM_LOG_ADD_SOURCE` |
| `metrics.enabled` | `true` | `CAELUM_METRICS_ENABLED` |
| `tracing.enabled` | `false` | `CAELUM_TRACING_ENABLED` |
| `tracing.service_name` | `caelum` | `CAELUM_TRACING_SERVICE_NAME` |
| `tracing.endpoint` | `localhost:4317` | `CAELUM_TRACING_ENDPOINT` |
| `tracing.insecure` | `true` | `CAELUM_TRACING_INSECURE` |
| `tracing.sample_ratio` | `1.0` | `CAELUM_TRACING_SAMPLE_RATIO` |

Supported database drivers are `sqlite` and `postgres`. Logging levels are
`debug`, `info`, `warn`, and `error`; formats are `text` and `json`.
Configuration decoding rejects unknown keys so typos fail startup instead of
being ignored. Configuration is validated at startup (driver, log settings,
pool consistency, and tracing sample ratio). PostgreSQL pool settings are
applied to the connection pool; SQLite uses a single connection for
consistency. `db.auto_migrate` applies pending embedded schema migrations on
startup. Set `db.auto_migrate=false` when schema changes are managed externally
and run `caelum migrate` (or `make migrate`) as a separate deployment job before
starting the service.

## Logging

`internal/logging` builds a `log/slog` logger through Kratos v3's handler
decorators, including redaction for common secret keys (`password`, `token`,
`secret`, `authorization`, `cookie`, `api_key`, `apikey`). The logger is
installed as the slog default and attached to the Kratos application.

Log records include `service.name`/`service.version` attributes. Request
middleware adds `request_id` from `X-Request-ID`, plus `trace_id`/`span_id` when
a valid OpenTelemetry span context is active. The GORM logger writes structured
records for slow queries and SQL errors with single-quoted SQL literals redacted
so user content does not leak into logs.

## Tracing

Set `tracing.enabled=true` to create an OTLP gRPC trace exporter
(`internal/tracing`), install a parent-based ratio sampler, configure W3C trace
context/baggage propagation, and enable the Kratos v3 OpenTelemetry server
middleware for HTTP and gRPC. Pending spans are flushed on shutdown with a
bounded timeout. Tracing is disabled by default; no external collector is
required during local development or tests.

## Persistence

`internal/data.NewDBConn` opens SQLite or PostgreSQL with GORM error
translation, UTC timestamps, a structured GORM logger, and a startup ping that
fails fast on connectivity or permission errors. SQLite uses a single
connection with `busy_timeout`, foreign-key enforcement, and for file databases
WAL journal mode with `synchronous=NORMAL`; this avoids write contention and
keeps in-memory databases attached to one connection. PostgreSQL uses
configurable bounded connection pool settings. Driver names are strict: only
`sqlite` and `postgres` are accepted.

Schema changes are versioned SQL migrations embedded in the binary under
`internal/data/migrations/{sqlite,postgres}` and applied by goose. The applied
version is tracked in `goose_db_version`; applying migrations is idempotent,
and `caelum migrate` runs only pending migrations. GORM AutoMigrate is no
longer used, so schema changes are reviewable, deterministic, and identical
across environments and both database engines. The initial schema includes
query-aligned composite indexes for post and comment listings.

The schema is normalized around `posts`, `categories`, `tags`, `post_tags`,
and `comments`. Foreign keys enforce referential integrity: deleting a post
cascades to its comments and tag links, deleting a comment cascades to its
descendants, deleting a category clears the category reference on its posts,
and deleting a tag removes its post links. Check constraints guard post status
and comment rating values, and required columns are non-null.

Domain errors are translated at the data boundary:

- `gorm.ErrRecordNotFound` becomes `biz.ErrNotFound` (HTTP 404 / gRPC NotFound).
- `gorm.ErrDuplicatedKey` becomes `biz.ErrConflict` (HTTP 409 / gRPC AlreadyExists).
- `gorm.ErrForeignKeyViolated` becomes `biz.ErrInvalidArgument` as a backstop for
  concurrent reference changes.
- Input validation produces `biz.ErrInvalidArgument` (HTTP 400 / gRPC InvalidArgument).
- Context cancellation maps to HTTP 499 / gRPC Canceled; deadlines map to HTTP
  504 / gRPC DeadlineExceeded.
- Unknown errors are mapped to HTTP 500 with the cause preserved for logs.

Deletes are hard deletes so unique name and slug constraints are released and
cascade behavior is handled by the database foreign keys. Database cleanup is
returned by the Wire provider and deferred by the CLI, so connections close on
both graceful shutdown and startup failures.

## Validation and invariants

Use cases enforce domain invariants in addition to protobuf validation rules:
required text and length limits, post status values, referenced category and tag
existence, comment rating bounds, comment parent/post consistency, slug
generation and collision suffixing, full replacement post updates, and
pagination bounds. These checks keep direct Go callers consistent with HTTP and
gRPC behavior.

## Testing

- `internal/biz`, `internal/config`, `internal/data`, `internal/logging`,
  `internal/reqctx`, `internal/service`, and `internal/tracing` contain focused
  unit tests, including slug fuzz seeds, config validation, strict decoding,
  SQL redaction, SQLite pragma/migration tests, and error mapping.
- `test/` contains end-to-end HTTP and gRPC tests against SQLite by default,
  covering success, validation, not-found, conflict, pagination, cascading
  deletes, codec behavior, request IDs, security headers, body limits (declared
  and chunked), routing errors, health/readiness, Prometheus metrics, and
  protojson. Setting `CAELUM_TEST_POSTGRES_DSN` runs the same suite against
  PostgreSQL with an isolated schema per test.
- `make test` runs with `-race -shuffle=on`; CI also runs `go vet`, gofmt and
  `go mod tidy -diff` checks, PostgreSQL integration tests, golangci-lint v2
  (including modernize, sloglint, gosec, errorlint), Buf
  lint/format/generation drift checks, `govulncheck`, and a container build
  smoke test.

## Operations and deployment

The binary is built from `cmd/caelum` and packaged as a multi-stage distroless
non-root image. The image copies `configs/` to `/app/configs`, uses `/data` for
SQLite persistence (`CAELUM_DB_DSN=/data/caelum.db`), exposes ports 8080 and
9000, and provides:

- `GET /healthz` for process liveness.
- `GET /readyz` for database readiness (pings the database with a 2s timeout).
- `GET /metrics` for Prometheus scraping when `metrics.enabled` is true, with
  Go runtime/process collectors and `caelum_server_requests_total`,
  `caelum_server_request_duration_seconds`, and
  `caelum_server_requests_in_flight` request metrics.
- The Kratos gRPC health service.

HTTP requests are bounded by configured read-header, read, write, idle, and
handler timeouts plus a maximum body size. The process handles `SIGINT`,
`SIGTERM`, and `SIGQUIT`, stops servers gracefully, then closes the database and
flushes tracing in deferred cleanup.

A dedicated `caelum migrate` subcommand loads the same configuration, applies
all pending versioned migrations, logs completion, and closes the database
connection. Use it as a pre-deploy job when `db.auto_migrate=false` is set on
application pods. Protect `/metrics` at the ingress or service mesh if metrics
should not be publicly reachable.

Authentication and authorization are intentionally not part of this service;
deploy behind an authenticated gateway or add an identity-aware middleware
before exposing write endpoints publicly. Use TLS termination at the ingress or
service mesh, and keep gRPC reflection disabled in production unless needed for
debugging.
