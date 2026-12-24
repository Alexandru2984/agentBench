# AgentBench security audit

- **Date:** 2026-12-24
- **Baseline revision:** `2bad55e`
- **Fixes:** commits `2409056` to the one that adds this report (0.3.0).
- **Scope:** Go API, authentication, ingestion adapters, collector, Git and OpenCode subprocesses, React interface, CI, NGINX and systemd files. The running production service was inspected with read-only requests only.
- **Method:** source review along each trust boundary, reproduction of findings in tests or in an isolated PostgreSQL container, then fixes with regression tests.
- **Not done:** external penetration test, load test, formal WCAG audit, Firefox or WebKit runs.

## Findings that need action by the operator

### [CRITICAL] O-01: production runs a build from before the 2026-12-14 fixes

- **Evidence:** the live site sends no HSTS, COOP or CORP header, its request IDs end in the literal `-000000` described in F-07 of the previous audit, `/api/v1/budgets` returns 404, and `bin/agentbench` contains none of the 0.2.0 table names. The database has migrations 001 to 005.
- **Impact:** F-01 to F-08 of the previous audit (validation bypass, administrator-to-owner escalation, activity leak between tenants and others) are fixed in the source and still open on the live site.
- **Status:** closed on 2026-12-25. Production runs 0.4.0 (`d8a6ffb`) with migrations 001 to 010. The live site sends HSTS, COOP and CORP, request IDs are random, and `/api/v1/budgets` asks for authentication.

### [MEDIUM] O-02: no scheduled backup

- **Evidence:** no timer or cron entry runs `deploy/backup.sh`; the newest dump is from 2026-12-10.
- **Status:** closed on 2026-12-25. `agentbench-backup.timer` runs every night, and the first dump was written and read back. Dumps stay on the same disk as the database; copying them to another machine is left to the operator.

### [LOW] O-03: private vulnerability reporting is off on GitHub

- **Status:** closed on 2026-12-25. The setting is on.

## Findings fixed in the source

Severity assumes the default configuration. Regression tests cover every item except S-02, S-09, S-11, S-12, S-13 and D-04, which were checked by review.

| ID | Severity | Finding | Fix |
|---|---|---|---|
| S-01 | High | A registered repository could run a program as the service account. With `log.showSignature` and `gpg.program` in its own config, `git log` started the program. Reproduced with a harmless script. | Signature, GPG and SSH helpers disabled, minimal environment, path checked again before each run |
| S-02 | High | Unlimited parallel Argon2 work (64 MiB each) could exhaust the 512 MiB service limit through sign-in requests | Bounded concurrency |
| S-03 | High | The web form for the first owner was reachable in production, and two parallel requests could both pass the "no users" check | Closed in production; advisory lock and one transaction |
| S-04 | High | "Delete everything" could remove the owner account itself with no password | Owner account kept, password required |
| S-05 | Medium | `AGENTBENCH_*` secrets, including the database URL, were inherited by the `opencode` child process | Removed from the child environment |
| S-06 | Medium | Members could trigger work on the server's host: OpenCode collection, Go quota and Git snapshots | Administrators only |
| S-07 | Medium | Sign-in limits were per address, so IPv6 clients could rotate addresses, and the limiter grew without bound | /64 grouping, limits per account, capped size |
| S-08 | Medium | Live streams stayed open after the session was revoked | Streams close on revocation, sign-out and password change, and are checked on each heartbeat |
| S-09 | Medium | Reset tokens were in the query string, which servers and proxies log | URL fragment |
| S-10 | Medium | Uploads were parsed before their size was known | Hard limit on the body first |
| S-11 | Medium | Git output was limited only after it was fully in memory | Limited while reading |
| S-12 | Low | A database failure during sign-in looked like a wrong password | 503 |
| S-13 | Low | `/readyz` published the ingestion queue depth | Readiness only |
| S-14 | Low | NUL bytes and invalid UTF-8 reached PostgreSQL and became 500 errors | Rejected as invalid input |

## Data integrity problems fixed

| ID | Problem | Effect before the fix |
|---|---|---|
| D-01 | Retention aggregated and deleted in separate steps, on UTC days | Totals could change after a run |
| D-02 | OTLP counters were checkpointed outside the transaction that stored their events, and event names did not match the documented ones | Lost or missing usage |
| D-03 | The collector dropped data on 401, 403, 408 and proxy errors | Telemetry lost during a credential problem or an outage |
| D-04 | 22 list handlers ignored errors while reading rows | Partial lists shown as complete |
| D-05 | Date filters, charts and heatmaps mixed UTC and local days | Usage on the wrong day |
| D-06 | CSV imports stopped at 100 rows | Silent truncation |
| D-07 | LCOV and SARIF totals could be negative or overflow | Impossible quality figures |
| D-08 | The collector replaced its queue file while the file was still open, which Windows refuses | The collector could not start on Windows. Found by the new CI job |

## Review of the new attack surface

| Feature | Main risk | Control |
|---|---|---|
| Webhooks | Requests into private networks | HTTPS on port 443 only, address checked at connection time, no redirects, no response body shown, secrets encrypted |
| Two-factor authentication | Replay, guessing, lockout | Each step is accepted once, sign-in limits apply, single-use recovery codes, owner reset, documented recovery |
| Public links and badge | Disclosure, token leaks | 192-bit token stored as a hash, no names of projects or sessions, revocation checked on every request, `noindex`, tokens kept out of logs |
| Demo | Confusion with real data, access to the API | No API request is made (asserted by a browser test), data is labeled as invented |
| Landing page for each installation | Injection through the configured address | The value comes from the operator's configuration and is escaped |

## Residual risks

- CodeQL reports `go/path-injection` twice for repository registration in `internal/api/projects.go`. This is accepted: the feature takes a path by design, only administrators can use it, it reveals only whether a Git work tree exists there, and `AGENTBENCH_ALLOWED_REPO_ROOTS` confines it. Set that variable in production.
- A stolen collector credential can add false telemetry for its host until it is rotated. It cannot read anything.
- `AGENTBENCH_ENCRYPTION_KEY` is in the server environment. Whoever controls the server can read stored secrets.
- Two-factor authentication is optional and there is no policy that forces it.

## Verification

Repeated on 2026-12-25 for 0.4.0.

| Check | Result |
|---|---|
| Go tests with the race detector | API package 49 of 49 passed, none skipped; all other packages passed |
| `go vet`, `gofmt` | Clean |
| govulncheck v1.1.4 | No vulnerabilities found |
| `npm audit`, all dependencies | 0 vulnerabilities |
| Vitest | 20 of 20 passed |
| Playwright, Chromium | 15 of 15 passed |
| Migrations 006 to 010 on a restored copy of the production database | Applied; no rows lost; the previous binary still starts on the new schema |
| Webhook delivery to real Discord or Slack | Not run |
| Password reset and alert email | Not run; no message was sent |
| macOS and Windows sampling | Runs in CI; not checked on a developer machine |

## Deployment

Done on 2026-12-25 without step 2: two-factor authentication and webhooks stay off until a key is set.

1. Take a backup and note the current binaries for rollback.
2. Set `AGENTBENCH_ENCRYPTION_KEY` in `.env` if two-factor authentication or webhooks are wanted.
3. Build both binaries, restart `agentbench`, and check `/readyz`, the logs and sign-in. Migrations 006 to 010 run at startup.
4. Restart `agentbench-collector` after the server. A new collector sends a field that an old server rejects.
