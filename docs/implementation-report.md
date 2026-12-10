# AgentBench implementation report

Date: 2026-12-10
Production: <https://usage.micutu.com>
Repository: <https://github.com/Alexandru2984/agentBench>

## Implementation summary

AgentBench is implemented as a modular Go/Gin monolith with an embedded strict-TypeScript React frontend, a dedicated PostgreSQL database and a separate lightweight Go collector. It is a real production application using real official OpenCode metadata, not a static dashboard or token-counting demonstration.

### Implemented features

- Secure first-owner bootstrap, login/logout, Argon2id passwords, opaque expiring sessions, secure/HttpOnly/SameSite=Strict cookies, CSRF rotation/validation, password change with session revocation, closed registration, account roles/status and security history.
- Owner-scoped analytics and management APIs, separate revocable ingestion-only collector identities, login/ingestion throttling, consistent JSON errors and request IDs.
- Canonical nullable telemetry with provenance, source versions, collection methods, observation/ingestion timestamps and data-quality classifications.
- Bounded two-worker ingestion queue, 100-event batches, payload/time/number/field validation, stable fingerprints, database uniqueness, source precedence and cumulative numeric OTLP checkpoints.
- OpenCode official daily stats and incremental session snapshots; Claude Code/Gemini CLI OTLP HTTP/JSON mappings; Codex official `exec --json` JSONL imports; canonical JSON/JSONL/CSV imports and safe CSV exports.
- Overview, token time series and cache ratios, model/provider/harness/project/host comparisons, Session Explorer/details/timeline, latency percentiles, authenticated SSE and polling fallback.
- Linux host/shared-harness resource samples, collector heartbeat/offline state, bounded spool, exponential backoff and retry handling.
- Explicit project registration, read-only bounded Git snapshots, JUnit/LCOV/SARIF summary imports and attribution/quality caveats.
- Versioned benchmark definitions, manually registered runs, environment/reproducibility metadata, acceptance outcomes and quality/time/usage comparison views.
- Subscription CRUD, manual quota snapshots, effective-dated integer micro-USD pricing, API-equivalent cost coverage and observed-efficiency calculations.
- Configurable retention with aggregation before expiration, scoped deletion, import history, notifications and optional opt-in Resend email.
- Responsive dark/light/system UI, English/Romanian resources, global filters, collapsible/mobile navigation, keyboard command palette, accessible dialogs/tables/chart alternatives and useful empty states.
- systemd/NGINX/backup assets, CI, cross-compiled collector artifacts/checksums and English architecture/API/security/compliance/testing/performance documentation.

### Architectural decisions

- One service and PostgreSQL, rather than microservices, Redis, Kafka, Elasticsearch or TimescaleDB.
- Ordinary indexed PostgreSQL tables and precomputed daily aggregates where useful.
- Narrow official-format structs and field allowlists at the collection boundary, rather than persisting raw payloads and filtering later.
- Official OpenCode daily aggregates take precedence over same-day cumulative session snapshots. OTLP request logs take precedence over same-session/day token metrics when both exist.
- Integer micro-USD and minor currency units, not floating-point financial totals.
- Fixed read-only Git argv on explicitly registered canonical paths. No arbitrary shell endpoint or automatic paid benchmark execution.
- Loopback service behind the existing NGINX/Cloudflare architecture, with non-root systemd resource limits.

### Major dependencies

Go 1.26.11 toolchain, Gin 1.11, pgx 5.9.2, `x/crypto` Argon2id, React 19, TypeScript 5.9, Vite 7, Tailwind CSS 3, TanStack Query 5, Apache ECharts 6, Lucide, Vitest and Playwright. Dependencies are pinned in `go.sum` and `web/package-lock.json`; licenses are inventoried in `docs/third-party-components.md`.

### Remaining limitations and unimplemented features

- OTLP gRPC/protobuf and cumulative histogram ingestion are not implemented. Delta histograms and cumulative numeric sums are supported; cumulative histograms are explicitly rejected rather than miscounted.
- Collector runtime is validated on Linux only. Windows/macOS binaries are cross-compiled, not runtime-tested.
- OpenCode request-level traces, exact per-session resource attribution and official subscription quota are unavailable from the implemented sources. Shared-process usage remains harness-level.
- Claude Code and Gemini CLI receivers were tested with synthetic OTLP. Their official exporters were not enabled in the user's active global configurations.
- Password recovery/email verification, invitation workflows, TOTP and recovery codes are not included.
- Subscription editing stores current plan state, not a full visual plan-history editor. Quota projections are documented but not presented as official forecasts.
- Notifications currently cover collector-offline and upcoming renewal; advanced configurable token/resource/latency threshold rules and webhooks remain future work.
- Benchmarks are manually initiated. Advanced repeated-run median/variability/Pareto analysis is limited to the implemented comparison views.
- Quality import currently provides summary ingestion rather than a complete historical quality-query dashboard. Saved filters and richer administrative storage charts remain future work.
- Route-level frontend lazy loading can further reduce initial ECharts transfer for public visitors.
- No external penetration test or universal provider/legal compliance claim is made.

## Integration coverage

### OpenCode 2.5.0

- **Mechanism:** official `opencode stats --json` and read-only paginated local session API, with a configurable binary path.
- **Metrics:** sessions, pseudonymous projects, provider/model IDs, input/output/reasoning/cache tokens, steps/prompts, tool aggregates and harness-reported cost.
- **Unavailable:** aggregate request timing, per-session PID attribution and subscription quota unless separately supplied by an authorized source.
- **Historical:** official daily stats and historical session snapshots. Full-range aggregates are not mislabeled as daily data.
- **Live:** incremental passive snapshots and SSE refreshes; no global plugin or configuration activation.
- **Configuration:** none for local manual collection; unattended collection uses a scoped collector. Only OpenCode's own log directory is writable by the sandbox.
- **Privacy:** titles, locations, prompts, messages, metadata and credentials are not read into canonical records. Project aliases are hashed.
- **References:** <https://opencode.ai/docs/cli/> and <https://opencode.ai/docs/build/api/>, verified 2026-12-09.

### Claude Code 2.1.340

- **Mechanism:** official OpenTelemetry metrics/logs through authenticated OTLP HTTP/JSON.
- **Metrics:** mapped token categories, model/session, cost, request/tool timing and errors when emitted.
- **Unavailable:** historical pre-instrumentation data and content fields by design; gRPC/protobuf transport.
- **Historical/live:** new live telemetry after explicit user opt-in.
- **Configuration:** required. Documentation disables prompts, assistant responses, tool details/content and raw API bodies.
- **Privacy:** arbitrary attributes, host/account/repository IDs, paths and log bodies are discarded even if emitted.
- **Reference:** <https://code.claude.com/docs/en/monitoring-usage>, verified 2026-12-09.

### Gemini CLI 0.47.0

- **Mechanism:** official OpenTelemetry through authenticated HTTP OTLP.
- **Metrics:** available requests, tokens, sessions, tools, errors and timing.
- **Unavailable:** private account/subscription quotas and historical pre-instrumentation data.
- **Historical/live:** new live telemetry after explicit user opt-in.
- **Configuration:** required; `GEMINI_TELEMETRY_LOG_PROMPTS=false` is mandatory in the documented setup.
- **Privacy:** prompts, user email, installation/host identifiers and arbitrary resource/event attributes are excluded.
- **Reference:** <https://geminicli.com/docs/cli/telemetry/>, verified 2026-12-09.

### Codex CLI 0.174.0

- **Mechanism:** user-supplied official `codex exec --json` JSONL; AgentBench never invokes Codex.
- **Metrics:** thread/turn identifiers, token usage, selected tool categories, exit status and error codes.
- **Unavailable:** model/timestamps not present in the documented records, private quota and automatic live collection.
- **Historical/live:** manual historical imports only.
- **Configuration:** the user runs and exports Codex explicitly.
- **Privacy:** message text, reasoning, commands and file-change contents are ignored.
- **Reference:** <https://developers.openai.com/codex/noninteractive>, verified 2026-12-09.

Other harnesses can use canonical authenticated events/imports, but no native support is advertised for them.

## Data correctness

- Canonical total processed tokens are input + output + cache read + cache write. Reasoning is not added again. Codex cached input is subtracted from its documented inclusive input count.
- Unknown remains `NULL`; observed zero remains zero. OpenCode overall/model rows separate non-additive metadata from token totals.
- Generic retries use source/event uniqueness and fingerprints. OpenCode snapshots update one cumulative event per session. Daily official stats and metrics/logs precedence prevent double counting.
- Cumulative numeric series use collector/series checkpoints. The first value is a baseline; lower values are counter resets. A crash between checkpoint and event persistence can lose one delta, a known durability limitation documented in `docs/security.md`.
- Session state is not marked completed due to inactivity. Client request duration is not labeled pure inference. P99 requires 100 samples. Session token totals are never divided by session duration to create a fake inference benchmark.
- API-equivalent cost uses effective-dated rates and overflow-checked integer arithmetic. Missing category prices produce unpriced observations. Fixed subscriptions, provider/harness charges and hypothetical API-equivalent values remain separate.
- Shared subscriptions and shared processes are not allocated as exact per-model/session costs/resources. Git activity is not agent authorship and test/line/commit/token counts are not productivity scores.

## Testing actually executed

| Check | Result |
|---|---|
| `go test ./...` with `AGENTBENCH_TEST_DATABASE_URL` | Passed; all backend unit and real PostgreSQL integration tests |
| `go test -race ./...` with isolated PostgreSQL | Passed |
| `go vet ./...` | Passed |
| `govulncheck ./...` after dependency/toolchain upgrades | 0 vulnerabilities found in called code |
| `npm test` | 3 files, 8 tests passed |
| `npm run build` / strict TypeScript | Passed |
| `npm audit --omit=dev --audit-level=high` | 0 vulnerabilities |
| Playwright Chromium workflow | 1 comprehensive test passed (11 seconds): login, ingestion, session, subscription, pricing, quota, benchmark, JUnit, export, keyboard/mobile and deletion |
| Real OpenCode CLI/API collection | Passed; 2 sessions observed during initial verification, official stats normalized and model comparisons returned |
| Public production smoke | Passed; 401, ingestion 202, exact 175-token session, SSE 200, CSV, deletion 200 and zero residual sessions |
| Collector cross-builds | Linux amd64/arm64, Windows amd64, macOS amd64/arm64 built; only Linux runtime tested |
| GitHub Actions CI run `48453455602` | Passed: backend, race, vet, govulncheck, frontend, E2E and collector cross-builds |

Earlier test failures were fixed rather than weakened: login `Scan` mapping, pricing placeholder count, JUnit nullable UUID typing, subscription request boundary, React post-await form reset, and mobile off-canvas overflow/focus. Final assertions remained enabled.

Privacy tests used synthetic prompt/response/host/path fixtures and verified non-persistence. Ownership tests verified a second user receives 404 for another user's session and no telemetry. CSRF tests verified 403. Security-header tests verified no-store and CSP. Git tests used an isolated synthetic repository. No production account credentials, real private prompts or paid model calls were used.

## Security and privacy

The threat model and residual risks are detailed in `docs/security.md`. Controls include modern password hashing, generic authentication failures, throttling, CSRF, ownership predicates, separate collector scopes, token hashing/revocation, allowlists, body/queue/rate limits, safe XML/CSV, fixed Git argv, restrictive security headers and private no-store caching.

Dependency review initially found called-code vulnerabilities in the old Go toolchain, pgx, x/net, x/text and quic-go. The project was upgraded to Go 1.26.11, pgx 5.9.2, x/net 0.60, x/text 0.42 and quic-go 0.59.1; race/tests were rerun and govulncheck then found none in called code. npm production audit also found none.

Secrets are confined to mode-`0600` local environment files outside Git. No secrets, raw sessions or production telemetry were committed. Prompt/response/reasoning text, source code, command arguments, environment variables, credentials, raw imports/reports and arbitrary OTLP attributes are not persisted. Resend uses only a dedicated optional credential and explicit email opt-in; no production email was sent because no credential was configured.

Remaining risks include valid-looking telemetry injection after collector compromise, backup/operator security, source-format evolution, the cumulative-checkpoint durability limitation and the absence of an external penetration test.

## Performance

Full methodology is in `docs/performance.md`. On this shared VPS (10 CPUs, 60 GiB RAM, PostgreSQL 18.7, Go 1.26.11):

- 1,000 sequential synthetic events ingested in 1.064 seconds: 940.2 events/s.
- Batch median 104.4 ms, batch p95 112.4 ms (10 samples).
- Overview median 3.97 ms, p95 6.34 ms (20 samples).
- Database growth after migrations and 1,000 events: 2,700,464 bytes; final test DB 10,483,391 bytes. Test DB was dropped.
- Production backend RSS 26.8 MiB; collector RSS 16.8 MiB.
- Both services measured 0.000% CPU over a five-second intentional-idle window (below measurement precision).
- Backend binary 25.3 MiB; collector binary 6.4 MiB.
- ECharts chunk reduced from approximately 1,126 KiB to 576 KiB (196 KiB gzip); main app approximately 360 KiB (108 KiB gzip).

These are small bounded measurements, not maximum-capacity claims or aggressive production load tests.

## Deployment

- **Public URL:** <https://usage.micutu.com> — HTTPS verified.
- **Services:** `agentbench.service` and `agentbench-collector.service`, enabled and active under the unprivileged `micu` user.
- **Database:** dedicated `agentbench` role/database; connection limit 16, statement timeout 15 seconds and idle transaction timeout 10 seconds. `agentbench_test` and `agentbench_e2e` are isolated test databases; `agentbench_perf` was dropped after measurement.
- **Internal listener:** `127.0.0.1:18120`; no public development port.
- **Configuration:** `/home/micu/agentbench/.env` and `.env.collector` (mode 0600, values intentionally omitted).
- **systemd:** `/etc/systemd/system/agentbench.service` and `agentbench-collector.service`.
- **NGINX:** `/etc/nginx/sites-available/usage.micutu.com` and the enabled symlink. Configuration passed `nginx -t` before every reload.
- **TLS:** `/etc/letsencrypt/live/usage.micutu.com/`; certificate issued for this hostname and verified publicly.
- **Cloudflare:** existing DNS/tunnel catch-all reused; no tunnel, DNS, Access or global Cloudflare policy changes.
- **Authentication:** owner operational; unauthorized private API returns 401. CSRF and secure cookies verified.
- **Collector:** `vps-primary` enrolled on the existing `local` host, online with real heartbeat and resource samples.
- **Email:** implemented but unconfigured/disabled; no email sent.
- **Health:** readiness returns queue depth/capacity and PostgreSQL status. Public SSE returned `text/event-stream` and the connection heartbeat.

### Rollback

Stop only AgentBench, restore its previous binary and restart it. The frontend is embedded in the binary. Restore only `usage.micutu.com` for NGINX rollback, run `nginx -t`, then reload. Current migrations are additive and need not be dropped for application rollback. Restore database backups only after isolated validation. Revoke/recreate collector credentials independently. Backup/restore commands and credential rotation are in `docs/deployment.md`.

## Production infrastructure protection

Files/configurations created outside the repository specifically for AgentBench:

- `/etc/systemd/system/agentbench.service` and `agentbench-collector.service`, plus their systemd enablement symlinks.
- `/etc/nginx/sites-available/usage.micutu.com` and `/etc/nginx/sites-enabled/usage.micutu.com`.
- `/etc/letsencrypt/live/usage.micutu.com/`, the corresponding archive/renewal entries created by Certbot, and Certbot log entries.
- `/var/log/nginx/agentbench.access.log` and `agentbench.error.log` as used by the new virtual host.
- Dedicated AgentBench/test PostgreSQL roles/databases as described above.
- Temporary diagnostics under `/tmp/opencode`; no unrelated temporary files were cleaned.

No system packages were installed globally. Go's newer toolchain was downloaded through the Go toolchain mechanism and npm dependencies are project-local. No global Go, Node, Git, shell, OpenCode, SSH, firewall, Docker, Cloudflare or PostgreSQL service configuration was changed.

AgentBench and its collector were started/enabled. NGINX alone was reloaded after successful validation. PostgreSQL, Docker, cloudflared and unrelated services were not restarted. Cloudflare Tunnel configuration was not edited. Existing OpenCode configuration/session storage was not modified; only its official log directory is writable by the AgentBench sandbox.

DocForge files were not read or modified, and no DocForge command/process was run, stopped or restarted. Other production application files and databases were not modified. Verification of service state was read-only.

## Git

- **Repository:** <https://github.com/Alexandru2984/agentBench>
- **Branch:** `main`
- **Final commit:** recorded in the handoff addendum below.
- **Meaningful implementation commits:** 10 before this report; this report is the eleventh implementation commit. The repository also contains its pre-existing initial commit.
- **Push status:** all implementation milestones through `7978a82` were pushed. The final report is committed/pushed after CI confirmation.
- **Working-tree status:** clean after the final commit; ignored local environment files, binaries, spool and production telemetry are not tracked.
- **Attribution:** no LLM/agent attribution, generated-by metadata or co-author trailers were added.

## Handoff addendum

GitHub Actions run `48453455602` completed successfully after the backend asset-build workflow fix. Final application commit before this documentation report: `7978a82` (`Fix backend CI asset build`). This report is the final documentation milestone.

A production custom-format backup was created with `pg_dump` and its manifest was successfully read with `pg_restore --list` (113,902 bytes at verification time). No destructive restore was performed. The backup is stored outside Git under `/home/micu/agentbench/backups/`.
