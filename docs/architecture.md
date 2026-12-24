# Architecture

## System boundaries

AgentBench is a modular monolith, not an observability distribution. The Go process serves the embedded React build, private JSON API, authenticated collector ingestion and OTLP HTTP/JSON receiver. PostgreSQL stores all durable state. A separate collector process is optional for unattended local or remote collection.

## Data flow

1. An official adapter or user import produces metadata.
2. The adapter decodes only supported fields. Sensitive content is never copied into a canonical event.
3. Validation enforces bounded identifiers, timestamps, numbers, batch/body sizes and data-quality values.
4. Stable source/event IDs and SHA-256 fingerprints provide idempotency. Source precedence avoids aggregate/session and metrics/logs duplication.
5. Two workers consume a 256-batch queue. A full queue returns backpressure rather than allocating without bound.
6. PostgreSQL commits normalized events and upserted session/project mappings transactionally.
7. Analytics SQL unions official daily aggregates with detailed events and applies ownership/date/filter constraints. PostgreSQL performs aggregation/downsampling; the browser receives at most 1,000 time buckets or 5,000 resource samples.
8. Ingestion publishes coalesced SSE invalidations. Clients refetch queries and retain a 30-second polling fallback.

## Canonical identity

Provider, harness, model, billing account, host, project and session are independent. A session stores the original provider/model identifiers and source version. Model aliases are a presentation concern and are not used to rewrite source IDs. Collector identity maps to one owner and host and grants ingestion only.

## Storage

- `users`, `auth_sessions`, `security_events`: private account state.
- `hosts`, `collectors`, `projects`: ownership and enrollment.
- `agent_sessions`, `usage_events`, `daily_usage`: canonical observations and source precedence.
- `resource_samples`: bounded host/harness measurements.
- `subscriptions`, `pricing_rates`, `quota_snapshots`: fixed and hypothetical billing inputs.
- `git_snapshots`, `quality_reports`, `benchmark_*`: engineering outcomes.
- `imports`, `notifications`, `settings`: operational state.
- `otel_checkpoints`: cumulative numeric series state, updated with the events it produced.
- `user_totp`, recovery codes, `webhooks`: encrypted or hashed secrets.
- `share_links`: hashed tokens and what each public summary may show.

`BIGINT` stores token counts and micro-USD. SQL `NULL` represents unavailable. Monetary subscription prices use minor units. Events include source, source version, collection method, observed/ingested timestamps and data quality. Indexes cover owner/time, dimension and session access.

## Security boundaries

Browser sessions and collector credentials are separate. Session cookies cannot ingest and collector tokens cannot read analytics. Every private query includes owner scope. Git execution is a fixed `git log` argv against a registered canonical path; no user string reaches a shell. Benchmark definitions are data, not executable specifications.

The public site is a landing page, a demo that never calls the API, and the summaries that users publish. Serving the SPA is not authorization; every private API independently requires authentication. NGINX, Cloudflare and optional edge access controls are additive, not substitutes.

## Resource model

Backend limits: 512 MiB systemd memory, 100% CPU quota, 128 tasks, 32 pool connections configured in code, 16 role connections in production, 1–4 MiB request bodies, two ingestion workers, 256 queued batches and 100 events per batch. Retention uses 5,000-row batches and at most 20 batches per category per run.

Collector limits: 128 MiB memory, 25% CPU quota, 64 tasks, 60-second OpenCode interval, 30-second resource interval, 2,000-event spool and 15-second HTTP timeout. Idle collectors sleep on timers and maintain only two idle HTTP connections.

## Failure behavior

- Full ingestion queue: HTTP 429 with retry guidance.
- Slow SSE consumer: intermediate updates skipped; ingestion continues.
- Collector offline: bounded spool and retry; data the server calls invalid is discarded rather than retried forever; refused credentials keep the queue.
- Invalid cumulative histogram: rejected with guidance to use delta.
- Database failure: no success response; generic client error and structured server log without raw telemetry.
- Broken adapter: its import fails independently; other adapters/routes remain available.
- Graceful shutdown: HTTP stops accepting, in-flight requests receive a bounded shutdown interval, background context is canceled and PostgreSQL closes.
