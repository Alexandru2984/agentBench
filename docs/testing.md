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

## Browser end-to-end tests

`web/e2e` runs a real Chromium workflow against `agentbench_e2e`: authentication, synthetic ingestion, overview, Session Explorer, subscription/pricing/quota creation, benchmark definition/run/outcome, JUnit import, CSV download, keyboard navigation, mobile overflow and scoped deletion. It uses one worker and never touches production or paid providers.

```bash
export AGENTBENCH_E2E_DATABASE_URL='postgres://agentbench:TEST_PASSWORD@127.0.0.1:5432/agentbench_e2e?sslmode=disable'
go build -o bin/agentbench ./cmd/agentbench
cd web
npx playwright install chromium
npm run test:e2e
```

## CI

GitHub Actions starts isolated PostgreSQL 18 and runs `go vet`, `go test -race ./...`, backend/collector builds and govulncheck. Frontend CI runs `npm ci`, TypeScript, Vitest, build and production dependency audit. Collector CI cross-compiles Linux/Windows/macOS targets and generates SHA-256 checksums. Cross-compilation is not runtime validation.

## Security regression policy

Use only synthetic sensitive fixtures such as `SYNTHETIC_PRIVATE_PROMPT`, never actual credentials/private prompts. Check normalized events, database rows, API responses, exports and logs. Do not scan unrelated VPS services or send paid requests. New parsers require size/depth/malformed-input tests; new private queries require an ownership test.

## Performance tests

Performance tests use bounded synthetic data and a test database, with a separate baseline and final measurement. Document CPU, memory, ingestion throughput, query latency and storage with units and conditions. No fabricated numbers or aggressive production load tests.
