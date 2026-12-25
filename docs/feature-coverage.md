# Feature coverage matrix

Updated 2026-12-25 for 0.4.0. “Verified” means a real HTTP/browser/integration workflow, not merely the presence of a route or table.

| Area | Status | Evidence / limitation |
|---|---|---|
| Public landing and root `/` | Implemented and verified | Chromium on the public domain; HTML MIME, React, no download |
| SPA routes/assets/MIME/HEAD/cache | Implemented and verified | Backend observable HTTP tests, public nested routes and missing-asset 404s |
| Authentication/bootstrap/logout | Implemented and verified | Production login/logout and synthetic ownership/CSRF tests |
| Password change/recovery | Implemented and verified | One-time hashed reset token, expiry/reuse/session-revocation tests; production email not sent |
| TOTP/recovery codes | Implemented and verified | Browser workflow and integration tests; needs `AGENTBENCH_ENCRYPTION_KEY` |
| Public demo | Implemented and verified | All 19 pages at two widths in Chromium, without API requests |
| Forecast and unusual days | Implemented and verified | Unit and integration tests; needs 7 full days of data |
| Webhooks | Implemented and verified | Signature and address-guard tests; no message was sent to a real Discord or Slack channel |
| Public links, badge, year in review | Implemented and verified | Browser workflow, revocation and privacy tests |
| Overview/dashboard/charts | Implemented and verified | Production Chromium with real OpenCode data and ECharts canvas |
| Live monitoring/SSE | Implemented and verified | Two heartbeats in 40.6s locally; public `readyState=1` after 35s |
| Session explorer/details/timeline | Implemented and verified | Synthetic E2E and real Kimi/DeepSeek sessions; cumulative timing limitations shown |
| Token/model/provider/harness analytics | Implemented and verified | Aggregation/source-precedence tests and current official OpenCode reconciliation |
| OpenCode historical/incremental import | Implemented and verified | Official stats/API, restart idempotency and real current-day reconciliation |
| Claude Code OTLP | Requires user configuration | Synthetic receiver tests; official exporter not enabled globally |
| Gemini CLI OTLP | Requires user configuration | Synthetic receiver tests and prompt-free configuration documentation |
| Codex CLI OTLP | Requires user configuration | Records exported by the real client against a synthetic model server |
| Codex CLI JSONL | Implemented and verified | Official fixture parser; no Codex invocation |
| OpenCode Go official quota | Requires user configuration | Official endpoint/parser implemented; needs explicit `Usage:Read` key in server environment |
| Host CPU/memory/load/disk | Implemented and verified | Real Linux samples; Windows in CI; macOS last tested on a real runner on 2026-12-25 |
| Harness logical and host block I/O | Implemented and verified | Real cumulative values and per-sample/daily deltas; not NAND wear |
| Precise per-session resource attribution | Blocked by shared-process architecture | Shared OpenCode service is reported at harness level only |
| Physical SSD NAND wear | Not implemented | procfs/block counters cannot establish physical endurance |
| Projects and read-only Git | Implemented and verified | Explicit registration and actual isolated/read-only snapshot workflow |
| JUnit/LCOV/SARIF imports | Implemented and verified | Parser and browser JUnit workflow; unsafe XML test |
| Subscription management | Implemented and verified | E2E CRUD; grouped currency totals, no mixed-currency arithmetic |
| Pricing/API-equivalent cost | Implemented and verified | Historical integer micro-USD tests; USD-only pricing input |
| Manual quota snapshots | Implemented and verified | E2E snapshots and provider-reported/manual distinction |
| Benchmark definitions/runs/comparison | Implemented and verified | Definition/run/outcome workflow |
| Collectors/hosts/revocation | Implemented and verified | Enrollment and real heartbeat/restart deduplication |
| Canonical imports/exports | Implemented and verified | Bounded imports, duplicate handling and CSV download |
| Notifications/Resend alerts | Implemented and verified | Budget, spike, offline and renewal alerts; production email not sent |
| Administration/settings/retention/deletion | Implemented and verified | E2E administration, locale/timezone, retention and scoped deletion tests |
| English/Romanian themes/mobile | Implemented and verified | Every interface text and API error has a Romanian text; no English left on demo pages; dark/light and mobile overflow checks |
| Accessibility/keyboard | Implemented and verified | Keyboard palette, accessible chart table and labeled controls; no formal WCAG audit |
| Firefox/WebKit runtime | Insufficiently tested | Chromium is required and verified; other engines were not run |
| Repeated-run statistical analysis | Implemented and verified | Wilson interval, median, spread and frontier with unit tests |
| Full plan-history editor/invitations | Not implemented | Current plan CRUD and owner/admin status only |
| Advanced quality-history dashboard | Partially implemented | Quality summaries are imported; richer historical analytics remain |
| Non-Linux collector runtime | Partially implemented | Host figures and spool are tested on Windows in CI, and on macOS last on 2026-12-25; per-harness figures are Linux only |
| Backup/restore | Implemented but restore not performed | Production `pg_dump` and manifest verified; destructive restore intentionally not run |

Provider-restricted or undocumented collection is not treated as an implementation target. Unsupported metrics remain unavailable rather than fabricated.
