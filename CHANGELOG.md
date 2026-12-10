# Changelog

All notable changes are documented here in English.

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
