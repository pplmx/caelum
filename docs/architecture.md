# Architecture

## Overview

Caelum is a Go 1.27.5+ service exposing REST and gRPC APIs for posts, categories,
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
cmd/caelum/          CLI commands, Cobra/Viper flags, logging/tracing setup, and composition root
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
internal/server/      HTTP/gRPC servers, middleware, filters, protobuf-aware codecs
internal/service/     Handlers adapting use cases to the protobuf contract
internal/tracing/     Optional OpenTelemetry OTLP tracer provider setup
test/                 End-to-end HTTP/gRPC integration tests against SQLite/PostgreSQL
```

Dependencies point inward: `service` depends on `biz` interfaces, `data`
implements those interfaces, and `server` wires transports and middleware.
Persistence models stay isolated in `internal/data/model` and are mapped to
domain entities in the data package. `biz` owns domain invariants and
cross-aggregate rules; `data` stays focused on persistence. Dependency
construction is explicit in `cmd/caelum/app.go`, which composes repositories,
use cases, services, and servers and propagates database cleanup to the CLI
entry point. The graph is small enough that direct Go code is easier to follow
and avoids reliance on archived code-generation tooling.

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

HTTP request flow has two layers:

1. **HTTP filters**, applied before routing and before request-body decoding:
   1. Security headers (`X-Content-Type-Options`, `X-Frame-Options`,
      `Referrer-Policy`, `Content-Security-Policy`, and `Cache-Control:
      no-store`).
   2. Request ID resolution and response header assignment (`X-Request-ID`),
      covering every HTTP response including bind errors, routing errors,
      redirects, probes, and body-limit failures.
   3. Observation filter for request tracing, structured request logging,
      Prometheus counters/histograms/in-flight gauge, and response status
      capture. Error information is sanitized before logging or tracing.
   4. Panic recovery for filter/routing/custom-route panics.
   5. Streaming body size limiting (`http.max_body_bytes`). Declared oversized
      bodies fail immediately with HTTP 413; chunked bodies are bounded by
      `http.MaxBytesReader` while the request decoder reads the body, and
      overflow is mapped to HTTP 413 `PAYLOAD_TOO_LARGE`. The body is not
      buffered twice.
2. **Service middleware**:
   - HTTP service middleware observes handler operation/error state for the
     outer observation filter, performs privacy-safe panic recovery, and runs
     protobuf validation. The outer filter logs and measures all HTTP requests,
     including requests rejected before middleware runs.
   - gRPC unary middleware performs request ID propagation, optional tracing,
     Prometheus metrics, structured logging, privacy-safe recovery, and
     validation. Streaming RPCs, including `Health.Watch`, bypass the unary
     middleware chain.

Request ID and metrics behavior:

- Every HTTP response has `X-Request-ID`; gRPC replies may carry it in reply
  metadata. Incoming IDs are validated (up to 64 ASCII alphanumeric plus `.`,
  `_`, `-`); invalid or missing IDs generate a random 16-byte hex ID.
- Metrics include `kind`, `operation`, `code`, and `reason`. Matched HTTP
  requests use the matched route template; pre-routing failures (404/405/413)
  use `http:<method>`; health/metrics probes use their static path. gRPC
  requests use the RPC operation name. The operation label remains bounded.
- Request logging records operation, code, reason, latency, error message,
  request ID, and trace/span IDs. Causes, request payloads, and arbitrary
  internal error strings are never logged.
- Invalid requests, including protobuf validation and custom validation
  middleware, use HTTP 400 with reason `INVALID_ARGUMENT` / gRPC
  `InvalidArgument`.
- `http.StrictSlash` is disabled: trailing-slash mutations such as
  `POST /api/v1/posts/` return 404 instead of a 301 redirect that clients could
  follow as GET.
- Only `application/json` and `application/protojson` are accepted response
  media types. Unsupported `Accept` values fall back to JSON instead of
  selecting Kratos's XML/YAML codecs. Unsupported request `Content-Type` values
  return a `CODEC` 400 error.
- Server read/write/idle timeouts and the handler timeout are configurable.
  `http.read_timeout` bounds connection reads (including request uploads);
  `http.timeout` bounds matched-route execution and is also used as the body
  decode deadline. The gRPC handler timeout is configured separately.

## API contract and code generation

The protobuf contract lives in `api/caelum/v1` and is generated in-place with Buf.
Remote plugins are pinned in `buf.gen.yaml`; the local plugin version is pinned
in the `Makefile`:

- `buf.build/protocolbuffers/go` v1.36.12
- `buf.build/grpc/go` v1.6.2
- local `protoc-gen-go-http` v3 (installed by `make proto-tools` from
  `PROTOC_GEN_GO_HTTP_VERSION` in the `Makefile`)

Typical workflow:

```shell
make proto-tools   # install Buf and protoc-gen-go-http once
make proto         # update deps, format, lint, and generate
make proto-check   # formatting and lint verification (used in CI)
make proto-breaking # compare API against the main branch
```

All API HTTP routes use the `/api/v1` prefix. List endpoints, including the comment
thread endpoint, accept optional `page`/`page_size` parameters with defaults of
1 and 10 and a maximum page size of 100. List responses include `totalCount` in
JSON (`total_count` in protobuf, or in snake_case requests); all JSON response
fields follow protobuf JSON lowerCamelCase naming, while protobuf JSON input
accepts both lowerCamelCase and original snake_case names. Posts reference an
optional category by ID and up to 100 tags by ID; responses embed the resolved
category and tags. `PUT /api/v1/posts/{id}` is a full replacement of the mutable
post fields and tag links, while the slug remains stable. Post lists can filter
by `author`, `category_id`, `tag_id`, and `status`.

Comment invariants and privacy:

- Comments may be nested at most 32 levels including the root comment.
- Comment thread responses are paginated chronologically (`created_at`, `id`)
  and include `totalCount`; querying a thread executes a recursive CTE rather
  than one query per nesting level.
- `email` is write-only: it is accepted and stored for moderation but is never
  returned by create, list, or thread responses.
- Email values must be valid addresses; website values must be absolute HTTP(S)
  URLs.
- Text fields reject invalid UTF-8 and NUL bytes. Post title/content, tag and
  category names, comment content, and author fields are validated before any
  database access.

### JSON codecs

Kratos v3 separates standard Go JSON (`application/json`) from protobuf JSON
(`application/protojson`). This service exposes protobuf messages over REST, so
`internal/server/codec.go` registers a proto-aware `json` codec after Kratos
transport initialization and supplies explicit request/response/error encoders.
Clients can use `application/json` with normal protobuf JSON field names, enum
strings, and timestamps, or explicitly request `application/protojson`. gRPC
uses protobuf encoding. Error responses are encoded using the same JSON codecs
and never include internal error causes.

## Configuration

`internal/config` exposes `NewViper`/`LoadWithViper` so Cobra commands can bind
flags to Viper and retain its standard precedence: CLI flags > `CAELUM_*`
environment variables > config file > defaults. It loads configuration from an
explicit `--config` file or the default search paths `./configs`,
`$HOME/.config/caelum`, and `.`. Common runtime flags (`--http-addr`,
`--grpc-addr`, `--grpc-reflection`, `--log-level`, `--log-format`,
`--log-add-source`, `--metrics-enabled`, `--tracing-enabled`) are available on
the root command and on `config validate`; persistent logging and config flags
are inherited by `config`, `migrate`, and `migrate status`. Cobra provides
standard help, version, argument validation, and shell completion commands.
`caelum config validate [--json]` validates the effective merged configuration
without printing credentials or opening a database connection. Runtime config
hot-reload/watch is intentionally not enabled because changing listeners,
pools, or exporters requires a restart.
`config.Default()` returns the complete documented defaults; `WithDefaults()`
fills unset unambiguous fields while preserving
explicit boolean/ratio zero values. Defaults are documented in
`configs/config.yaml`:

| Setting | Default | Environment variable |
| --- | --- | --- |
| `db.driver` | `sqlite` | `CAELUM_DB_DRIVER` |
| `db.dsn` | `caelum.db` (SQLite only) | `CAELUM_DB_DSN` |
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
`debug`, `info`, `warn`, and `error`; formats are `text` and `json`. Durations
must include a unit (`5s`, `2m`); unitless numbers are rejected. Configuration
decoding rejects unknown keys in config files so typos fail startup instead of
being ignored. Environment variables are resolved only for known keys.
Validation rejects negative durations, negative pool limits, invalid driver/log
values, invalid tracing ratios, and missing PostgreSQL DSNs. `max_idle_conns`
is clamped to `max_open_conns`. PostgreSQL pool settings are applied to the
connection pool; SQLite uses a single connection for consistency.

`db.auto_migrate` applies pending embedded schema migrations on startup.
PostgreSQL auto-migration uses a goose session advisory lock so concurrent
replicas serialize migration execution. Set `db.auto_migrate=false` when schema
changes are managed externally and run `caelum migrate` (or `make migrate`) as a
separate deployment job before starting the service. SQLite is intended for a
single process per database file; concurrent SQLite writers are serialized by
the single connection and `busy_timeout`.

## Logging

`internal/logging` builds a `log/slog` logger through Kratos v3's handler
decorators, including redaction for common secret keys (`password`, `token`,
`secret`, `authorization`, `cookie`, `api_key`, `apikey`). The logger is
installed as the slog default and attached to the Kratos application.

Log records include `service.name`/`service.version` attributes. Request
middleware adds `request_id` from `X-Request-ID`, plus `trace_id`/`span_id` when
a valid OpenTelemetry span context is active. The GORM logger implements
`gorm.ParamsFilter` so SQL values remain placeholders and user content never
appears in slow-query or error logs, regardless of dialect quoting. Request
logs include only sanitized code/reason/message fields; panic recovery logs
panic details and stack without request payloads. The GORM logger uses warning
level for slow queries and errors (the application `log.level` controls
application logs).

## Tracing

Set `tracing.enabled=true` to create an OTLP gRPC trace exporter
(`internal/tracing`), install a parent-based ratio sampler, configure W3C trace
context/baggage propagation, and trace HTTP and gRPC server requests. HTTP
spans are created by the observation filter so bind errors, routing errors, and
probes are covered; gRPC spans use a sanitized telemetry wrapper so error
causes never reach span status or events while the original gRPC status still
flows to clients. Pending spans are flushed on shutdown with a bounded timeout.
Tracing is disabled by default; no external collector is required during local
development or tests.

## Persistence

`internal/data.NewDBConnContext` opens SQLite or PostgreSQL with GORM error
translation, UTC timestamps, a structured GORM logger, and a startup ping that
fails fast on connectivity errors. SQLite uses a single connection with
`busy_timeout`, foreign-key enforcement, and for file databases WAL journal mode
with `synchronous=NORMAL`; this avoids write contention and keeps in-memory
databases attached to one connection. PostgreSQL uses configurable bounded
connection pool settings. Driver names are strict: only `sqlite` and `postgres`
are accepted.

Schema changes are versioned SQL migrations embedded in the binary under
`internal/data/migrations/{sqlite,postgres}` and applied by goose. The applied
version is tracked in `goose_db_version`; applying migrations is idempotent,
and `caelum migrate` runs only pending migrations. GORM AutoMigrate is no longer
used, so schema changes are reviewable, deterministic, and identical across
environments and both database engines. The initial schema includes
query-aligned composite indexes for post and comment listings.

Migration compatibility:

- The baseline migration creates the complete schema from scratch. Databases
  created by older unreleased schemas are not adopted in place and should be
  recreated or migrated explicitly before deployment.
- PostgreSQL migrations use a session-level advisory lock and a 5-minute
  startup migration timeout. Multi-replica deployments should still prefer an
  explicit migration job (`db.auto_migrate=false`) when schema changes are large.
- GORM models intentionally carry only field/key mappings; database schema
  details live in the SQL migrations to avoid drift.
- API IDs are `uint32`; PostgreSQL uses `BIGINT`/`BIGSERIAL` storage and SQLite
  uses 64-bit `INTEGER` storage for future headroom, so deployments must stay
  within the 32-bit API ID range.

The schema is normalized around `posts`, `categories`, `tags`, `post_tags`,
and `comments`. Foreign keys enforce referential integrity. Deleting comments
removes descendants explicitly in leaf-to-root chunks (limiting SQLite cascade
trigger depth) in addition to the foreign-key cascade backstop, and deleting a
post removes its comments the same way before deleting the post. Comment
nesting is capped at 32 levels; deleting a category clears the category
reference on its posts, and deleting a tag removes its post links. Check
constraints guard post status, comment rating, and nonblank text fields, and
required columns are non-null.

Domain errors are translated at the data boundary:

- `gorm.ErrRecordNotFound` becomes `biz.ErrNotFound` (HTTP 404 / gRPC NotFound).
- `gorm.ErrDuplicatedKey` becomes `biz.ErrConflict` (HTTP 409 / gRPC
  AlreadyExists via a transport-aware error).
- `gorm.ErrForeignKeyViolated` becomes `biz.ErrInvalidArgument` as a backstop for
  concurrent reference changes.
- Input validation produces `biz.ErrInvalidArgument` (HTTP 400 / gRPC InvalidArgument).
- Context cancellation maps to HTTP 499 / gRPC Canceled; deadlines map to HTTP
  504 / gRPC DeadlineExceeded.
- Unknown errors are mapped to HTTP 500 with internal details suppressed; the
  cause is preserved only for in-process callers and is not logged or traced.

Deletes are hard deletes so unique name and slug constraints are released.
Database cleanup is returned by `data.NewDBConnContext` and deferred by the CLI,
so connections close on both graceful shutdown and startup failures.

## Validation and invariants

Use cases enforce domain invariants in addition to protobuf validation rules:
required text and length limits, valid UTF-8 without NUL bytes, post status
values, referenced category and tag existence, a maximum of 100 tags per post,
comment rating bounds, comment parent/post consistency, a 32-level comment
nesting limit, slug generation/collision suffixing with bounded lengths, email
syntax, absolute HTTP(S) website URLs, full replacement post updates, and
pagination bounds. These checks keep direct Go callers consistent with HTTP and
gRPC behavior.

## Testing

- `internal/biz`, `internal/config`, `internal/data`, `internal/logging`,
  `internal/reqctx`, `internal/server`, `internal/service`, and `internal/tracing`
  contain focused unit tests: slug fuzz seeds, config defaults/validation,
  Cobra/Viper flag precedence, duration parsing, SQL redaction, SQLite
  pragma/migration tests, comment thread pagination/deep deletion, sanitized
  logging/recovery/tracing, codec fallback, and error mapping.
- `test/` contains end-to-end HTTP and gRPC tests against SQLite by default,
  covering success, validation, not-found, conflict, pagination, cascading
  deletes, comment privacy/depth/thread pagination, tag limits, codec behavior,
  request IDs on pre-middleware paths, security headers, body limits (declared
  and chunked), routing errors, strict-slash behavior, health/readiness
  (including gRPC health), Prometheus metrics (including bind/routing errors),
  protojson, and gRPC conflict/admin-protection behavior. CLI tests cover
  Cobra/Viper flag precedence, config validation including secret redaction,
  migration status JSON/check modes, dry-run behavior, and context-aware
  database startup cancellation. Setting
  `CAELUM_TEST_POSTGRES_DSN` runs the same suite against PostgreSQL with an
  isolated schema per test, including a concurrent migration test.
- `make test` runs with `-race -shuffle=on`; CI also runs `go vet`, gofmt,
  `go mod tidy -diff`, `golangci-lint` v2, Markdown linting with rumdl,
  PostgreSQL integration tests, Buf lint/format/breaking/generation drift
  checks, `govulncheck`, and a container boot smoke test.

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
- The gRPC health service (`grpc.health.v1.Health`) backed by the same database
  readiness checker as `/readyz`; Check and Watch report `NOT_SERVING` when the
  database is unavailable.

HTTP responses include `Cache-Control: no-store` in addition to security
headers. HTTP request bodies are limited by `http.max_body_bytes` without
duplicate buffering, and requests are bounded by configured read-header, read,
write, idle, and handler timeouts. The process handles `SIGINT`, `SIGTERM`, and
`SIGQUIT`, stops servers gracefully, then closes the database and flushes
tracing in deferred cleanup.

A dedicated `caelum migrate` subcommand loads the same configuration, applies
all pending versioned migrations, logs completion, and closes the database
connection. Use it as a pre-deploy job when `db.auto_migrate=false` is set on
application pods. `caelum migrate status [--json] [--check]` reports applied and
pending embedded migrations, with `--check` exiting non-zero when pending work
exists; `caelum migrate --dry-run` previews pending migrations without applying
them. CLI execution uses a signal-aware context (`SIGINT`/`SIGTERM`) so pings and
migration operations can be canceled cleanly. Protect `/metrics` at the ingress
or service mesh if metrics should not be publicly reachable. The Kratos
Channelz admin service is blocked with a gRPC middleware; reflection remains
controlled by `grpc.reflection`.
SQLite readiness probes share the single connection pool and can be delayed
under long-running queries; use PostgreSQL for multi-instance deployments.

Authentication and authorization are intentionally not part of this service;
deploy behind an authenticated gateway or add an identity-aware middleware
before exposing write endpoints publicly. Use TLS termination at the ingress or
service mesh, and keep gRPC reflection disabled in production unless needed for
debugging.
