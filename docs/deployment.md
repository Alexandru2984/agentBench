# Deployment and operations

## Production topology

- Public URL: `https://usage.micutu.com`.
- Go service: `agentbench.service`, user `micu`, loopback `127.0.0.1:18120`.
- Optional local collector: `agentbench-collector.service`, same unprivileged user.
- PostgreSQL: dedicated `agentbench` role/database; role connection limit 16 and query/transaction timeouts.
- NGINX: dedicated `usage.micutu.com` virtual host and Let's Encrypt origin certificate.
- Cloudflare: existing tunnel catch-all and existing DNS; no AgentBench-specific tunnel ingress modification is required.

## Build

```bash
cd /home/micu/agentbench/web
npm ci --no-audit --no-fund
npm run build
cd ..
go build -trimpath -ldflags='-s -w' -o bin/agentbench ./cmd/agentbench
go build -trimpath -ldflags='-s -w' -o bin/agentbench-collector ./cmd/agentbench-collector
```

Production `.env` must set `AGENTBENCH_ENV=production`, `AGENTBENCH_COOKIE_SECURE=true`, the dedicated database URL and public URL. Keep mode `0600`. Do not place secrets in systemd unit files, Git, NGINX or shell arguments. Set `AGENTBENCH_ENCRYPTION_KEY` (`openssl rand -base64 32`) to enable two-factor authentication and webhooks, and keep a copy apart from the database backups. Create the first owner with `AGENTBENCH_BOOTSTRAP_EMAIL` and `AGENTBENCH_BOOTSTRAP_PASSWORD`; the web form is closed in production.

## Service installation

```bash
sudo cp deploy/agentbench.service /etc/systemd/system/
sudo cp deploy/agentbench-collector.service /etc/systemd/system/  # optional
sudo systemctl daemon-reload
sudo systemctl enable --now agentbench
```

The service has automatic restart, boot startup, graceful SIGTERM shutdown, 512 MiB memory/100% CPU limits and filesystem/capability restrictions. Collector spool and backups should be under project-owned `data/`/`backups/` with owner-only permissions.

Useful checks:

```bash
systemctl status agentbench --no-pager
journalctl -u agentbench -n 100 --no-pager
curl -fsS http://127.0.0.1:18120/readyz
```

For a binary upgrade, take a backup, build and test, then `sudo systemctl restart agentbench`. Restart the server before its collectors when upgrading to 0.3.0. **Administration → System status** shows the revision that is running. Restart only AgentBench, never shared PostgreSQL/NGINX/cloudflared for an application upgrade.

## NGINX and certificate

The repository contains `deploy/nginx/usage.micutu.com`. Install only this file and symlink, validate the complete configuration before reload:

```bash
sudo cp deploy/nginx/usage.micutu.com /etc/nginx/sites-available/
sudo ln -s /etc/nginx/sites-available/usage.micutu.com /etc/nginx/sites-enabled/
sudo nginx -t
sudo systemctl reload nginx
```

If the origin certificate is absent, issue it through the existing Certbot/NGINX mechanism after port 80 routes correctly. Certbot may alter only the AgentBench virtual host. Keep a copy of that exact file for rollback. Do not modify other virtual hosts or tunnel ingress.

NGINX disables SSE buffering, limits bodies to 4 MiB, sets private API no-store and normalizes proxy headers. Backend proxy trust remains loopback-only.

## Database migrations

Migrations are embedded and applied transactionally at startup. Back up before upgrades. Current migrations are additive; rollback of application code does not drop new tables/columns. Never reset production to run tests. Tests use `agentbench_test` and an explicit environment variable.

## Backup

`deploy/backup.sh` uses `pg_dump --format=custom --no-owner --no-acl`, checks that the dump can be read back, and removes dumps older than 14 days. It reads `AGENTBENCH_DATABASE_URL` or the `PG*` variables from the environment and touches only the AgentBench database.

Install the daily timer:

```bash
sudo cp deploy/agentbench-backup.service deploy/agentbench-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now agentbench-backup.timer
sudo systemctl start agentbench-backup.service      # first backup now
systemctl list-timers agentbench-backup.timer
```

A failed run appears in `systemctl --failed` and in `journalctl -u agentbench-backup`. The dumps are on the same disk as the database, so copy them to another machine as well.

Restore to an **isolated** database first:

```bash
createdb -O agentbench agentbench_restore_test
pg_restore --dbname=agentbench_restore_test --no-owner --no-acl backup.dump
```

Do not perform destructive production restore drills. Configuration backups should include `.env` only in an encrypted owner-only location, never Git. Deleted telemetry can persist in backups until their retention expires.

## Rollback

1. Stop only `agentbench` if the new version is unhealthy.
2. Restore the previous known-good binary (and frontend assets are embedded in that binary).
3. Start and check `/readyz`, logs, login and dashboard.
4. For NGINX rollback, restore only `usage.micutu.com`, run `nginx -t`, then reload.
5. Additive migrations normally remain; do not drop them automatically. If a future destructive migration is introduced, use the pre-upgrade database backup after an isolated restore validation.

## Credential rotation

- **User password:** Settings → Security; all sessions are revoked.
- **Collector:** choose **Rotate credential** in Collectors, update the collector environment, restart only that collector. It keeps its queue meanwhile.
- **Database:** create/rotate the dedicated role password through the PostgreSQL administrator, update protected `.env`, restart AgentBench. Never reuse another application's role.
- **Encryption key:** there is no re-encryption. After a change, users set up two-factor authentication again and webhooks are created again.
- **Resend:** replace only the dedicated AgentBench credential after configuring the replacement; no email is sent while absent.

## Health and operations

Readiness checks PostgreSQL. Queue depth is under **System status**. Logs include request ID, route, status, duration and event categories, never raw telemetry. Alerts cover budgets, unusual days, offline collectors and upcoming renewals. Retention runs every hour, aggregates eligible events by whole local days and deletes them in the same transaction.

Production smoke tests should be lightweight: DNS/HTTPS, headers, frontend, login, unauthorized 401, one synthetic collector ingestion, matching dashboard values, SSE, CSV and deletion of the synthetic source. Do not consume paid provider requests for a smoke test.

Always verify the root `/` in a real browser, not only `/login` or `/readyz`: require `text/html`, no download, successful JS/CSS assets and visible React content. Test direct nested navigation, refresh, missing assets and the authenticated dashboard. The Go server uses `WriteTimeout=0` for long-lived SSE and a 30-second context timeout for ordinary requests. Keep an SSE observation open beyond 30 seconds in deployment verification.

## Performance verification

Measure on the actual host with `ps`, `systemd-cgtop`, PostgreSQL `pg_stat_activity`/`pg_database_size`, and bounded synthetic ingestion on a test database. Record environment, sample sizes and query latency. Do not run load tests against unrelated production services or claim estimated measurements as measured results.
