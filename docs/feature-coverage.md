# Feature coverage matrix

Updated 2026-12-10 after the functional audit. “Verified” means a real HTTP/browser/integration workflow, not merely the presence of a route or table.

| Area | Status | Evidence / limitation |
|---|---|---|
| Public landing and root `/` | Implemented and verified | Chromium on the public domain; HTML MIME, React, no download |
| SPA routes/assets/MIME/HEAD/cache | Implemented and verified | Backend observable HTTP tests, public nested routes and missing-asset 404s |
| Authentication/bootstrap/logout | Implemented and verified | Production login/logout and synthetic ownership/CSRF tests |
| Password change/recovery | Implemented and verified | One-time hashed reset token, expiry/reuse/session-revocation tests; production email not sent |
| TOTP/recovery codes | Not implemented | Optional future account-security work |
| Overview/dashboard/charts | Implemented and verified | Production Chromium with real OpenCode data and ECharts canvas |
| Live monitoring/SSE | Implemented and verified | Two heartbeats in 40.6s locally; public `readyState=1` after 35s |
| Session explorer/details/timeline | Implemented and verified | Synthetic E2E and real Kimi/DeepSeek sessions; cumulative timing limitations shown |
| Token/model/provider/harness analytics | Implemented and verified | Aggregation/source-precedence tests and current official OpenCode reconciliation |
| OpenCode historical/incremental import | Implemented and verified | Official stats/API, restart idempotency and real current-day reconciliation |
| Claude Code OTLP | Requires user configuration | Synthetic receiver tests; official exporter not enabled globally |
| Gemini CLI OTLP | Requires user configuration | Synthetic receiver tests and prompt-free configuration documentation |
| Codex CLI JSONL | Implemented and verified | Official fixture parser; no Codex invocation |
| OpenCode Go official quota | Requires user configuration | Official endpoint/parser implemented; needs explicit `Usage:Read` key in server environment |
| Host CPU/memory/load/disk | Implemented and verified | Real Linux collector samples |
| Harness logical and host block I/O | Implemented and verified | Real cumulative values and per-sample/daily deltas; not NAND wear |
| Precise per-session resource attribution | Blocked by shared-process architecture | Shared OpenCode service is reported at harness level only |
| Physical SSD NAND wear | Not implemented | procfs/block counters cannot establish physical endurance |
| Projects and read-only Git | Implemented and verified | Explicit registration and actual isolated/read-only snapshot workflow |
| JUnit/LCOV/SARIF imports | Implemented and verified | Parser and browser JUnit workflow; unsafe XML test |
| Subscription management | Implemented and verified | E2E CRUD; grouped currency totals, no mixed-currency arithmetic |
| Pricing/API-equivalent cost | Implemented and verified | Historical integer micro-USD tests; USD-only pricing input |
| Manual quota snapshots | Implemented and verified | E2E snapshots and provider-reported/manual distinction |
| Benchmark definitions/runs/comparison | Implemented and verified | Definition/run/outcome workflow; advanced repeated-run variance remains partial |
| Collectors/hosts/revocation | Implemented and verified | Enrollment and real heartbeat/restart deduplication |
| Canonical imports/exports | Implemented and verified | Bounded imports, duplicate handling and CSV download |
| Notifications/Resend alerts | Partially implemented | Offline/renewal alerts implemented; advanced threshold rules/webhooks remain |
| Administration/settings/retention/deletion | Implemented and verified | E2E administration, locale/timezone, retention and scoped deletion tests |
| English/Romanian themes/mobile | Implemented and verified | Locale/timezone controls, dark/light and mobile overflow checks |
| Accessibility/keyboard | Implemented and verified | Keyboard palette, accessible chart table and labeled controls; no formal WCAG audit |
| Firefox/WebKit runtime | Insufficiently tested | Chromium is required and verified; other engines were not run |
| Advanced repeated-run statistical analysis | Partially implemented | Comparison charts exist; robust median/variability/Pareto analysis remains |
| Full plan-history editor/invitations | Not implemented | Current plan CRUD and owner/admin status only |
| Advanced quality-history dashboard | Partially implemented | Quality summaries are imported; richer historical analytics remain |
| Remote non-Linux collector runtime | Insufficiently tested | Cross-builds pass; only Linux runtime is verified |
| Backup/restore | Implemented but restore not performed | Production `pg_dump` and manifest verified; destructive restore intentionally not run |

Provider-restricted or undocumented collection is not treated as an implementation target. Unsupported metrics remain unavailable rather than fabricated.
