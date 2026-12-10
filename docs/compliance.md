# Compliance, provider terms and privacy

## Scope

AgentBench is local observability software. It does not grant rights to hosted provider data, bypass subscription controls or decide contractual/licensing questions for the user. Technical support for an official interface is not a representation that every provider plan permits every use. Users must review their current provider terms, software licenses, organization policies and privacy obligations.

## Permitted design

- Official CLI statistics and structured output.
- Documented local read-only APIs and OpenTelemetry exporters.
- Explicit user-supplied exports and manually entered billing/quota information.
- Authorized local resource statistics and Git metadata from explicitly registered repositories.
- Scoped bearer authentication for remote telemetry over encrypted transport.

## Prohibited design

AgentBench does not implement private dashboard scraping, undocumented hosted APIs, proprietary API reverse engineering, TLS interception, packet-content inspection, browser/session/OAuth/cookie extraction, credential-file collection, rate-limit or quota bypass, account rotation, CAPTCHA/device/evasion mechanisms, hidden-limit probing or automatic paid usage generation.

If an authorized source does not expose a value, it remains unavailable. No alternative collection path is invented.

## Collected fields

Depending on source capabilities: pseudonymous session/project/host identifiers, provider/harness/model identifiers, timestamps, token counts, request/turn counts, durations, tool categories, error categories, retry counts, exit categories, harness-reported costs, resource usage, Git numeric summaries, test/benchmark summaries, subscription inputs and provenance.

## Never collected by default

Prompt or response contents, hidden reasoning text, source code, diffs, commit messages, terminal transcripts, shell command arguments, tool arguments/results containing content, environment variables, API/OAuth keys, cookies, SSH/private keys, database/Cloudflare/Resend credentials, authentication files, personal documents, production customer data and unnecessary paths.

Official exports are decoded into narrow structures rather than persisted and filtered afterward. Raw imports, original filenames and raw reports are not stored. Unknown OTLP attributes and log bodies are discarded. Synthetic privacy fixtures verify this boundary; real secrets/prompts are not test fixtures.

## User controls

- Collection is explicit per integration through local collection, opt-in exporter configuration or collector enrollment.
- Projects are explicitly registered; there is no home-directory repository discovery.
- Project aliases are pseudonymous for discovered OpenCode projects. Host aliases replace hostnames.
- Detailed retention and aggregate retention are configurable. Manual retention, scoped deletion, export and account deletion are provided.
- Email is optional, uses a dedicated Resend credential and requires explicit preference opt-in.
- Deleted telemetry may remain in pre-existing backups until backup expiration; the UI states this limitation.

## Local source safety

The OpenCode adapter invokes official read-only commands and does not parse raw session storage. Git uses read-only bounded commands without changing work trees, hooks, authorship, configuration or history. Collector spool files contain normalized metadata only, use mode `0600` and have a fixed event quota.

## External communication

AgentBench requires no generative AI service. Production telemetry is not sent to external LLMs. The only optional external application integration is Resend email after explicit opt-in. Email contains alert summaries, not raw telemetry, prompts or credentials. Public pricing and documentation links are informational and are not authenticated scraping mechanisms.

## Provider restrictions and unresolved questions

Open-source client licenses and hosted-service terms are different. Compatibility with local OpenCode/Codex formats does not imply rights to query hosted services. Subscription pricing, plan names and quotas change; manual records and source URLs must be reviewed. No universal legal compliance is claimed.
