# Changelog

All notable changes are documented here in English.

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
