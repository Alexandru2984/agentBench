# Contributing

## Principles

Keep the modular monolith simple. Prefer standard Go facilities, parameterized PostgreSQL queries, strict allowlists and small testable modules. Do not add infrastructure or integrations without a concrete authorized data source and user benefit.

## Development

1. Read the architecture, security and provider documentation.
2. Create a dedicated test database, never use production for tests.
3. Build frontend before embedding the backend.
4. Run `go test ./...`, `go vet ./...`, frontend tests/typecheck/build and relevant integration tests.
5. Add regression tests for correctness, privacy, ownership and malformed inputs.
6. Update documentation to match actual behavior and mark unsupported metrics honestly.

## Privacy and providers

Use synthetic fixtures only. Never commit `.env`, real telemetry, raw sessions, credentials, private exports or production reports. Do not add private dashboard scraping, undocumented endpoints, credential extraction, TLS interception or quota-limit probing. Verify current official documentation and record the verification date.

## Interface text

Write interface text in English inside `tr('…')`, or `trn(count, one, other)` when it depends on a count, and add the Romanian text to `web/src/locales/ro.ts`. Call them while rendering, not in module constants. `npm test` fails when a text or an API error message has no translation.

## Git

Use short English commit subjects and scoped commits. Do not add AI/agent attribution, co-author trailers or generated signatures. Do not change global Git settings, rewrite history or force push. Keep repository documentation in English; application localization may include English and Romanian.

AgentBench uses the [MIT License](LICENSE), and contributions are accepted under it. They do not grant permission to relicense third-party code. Preserve legitimate dependency notices.
