# Changelog

All notable changes are documented here in English.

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
