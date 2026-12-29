# AgentBench

[![CI](https://github.com/Alexandru2984/agentBench/actions/workflows/ci.yml/badge.svg)](https://github.com/Alexandru2984/agentBench/actions/workflows/ci.yml)

Self-hosted usage, cost and benchmark tracking for AI coding agents. AgentBench records what Claude Code, OpenCode, Gemini CLI and Codex CLI use across your projects and machines, without storing prompts, responses, source code or provider credentials.

**[Try the demo](https://usage.micutu.com/demo)**: the whole interface with invented data, in your browser, no account needed.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="web/public/img/overview-dark.webp">
  <img alt="AgentBench overview with tokens per day, a month-end forecast, an activity calendar and budgets" src="web/public/img/overview-light.webp">
</picture>

## What it measures

- **Usage:** input, output, cache-read, cache-write and reasoning tokens, requests/turns where exposed, sessions, harness-reported costs and coverage.
- **Sessions:** harness/provider/model/project/host identity, observed states, wall-clock duration, recent activity, errors, tools and available request timing.
- **Comparisons:** time-series and model/provider/harness/project/host distributions with source precedence and no subjective rankings.
- **Forecast and budgets:** a month-end projection with a range, notes about unusual days, and daily or monthly limits on tokens, cost and errors.
- **Alerts:** in the app, by email, in Discord, in Slack or through signed webhooks.
- **Sharing:** revocable public summaries, a README badge and a year in review, without project names.
- **Local resources:** host CPU, memory and disk on Linux, macOS and Windows; shared-harness RSS/CPU on Linux, plus logical process I/O and host block-layer read/write counters with per-sample/daily deltas and explicit attribution limits.
- **Engineering outcomes:** read-only Git activity, bounded JUnit/LCOV/SARIF summaries and versioned manual benchmark runs.
- **Value:** fixed subscriptions, manual quota snapshots, effective-dated API-equivalent prices and observed cost/usage ratios.
- **Operations:** two-factor authentication, collector enrollment, rotation and revocation, system status, SSE updates with polling fallback, imports/exports, retention, notifications, administration and security events.

Unknown measurements remain unavailable. Zero is an observed zero. Missing prices are not free. API-equivalent estimates are not actual spend or savings. Tokens, commits, lines and tool calls are not presented as productivity scores.

## Integration coverage

| Integration | Mechanism | Historical | Live | Status |
|---|---|---:|---:|---|
| OpenCode 2.5.x | Official `opencode stats --json` and read-only local HTTP API | Yes | Passive snapshots | Implemented |
| Claude Code 2.1.x | Official OpenTelemetry over authenticated OTLP HTTP/JSON | New telemetry only | Yes, opt-in | Implemented receiver; user configuration required |
| Gemini CLI 0.47.x | Official OpenTelemetry over authenticated OTLP HTTP/JSON | New telemetry only | Yes, opt-in | Implemented receiver; user configuration required |
| Codex CLI 0.179.x | Official OpenTelemetry logs over HTTP/JSON, or `codex exec --json` JSONL | Explicit exports | Yes, after opt-in | Implemented |
| Other harnesses | Canonical JSON/JSONL/CSV | Explicit exports | Collector API | Generic adapter, not claimed native support |

No private account scraping, undocumented hosted APIs, credential extraction, TLS interception, subscription probing or automatic paid agent invocation. See [provider integrations](docs/provider-integrations.md) and [compliance](docs/compliance.md).

## Architecture

AgentBench is a modular monolith with one PostgreSQL database and a lightweight collector.

```mermaid
flowchart LR
  OC[OpenCode CLI/API] -->|allowlisted metadata| C[Go collector]
  CC[Claude Code] -->|OTLP HTTP/JSON| R[Authenticated receiver]
  GC[Gemini CLI] -->|OTLP HTTP/JSON| R
  CX[Codex CLI] -->|OTLP HTTP/JSON or JSONL import| R
  C -->|HTTPS + scoped token| API[Go / Gin API]
  R --> API
  API --> N[Validation · normalization · deduplication]
  N --> DB[(Dedicated PostgreSQL)]
  API --> SPA[React · TypeScript · ECharts]
  GIT[Explicit repositories] -->|read-only bounded Git| API
```

- **Backend:** Go, Gin, pgx, embedded/versioned SQL migrations, `slog`, Argon2id and opaque database sessions.
- **Frontend:** React, strict TypeScript, Vite, Tailwind CSS, TanStack Query, Apache ECharts and accessible local component primitives.
- **Collector:** Go, bounded spool, batching, exponential retry, procfs on Linux and scoped ingestion-only credentials.
- **Deployment:** one non-root systemd service, optional collector service, loopback HTTP behind NGINX and the existing Cloudflare Tunnel.

## Repository layout

```text
cmd/agentbench/             Server entry point
cmd/agentbench-collector/   Lightweight collector and OS-specific resources
internal/adapters/          OpenCode, Codex and OTLP normalization
internal/api/               HTTP transport, analytics and background work
internal/auth/              Passwords, sessions, CSRF and collector identity
internal/config/            Validated environment configuration
internal/notify/            Optional Resend delivery
internal/secretbox/         Encryption of stored TOTP seeds and webhook URLs
internal/stats/             Forecast and benchmark statistics
internal/store/             PostgreSQL pool and embedded migrations
internal/telemetry/         Canonical events, pricing and timing correctness
internal/webhook/           Webhook delivery that only reaches public addresses
web/src/                    React application and tests
web/src/demo/               Invented data and the in-browser API behind /demo
web/e2e/                    Browser tests
deploy/                     systemd, NGINX and backup assets
docs/                       Architecture, API, operations and compliance
.github/workflows/          Build, test, race, vulnerability and cross-build CI
```

## Requirements

- Go 1.26 or a compatible toolchain supported by `go.mod`.
- Node.js 24 and npm for frontend builds.
- PostgreSQL 15+ (`UNIQUE NULLS NOT DISTINCT` is required); production verified on PostgreSQL 18.
- Linux for the server. Collectors also run on macOS and Windows, where they report host figures but not per-harness ones.
- NGINX and Cloudflare Tunnel only for the documented public deployment; they are not development dependencies.

## Local development

### 1. Create a dedicated database

Use a role and database dedicated to AgentBench. Do not reuse another application's role or database.

```sql
CREATE ROLE agentbench LOGIN PASSWORD 'REPLACE_WITH_A_LONG_RANDOM_VALUE' CONNECTION LIMIT 16;
CREATE DATABASE agentbench OWNER agentbench;
ALTER ROLE agentbench SET statement_timeout = '15s';
ALTER ROLE agentbench SET idle_in_transaction_session_timeout = '10s';
```

### 2. Configure

```bash
cp .env.example .env
chmod 600 .env
# Replace every placeholder. For shell sourcing, quote values containing spaces.
set -a; . ./.env; set +a
```

The application reads process environment variables, not `.env` directly. Never commit `.env`.

| Variable | Default | Purpose |
|---|---|---|
| `AGENTBENCH_ENV` | `development` | `production` enforces secure cookies |
| `AGENTBENCH_LISTEN` | `127.0.0.1:18120` | Loopback address and port |
| `AGENTBENCH_DATABASE_URL` | required | Dedicated PostgreSQL URL |
| `AGENTBENCH_PUBLIC_URL` | local URL | External URL used in enrollment instructions, public links, the canonical address and the sitemap |
| `AGENTBENCH_ENCRYPTION_KEY` | empty | 32 random bytes in Base64 (`openssl rand -base64 32`). Enables two-factor authentication and webhooks |
| `AGENTBENCH_COOKIE_SECURE` | `false` | Must be `true` in production |
| `AGENTBENCH_TRUSTED_PROXIES` | `127.0.0.1` | Gin proxy allowlist |
| `AGENTBENCH_BOOTSTRAP_EMAIL` | empty | Optional first-owner email |
| `AGENTBENCH_BOOTSTRAP_PASSWORD` | empty | Optional first-owner password, 12+ characters |
| `AGENTBENCH_RETENTION_RESOURCE_DAYS` | `7` | Initial resource-sample retention |
| `AGENTBENCH_RETENTION_EVENT_DAYS` | `90` | Initial detailed-event retention |
| `AGENTBENCH_RETENTION_AGGREGATE_DAYS` | `400` | Initial daily-aggregate retention |
| `AGENTBENCH_ALLOWED_REPO_ROOTS` | empty | Comma-separated parent directories in which local repositories may be registered |
| `AGENTBENCH_OPENCODE_BINARY` | empty | Absolute path when `opencode` is not in the service `PATH` |
| `AGENTBENCH_OPENCODE_GO_API_KEY` | empty | Optional key with `Usage:Read` for official quota snapshots |
| `AGENTBENCH_RESEND_API_KEY` | empty | Optional dedicated Resend credential |
| `AGENTBENCH_EMAIL_FROM` | empty | Verified Resend sender |

Back up `AGENTBENCH_ENCRYPTION_KEY` separately from the database. If it is lost, stored TOTP seeds and webhook URLs cannot be read.

Bootstrap credentials create an owner only when no user exists. In development you can also open `/login` and create the first owner there; in production that form is closed and the environment is the only way. Public registration is always disabled.

### 3. Build and run

```bash
cd web
npm ci
npm run build
cd ..
go build -trimpath -o bin/agentbench ./cmd/agentbench
go build -trimpath -o bin/agentbench-collector ./cmd/agentbench-collector
./bin/agentbench
```

Vite development mode is available on loopback:

```bash
cd web
npm run dev
```

The Vite proxy expects the Go server on `127.0.0.1:18120`.

## OpenCode setup

### OpenCode Go official quota snapshots

The documented `https://opencode.ai/inference/go/v1/usage` endpoint is supported for rolling five-hour, weekly and monthly percentages. Create an explicit OpenCode Go API key with **Usage:Read** permission and set `AGENTBENCH_OPENCODE_GO_API_KEY` in the protected server environment. AgentBench never extracts the existing OpenCode OAuth/session credentials. Select an OpenCode subscription in **Quota snapshots** and choose **Sync official Go quota**. Without the key, manual snapshots remain available and the UI states the exact requirement. Rounded percentages are never converted into a fixed token allowance.


No global configuration, plugin, restart or session-file modification is required.

1. Sign in and select **Collect OpenCode** on the overview or integrations page.
2. AgentBench executes `opencode stats --days 0 --json` and reads paginated `/api/session` metadata through the official local API.
3. Official daily aggregates feed time series. Cumulative session snapshots feed Session Explorer. Same-day session snapshots are excluded when official daily aggregates exist, preventing double counting.
4. To collect unattended, enroll a collector and configure its environment as shown once in the UI.

OpenCode uses a shared background service. Resource usage is labeled harness-level and is never multiplied by the number of sessions. Session request timing and quota are unavailable unless an official source exposes them.

## Claude Code and Gemini CLI

The **Integrations** page produces opt-in environment examples with the current public endpoint and a placeholder collector token. Configure only a new shell or your own user settings; AgentBench does not modify global agent settings.

The receiver supports **OTLP HTTP/JSON**, not gRPC or protobuf. Configure:

- `OTEL_EXPORTER_OTLP_PROTOCOL=http/json` for Claude Code;
- `GEMINI_TELEMETRY_OTLP_PROTOCOL=http` for Gemini CLI;
- endpoint base `https://your-host/api/v1/otlp` (the routes append `/v1/metrics` and `/v1/logs`);
- `Authorization=Bearer YOUR_SCOPED_COLLECTOR_TOKEN`.

Keep all prompt, response, reasoning, tool-detail, tool-content and raw-body logging disabled. Gemini prompt logging must be explicitly set to `false`. Arbitrary resource/event attributes are discarded even if an exporter sends them.

## Codex CLI

For live collection, add this to `~/.codex/config.toml`. The **Integrations** page fills in your address:

```toml
[otel]
log_user_prompt = false
log_sse_deltas = false
exporter = { otlp-http = { endpoint = "https://your-host/api/v1/otlp/v1/logs", protocol = "json", headers = { Authorization = "Bearer YOUR_SCOPED_COLLECTOR_TOKEN" } } }

[otel.tool_result]
max_bytes = 0
```

Codex always adds command arguments to its tool events. AgentBench discards them on arrival, so send this stream only to a server you control.

To import a single run instead, save its documented JSONL:

```bash
codex exec --json "your task" > codex-run.jsonl
```

Import that file as **Codex exec --json JSONL**. Do not import a run that was already exported live, or its tokens are counted twice. AgentBench never starts Codex. It reads only thread/turn identifiers, token usage, sanitized item categories, exit status and error codes. Agent messages, reasoning text, commands and file-change contents are ignored.

Codex `input_tokens` includes `cached_input_tokens`; AgentBench subtracts cached input before computing total processed tokens. Reasoning remains included in output.

## Collector

Enrollment returns a one-time credential. Store it in a root-only environment file:

```sh
AGENTBENCH_SERVER=https://agentbench.example.com
AGENTBENCH_COLLECTOR_TOKEN=REPLACE_WITH_ONE_TIME_TOKEN
AGENTBENCH_SPOOL=/var/lib/agentbench/collector.spool
AGENTBENCH_OPENCODE_INTERVAL=60
AGENTBENCH_RESOURCE_INTERVAL=30
AGENTBENCH_OPENCODE_ENABLED=true
AGENTBENCH_RESOURCES_ENABLED=true
```

While OpenCode is unavailable, the collector retries after 1, 2, 4, 8 and then every 15 minutes. The counters are cumulative, so nothing is lost.

Remote servers require HTTPS; plain HTTP is accepted only on loopback. The spool contains only normalized allowlisted telemetry, is capped at 2,000 events and uses mode `0600`. Batches contain at most 100 events. Payloads the server calls invalid (400, 413, 415, 422) are logged by category and dropped. Everything else, including a refused credential, a full queue and network failures, stays queued for retry.

Collector credentials cannot authenticate to dashboard APIs and can be rotated or revoked independently. There is no remote shell, remote install, SSH key or host root requirement.

## Analytics definitions

`total_processed = input + output + cache_read + cache_write`. Reasoning is not added again unless a pricing schedule explicitly charges it separately. Cache-hit ratio is `cache_read / (input + cache_read + cache_write)` when the denominator is observed.

Source precedence:

1. Official OpenCode daily aggregates replace same-day OpenCode cumulative session snapshots for aggregate analytics.
2. Request-level OTLP logs replace same-session/day token metrics when both exist, preventing metrics/logs duplication.
3. Fingerprints and source/event uniqueness make retries idempotent. Cumulative OTLP counters use collector/series checkpoints; a first cumulative value is a baseline and a lower value is a reset.
4. OpenCode snapshots update one cumulative event per session rather than creating requests.

Timing values are client-observed end-to-end durations, not pure inference time. P99 requires 100 samples. Overlapping operations must not be summed as wall-clock activity. No output-speed benchmark is inferred from session totals.

See [metrics and methodology](docs/metrics.md).

## Subscriptions, quotas and pricing

Subscription prices are stored as integer minor currency units. API rates use integer micro-USD per million tokens with effective dates. Costs are calculated without floating-point financial accumulation.

- Fixed subscription fees and API-equivalent usage are separate.
- Shared plans do not get invented per-model billing.
- Cost ratios are based on observed telemetry and may be incomplete.
- Quota snapshots are manual unless an authorized API is implemented.
- Conditional projections are not official forecasts and rounded percentages cannot reveal token allowances.

## Benchmarks

Create a versioned definition, register an isolated fixture and model/harness configuration, start the agent manually, then record acceptance, timing and interventions. Import quality reports and compare runs across quality, time and observed usage.

The model comparison shows acceptance with a Wilson interval, the median and spread of time and tokens, and which models are not beaten on both quality and cost. Groups with few runs are marked as uncertain.

There is no automatic paid execution and no arbitrary shell endpoint. One run is not a universal ranking; environment differences and sample sizes remain visible.

## Testing

```bash
go test ./...
go vet ./...
cd web && npm test && npm run build
```

`npm run images` renders the landing page pictures, the social card and the icons again from the built demo.

PostgreSQL integration tests are opt-in and truncate only the explicitly named test database:

```bash
export AGENTBENCH_TEST_DATABASE_URL='postgres://agentbench:TEST_PASSWORD@127.0.0.1:5432/agentbench_test?sslmode=disable'
go test ./internal/api -v
```

Never point this variable at production. The suite covers authentication, CSRF, ownership isolation, ingestion, duplicate retries, source precedence, sensitive fixtures, Git metadata, XML safety and headers. See [testing](docs/testing.md).

## Production

Production assets are in `deploy/`. The verified target is `https://usage.micutu.com`, with a dedicated PostgreSQL role/database, non-root systemd runtime, loopback port `18120` and an AgentBench-only NGINX virtual host. The existing Cloudflare catch-all is reused; no tunnel route changes are required.

See [deployment and operations](docs/deployment.md), including backup, restore, rollback, credential rotation and smoke checks.

## Security and privacy

- Argon2id password hashing, optional two-factor authentication with recovery codes, opaque HttpOnly/SameSite=Strict cookies, session rotation on password change, CSRF tokens and login/ingestion rate limits.
- Owner-scoped SQL throughout private APIs and separate collector-only credentials.
- Strict JSON allowlists, numerical/time/size limits, bounded queues/workers and safe XML/CSV handling.
- Restrictive CSP, `nosniff`, denied framing, no-referrer, no-store private responses and trusted-proxy allowlisting.
- No prompts, responses, reasoning text, source code, command arguments, environment variables, credentials, raw sessions or arbitrary OTLP attributes.
- TOTP seeds and webhook URLs encrypted with AES-256-GCM; webhooks only reach public HTTPS addresses and carry an HMAC signature.
- Public links are stored as hashes, can expire and stop working as soon as they are revoked. Model names and cost appear only when chosen.
- Retention runs every hour and rolls eligible detailed events into daily aggregates before bounded deletion. Original agent data is never modified.

Read [security/threat model](docs/security.md) and [privacy/compliance](docs/compliance.md). Report vulnerabilities through [SECURITY.md](SECURITY.md).

## Known limitations

- OTLP gRPC/protobuf and cumulative histogram ingestion are not implemented; use delta histograms and HTTP/JSON. Cumulative numeric sums are checkpointed.
- Historical OpenCode session snapshots are cumulative, not per-request traces. Exact request timing and tool intervals require an event-level source.
- Per-harness CPU, memory and I/O are Linux only. Windows has no load average.
- Email verification and passkeys are not included.
- Emails and webhook messages are in English.
- Codex CLI does not export the full duration of a request, so only its time to first token is shown.
- Email requires a dedicated Resend credential and explicit opt-in. No email is sent when unconfigured.
- Benchmarks are manually initiated; repeated-run statistical analysis is descriptive and does not prove a universal model winner.
- AgentBench does not claim universal legal compliance or provider-contract clearance. Users remain responsible for their provider terms and configured sources.

See the requirement-by-requirement evidence in [feature coverage](docs/feature-coverage.md).

## Roadmap

1. Additional official event-level adapters with equivalent privacy guarantees.
2. Per-harness resource figures on macOS and Windows.
3. Saved report templates and a scheduled summary.
4. Passkeys.

Done since 0.2.0: macOS and Windows host sampling, collector enrollment for existing hosts, repeated-run statistics, TOTP with recovery codes, live Codex CLI telemetry and a complete Romanian interface.

## License

AgentBench is available under the [MIT License](LICENSE).

Major dependencies include Gin/pgx (MIT), Go `x/crypto` (BSD-3-Clause), React/Vite/Tailwind/TanStack (MIT), Apache ECharts (Apache-2.0), TypeScript (Apache-2.0) and Lucide (ISC). See [third-party components](docs/third-party-components.md).

## Contributing and changelog

See [CONTRIBUTING.md](CONTRIBUTING.md) and [CHANGELOG.md](CHANGELOG.md). Documentation and commit messages are English. Do not add credentials, real telemetry, private exports or agent attribution to commits.

## Production runtime isolation

Provision `svc-agentbench` as a non-login system user and group. After the ordinary web build and Go build, install both binaries as root-owned mode 0755 under `/opt/agentbench`, then install the two systemd templates in `deploy/`. The collector intentionally retains the owner identity for agent telemetry. Its private Unix socket permits the server to request only OpenCode snapshots, repository validation and bounded Git statistics. Configure `AGENTBENCH_LOCAL_REPO_ROOTS` on the collector for the authorized development roots. The server has no access to the owner home.
