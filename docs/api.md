# HTTP API

Base path: `/api/v1`. JSON errors have the form:

```json
{"error":{"code":"validation_error","message":"Human-readable summary"},"request_id":"..."}
```

Normal bodies are limited to 1 MiB, ingestion/OTLP to 4 MiB. Date ranges use `YYYY-MM-DD` or RFC3339 and are capped at 366 days. Pagination uses `page`/`page_size` (maximum 100). Private responses are `Cache-Control: no-store`.

## Authentication

- `GET /auth/status` — closed-registration/bootstrap state.
- `POST /auth/bootstrap` — first owner only; subsequent calls return 409.
- `POST /auth/login` — creates an opaque cookie session and returns a CSRF token.
- `POST /auth/logout` — destroys the current session.
- `GET /auth/session` — current user.
- `POST /auth/csrf` — rotates and returns a CSRF token.
- `POST /auth/password` — changes password and revokes all sessions.
- `GET /auth/security-events` — current user's security history.

Cookie-authenticated mutations require `X-CSRF-Token`. Login and bootstrap have IP rate limits.

## Collector-only ingestion

All require `Authorization: Bearer SCOPED_COLLECTOR_TOKEN`; dashboard cookies are not accepted.

- `POST /ingest/events` — `{"events":[...]}`, 1–100 canonical events; returns accepted/duplicates/rejected.
- `POST /ingest/opencode/stats` — official daily stats JSON.
- `POST /ingest/opencode/sessions` — up to 100 sanitized session snapshots.
- `POST /ingest/resources` — 1–100 resource samples.
- `POST /ingest/heartbeat` — version and bounded error category.
- `POST /otlp/v1/metrics`, `/otlp/v1/logs` — OTLP HTTP/JSON only.

Collector tokens have no analytics permissions. Full queues/rate limits return 429. Arbitrary attributes/content are rejected or discarded.

## Analytics and sessions

All require a valid user cookie.

- `GET /overview?from&to&provider&model&harness&project&host`
- `GET /analytics/tokens?bucket=hour|day|week|month&...filters`
- `GET /analytics/dimensions?dimension=model|provider|harness|project|host&...filters`
- `GET /analytics/subscriptions?...filters`
- `GET /sessions?page&page_size&q&sort&order&provider&model&harness&project&host&status`
- `GET /sessions/:id`, `/sessions/:id/timeline`
- `GET /live` — authenticated SSE with heartbeats and coalesced invalidations.
- `GET /resources?from&to&host`
- `GET /export/usage.csv?...filters` — bounded to 100,000 aggregate rows and spreadsheet-safe.

## Collectors, integrations and imports

- `GET/POST /collectors`, `DELETE /collectors/:id`
- `POST /hosts`
- `GET /integrations`, `POST /integrations/opencode/collect`
- `POST /imports` — multipart `file`, `source`, `preview`; maximum 4 MiB.
- `GET /imports`
- `POST /quality-reports` — bounded JUnit/LCOV/SARIF multipart summary.

The collector credential is returned only at enrollment. Raw imports are not retained.

## Projects and benchmarks

- `GET/POST /projects`, `DELETE /projects/:id`
- `POST /projects/:id/git-snapshot` — fixed read-only Git metadata for a registered path.
- `GET /git-snapshots`
- `GET/POST /benchmarks`
- `GET/POST /benchmark-runs`, `PATCH /benchmark-runs/:id`

Benchmark APIs register metadata only; they never execute agents or arbitrary commands.

## Billing and operations

- `GET/POST /subscriptions`, `PATCH/DELETE /subscriptions/:id`
- `GET/POST /pricing`, `DELETE /pricing/:id`
- `GET/POST /quotas`
- `GET /notifications`, `POST /notifications/:id/read`
- `GET/PATCH /settings`
- `POST /retention/run`
- `DELETE /data` — `scope`, optional `id`, and `confirmation=DELETE`.
- `GET /admin/users`, `PATCH /admin/users/:id` — owner/admin only; self-lockout prevented.

## Health

- `GET /healthz` — process liveness.
- `GET /readyz` — PostgreSQL readiness and bounded queue depth/capacity.

Health endpoints expose no credentials or private telemetry. Detailed errors remain in structured server logs without raw payloads.
