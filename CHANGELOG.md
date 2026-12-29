# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- introduce Cobra and Viper with typed configuration loading and validation
- introduce Kratos v3 HTTP and gRPC servers with protovalidate validation
- introduce GORM with SQLite and PostgreSQL backends and structured query logging
- implement post, category, tag, and comment APIs with list pagination
- add post slug lookup/deletion, status management, and comment thread APIs
- link posts to categories and tag sets, exposing resolved category and tags in post responses
- enforce foreign keys, check constraints, and cascading deletes in the database schema
- expose category and tag timestamps
- add `GET /healthz` alongside the gRPC health service
- add Buf configuration and Makefile targets for protobuf tooling
- add structured `log/slog` logging with text/JSON formats and secret redaction
- add architecture documentation, fuzz tests, `govulncheck`, and CI security checks
- add request ID propagation, security headers, body limits, server timeouts, and readiness checks
- add optional OpenTelemetry OTLP tracing with graceful shutdown
- add configurable database pool settings and migration-on-start toggle
- add CI container build verification and SBOM/provenance attestations
- add a `caelum migrate` subcommand and health checker port
- add embedded versioned goose SQL migrations for SQLite and PostgreSQL
- add Prometheus `/metrics` endpoint and HTTP/gRPC request metrics middleware
- add PostgreSQL integration test suite and CI database service
- add startup database ping, SQLite WAL journaling, and query-aligned indexes
- add comment thread pagination, comment depth limits, and write-only email
  handling
- add PostgreSQL migration session locking and Markdown linting with rumdl

### Changed

- rename project from blog-go to Caelum (`github.com/pplmx/caelum`, `caelum` CLI, `CAELUM_*` env, `caelum.v1` proto namespace)
- migrate the framework from Kratos v2 to Kratos v3
- move the entry point to `cmd/caelum` and default config to `configs/config.yaml`
- organize persistence under `internal/data` with models in `internal/data/model`
- move application lifecycle wiring into `internal/app` and logging into `internal/logging`
- move protobuf sources and generated Go code into `api/caelum/v1`
- unify HTTP routes under `/api/v1` with plural resource names
- return full resources from create, get, update, and list responses
- make list pagination optional with explicit defaults and total counts
- make post updates full replacements of mutable fields and relations while preserving slugs
- filter post lists by author, category ID, tag ID, and status
- expose slugs and timestamps on category and tag resources
- restrict database drivers to canonical `sqlite` and `postgres` names
- use a proto-aware JSON codec compatible with Kratos v3's separated JSON codecs
- redact SQL string literals in structured database logs and use UTC timestamps
- move domain invariants into use cases, centralize config defaults, and share pagination/slug helpers
- keep readiness contracts inside their owning packages
- return consistent JSON errors for unknown routes and unsupported methods
- upgrade Go to 1.27 and dependencies to current releases
- use a multi-stage distroless Docker image
- expand CI with concurrency control, vet, shuffled race tests, proto drift
  checks, formatting, module tidiness, and PostgreSQL integration tests
- make category and tag updates single-statement atomic updates
- use matched HTTP route templates for operation labels in metrics, logs, and
  spans
- reject unknown configuration keys during decoding
- handle chunked oversized request bodies as HTTP 413
- redact cookies and API keys in structured logs and add a restrictive Content-Security-Policy header
- update README and architecture documentation for migrations, metrics, and PostgreSQL testing
- require Go 1.27.5 to include standard library security fixes
- replace archived Google Wire with an explicit composition root in
  `cmd/caelum/app.go` and remove generated Wire files and tool dependencies
- move HTTP request ID, metrics, tracing, and access logging to filters so bind
  errors, routing errors, probes, and body-limit failures are covered
- switch request body limiting to a single streaming read with a bounded decode
  deadline and reject unsupported response media types via JSON fallback
- disable StrictSlash redirects, block gRPC Channelz admin services, and back
  gRPC health with database readiness
- remove dead GORM schema tags and keep schema ownership in SQL migrations
- add Markdown CI checks and document unitless duration rejection, pool
  clamping, and PostgreSQL DSN requirements
- bind common Cobra flags through Viper with flag > env > file > default
  precedence, expose `NewViper`/`LoadWithViper`, validate positional arguments,
  and document shell completion support
- add `config validate` (text/JSON), `migrate status` (text/JSON and `--check`),
  and `migrate --dry-run`, plus signal-aware CLI cancellation and context-aware
  database startup/migration operations

### Fixed

- enforce protobuf validation rules with protovalidate in both HTTP and gRPC
- fix empty slug generation and preserve post slugs across updates
- return not-found and conflict errors instead of panics or empty responses
- migrate all models, keep SQLite connections consistent, and close the database on shutdown
- store comment content as text to support the declared maximum length
- remove soft-delete conflicts with unique name and slug constraints
- fix the Compose file and Docker release workflow
- reject incomplete post updates and map context cancellation/timeouts consistently
- use a database health ping at startup instead of failing lazily on the first query
- keep GORM SQL parameters out of logs so SQLite double-quoted literals cannot
  leak user content
- reject invalid UTF-8, NUL bytes, invalid emails/websites, and over 100 post
  tags consistently across transports and databases
- cap comment nesting and delete comment subtrees leaf-to-root so deep threads
  cannot exceed SQLite trigger depth
- serialize PostgreSQL migrations with an advisory session lock
- report gRPC conflict errors as AlreadyExists and sanitize request logs,
  panic recovery, HTTP tracing, and gRPC telemetry
- fix config defaults/test drift, duration parsing without units, negative
  value handling, implicit SQLite DSN on PostgreSQL, and metrics default tests
- remove comment emails from public responses and always send
  `Cache-Control: no-store`
- no longer log request payloads or internal error causes during panic recovery
  and request processing
- make migration status inspection read-only on fresh databases, restore HTTP
  read deadlines after body decoding, and reject unitless zero durations
- normalize Prometheus reason labels for raw gRPC status errors and avoid
  duplicate log context attributes

### Removed

- remove the external `github.com/pplmx/pb/blog` dependency
- remove Kratos v2 and its contrib validation middleware dependency
- remove the no-op tracing middleware from the Kratos v2 setup
- remove legacy category/tag description and count columns and legacy driver aliases
- remove legacy AutoMigrate schema adoption migrations and the unused `gen`
  Makefile alias
