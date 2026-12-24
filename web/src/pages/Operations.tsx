import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, Check, CloudDownload, Copy, FileJson, KeyRound, Plus, RefreshCw, Trash2, Upload } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, deleteRequest, jsonBody } from '../lib/api'
import { formatDate, formatDuration, formatNumber, isRecentlyObserved, safeText } from '../lib/format'
import { useCopy } from '../lib/hooks'
import { useOpenCodeCollect } from './Dashboard'
import { useFilterQuery, useIsAdmin } from '../components/Layout'
import { Badge, Button, Card, DataTable, Dialog, EmptyState, ErrorState, Field, LoadingState, Notice, PageHeader } from '../components/ui'
import type { Collector, Integration, SessionItem } from '../lib/types'
import { tr, trCode, trServer } from '../lib/translate'

export function LivePage() {
  const { data, isLoading, error } = useQuery({ queryKey: ['live-sessions'], queryFn: () => api<{ items: SessionItem[] }>('/sessions?page_size=100&sort=started_at'), refetchInterval: 30000 })
  const { data: collectors } = useQuery({ queryKey: ['collectors'], queryFn: () => api<{ items: Collector[] }>('/collectors'), refetchInterval: 30000 })
  const recent = data?.items.filter((session) => isRecentlyObserved(session.last_event_at)) ?? []
  const idle = data?.items.filter((session) => !isRecentlyObserved(session.last_event_at)).slice(0, 10) ?? []
  return <><PageHeader title={tr('Live activity')} description={tr('Sessions seen in the last 15 minutes. New data appears as it is recorded.')} /><div className="live-layout"><Card title={<span><Activity size={16} />{tr('Recently observed sessions')}</span>} action={<Badge tone={recent.length ? 'good' : 'neutral'}>{tr('{count} recent', { count: recent.length })}</Badge>}>{isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !recent.length ? <EmptyState title={tr('No recent live activity')} body={tr('AgentBench does not fabricate active sessions when an adapter provides only historical or stale data.')} /> : <div className="live-session-list">{recent.map((session) => <Link to={`/sessions/${session.id}`} key={session.id}><div className="session-pulse" /><div><strong>{safeText(session.model)}</strong><span>{session.harness} · {safeText(session.project)}</span></div><div><strong>{formatNumber(session.tokens.total_processed)}</strong><span>{tr('processed tokens')}</span></div><div><strong>{formatDuration(session.duration_seconds)}</strong><span>{tr('elapsed')}</span></div><small>{formatDate(session.last_event_at)}</small></Link>)}</div>}</Card><Card title={tr('Collector health')}><div className="collector-health">{collectors?.items.map((collector) => <div key={collector.id}><span className={`status-dot ${collector.status}`} /><div><strong>{collector.name}</strong><small>{collector.host_name} · {collector.version || tr('version unknown')}</small></div><Badge tone={collector.status === 'online' ? 'good' : 'warn'}>{trCode(collector.status)}</Badge></div>)}{!collectors?.items.length && <p className="muted-text">{tr('No collectors enrolled. Local OpenCode import remains available.')}</p>}</div><Link to="/collectors" className="text-link">{tr('Manage collectors')}</Link></Card></div><Card title={tr('Stale / historical sessions')}><DataTable caption={tr('Stale and historical sessions')} headers={[tr('Model'), tr('Harness'), tr('Project'), tr('Last observed'), tr('State')]}>{idle.map((session) => <tr key={session.id}><td data-label={tr('Model')}><Link className="table-primary" to={`/sessions/${session.id}`}>{safeText(session.model)}</Link></td><td data-label={tr('Harness')}>{session.harness}</td><td data-label={tr('Project')}>{safeText(session.project)}</td><td data-label={tr('Last observed')}>{formatDate(session.last_event_at)}</td><td data-label={tr('State')}><Badge>{trCode(session.status)} · {tr('stale')}</Badge></td></tr>)}</DataTable></Card></>
}

const collectorEnv = (token: string) => `AGENTBENCH_SERVER=${location.origin}
AGENTBENCH_COLLECTOR_TOKEN=${token}
AGENTBENCH_SPOOL=/var/lib/agentbench-collector/spool`

const collectorUnit = `[Unit]
Description=AgentBench collector
After=network-online.target
Wants=network-online.target

[Service]
User=YOUR_USER
EnvironmentFile=/etc/agentbench-collector.env
ExecStart=/usr/local/bin/agentbench-collector
StateDirectory=agentbench-collector
ReadWritePaths=-/home/YOUR_USER/.local/share/opencode/log
Restart=on-failure
RestartSec=10
NoNewPrivileges=true
ProtectSystem=strict
PrivateTmp=true

[Install]
WantedBy=multi-user.target`

function Snippet({ title, text }: { title: string; text: string }) {
  const [copied, copy] = useCopy()
  return (
    <figure className="snippet">
      <figcaption><span>{title}</span><Button variant="ghost" size="sm" onClick={() => copy(text)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? tr('Copied') : tr('Copy')}</Button></figcaption>
      <pre>{text}</pre>
    </figure>
  )
}

export function CollectorsPage() {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const [credential, setCredential] = useState<{ token: string; rotated: boolean } | null>(null)
  const [hostID, setHostID] = useState('__new__')
  const { data, isLoading, error } = useQuery({ queryKey: ['collectors'], queryFn: () => api<{ items: Collector[] }>('/collectors') })
  const { data: hosts } = useQuery({ queryKey: ['hosts'], queryFn: () => api<{ items: { id: string; name: string }[] }>('/hosts') })
  const refresh = () => void client.invalidateQueries({ queryKey: ['collectors'] })
  const enroll = useMutation({
    mutationFn: async ({ host, name }: { host: string; name: string }) => {
      const id = hostID === '__new__' ? (await api<{ id: string }>('/hosts', jsonBody({ name: host }))).id : hostID
      return api<{ credential: string }>('/collectors', jsonBody({ host_id: id, name }))
    },
    onSuccess: (result) => { setCredential({ token: result.credential, rotated: false }); setOpen(false); refresh(); void client.invalidateQueries({ queryKey: ['hosts'] }) },
  })
  const rotate = useMutation({
    mutationFn: (id: string) => api<{ credential: string }>(`/collectors/${id}/rotate`, jsonBody({})),
    onSuccess: (result) => { setCredential({ token: result.credential, rotated: true }); refresh(); window.scrollTo({ top: 0 }) },
  })
  const revoke = useMutation({ mutationFn: (id: string) => api(`/collectors/${id}`, deleteRequest), onSuccess: refresh })
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    enroll.mutate({ host: String(raw.host ?? ''), name: String(raw.name) })
  }
  const failure = rotate.error ?? revoke.error

  return (
    <>
      <PageHeader
        title={tr('Collectors')}
        description={tr('Explicit enrollment, revocable ingestion-only credentials, bounded buffering and no remote shell capability.')}
        actions={<Button onClick={() => setOpen(true)}><Plus size={15} />{tr('Enroll collector')}</Button>}
      />
      {credential && (
        <Card title={tr('Save this credential now')} className="credential-card">
          <Notice tone="success">
            {credential.rotated && `${tr('The previous credential no longer works. Update the collector and restart it; anything it queued is delivered afterwards.')} `}
            {tr('This token is shown once. It can only send telemetry for its own host and cannot read analytics.')}
          </Notice>
          <Snippet title="/etc/agentbench-collector.env (600)" text={collectorEnv(credential.token)} />
          {!credential.rotated && <Snippet title="/etc/systemd/system/agentbench-collector.service" text={collectorUnit} />}
          <Snippet title={tr('Apply')} text={credential.rotated ? 'sudo systemctl restart agentbench-collector' : 'sudo systemctl daemon-reload && sudo systemctl enable --now agentbench-collector'} />
          <Button variant="secondary" onClick={() => setCredential(null)}>{tr('I have saved the credential')}</Button>
        </Card>
      )}
      {failure && <Notice>{failure.message}</Notice>}
      <Card title={tr('Registered collectors')}>
        {isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !data?.items.length ? (
          <EmptyState title={tr('No collectors enrolled')} body={tr('Create an identity for this server or another machine. Installation is always manual; AgentBench never installs remote collectors automatically.')} />
        ) : (
          <DataTable caption={tr('Collectors')} headers={[tr('Collector'), tr('Host'), tr('Version'), tr('Credential prefix'), tr('Last heartbeat'), tr('Status'), tr('Last error'), tr('Actions')]}>
            {data.items.map((collector) => (
              <tr key={collector.id}>
                <td data-label={tr('Collector')} className="table-primary">{collector.name}</td>
                <td data-label={tr('Host')}>{collector.host_name}</td>
                <td data-label={tr('Version')}>{collector.version || '—'}</td>
                <td data-label={tr('Credential prefix')} className="mono-cell">{collector.token_prefix}…</td>
                <td data-label={tr('Last heartbeat')}>{formatDate(collector.last_heartbeat_at)}</td>
                <td data-label={tr('Status')}><Badge tone={collector.status === 'online' ? 'good' : collector.status === 'revoked' ? 'bad' : 'warn'}>{trCode(collector.status)}</Badge></td>
                <td data-label={tr('Last error')}>{trServer(collector.last_error ?? '') || '—'}</td>
                <td data-label={tr('Actions')}>
                  {collector.status !== 'revoked' && (
                    <div className="row-actions">
                      <Button variant="ghost" size="sm" aria-label={tr('Rotate credential for {name}', { name: collector.name })} title={tr('Rotate credential')} disabled={rotate.isPending} onClick={() => { if (window.confirm(tr('Replace the credential of {name}? The current one stops working immediately.', { name: collector.name }))) rotate.mutate(collector.id) }}><KeyRound size={14} /></Button>
                      <Button variant="ghost" size="sm" aria-label={tr('Revoke collector')} title={tr('Revoke collector')} onClick={() => { if (window.confirm(tr('Revoke this ingestion credential?'))) revoke.mutate(collector.id) }}><Trash2 size={14} /></Button>
                    </div>
                  )}
                </td>
              </tr>
            ))}
          </DataTable>
        )}
      </Card>
      <div className="dashboard-grid">
        <Card title={tr('Linux quick start')}>
          <ol className="steps-list">
            <li>{tr('Build or download the collector binary for your architecture.')}</li>
            <li>{tr('Enroll it here and save the shown environment file with mode 600.')}</li>
            <li>{tr('Install the systemd unit and run it as the unprivileged user who owns the agent data.')}</li>
            <li>{tr('Keep the server on HTTPS for remote hosts. Loopback HTTP is for local development only.')}</li>
          </ol>
        </Card>
        <Card title={tr('Security boundary')}>
          <Notice>{tr('Collectors send allowlisted telemetry only. The backend cannot issue arbitrary commands, request credentials or read dashboards through a collector token.')}</Notice>
          <Notice>{tr('Buffer: 2,000 events maximum · batches: 100 · exponential backoff · heartbeat and graceful shutdown.')}</Notice>
        </Card>
      </div>
      <Dialog open={open} onClose={() => setOpen(false)} title={tr('Enroll collector')}>
        <form className="form-grid" onSubmit={submit}>
          <Field label={tr('Host')}>
            <select value={hostID} onChange={(event) => setHostID(event.target.value)}>
              <option value="__new__">{tr('Create new host')}</option>
              {hosts?.items.map((host) => <option key={host.id} value={host.id}>{host.name}</option>)}
            </select>
          </Field>
          {hostID === '__new__' && <Field label={tr('New host alias')}><input name="host" required maxLength={80} placeholder={tr('Ubuntu laptop')} /></Field>}
          <Field label={tr('Collector name')}><input name="name" required maxLength={80} placeholder="laptop-primary" /></Field>
          {enroll.isError && <div className="form-error" role="alert">{enroll.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>{tr('Cancel')}</Button><Button type="submit" disabled={enroll.isPending}>{tr('Create scoped credential')}</Button></div>
        </form>
      </Dialog>
    </>
  )
}

export function IntegrationsPage() {
  const { data, isLoading } = useQuery({ queryKey: ['integrations'], queryFn: () => api<{ items: Integration[]; verified_at: string; privacy: string }>('/integrations') })
  const collect = useOpenCodeCollect()
  const isAdmin = useIsAdmin()
  const [copiedId, setCopiedId] = useState('')
  const claudeSnippet = `CLAUDE_CODE_ENABLE_TELEMETRY=1
OTEL_METRICS_EXPORTER=otlp
OTEL_LOGS_EXPORTER=otlp
OTEL_EXPORTER_OTLP_PROTOCOL=http/json
OTEL_EXPORTER_OTLP_ENDPOINT=${location.origin}/api/v1/otlp
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer YOUR_SCOPED_TOKEN
OTEL_LOG_USER_PROMPTS=0
OTEL_LOG_ASSISTANT_RESPONSES=0
OTEL_LOG_TOOL_DETAILS=0
OTEL_LOG_TOOL_CONTENT=0
OTEL_LOG_RAW_API_BODIES=0`
  const geminiSnippet = `GEMINI_TELEMETRY_ENABLED=true
GEMINI_TELEMETRY_TARGET=local
GEMINI_TELEMETRY_OTLP_PROTOCOL=http
GEMINI_TELEMETRY_OTLP_ENDPOINT=${location.origin}/api/v1/otlp
GEMINI_TELEMETRY_OTLP_HEADERS=Authorization=Bearer YOUR_SCOPED_TOKEN
GEMINI_TELEMETRY_LOG_PROMPTS=false`
  const codexSnippet = `# ~/.codex/config.toml
[otel]
log_user_prompt = false
log_sse_deltas = false
exporter = { otlp-http = { endpoint = "${location.origin}/api/v1/otlp/v1/logs", protocol = "json", headers = { Authorization = "Bearer YOUR_SCOPED_TOKEN" } } }

[otel.tool_result]
max_bytes = 0`
  const copySnippet = (id: string, text: string) => {
    void navigator.clipboard.writeText(text)
    setCopiedId(id)
    setTimeout(() => setCopiedId((prev) => (prev === id ? '' : prev)), 2000)
  }
  return <><PageHeader title={tr('Integrations')} description={tr('Capabilities checked on {date}. Unavailable metrics remain unavailable.', { date: formatDate(data?.verified_at, false) })} actions={isAdmin && <Button disabled={collect.isPending} onClick={() => collect.mutate()}><RefreshCw size={15} />{tr('Collect local OpenCode')}</Button>} />{collect.isSuccess && <Notice tone="success">{tr('OpenCode collection completed without changing global agent configuration.')}</Notice>}{collect.isError && <Notice>{collect.error.message}</Notice>}{isLoading ? <LoadingState /> : <div className="integration-grid">{data?.items.map((integration) => <Card key={integration.id}><div className="integration-head"><div className="integration-logo">{integration.name.slice(0, 1)}</div><div><h3>{integration.name}</h3><span>{integration.harness}</span></div><Badge tone={integration.status === 'implemented' ? 'good' : integration.status === 'manual_import_only' ? 'info' : 'warn'}>{trCode(integration.status)}</Badge></div><p>{tr(integration.mechanism)}</p><dl className="detail-list"><div><dt>{tr('Historical import')}</dt><dd>{integration.historical ? tr('Supported') : tr('Not supported')}</dd></div><div><dt>{tr('Live collection')}</dt><dd>{typeof integration.live === 'string' ? tr(integration.live) : integration.live ? tr('Supported with OTLP configuration') : tr('Unavailable')}</dd></div><div><dt>{tr('User configuration')}</dt><dd>{integration.configuration_required ? tr('Explicit opt-in required') : tr('No global changes')}</dd></div></dl><div className="capability-tags">{integration.metrics.map((metric) => <span key={metric}>{tr(metric)}</span>)}</div><details><summary>{tr('Unavailable / limitations')}</summary><ul>{integration.unavailable.map((item) => <li key={item}>{tr(item)}</li>)}</ul></details></Card>)}</div>}<div className="dashboard-grid"><Card title={tr('Claude Code · OTLP HTTP/JSON opt-in')} action={<Button size="sm" variant="ghost" onClick={() => copySnippet('claude', claudeSnippet)}>{copiedId === 'claude' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'claude' ? tr('Copied') : tr('Copy')}</Button>}><p className="section-description">{tr('Set these variables only in a new shell or your own user settings. Do not enable prompt, response, tool-detail or raw-body logging.')}</p><pre>{claudeSnippet}</pre></Card><Card title={tr('Gemini CLI · OTLP HTTP/JSON opt-in')} action={<Button size="sm" variant="ghost" onClick={() => copySnippet('gemini', geminiSnippet)}>{copiedId === 'gemini' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'gemini' ? tr('Copied') : tr('Copy')}</Button>}><p className="section-description">{tr('Gemini defaults may include prompts. Explicitly disable prompt logging before enabling export. The receiver currently supports HTTP/JSON, not gRPC.')}</p><pre>{geminiSnippet}</pre><Notice>{tr('Provider subscription quotas are not inferred from these telemetry streams.')}</Notice></Card><Card title={tr('Codex CLI · OTLP HTTP/JSON opt-in')} action={<Button size="sm" variant="ghost" onClick={() => copySnippet('codex', codexSnippet)}>{copiedId === 'codex' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'codex' ? tr('Copied') : tr('Copy')}</Button>}><p className="section-description">{tr('Works with codex and codex exec. Use live collection or file import for a run, not both, or its tokens are counted twice.')}</p><pre>{codexSnippet}</pre><Notice>{tr('Codex always adds command arguments to tool events. The receiver discards them on arrival, so send this stream only to a server you control.')}</Notice></Card></div><Notice>{trServer(data?.privacy ?? '')}</Notice></>
}

export interface ImportRecord { id: string; source: string; status: string; rows_accepted: number; rows_rejected: number; error_summary: string; created_at: string; completed_at: string | null }
export function ImportsPage() {
  const client = useQueryClient(); const filterQuery = useFilterQuery(); const [result, setResult] = useState(''); const [busy, setBusy] = useState(false)
  const { data } = useQuery({ queryKey: ['imports'], queryFn: () => api<{ items: ImportRecord[] }>('/imports') })
  const submit = async (event: FormEvent<HTMLFormElement>, preview: boolean) => { event.preventDefault(); const formElement = event.currentTarget; const form = new FormData(formElement); form.set('preview', String(preview)); setBusy(true); setResult(''); try { const response = await api<{ status: string; accepted: number; rejected: number; duplicates: number }>('/imports', { method: 'POST', body: form }); setResult(tr(preview ? 'Preview: {accepted} accepted, {rejected} rejected, {duplicates} duplicates. Nothing was stored.' : 'Import: {accepted} accepted, {rejected} rejected, {duplicates} duplicates. The raw file was not stored.', { accepted: response.accepted, rejected: response.rejected, duplicates: response.duplicates })); if (!preview) { formElement.reset(); void client.invalidateQueries({ queryKey: ['imports'] }) } } catch (cause) { setResult(cause instanceof Error ? cause.message : tr('Import failed')) } finally { setBusy(false) } }
  return <><PageHeader title={tr('Import & export')} description={tr('Preview bounded official or canonical metadata files, detect duplicates and export filtered aggregates safely.')} /><div className="dashboard-grid"><Card title={tr('Import telemetry')}><form className="form-grid" onSubmit={(event) => void submit(event, false)}><Field label={tr('Source format')}><select name="source"><option value="opencode-stats">{tr('OpenCode stats JSON (daily)')}</option><option value="codex-jsonl">{tr('Codex exec --json JSONL')}</option><option value="events-json">{tr('Canonical events JSON')}</option><option value="events-jsonl">{tr('Canonical events JSONL')}</option><option value="usage-csv">{tr('Canonical usage CSV')}</option></select></Field><Field label={tr('File (maximum 4 MiB)')}><input name="file" type="file" accept=".json,.jsonl,.csv" required /></Field><div className="button-row"><Button type="button" variant="secondary" disabled={busy} onClick={(event) => { const form = event.currentTarget.form; if (form?.reportValidity()) void submit({ currentTarget: form, preventDefault: () => undefined } as FormEvent<HTMLFormElement>, true) }}>{tr('Preview')}</Button><Button type="submit" disabled={busy}><Upload size={15} />{busy ? tr('Processing…') : tr('Import')}</Button></div>{result && <Notice>{result}</Notice>}<p className="field-note">{tr('Up to 100 events, or 10,000 usage CSV rows, per file. Raw files and filenames are not stored. CSV cells are escaped against spreadsheet formulas on export.')}</p></form></Card><Card title={tr('Export & retention')}><p className="section-description">{tr('Export the current aggregate model with unknown numeric fields left empty. Formula-like strings are neutralized for spreadsheet safety.')}</p><div className="button-row"><a href={`/api/v1/export/usage.csv?${filterQuery}`} className="button button-secondary button-md"><CloudDownload size={15} />{tr('Export usage CSV')}</a><a href={`/api/v1/export/report.json?${filterQuery}`} className="button button-secondary button-md"><FileJson size={15} />{tr('Export JSON report')}</a></div><Link to="/settings" className="text-link">{tr('Configure retention or delete scoped data')}</Link></Card></div><Card title={tr('Import history')}><DataTable caption={tr('Import history')} headers={[tr('Source'), tr('Status'), tr('Accepted'), tr('Rejected'), tr('Errors'), tr('Created'), tr('Completed')]}>{data?.items.map((item) => <tr key={item.id}><td data-label={tr('Source')}>{item.source}</td><td data-label={tr('Status')}><Badge tone={item.status === 'completed' ? 'good' : 'warn'}>{trCode(item.status)}</Badge></td><td data-label={tr('Accepted')}>{item.rows_accepted}</td><td data-label={tr('Rejected')}>{item.rows_rejected}</td><td data-label={tr('Errors')}>{trServer(item.error_summary) || '—'}</td><td data-label={tr('Created')}>{formatDate(item.created_at)}</td><td data-label={tr('Completed')}>{formatDate(item.completed_at)}</td></tr>)}</DataTable></Card></>
}
