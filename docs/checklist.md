# Implementation checklist

Status legend: `[ ]` pending, `[~]` in progress, `[x]` implemented and checked, `[!]` blocked with explanation.

## Phase 0 — Discovery and planning
- [x] Read applicable instructions and inspect existing repository.
- [x] Assess VPS resources, toolchains, ports, service and proxy conventions.
- [x] Verify installed OpenCode CLI and official V2 stats/API surfaces.
- [x] Verify current Claude Code and Gemini CLI OTLP documentation.
- [x] Record architecture, privacy boundaries and resource budgets.
- [x] Confirm existing Cloudflare catch-all and DNS for `usage.micutu.com`.

## Phase 1 — Foundation
- [x] Go module, configuration, PostgreSQL migrations and structured logging.
- [x] React/Vite/Tailwind frontend shell and professional design system.
- [x] Health/readiness, static asset embedding and graceful shutdown.
- [x] Foundational tests and commit.

## Phase 2 — Authentication and privacy
- [x] First-run owner bootstrap, login/logout, password and account settings.
- [x] Argon2id, opaque sessions, secure cookies, CSRF and rate limiting.
- [x] Ownership isolation, security events and privacy regression tests.

## Phase 3 — Telemetry ingestion
- [x] Canonical nullable usage schema and allowlisted validation.
- [x] Batch ingestion, deduplication, checkpoints and bounded backpressure.
- [x] Collector enrollment, scoped credentials, heartbeat and revocation.
- [x] JSON/JSONL/CSV imports, previews, history and safe exports.
- [x] OTLP HTTP JSON metrics/logs with strict attribute filtering.

## Phase 4 — OpenCode integration
- [x] Official daily stats and historical session API import normalized without treating full-range aggregates as daily values.
- [x] Incremental sanitized session metadata via official read-only API.
- [x] Passive snapshots and SSE updates; no global plugin/configuration changes.
- [x] Fixture and real-import verification.

## Phase 5 — Additional integrations
- [x] Claude Code OTLP mapping and opt-in documentation (synthetic receiver tests; user exporter opt-in remains).
- [x] Gemini CLI OTLP mapping and opt-in documentation (synthetic receiver tests; user exporter opt-in remains).
- [x] Codex CLI OTLP mapping, verified with records from the real client and a synthetic model server.
- [x] Codex official `exec --json` structured-export import, without invoking paid commands.
- [x] Honest compatibility matrix.

## Phase 6 — Analytics foundation
- [x] Overview, token time series, model/provider/harness comparisons.
- [x] Session explorer, details, filtering, sorting, pagination and export.
- [x] Project filters, data-quality labels and accessible chart alternatives.

## Phase 7 — Live monitoring and profiling
- [x] Authenticated SSE with heartbeat, bounded updates and polling fallback.
- [x] Session timing/tool/error views and resource monitoring.
- [x] Correct attribution/stale-state labels.

## Phase 8 — Subscriptions and pricing
- [x] Subscription CRUD (current plan state; full historical plan editor remains future work).
- [x] Manual quota snapshots and conditional-projection documentation.
- [x] Effective-dated prices and tested integer micro-USD cost engine.
- [x] Subscription efficiency analytics.

## Phase 9 — Projects, Git and quality
- [x] Explicit project registration and read-only Git snapshots.
- [x] Bounded JUnit/LCOV/SARIF summary imports.
- [x] Engineering outcomes views and attribution limitations.

## Phase 10 — Benchmarks
- [x] Definitions, manual runs, reproducibility metadata and acceptance outcomes.
- [x] Result import and comparison charts; advanced repeated-run variance analysis remains future work.

## Phase 11 — Collector
- [x] Linux collector, batching, offline buffer, exponential backoff and host samples.
- [x] Cross-builds and checksums; host sampling is tested on Linux, macOS and Windows.

## Phase 12 — Operations
- [x] Notifications, retention, administration, imports/exports and user controls.
- [x] Resend integration with disabled/unconfigured state; no production email sent.

## Phase 13 — UX
- [x] Responsive/mobile layouts, accessibility and keyboard navigation.
- [x] Dark/light/system themes and English/Romanian localization.
- [x] Public landing, login and useful no-data onboarding.

## Phase 14–16 — Verification and delivery assets
- [x] Backend/frontend/unit/integration/E2E/security/privacy tests.
- [x] go vet, race detector and dependency vulnerability checks.
- [x] Measured idle/ingestion/query/storage performance in `docs/performance.md`.
- [x] GitHub Actions, API docs, deployment/backup/runbook documentation.

## Phase 17 — Production
- [x] Dedicated least-privilege PostgreSQL role/database.
- [x] Dedicated non-root systemd runtime with resource limits.
- [x] AgentBench-only NGINX virtual host and origin TLS.
- [x] Verify HTTPS, authentication, security headers, ingestion and private caching.
- [x] Remove synthetic smoke data; no unrelated service was modified or restarted by AgentBench operations.
- [x] Final implementation report, final commit/push and CI result confirmation.

## Corrective functional audit — 2026-12-10
- [x] Reproduce root download on loopback/public and fix HTML MIME without proxy workarounds.
- [x] Complete asset MIME/HEAD/path/cache/missing-asset behavior and backend HTTP regressions.
- [x] Start browser coverage at `/`, verify assets/React/nested routes and capture real screenshots.
- [x] Keep SSE alive beyond 30 seconds and verify public reconnection/heartbeat behavior.
- [x] Audit and fix retention, scoped deletion, imports, currency grouping, Git, locale/timezone and logout workflows.
- [x] Add secure one-time password recovery with optional Resend delivery.
- [x] Add Linux process/host I/O counters, deltas and PID-reset safeguards.
- [x] Implement official OpenCode Go quota sync with explicit `Usage:Read` configuration.
- [x] Reconcile real Kimi/DeepSeek usage and verify collector restart idempotency.
- [x] Run three Chromium workflows, race/vet/security scans and public authenticated production verification.
- [x] Confirm final GitHub Actions and close the corrective report.

## Current resume point

Production is operational at `https://usage.micutu.com`. Backend and collector are active, real OpenCode telemetry is collected, and the synthetic production smoke source has been deleted. GitHub Actions run `48453455602` is green and `docs/implementation-report.md` contains the final evidence and limitations.

No global OpenCode configuration was changed. NGINX was reloaded only after successful validation. Cloudflare tunnel configuration was not changed. DocForge and unrelated services were not modified, restarted or interrupted by AgentBench operations.
