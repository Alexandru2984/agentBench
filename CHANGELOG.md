# Changelog

All notable changes are documented here in English.

## Unreleased

### Fixed

- Page addresses with a slash at the end, such as `/demo/`, open the page instead of returning 404.
- The collector waits 1 to 15 minutes between attempts while OpenCode is unavailable, and asks for its process ID once instead of every 30 seconds. Each attempt started a new OpenCode server.
- The process ID lookup no longer passes the collector token to OpenCode and stops after 20 seconds.
- A process that an OpenCode command leaves behind is stopped with it. Before, it could keep the collector waiting past every timeout and delay its shutdown.
- Tests can no longer start the OpenCode installation of the machine they run on.

## 0.4.0 — 2026-12-25

### Added

- Live telemetry from Codex CLI over OTLP HTTP/JSON: tokens, cache, turns, tools, failures and retries.
- Complete Romanian interface, including errors and notes from the server. The language follows the browser, can be changed on public pages, and changes without losing what is on the page.
- MIT License.
- A systemd timer for a daily database backup. `deploy/backup.sh` reads the server's own configuration and verifies each dump.

## 0.3.0 — 2026-12-24

Deploy the server before the collectors: a 0.3.0 collector sends its UTC offset, which older servers reject. Migrations 006 to 010 run at startup.

### Security

- Registered repositories can no longer run programs: Git ignores repository-level signature, GPG and SSH helpers, gets a minimal environment, and its output is limited while it is read.
- The first owner can be created on the web only in development. The check and the insert are one transaction.
- Limit concurrent Argon2 work, limit sign-in per account and network as well as per account, group IPv6 clients by /64, and bound the memory of the limiter.
- Database errors during sign-in return 503 instead of "invalid credentials". A crash in a request handler returns 500 with a request ID.
- Live streams close as soon as their session is revoked or the password changes.
- Password reset tokens travel in the URL fragment, so they do not reach server or proxy logs. Reset work runs in a bounded background queue.
- Actions that touch the server's host (OpenCode collection, Go quota, Git snapshots) require an administrator.
- `AGENTBENCH_*` secrets are no longer passed to the `opencode` child process.
- Uploads are limited before they are parsed. Impossible LCOV and SARIF totals, NUL bytes and invalid UTF-8 are rejected.
- "Delete everything" keeps the owner account and asks for the password.
- `/readyz` no longer reveals the queue depth.

### Added

- Two-factor authentication with TOTP and single-use recovery codes, and credential rotation for collectors.
- Month-end forecast with a range, notes about unusual days, and one alert per collector outage.
- Webhooks for Discord, Slack and generic receivers, encrypted at rest and signed.
- Model comparison for repeated benchmark runs: Wilson intervals, medians, spread and the efficient frontier.
- Public summaries, a README badge, a year in review with a downloadable image, and a system status page.
- A demo at `/demo` that runs entirely in the browser with invented data.
- Host resource sampling on macOS and Windows, tested on both in CI.
- A prerendered landing page. Canonical address, social card, robots and sitemap follow `AGENTBENCH_PUBLIC_URL`; the application itself is not indexed.
- CodeQL analysis for Go and TypeScript.

### Changed

- New interface: one type scale and color system for light and dark, a compact top bar, tables that become records on phones, and chart colors checked for color-vision deficiencies.
- The default theme follows the system and applies before sign-in.
- Retention runs every hour on whole local days. Aggregation and deletion are one transaction, so totals do not change.
- `AGENTBENCH_RETENTION_*` now sets the defaults of new accounts, and any IANA timezone is accepted.
- Collectors keep telemetry when their credential is refused or a proxy fails, and drop it only when the payload is invalid.

### Fixed

- Rewrote the OTLP adapter: event names, cumulative counters and session merging follow the documented formats, and checkpoints are stored in the same transaction as their events. Migration 007 merges sessions that were split.
- Calendar dates, charts and heatmaps use the viewer's timezone. Weekdays in the calendar line up.
- Session counts respect the active filters.
- The collector starts on Windows; it used to fail while replacing its queue file.
- 22 list endpoints now report a database error instead of returning a partial list.
- CSV imports accept up to 10,000 usage rows instead of 100.
- Sizes labeled GiB and MiB were decimal and are now labeled GB and MB.

## 0.2.0 — 2026-12-14

### Security

- Enforce struct validation tags in `decodeStrict` across all mutating JSON endpoints and bound authentication request bodies to 16 KiB.
- Prevent admin-to-owner privilege escalation and cross-admin modifications; only `owner` can provision users or manage administrator roles.
- Partition SSE streams strictly per user (`userID`), enforce per-user (8) and global (256) connection caps, and terminate streams on logout, password reset/change and account deactivation.
- Restrict local Git `repository_path` registration to administrators with optional `AGENTBENCH_ALLOWED_REPO_ROOTS` confinement, and disable `core.fsmonitor`, `core.hooksPath`, system Git config and remote protocols during read-only stats collection.
- Require `http`/`https` schemes for `pricing_rates.source_url` on both backend and frontend (`safeExternalURL` + `rel="noopener noreferrer"`).
- Add per-account throttling for sign-in and password-reset requests, same-origin (`Origin`/`Sec-Fetch-Site`) checks on cookie mutations, cryptographic `X-Request-ID`, HSTS/COOP/CORP headers, strict UUID validation, and security event logging for failed logins, resets, collectors and admin actions.
- Remove shutdown race/panic on the ingestion channel and strip recovery tokens from browser URLs on mount.

### Fixed

- Fix subscription form bug where `delete raw.price` ran before reading the price value.
- Fix 100x inflation in subscription cost-per-observed-session calculation, use overflow-safe integer math for cost-per-million tokens, and include `agent_sessions` counts.
- Apply `from`/`to` date filters and escape SQL LIKE wildcards in Session Explorer; resolve human-readable project aliases and host names in dimension comparisons; respect per-user timezone in analytics and retention.
- Reject malformed numeric rows completely in CSV imports, enforce `DisallowUnknownFields` on canonical JSON/JSONL imports, support CRLF line endings in LCOV parsing, and fix PostgreSQL interval syntax in notification cooldown checks.
- Repaint ECharts charts automatically when toggling Dark/Light themes and include `codex-cli` in global harness filters.

### Added

- Budget guardrails (`/budgets`, `GET/POST/PATCH/DELETE /api/v1/budgets`) with live progress bars and automated 80%/100% alert generation.
- Operational insights (`GET /api/v1/analytics/insights`) with period-over-period delta badges, 91-day activity calendar heatmap, 7×24 hourly punchcard, and tool/error category breakdowns.
- Structured JSON report export (`GET /api/v1/export/report.json`), saved filter views (`/api/v1/saved-views`), quick date range presets (`Today`/`7D`/`14D`/`30D`/`90D`/`YTD`), and live SSE status + topbar notification center with `Mark all read`.
- Session annotations (bookmarks/stars, tags, operational notes) and side-by-side Session Comparison modal.
- Interactive What-If API Cost Simulator on Model Analytics, Head-to-Head Benchmark Comparison Matrix, session linking on benchmark runs, and benchmark/quality-report listing & deletion.
- Active session management (`GET/DELETE /api/v1/auth/sessions`, `POST /api/v1/auth/sessions/revoke-others`) with privacy-preserving `/24` or `/48` IP prefixes, plus owner-only user provisioning (`POST /api/v1/admin/users`).
- Interactive client-side Privacy Boundary Inspector on `/welcome`, mobile bottom navigation bar, mobile card table labels, PWA manifest, OpenGraph card, JSON-LD structured data, dynamic route titles/`noindex` guards, and expanded CI/E2E coverage.

## 0.1.1 — 2026-12-10

### Fixed

- Serve the root HTML entry as `text/html` instead of downloading it, with complete asset MIME, HEAD, cache and missing-asset handling.
- Keep SSE alive beyond the old global 30-second write timeout while bounding ordinary request contexts.
- Prevent orphan telemetry after scoped host/project deletion and report nonexistent deletion targets accurately.
- Fix PostgreSQL interval encoding in retention jobs.
- Fix subscription request filtering, pricing placeholder count, nullable quality-report associations and mixed-currency totals.
- Fix React logout navigation, post-await form reset, locale/timezone application, Git end-date handling and Git buttons for unregistered projects.
- Reject silent canonical-import truncation and non-USD API-equivalent pricing.

### Added

- Root/assets/HEAD regression tests and three real Chromium workflows, including production verification.
- Linux logical process I/O and host block-layer counters, per-sample/daily deltas and PID-reset handling.
- Official OpenCode Go rolling/weekly/monthly quota sync with an explicit `Usage:Read` key.
- Secure one-time password recovery tokens with expiry, session revocation and optional Resend delivery.

## 0.1.0 — 2026-12-09

### Added

- Go/Gin backend, strict React/TypeScript frontend and dedicated PostgreSQL schema/migrations.
- Private Argon2id authentication, opaque sessions, CSRF, ownership isolation and security events.
- Official OpenCode daily stats and incremental session metadata collection with source precedence.
- Claude Code/Gemini CLI authenticated OTLP HTTP/JSON ingestion and Codex official JSONL imports.
- Canonical JSON/JSONL/CSV imports, deduplication, safe exports and configurable retention.
- Overview, token/dimension analytics, Session Explorer, SSE live view and Linux resource monitoring.
- Subscriptions, quota snapshots, effective-dated API-equivalent pricing and efficiency analytics.
- Registered projects, read-only Git snapshots, JUnit/LCOV/SARIF imports and manual benchmark runs/comparisons.
- Bounded multi-host collector with enrollment, revocation, spool, heartbeat and systemd limits.
- Notifications with optional Resend delivery, administration, responsive themes and English/Romanian UI.
- Unit/integration/privacy/security tests, CI, cross-builds and production deployment assets.

### Known limitations

- OTLP HTTP/JSON only; cumulative histograms rejected.
- Linux resource runtime only; other collector targets are cross-compiled, not runtime-validated.
- No TOTP/password-recovery flow or automatic benchmark execution.
