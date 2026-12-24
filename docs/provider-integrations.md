# Provider integrations

Verification date: **2026-12-09**, Codex CLI **2026-12-25**. Versions describe the installed clients used for verification, not a claim that every past/future version is compatible. Official references are the source of truth; an adapter must be re-reviewed when formats change.

## Compatibility matrix

| Provider / harness | Supported mechanism | Available metadata | Unavailable / limitations | Status |
|---|---|---|---|---|
| OpenCode 2.5.0 | `opencode stats --days N --json`; read-only `/api/session` through `opencode api` | Sessions, projects, provider/model IDs, input/output/reasoning/cache tokens, steps/prompts, tool aggregates, harness cost | Aggregate stats are not requests; exact request timing/quota not assumed | Fully implemented for documented sources |
| Claude Code 2.1.340 | Official OpenTelemetry metrics/logs via OTLP HTTP/JSON | Token categories, model/session, costs, request/tool timing and errors when emitted | New telemetry only; content deliberately excluded; gRPC/protobuf not implemented | Receiver implemented; explicit user configuration |
| Gemini CLI 0.47.0 | Official OpenTelemetry via HTTP OTLP | Requests, tokens, sessions, tools, errors/timing when emitted | New telemetry only; account/subscription quota not inferred; prompt logging must be disabled | Receiver implemented; explicit user configuration |
| Codex CLI 0.179.0 | Official OpenTelemetry logs via OTLP HTTP/JSON | Model, session, token categories, turns, tool categories and timing, HTTP failures and retries, estimated turn cost when emitted | New telemetry only; full request duration is not exported; metrics and traces are not read | Receiver implemented; explicit user configuration |
| Codex CLI 0.174.0 | Official `codex exec --json` JSONL supplied manually | Thread/turn IDs, token categories, tool item categories, exit status, error codes | Model/timestamps absent from documented sample remain unavailable; no historical local rollout parser | Manual import implemented |
| Kimi CLI, Copilot CLI, Antigravity, Cline, Roo Code, Aider, Continue, Cursor, Zed | Canonical authenticated events or manual canonical import | Only metrics supplied by the user | No native adapter claimed | Generic import only / planned native support |

## OpenCode

- **Official references:** <https://opencode.ai/docs/cli/>, <https://opencode.ai/docs/build/api/>, and the installed `opencode stats --help` / `session --help` / OpenAPI 3.1 document.
- **Authentication:** existing local CLI/service context. AgentBench does not read OpenCode auth files or create new credentials.
- **Collection:** fixed `opencode stats --days 0 --json` argv and read-only paginated session API calls with a 100-page cap.
- **Historical import:** official stats JSON and session snapshots. Only daily stats ranges (up to 32 hours) are accepted for daily aggregates.
- **Incremental behavior:** stats upsert per source/day/dimension; cumulative session snapshots upsert one event per session. Pagination and unique constraints prevent duplicate inserts.
- **Privacy:** titles, locations, metadata, prompts, messages and all other session properties are ignored. Project aliases are pseudonymous hashes.
- **Shared service:** resource usage is harness-level. A shared PID is not attributed independently to sessions.
- **Subscription:** harness-reported cost remains separate from actual plan billing. The experimental usage-limit route is not used automatically.

## Claude Code

- **Official reference:** <https://code.claude.com/docs/en/monitoring-usage>.
- **Configuration:** user-managed `CLAUDE_CODE_ENABLE_TELEMETRY`, OTLP exporter variables and a scoped AgentBench bearer token. No managed/user settings are modified by AgentBench.
- **Transport:** `/api/v1/otlp/v1/metrics` and `/v1/logs`, HTTP/JSON only. The documented `http/json` protocol is required.
- **Metrics:** supported numeric sums and delta histograms where mapped. Cumulative numeric sums use per-series checkpoints, baselines and reset handling.
- **Privacy configuration:** `OTEL_LOG_USER_PROMPTS=0`, `OTEL_LOG_ASSISTANT_RESPONSES=0`, `OTEL_LOG_TOOL_DETAILS=0`, `OTEL_LOG_TOOL_CONTENT=0`, `OTEL_LOG_RAW_API_BODIES=0`. Host/account/repository/resource attributes are discarded by the receiver regardless of exporter settings.
- **Restrictions:** no Anthropic subscription credential recovery, private dashboard access or hidden-limit discovery.

## Gemini CLI

- **Official reference:** <https://geminicli.com/docs/cli/telemetry/>.
- **Configuration:** explicit user opt-in. AgentBench documents settings but does not write `.gemini/settings.json`.
- **Transport:** HTTP OTLP only; gRPC and external collector pipelines are not installed.
- **Privacy:** Gemini documentation reports prompt logging enabled by default in some configurations. Set `GEMINI_TELEMETRY_LOG_PROMPTS=false` before export. `user.email`, installation IDs, host information, prompts and tool/file details are not allowlisted.
- **Product distinction:** Gemini CLI telemetry is not conflated with AI Studio API charges, Antigravity or Google One quotas.

## Codex CLI

### Live telemetry

- **Official references:** the `[otel]` section of <https://developers.openai.com/codex/config-advanced> lists the events and what they carry. The page does not spell out the attribute names, so they come from the exporter in the open-source client, `codex-rs/otel` at tag `rust-v0.179.0`.
- **Verification:** the installed client ran against a synthetic model server on loopback, without an account. The exported records are the fixture `internal/adapters/testdata/codex-otlp-logs.json`, and the token total matches what Codex printed for that run.
- **Configuration:** explicit user opt-in in `~/.codex/config.toml`. AgentBench shows the settings and never writes that file. Only the logs exporter is needed.
- **Mapped events:** `codex.sse_event` for a completed response, `codex.api_request` and `codex.websocket_request` for failures and retries, `codex.tool_result`, `codex.user_prompt` as a turn count, and `codex.turn_cost`.
- **Token rule:** cached and cache-write tokens are part of `input_token_count` and are subtracted from it. `tool_token_count` holds the total and is ignored.
- **Provider:** recorded as `openai`. Usage events do not name a custom model provider.
- **Privacy:** Codex adds the account email, host name, command arguments and a preview of tool output to its events. `max_bytes = 0` removes the output; there is no setting for the arguments. The receiver discards all of them, and error text is reduced to the fact that an error occurred.

### File import

- **Official reference:** <https://developers.openai.com/codex/noninteractive> and installed `codex exec --help`.
- **Collection:** user runs `codex exec --json` and imports the JSONL. AgentBench never launches the command.
- **Parsed events:** `thread.started`, `turn.completed`, `turn.failed`, selected `item.completed` tool categories and `error`.
- **Token rule:** `input_tokens` includes cached input; uncached input is input minus cached. Reasoning remains included in output.
- **Privacy:** message text, reasoning, commands, file changes and final responses are not decoded into canonical events.
- **Overlap:** a run that is both exported live and imported is counted twice, because the file has no per-request identifiers to match.
- **Restrictions:** no private OpenAI endpoints, authentication-file access or estimated official subscription limits.

## Capability and provenance policy

Adapters expose different metrics rather than pretending parity. Every observation records source, source version, method, timestamps and quality (`measured`, `provider_reported`, `harness_reported`, `calculated`, `estimated`, or `manual`). An empty adapter interface is not advertised as support. Unsupported metrics are null, never zero.
