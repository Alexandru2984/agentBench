# Metrics and calculation methodology

## Data quality

- `measured`: directly observed by an instrumented collector/receiver.
- `provider_reported`: provider-reported totals or charges.
- `harness_reported`: official CLI/API/export values.
- `calculated`: deterministic transformation of observed inputs.
- `estimated`: explicitly uncertain attribution or approximation.
- `manual`: user-entered subscriptions, quotas or imports without stronger provenance.

Unknown is SQL `NULL`, not zero. The UI uses an em dash and exposes coverage/method notes.

## Token normalization

Canonical processed total is `input + output + cache_read + cache_write`. Reasoning is retained separately and normally included in output; it is never blindly added. Source-specific rules:

- **OpenCode:** input/output/reasoning/cache read/write are independent documented categories.
- **Claude Code:** API usage input excludes cache read/creation according to official telemetry documentation.
- **Codex:** documented input includes cached input, and the live export also includes cache writes in it, so canonical uncached input is input minus both; reasoning remains included in output.
- **Gemini:** mapped names depend on emitted official attributes; unsupported categories remain unavailable.

Cache-hit ratio is cache read divided by input + cache read + cache write. This is a processed-token ratio, not context-window occupancy or guaranteed financial savings.

## Deduplication and precedence

Generic events use `(user, source, external_event_id)` and `(user, fingerprint)` uniqueness. OpenCode session snapshots update one cumulative observation per session. Official OpenCode daily stats take precedence over same-day snapshots. A snapshot is one total on the day its session started, so when that day has no stats and the session continued on a day that has them, the later part is counted twice. Same-session/day OTLP logs take precedence over token metrics when both sources exist. Counter delta uses stable series IDs; cumulative initial values establish baselines and lower values are resets.

## Timing

Wall-clock session duration uses start and explicit end when available, otherwise last observation. Inactivity does not imply completion. `ActiveUnion` merges overlapping intervals for active-time calculations. Request latency percentiles use observed durations only; P99 requires at least 100 observations. Client duration includes network, provider queueing, inference and other overhead.

## API-equivalent cost

Each rate is micro-USD per million tokens, effective on the observation date. Each observed category is multiplied by its corresponding rate and divided by one million using overflow-checked integer arithmetic. Missing category rates mark the observation unpriced. A separate reasoning rate is applied only when explicitly supplied; otherwise reasoning is already included in output.

API-equivalent cost is hypothetical public-API pricing of observed usage. It is not actual paid amount, provider infrastructure cost, fixed subscription cost or guaranteed savings.

## Subscription efficiency

Monthly equivalents use monthly price or yearly price divided by 12; annualized is 12 times that equivalent. Cost per session/million tokens uses observed sessions/tokens and is labeled incomplete when coverage is incomplete. Shared-plan per-model billing is not inferred. Currency is not converted implicitly.

## Git and quality

Git commits/files/line counts describe repository activity over an explicit interval, not agent authorship or productivity. Commit messages, paths and diffs are not stored. Tests/coverage/findings are independent outcome indicators; none proves overall correctness or quality.

## Benchmarks

Definitions and runs are versioned with fixture/commit, model/provider/harness version, environment, acceptance, timing and interventions. Compare acceptance, duration, observed tokens/cost and sample counts together. Different environments are not controlled experiments. Manual execution avoids unexpected paid usage and remote shell exposure.
