# HTTP API

Base path: `/api/v1`. JSON errors have the form:

```json
{"error":{"code":"validation_error","message":"Human-readable summary"},"request_id":"..."}
```

Normal bodies are limited to 1 MiB, ingestion/OTLP to 4 MiB. Date ranges use `YYYY-MM-DD` or RFC3339 and are capped at 366 days. Pagination uses `page`/`page_size` (maximum 100). Private responses are `Cache-Control: no-store`.

## Authentication

- `GET /auth/status` — closed-registration/bootstrap state.
- `POST /auth/bootstrap` — first owner only, and only in development; subsequent calls return 409.
- `POST /auth/login` — creates an opaque cookie session and returns a CSRF token. Accounts with two-factor authentication also need `code`, a TOTP or recovery code.
- `POST /auth/logout` — destroys the current session and closes active SSE streams.
- `GET /auth/session` — current user.
- `GET /auth/sessions` — lists active authenticated sessions with truncated IP prefixes (`/24` or `/48`).
- `DELETE /auth/sessions/:id` — revokes an owned session.
- `POST /auth/sessions/revoke-others` — revokes all other sessions for the current user.
- `POST /auth/csrf` — rotates and returns a CSRF token.
- `POST /auth/password` — changes password and revokes all sessions.
- `POST /auth/password-reset/request`, `POST /auth/password-reset/confirm` — one-time password recovery.
- `GET /auth/security-events` — current user's security history.
- `GET /auth/2fa`, `POST /auth/2fa/setup`, `/auth/2fa/enable`, `/auth/2fa/recovery-codes`, `/auth/2fa/disable` — state, setup, confirmation, new recovery codes and removal. Changes need the current password; available when `AGENTBENCH_ENCRYPTION_KEY` is set.

Cookie-authenticated mutations require `X-CSRF-Token` and pass same-origin (`Origin`/`Sec-Fetch-Site`) validation. Sign-in is limited per account and network (10 in 10 minutes) and per account (60 in 10 minutes); bootstrap and password reset have their own limits.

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
- `GET /analytics/insights?...filters` — period-over-period deltas, 26-week calendar heatmap, 7×24 punchcard, tool/error breakdowns and factual highlights.
- `GET /sessions?page&page_size&q&sort&order&from&to&starred&tag&provider&model&harness&project&host&status`
- `GET /sessions/:id`, `/sessions/:id/timeline`, `PATCH /sessions/:id/annotation`
- `GET /live` — per-user partitioned SSE (max 8 streams/user, 256 global) with heartbeats and coalesced invalidations.
- `GET /resources?from&to&host`
- `GET /export/usage.csv?...filters` — bounded to 100,000 aggregate rows and spreadsheet-safe.
- `GET /export/report.json?...filters` — structured summary, model breakdown and daily series JSON export.
- `GET/POST /saved-views`, `DELETE /saved-views/:id`
- `GET /analytics/forecast` — month-end projection of tokens and cost with a range, and unusual days.
- `GET /analytics/year?year=` — totals for the year in review.

## Public summaries

- `GET/POST /shares`, `DELETE /shares/:id` — manage links; the address is returned once.
- `GET /public/shares/:token` — the summary behind a link, without an account; 120 requests per minute per network.
- `GET /badge/:token.svg` (outside the base path) — README badge for the same link.

A summary never contains project, host or session names. Model names and cost are included only if the owner chose them.

## Collectors, integrations and imports

- `GET/POST /collectors`, `DELETE /collectors/:id`
- `POST /collectors/:id/rotate` — replaces the credential; the old one stops working at once.
- `POST /hosts`
- `GET /integrations`, `POST /integrations/opencode/collect`
- `POST /integrations/opencode-go/refresh` — administrators only; reads the official OpenCode Go usage and stores a five-hour, a weekly and a monthly snapshot for the subscription in `subscription_id`. Returns 503 without `AGENTBENCH_OPENCODE_GO_API_KEY` and 502 when the provider cannot be read.
- `POST /imports` — multipart `file`, `source`, `preview`; maximum 4 MiB.
- `GET /imports`
- `GET/POST /quality-reports`, `DELETE /quality-reports/:id` — bounded JUnit/LCOV/SARIF multipart summaries and history.

The collector credential is returned only at enrollment. Raw imports are not retained.

## Projects and benchmarks

- `GET/POST /projects`, `DELETE /projects/:id`
- `POST /projects/:id/git-snapshot` — fixed read-only Git metadata for a registered path.
- `GET /git-snapshots`
- `GET/POST /benchmarks`, `DELETE /benchmarks/:id`
- `GET/POST /benchmark-runs`, `PATCH/DELETE /benchmark-runs/:id`
- `GET /benchmarks/summary` — repeated-run statistics per model.

Benchmark APIs register metadata only; they never execute agents or arbitrary commands.

## Billing and operations

- `GET/POST /subscriptions`, `PATCH/DELETE /subscriptions/:id`
- `GET/POST /pricing`, `DELETE /pricing/:id`
- `GET/POST /quotas`
- `GET/POST /budgets`, `PATCH/DELETE /budgets/:id` — daily/monthly token, cost and error guardrails with live status.
- `GET /notifications`, `POST /notifications/:id/read`, `POST /notifications/read-all`
- `GET/POST /webhooks`, `PATCH/DELETE /webhooks/:id`, `POST /webhooks/:id/test`
- `GET/PATCH /settings`
- `POST /retention/run`
- `DELETE /data` — `scope`, optional `id`, and `confirmation=DELETE`; deleting everything also needs the password.
- `GET/POST /admin/users`, `PATCH /admin/users/:id` — owner/admin only; only owner can create users or manage administrator roles.
- `POST /admin/users/:id/reset-2fa` — owner only; turns off two-factor authentication for a user who lost access.
- `GET /admin/system` — revision, uptime, schema, queue, database size and configured features.

## Webhook signature

Generic webhooks carry `X-AgentBench-Signature: t=<unix time>,v1=<hex>`, where `v1` is the HMAC-SHA256 of `<unix time>.<body>` with the secret shown when the webhook was created. Compare in constant time and reject old timestamps.

## Health

- `GET /healthz` — process liveness.
- `GET /readyz` — PostgreSQL readiness.

Health endpoints expose no credentials or private telemetry. Detailed errors remain in structured server logs without raw payloads.
