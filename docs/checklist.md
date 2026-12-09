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
- [~] Go module, configuration, PostgreSQL migrations and structured logging.
- [~] React/Vite/Tailwind frontend shell and professional design system.
- [ ] Health/readiness, static asset embedding and graceful shutdown.
- [ ] Foundational tests and commit.

## Phase 2 — Authentication and privacy
- [ ] First-run owner bootstrap, login/logout, password and account settings.
- [ ] Argon2id, opaque sessions, secure cookies, CSRF and rate limiting.
- [ ] Ownership isolation, security events and privacy regression tests.

## Phase 3 — Telemetry ingestion
- [ ] Canonical nullable usage schema and allowlisted validation.
- [ ] Batch ingestion, deduplication, checkpoints and bounded backpressure.
- [ ] Collector enrollment, scoped credentials, heartbeat and revocation.
- [ ] JSON/JSONL/CSV imports, previews, history and safe exports.
- [ ] OTLP HTTP JSON metrics/logs with strict attribute filtering.

## Phase 4 — OpenCode integration
- [ ] Historical `stats --all --json` normalized import.
- [ ] Incremental sanitized session metadata via official read-only API.
- [ ] Passive event support where allowlisted; no global plugin/configuration changes.
- [ ] Fixture and real-import verification.

## Phase 5 — Additional integrations
- [ ] Claude Code OTLP mapping and opt-in documentation.
- [ ] Gemini CLI OTLP mapping and opt-in documentation.
- [ ] Codex explicit structured-export import, without invoking paid commands.
- [ ] Honest compatibility matrix.

## Phase 6 — Analytics foundation
- [ ] Overview, token time series, model/provider/harness comparisons.
- [ ] Session explorer, details, filtering, sorting, pagination and export.
- [ ] Project filters, data-quality labels and accessible chart alternatives.

## Phase 7 — Live monitoring and profiling
- [ ] Authenticated SSE with heartbeat, bounded updates and polling fallback.
- [ ] Session timing/tool/error views and resource monitoring.
- [ ] Correct attribution/stale-state labels.

## Phase 8 — Subscriptions and pricing
- [ ] Subscription and plan history CRUD.
- [ ] Manual quota snapshots and projections labeled as conditional.
- [ ] Effective-dated prices and tested integer micro-USD cost engine.
- [ ] Subscription efficiency analytics.

## Phase 9 — Projects, Git and quality
- [ ] Explicit project registration and read-only Git snapshots.
- [ ] Bounded JUnit/coverage/SARIF summary imports.
- [ ] Engineering outcomes dashboard and attribution limitations.

## Phase 10 — Benchmarks
- [ ] Definitions, manual runs, reproducibility metadata and acceptance outcomes.
- [ ] Result import, repeated-run summaries and comparison charts.

## Phase 11 — Collector
- [ ] Linux collector, batching, offline buffer, backoff and host samples.
- [ ] Cross-builds and checksums; runtime testing distinguished from compilation.

## Phase 12 — Operations
- [ ] Notifications, retention, administration, imports/exports and user controls.
- [ ] Resend integration with disabled/unconfigured state if no dedicated credential exists.

## Phase 13 — UX
- [ ] Responsive/mobile layouts, accessibility and keyboard navigation.
- [ ] Dark/light/system themes and English/Romanian localization.
- [ ] Public landing, login and useful no-data onboarding.

## Phase 14–16 — Verification and delivery assets
- [ ] Backend/frontend/unit/integration/E2E/security/privacy tests.
- [ ] go vet, race detector and dependency vulnerability checks.
- [ ] Measured idle/ingestion/query/storage performance.
- [ ] GitHub Actions, API docs, deployment/backup/runbook documentation.

## Phase 17 — Production
- [ ] Dedicated least-privilege PostgreSQL role/database.
- [ ] Dedicated non-root systemd runtime with resource limits.
- [ ] AgentBench-only NGINX virtual host and origin TLS.
- [ ] Verify HTTPS, authentication, security headers, ingestion and private caching.
- [ ] Remove synthetic smoke data and verify unrelated services remain untouched.
- [ ] Final implementation report, commit and push.

## Current resume point

Foundation implementation is next. No production infrastructure has been changed. No files outside `/home/micu/agentbench` have been created by this task.
