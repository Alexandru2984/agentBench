# AgentBench Security and Functional Audit

- **Date:** 2026-12-14
- **Baseline revision:** `8b66c84` (`main`)
- **Scope:** Go HTTP API (`internal/api`, `internal/auth`, `internal/config`, `internal/notify`, `internal/adapters`, `internal/telemetry`, `internal/store`), collector binary (`cmd/agentbench-collector`), React frontend (`web/src`), NGINX/systemd deployment configuration (`deploy/`), and CI pipeline (`.github/workflows/ci.yml`).
- **Methodology:** Full static source audit, trust-boundary data-flow tracing, authorization matrix review, validation/parser boundary verification, frontend XSS/URL review, and integration verification against an isolated ephemeral PostgreSQL instance. No live production database or running service was modified during auditing.

## Confirmed Security Findings

### [CRITICAL] F-01: Struct Validation Completely Bypassed in `decodeStrict`
- **Location:** `internal/api/ingest.go:71-84` (affects 19 mutating endpoints across `operations.go`, `billing.go`, `projects.go`, `benchmarks.go`, `collectors.go`, `recovery.go`, `resources.go`, `ingest.go`, `opencode_go.go`)
- **Evidence:** `decodeStrict` uses `json.NewDecoder` with `DisallowUnknownFields()`, but never calls `binding.Validator.ValidateStruct(destination)`. All `binding:"..."` struct tags (`required`, `oneof`, `eq=DELETE`, `gte`, `lte`, `max`, `min=12`, `email`, `uuid`, `alphanum`, `url`) are silently ignored.
- **Impact:**
  - `DELETE /api/v1/data` can delete owned data or an entire account without `confirmation: "DELETE"` (`eq=DELETE` ignored).
  - `PATCH /api/v1/admin/users/:id` accepts arbitrary `role` strings (violating `oneof=owner admin member`).
  - `PATCH /api/v1/settings` accepts invalid retention intervals (e.g. `0` or negative days), arbitrary `locale`, and arbitrary `timezone`.
  - `POST /api/v1/subscriptions` accepts negative `price_minor`, arbitrary `billing_cycle`, and unbounded strings.
  - `POST /api/v1/auth/password-reset/confirm` bypasses `min=12` at JSON decoding (caught only later in `HashPassword`), while `requestPasswordReset` accepts invalid emails.
- **Recommended Fix:** Invoke `binding.Validator.ValidateStruct(destination)` inside `decodeStrict` after decoding and verify EOF; migrate `bootstrap`, `login`, and `changePassword` from unbounded `ShouldBindJSON` to `decodeStrict`.
- **Status:** Remediated in Stage 1.

### [HIGH] F-02: Admin-to-Owner Privilege Escalation in User Management
- **Location:** `internal/api/operations.go:238-269` (`updateUser`)
- **Evidence:** `PATCH /api/v1/admin/users/:id` is guarded by `requireAdmin()` (allowing both `owner` and `admin`), and accepts `role: "owner"`. It only prevents demoting/disabling an existing `owner` or modifying oneself; an `admin` can promote a `member` account to `owner` or disable/demote another `admin`.
- **Impact:** Horizontal and vertical privilege escalation from `admin` to `owner`.
- **Recommended Fix:** Only `owner` may assign the `owner` role or modify `owner`/`admin` users; `admin` may only activate/deactivate `member` accounts. Record `security_events` for all administrative role and status changes.
- **Status:** Remediated in Stage 1.

### [HIGH] F-03: Cross-Tenant SSE Broadcast Leak and Unbounded SSE Connections
- **Location:** `internal/api/live.go:14-86` (`liveBroker`, `live`, `publishChange`)
- **Evidence:** `liveBroker.clients` is a single global map without user partitioning. `publishChange(ctx, userID)` broadcasts `{"type":"telemetry_changed","user_id":userID,...}` to every connected SSE client across all tenants. No per-user or global connection cap exists.
- **Impact:** Authenticated users receive other tenants' `user_id` values and real-time activity timestamps; a single user can open unbounded SSE connections and exhaust file descriptors or reverse-proxy worker connections.
- **Recommended Fix:** Partition `liveBroker` by `userID`, enforce strict per-user (8) and global (256) connection caps (returning `429`), omit unnecessary `user_id` from SSE frames, and close user SSE streams on logout, password change, or deactivation.
- **Status:** Remediated in Stage 1.

### [HIGH] F-04: Stored Unsafe URL Scheme (`javascript:` / `data:`) in Pricing `source_url`
- **Location:** `internal/api/billing.go:129`, `web/src/pages/Billing.tsx:159`
- **Evidence:** Go's `url` validator accepts non-HTTP schemes such as `javascript:` or `data:`. The frontend renders `<a href={price.source_url} target="_blank" rel="noreferrer">` without scheme validation.
- **Impact:** Stored unsafe link injection (mitigated in part by strict CSP `script-src 'self'`, but still allows unsafe schemes and lacks `noopener`).
- **Recommended Fix:** Require `http` or `https` scheme with non-empty host on the backend and validate URLs with a `safeExternalURL` helper (`rel="noopener noreferrer"`) in the frontend.
- **Status:** Remediated in Stage 1 & 2.

### [HIGH] F-05: Arbitrary Local Repository Probing and Insufficient Git Hardening
- **Location:** `internal/api/projects.go:33-74, 113-120`
- **Evidence:** Any authenticated user (including non-admin `member`) can register an arbitrary absolute filesystem path as `repository_path`. `registeredRepository` reveals directory/Git existence via distinct errors, and `collectGitStats` runs `git` under the service account (`micu`) without disabling `core.fsmonitor`, `core.hooksPath`, or system config.
- **Impact:** Local filesystem existence probing and unauthorized read-only Git inspection of unrelated repositories on the VPS; potential risk if a repository config specifies `core.fsmonitor`.
- **Recommended Fix:** Restrict local `repository_path` registration to `owner`/`admin`, support an optional `AGENTBENCH_ALLOWED_REPO_ROOTS` allowlist, reject dash-prefixed paths, and harden `git` execution with `-c core.fsmonitor=false -c core.hooksPath=/dev/null -c safe.bareRepository=explicit`, `GIT_CONFIG_NOSYSTEM=1`, and `GIT_ALLOW_PROTOCOL=`.
- **Status:** Remediated in Stage 1.

### [MEDIUM] F-06: Per-Account Login Brute-Force, Password-Reset Email Bombing, and Missing Failure Audit
- **Location:** `internal/api/server.go:67-70, 305-314`, `internal/api/auth_handlers.go:51-68`, `internal/api/recovery.go:9-28`
- **Evidence:** `loginRateLimit` keys only on `ClientIP` (10/min), allowing distributed brute-force against a target account and distributed email bombing on `/auth/password-reset/request`. Failed logins and password reset requests are not logged to `security_events`.
- **Recommended Fix:** Add per-email rate limiting on login (10/10m) and password-reset requests (3/15m), record `login_failed`, `password_reset_requested`, `collector_enrolled`, `collector_revoked`, and `session_revoked` in `security_events`, and enforce same-origin checks (`Origin`/`Sec-Fetch-Site`) on cookie-authenticated mutations.
- **Status:** Remediated in Stage 1.

### [MEDIUM] F-07: Missing HSTS / COOP / CORP Headers, Non-Random Request IDs, and Shutdown Channel Panic
- **Location:** `internal/api/server.go:52-57, 162-175, 269-271`
- **Evidence:**
  - `randomID()` uses `time.Now().Format("000000")`, which literally emits `-000000` on every request.
  - `X-Request-ID` allows arbitrary printable characters beyond `\r\n`.
  - `Strict-Transport-Security`, `Cross-Origin-Opener-Policy`, and `Cross-Origin-Resource-Policy` are not sent.
  - `Server.Close()` closes `s.ingest` directly, which can panic (`send on closed channel`) if `ingestEvents` writes concurrently during shutdown.
- **Recommended Fix:** Generate `requestID` with `crypto/rand` (16 bytes hex), validate incoming `X-Request-ID` against `^[A-Za-z0-9._-]{8,64}$`, emit HSTS when `CookieSecure=true` plus COOP/CORP headers, and guard shutdown via `sync.Once` + context cancellation without closing `s.ingest` under active writers.
- **Status:** Remediated in Stage 1.

### [MEDIUM] F-08: Unchecked UUID Parameters Causing 500 Internal Server Errors & Missing `DisallowUnknownFields` on JSON Imports
- **Location:** `internal/api/resources.go:86-89`, `internal/api/benchmarks.go:126-129`, `internal/api/quality.go:158-163`, `internal/api/imports.go:88-116`
- **Evidence:** Malformed UUIDs in query/path parameters trigger PostgreSQL cast errors (500) instead of 400/404. `events-json` and `events-jsonl` imports do not set `DisallowUnknownFields()`, silently dropping unknown sensitive fields instead of rejecting them.
- **Recommended Fix:** Validate UUID inputs strictly before querying and enable `DisallowUnknownFields()` on canonical event imports.
- **Status:** Remediated in Stage 1 & 2.

## Confirmed Functional & Data Integrity Bugs

### [HIGH] B-01: Subscription Creation/Edit Silently Saves Price as `$0.00`
- **Location:** `web/src/pages/Billing.tsx:131`
- **Evidence:** `delete raw.price;` executes *before* `Math.round(Number(raw.price) * 100)`, producing `NaN` -> `null` -> `0` minor units in Go.
- **Status:** Remediated in Stage 2.

### [HIGH] B-02: Subscription Cost-Per-Session Inflated by 100x & Overflow Risk
- **Location:** `internal/api/billing.go:254-261`
- **Evidence:** `monthly` is already stored in minor units (cents), yet `monthly * 100 / *sessions` multiplies by 100 again, reporting 100x the actual cost per session. `monthly * 1_000_000 / *tokens` risks `int64` overflow for large prices. Additionally, `sessions` in `subscriptionAnalytics` summed `daily_usage.sessions` only, ignoring OTLP/Codex/JSON sessions in `agent_sessions`.
- **Status:** Remediated in Stage 2.

### [MEDIUM] B-03: Session Explorer Ignores Global Date Range & Raw UUIDs in Dimension Comparisons
- **Location:** `internal/api/analytics.go:206-210, 229-245`
- **Evidence:** `listSessions` ignores `from` and `to` query parameters sent by the frontend and does not escape SQL LIKE wildcards (`%`, `_`). `dimensionAnalytics` returns raw `project_id` and `host_id` UUIDs instead of human-readable aliases/names. Timezone `'Europe/Bucharest'` is hardcoded instead of respecting `identity.User.Timezone`.
- **Status:** Remediated in Stage 2.

### [MEDIUM] B-04: CSV Import Double-Counts Invalid Rows, LCOV CRLF Failure, and Write-Only Quality Reports
- **Location:** `internal/api/imports.go:199-219`, `internal/api/quality.go:114-136`
- **Evidence:** Invalid numeric cells in `parseUsageCSV` increment `rejected` without skipping the row. `parseLCOV` fails on `\r\n` line endings. No `GET /api/v1/quality-reports` endpoint exists to inspect uploaded quality summaries.
- **Status:** Remediated in Stage 2.

### [LOW] B-05: Frontend Reactivity & UX Defects
- **Location:** `web/src/components/Chart.tsx:205-226`, `web/src/components/Layout.tsx:284-304`, `web/src/pages/Recovery.tsx:8`, `web/src/pages/Operations.tsx:241`
- **Evidence:** ECharts instances do not repaint when switching Dark/Light theme; topbar live status is hardcoded instead of reflecting real `EventSource` state; `codex-cli` is missing from global harness filters; password reset token remains in browser URL/history; Imports page CSV export ignores active global filters.
- **Status:** Remediated in Stages 2 & 4.

## Limitations & Out-of-Scope Notes
- Production service binaries and live PostgreSQL database on the host were intentionally not mutated during this audit; all integration and E2E verifications run against an isolated ephemeral PostgreSQL cluster.
- Cloudflare Tunnel and host NGINX configurations (`deploy/nginx/usage.micutu.com`) were inspected read-only and confirmed to enforce Cloudflare origin validation (`$from_cloudflare_origin`), `real_ip` resolution, and `Cache-Control: no-store` on `/api/`.
