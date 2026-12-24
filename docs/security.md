# Security and threat model

## Assets

Private usage/session/project metadata, subscription information, account passwords/sessions, collector credentials, registered repository paths, PostgreSQL contents, availability of the VPS and the privacy of unrelated agent data.

## Trust boundaries

1. Browser ↔ NGINX ↔ Go private API.
2. Remote collector ↔ HTTPS ↔ scoped ingestion API.
3. Official local agent output ↔ adapter allowlist.
4. Uploaded JSON/JSONL/CSV/XML/LCOV/SARIF ↔ bounded parsers.
5. Registered Git repository ↔ fixed read-only subprocess.
6. Go service ↔ dedicated PostgreSQL role/database.
7. Optional Resend client ↔ external email API.

Repository content, imported text and telemetry are untrusted data, never instructions. There is no remote arbitrary command execution endpoint.

## Main threats and controls

| Threat | Controls | Residual concern |
|---|---|---|
| Unauthorized dashboard access | Argon2id with bounded concurrency, optional TOTP with recovery codes, generic login errors, limits per account and per network, opaque expiring HttpOnly/SameSite=Strict cookies, active session revocation, closed registration, secure production cookies, HSTS | Two-factor authentication is optional; turn it on for owner and administrators |
| CSRF/session fixation | Per-session random CSRF hashes, required mutation header, `Origin`/`Sec-Fetch-Site` validation, session creation only after login, all sessions revoked on password change/reset | SameSite=Strict and same-origin headers protect cookie mutations |
| Cross-user access | `user_id` predicates, strict RBAC (`owner` vs `admin` vs `member`), per-user partitioned SSE broker, association checks, integration tests | Ongoing review required for every new query |
| Collector impersonation/privilege escalation | Random 256-bit tokens, SHA-256 storage, prefix-only display, revocation, owner/host binding, ingestion-only routes | Compromised collector can inject telemetry for its owner/host until revoked; it cannot read analytics |
| Fake/malicious telemetry | Authentication, field/size/time/number allowlists, rate limits, deduplication, bounded queue/workers | Injected valid-looking telemetry remains an integrity limitation of a compromised credential |
| SQL injection/XSS | pgx parameters, fixed dynamic-column allowlists, React escaping, restrictive CSP, no HTML telemetry views | Security headers are defense in depth, not a replacement for review |
| Path traversal/unsafe Git | Admin-only local path registration, optional `AGENTBENCH_ALLOWED_REPO_ROOTS`, canonical absolute path checked again before each run, hooks, file-system monitor, signature, GPG and SSH helpers disabled, minimal environment, fixed argv, no shell, 20-second timeout and 8 MiB cap | Registered repository itself is trusted for metadata parsing; content is not stored |
| Unsafe XML/report bombs | Go strict XML decoder (no custom entity expansion), 4 MiB files, row/result caps, summaries only | Parser CPU/memory should remain bounded in review/fuzzing |
| CSV formula injection | Leading formula characters neutralized on export | Spreadsheet programs should still treat exports as untrusted |
| SSRF | Webhooks are the only user-supplied destinations: HTTPS on port 443, no redirects, and the address is checked when the connection is made, so DNS changes cannot reach private networks | Pricing source URLs are displayed, not fetched |
| Public link abuse | Random 192-bit tokens stored as SHA-256, optional expiry, immediate revocation, rate limit, `noindex`, tokens kept out of logs, only aggregate figures | Anyone who has a link can read it until it is revoked |
| Stored secret disclosure | TOTP seeds, webhook URLs and signing secrets use AES-256-GCM bound to their row; recovery codes and tokens are hashed | The key is in the server environment; protect it and back it up apart from the database |
| Cache leakage | `Cache-Control: no-store` on API, NGINX override, no shared authenticated cache, hashed static assets only | Browser history/export downloads remain user-managed |
| Secret exposure | `.env` ignored, mode `0600`, redacted logs, one-time enrollment display, no credential fixtures | Environment file and backups must be protected by the operator |
| Resource exhaustion | Body/row/rate/queue limits, pool/role limits, systemd memory/CPU/tasks, retention batches | Heavy imports can still create expected database load; no aggressive production benchmarking |
| SSE abuse | Cookie auth, per-user tenant isolation, per-user (8) and global (256) stream caps, bounded coalesced events, heartbeats, slow-client dropping, NGINX timeouts | Reconnection is expected; proxies must not buffer SSE |
| Dependency vulnerabilities | Go vet/race, govulncheck in CI, CodeQL, npm production audit, Dependabot | Findings require applicability review; zero-vulnerability claims are not made |

## Authentication details

Argon2id uses 64 MiB, three iterations, two lanes, 16-byte random salt and 32-byte output. Sessions use 32-byte URL-safe random tokens stored only as SHA-256 hashes and expire after seven days. CSRF tokens are independent 32-byte random values hashed in PostgreSQL. Unknown-account login performs a dummy Argon2 verification. Passwords require 12–1024 characters.

## Two-factor recovery

Recovery codes work once each. The owner can turn two-factor authentication off for any other user under Administration. If the owner loses both the authenticator and the recovery codes, someone with database access can turn it off:

```sql
DELETE FROM user_totp WHERE user_id = (SELECT id FROM users WHERE email = 'owner@example.com');
```

## Production isolation

The Go service binds to `127.0.0.1:18120` and runs as the unprivileged `micu` account with 512 MiB memory, 100% CPU, 128 tasks, no capabilities, no new privileges, strict/read-only filesystem protections and loopback-only application exposure. NGINX accepts only the existing Cloudflare origin/loopback convention and forwards normalized proxy headers. Cloudflare Access may be added by the owner but is not required for application security.

## Residual risks

- Valid telemetry injected after collector compromise can distort analytics; rotate/revoke promptly.
- Application-level authorization is not a substitute for PostgreSQL/host backup protection.
- Cross-source deduplication depends on stable IDs and documented precedence; unsupported formats may need review.
- No external penetration test has been performed. Testing is defensive and synthetic, not a claim of zero vulnerabilities.
