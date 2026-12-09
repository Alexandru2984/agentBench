# AgentBench implementation plan

## Environment baseline (2026-12-09)

- Existing private GitHub repository: `Alexandru2984/agentBench`, branch `main`.
- Linux production VPS, 10 CPUs, 60 GiB RAM (32 GiB available), 83 GiB free disk, load average approximately 2.8.
- Go 1.26.8, Node.js 24.16.0, npm 11.13.0, PostgreSQL 18.7, NGINX 1.28.3, cloudflared 2026.11.2 and Docker 29.10.1 are installed.
- OpenCode 2.5.0 uses a shared loopback service. Its documented read-only CLI/API surfaces will be used; no global configuration or active session storage will be changed.
- Claude Code 2.1.340 and Gemini CLI 0.47.0 document official OpenTelemetry exporters. Codex CLI 0.174.0 structured output is limited to explicit user exports; no automatic paid invocation is performed.
- Cloudflare already resolves `usage.micutu.com` and the existing tunnel forwards unknown hostnames to local HTTPS NGINX. Only an AgentBench NGINX virtual host and origin certificate are needed.
- PostgreSQL, NGINX, cloudflared and unrelated applications remain shared infrastructure. AgentBench receives a dedicated database, role and systemd service.

## Architecture

AgentBench is a modular Go monolith serving a React single-page application and a versioned JSON API. PostgreSQL is the only datastore. A separate Go collector binary performs explicitly enabled, allowlisted local collection and bounded HTTPS ingestion. The server embeds SQL migrations and frontend production assets.

```mermaid
flowchart LR
  OC[OpenCode CLI/API] --> C[AgentBench collector]
  CC[Claude Code OTLP] --> R[Authenticated OTLP/HTTP receiver]
  GC[Gemini CLI OTLP] --> R
  EX[User JSON/JSONL/CSV exports] --> I[Import pipeline]
  C -->|TLS + scoped bearer token| API[Go/Gin API]
  R --> API
  I --> API
  API --> N[Normalization, validation, deduplication]
  N --> DB[(Dedicated PostgreSQL database)]
  API --> SPA[React/TypeScript dashboards]
  GIT[Explicitly registered repositories] -->|read-only Git commands| API
```

### Backend boundaries

- `internal/config`: validated environment configuration and conservative defaults.
- `internal/store`: pgx pool, migrations, parameterized persistence and ownership filters.
- `internal/auth`: Argon2id passwords, opaque database-backed sessions, CSRF, rate limits and scoped collector credentials.
- `internal/telemetry`: canonical nullable usage model, strict allowlists, normalization, fingerprints and deduplication.
- `internal/adapters`: OpenCode stats/session imports, OTLP JSON and bounded generic imports.
- `internal/analytics`: time buckets, totals, percentiles, cost and data-quality metadata.
- `internal/pricing`: integer micro-USD arithmetic and effective-dated prices.
- `internal/git`: registered-project-only, read-only, timeout-bounded Git statistics.
- `internal/api`: REST transport, SSE, consistent errors, pagination and security middleware.
- `cmd/agentbench-collector`: enrollment, heartbeat, batching, retry and optional host resource samples.

### Frontend

React, strict TypeScript, Vite, Tailwind CSS, TanStack Query, React Router and Apache ECharts. A compact observability design system provides responsive navigation, accessible forms/tables/dialogs, dark/light/system themes, English/Romanian messages, global filters, explicit empty/loading/error states and accessible chart tables. Production views never generate demonstration telemetry.

## Data correctness and privacy invariants

1. Unknown numeric values remain SQL `NULL`; zero is only an observed zero.
2. Token categories preserve source semantics. Canonical `input_tokens` excludes separately reported cache tokens where the source contract says so. Total processed tokens are calculated from documented components, not by blindly adding reasoning twice.
3. Every usage row records source, source version, collection method, observation/ingestion time and data-quality classification.
4. Stable source IDs plus SHA-256 fingerprints and database uniqueness constraints make retries idempotent. Aggregate imports use source/date/dimension keys and never masquerade as sessions.
5. Prompts, responses, reasoning text, source code, command arguments, environment variables, credentials, raw files and arbitrary OTLP attributes are rejected or discarded at the boundary. Only numeric metadata and allowlisted bounded identifiers survive.
6. API-equivalent cost uses integer micro-USD, effective dates and explicit missing-price behavior. It is never labeled actual spend or savings.
7. Wall-clock duration, summed operation time and active-time union are separate. Session inactivity does not prove completion.
8. Git commit attribution is temporal/estimated, never authorship proof. Repository operations are read-only.
9. Every private query includes `user_id`; collectors can ingest only for their enrolled owner/host and cannot read analytics.

## Resource budgets

- Backend: loopback only, systemd `MemoryMax=512M`, `CPUQuota=100%`, 32 PostgreSQL connections maximum, 8 idle, 10-second normal request timeout, 1 MiB normal JSON body, 4 MiB OTLP body, 100-event batches.
- Ingestion: bounded queue of 256 batches, two workers, per-collector and per-user rate limits, explicit 429/backpressure responses.
- Background retention: one worker, hourly schedule, batches of 5,000 rows, resource samples retained 7 days by default, detailed events 90 days, aggregates 400 days.
- Collector: 30-second default host sampling, 60-second OpenCode aggregate collection, 100-event batches, bounded 2,000-event disk spool, exponential backoff capped at five minutes.
- Development: at most two parallel Go test/package jobs and four frontend build workers; no stress tests against production.
- Browser tests: one worker against isolated PostgreSQL databases and synthetic fixtures only.

## Delivery sequence

1. Foundation, migration, configuration, logging, health and frontend shell.
2. Authentication, authorization, security middleware and privacy tests.
3. Canonical ingestion, OpenCode import, OTLP/HTTP JSON, collector enrollment and deduplication.
4. Overview, session explorer, token/model/harness analytics, filters, exports and SSE.
5. Subscriptions, quota snapshots, effective-dated pricing and cost analytics.
6. Projects/Git, quality imports and manually initiated benchmark workflows.
7. Resource monitoring, collector management, retention, imports, notifications and administration.
8. Responsive/accessibility/localization refinement and end-to-end coverage.
9. Security/performance verification, CI and complete documentation.
10. Dedicated production database/service/NGINX deployment, public HTTPS and smoke tests.

Each stage includes focused tests and a scoped commit. The checklist in `docs/checklist.md` is the resume point after interruptions. A final evidence-based report will distinguish implemented, tested, unavailable and unverified behavior.
