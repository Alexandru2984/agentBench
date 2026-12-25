# Testing

## Backend unit tests

- Argon2id round trips and malformed/short passwords.
- Configuration validation, secure production cookies and defaults.
- Token normalization, sensitive-field rejection, invalid timestamps/numbers and stable fingerprints.
- Cache/reasoning pricing, missing prices, very large counts, separate reasoning and integer arithmetic.
- Overlapping active-time union and percentile behavior.
- OpenCode/Codex official fixtures and privacy filtering.
- OTLP metric/log mapping, delta/cumulative markers, invalid temporality and sensitive-attribute discard.
- Collector spool bounds/recovery and loopback-only HTTP configuration.
- Read-only Git numeric metadata without commit-message persistence.
- JUnit/LCOV/SARIF summaries and unsafe XML entities.

## PostgreSQL integration tests

Set `AGENTBENCH_TEST_DATABASE_URL` to an isolated test database. Setup truncates `users` with cascade, so this variable must never reference production. Tests execute the real Gin server through `httptest` and real pgx migrations:

1. Owner bootstrap/login and one-time collector enrollment.
2. Authenticated ingestion, exact duplicates and sensitive fixture rejection.
3. Ownership isolation for a second user and CSRF rejection.
4. OpenCode official stats + same-day session snapshots without double counting.
5. Security headers and private cache controls.

## Frontend tests

Vitest/React Testing Library covers API cookie/CSRF behavior and errors, unknown/zero/duration formatting, stale states, actionable empty states, textual status and stable chart colors. Strict TypeScript and the Vite production build run separately.

## Frontend-serving regressions

`internal/api/frontend_test.go` exercises observable HTTP behavior with realistic embedded assets: root and index HTML MIME, HEAD, JS/CSS/SVG/manifest/font MIME, robots/sitemap, nested SPA routes, missing assets, API 404/no-store, method rejection, security headers and immutable/no-cache rules. These tests fail on the original `application/octet-stream` root defect.

`internal/api/live_test.go` holds an authenticated SSE connection through two heartbeats (over 40 seconds), covering the former global 30-second `WriteTimeout` defect.

## Browser end-to-end tests

`web/e2e` runs real Chromium workflows against `agentbench_e2e`: two-factor sign-in and collector rotation; webhooks, forecast and model comparison; public links, badge, year in review and system status; every demo page at desktop and phone width with no error, API request or horizontal overflow; every demo page in Romanian with no English text left; the landing page without scripts; root/landing/assets/authenticated dashboard; filters, themes, Session search/sort, Git, collectors, integrations, administration, locale/timezone, retention, logout and recovery; plus ingestion, Session Explorer, subscriptions, pricing, quotas, benchmarks, JUnit, CSV, keyboard/mobile and scoped deletion. It uses one worker and never touches production or paid providers. The Git workflow creates an isolated synthetic repository under `test-results/git-fixture`, so it is portable to GitHub-hosted runners. Expected 401 challenges, navigation aborts and CSP-blocked Cloudflare analytics are distinguished from application failures.

```bash
export AGENTBENCH_E2E_DATABASE_URL='postgres://agentbench:TEST_PASSWORD@127.0.0.1:5432/agentbench_e2e?sslmode=disable'
go build -o bin/agentbench ./cmd/agentbench
cd web
npx playwright install chromium
npm run test:e2e
```

`AGENTBENCH_E2E_PORT` moves the server and its artifacts, so several groups of specs can run at once on separate databases.

## CI

GitHub Actions starts isolated PostgreSQL 18 and runs `go vet`, `go test -race ./...`, backend/collector builds and govulncheck. Frontend CI runs `npm ci`, TypeScript, Vitest, build and production dependency audit. Collector CI cross-compiles Linux/Windows/macOS targets and generates SHA-256 checksums. The collector tests, including one that samples the real host, also run on a Windows runner. macOS is compiled but not tested in CI, because GitHub often has no free macOS runner; run `go test ./cmd/agentbench-collector ./internal/adapters` on a Mac after changing the collector. CodeQL analyzes the Go and TypeScript code.

## Security regression policy

Use only synthetic sensitive fixtures such as `SYNTHETIC_PRIVATE_PROMPT`, never actual credentials/private prompts. Check normalized events, database rows, API responses, exports and logs. Do not scan unrelated VPS services or send paid requests. New parsers require size/depth/malformed-input tests; new private queries require an ownership test.

## Performance tests

Performance tests use bounded synthetic data and a test database, with a separate baseline and final measurement. Document CPU, memory, ingestion throughput, query latency and storage with units and conditions. No fabricated numbers or aggressive production load tests.
