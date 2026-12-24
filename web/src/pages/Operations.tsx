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

export function LivePage() {
  const { data, isLoading, error } = useQuery({ queryKey: ['live-sessions'], queryFn: () => api<{ items: SessionItem[] }>('/sessions?page_size=100&sort=started_at'), refetchInterval: 30000 })
  const { data: collectors } = useQuery({ queryKey: ['collectors'], queryFn: () => api<{ items: Collector[] }>('/collectors'), refetchInterval: 30000 })
  const recent = data?.items.filter((session) => isRecentlyObserved(session.last_event_at)) ?? []
  const idle = data?.items.filter((session) => !isRecentlyObserved(session.last_event_at)).slice(0, 10) ?? []
  return <><PageHeader title="Live activity" description="Sessions seen in the last 15 minutes. New data appears as it is recorded." /><div className="live-layout"><Card title={<span><Activity size={16} />Recently observed sessions</span>} action={<Badge tone={recent.length ? 'good' : 'neutral'}>{recent.length} recent</Badge>}>{isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !recent.length ? <EmptyState title="No recent live activity" body="AgentBench does not fabricate active sessions when an adapter provides only historical or stale data." /> : <div className="live-session-list">{recent.map((session) => <Link to={`/sessions/${session.id}`} key={session.id}><div className="session-pulse" /><div><strong>{safeText(session.model)}</strong><span>{session.harness} · {safeText(session.project)}</span></div><div><strong>{formatNumber(session.tokens.total_processed)}</strong><span>processed tokens</span></div><div><strong>{formatDuration(session.duration_seconds)}</strong><span>elapsed</span></div><small>{formatDate(session.last_event_at)}</small></Link>)}</div>}</Card><Card title="Collector health"><div className="collector-health">{collectors?.items.map((collector) => <div key={collector.id}><span className={`status-dot ${collector.status}`} /><div><strong>{collector.name}</strong><small>{collector.host_name} · {collector.version || 'version unknown'}</small></div><Badge tone={collector.status === 'online' ? 'good' : 'warn'}>{collector.status}</Badge></div>)}{!collectors?.items.length && <p className="muted-text">No collectors enrolled. Local OpenCode import remains available.</p>}</div><Link to="/collectors" className="text-link">Manage collectors</Link></Card></div><Card title="Stale / historical sessions"><DataTable caption="Stale and historical sessions" headers={['Model', 'Harness', 'Project', 'Last observed', 'State']}>{idle.map((session) => <tr key={session.id}><td data-label="Model"><Link className="table-primary" to={`/sessions/${session.id}`}>{safeText(session.model)}</Link></td><td data-label="Harness">{session.harness}</td><td data-label="Project">{safeText(session.project)}</td><td data-label="Last observed">{formatDate(session.last_event_at)}</td><td data-label="State"><Badge>{session.status} · stale</Badge></td></tr>)}</DataTable></Card></>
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
      <figcaption><span>{title}</span><Button variant="ghost" size="sm" onClick={() => copy(text)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? 'Copied' : 'Copy'}</Button></figcaption>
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
        title="Collectors"
        description="Explicit enrollment, revocable ingestion-only credentials, bounded buffering and no remote shell capability."
        actions={<Button onClick={() => setOpen(true)}><Plus size={15} />Enroll collector</Button>}
      />
      {credential && (
        <Card title="Save this credential now" className="credential-card">
          <Notice tone="success">
            {credential.rotated ? 'The previous credential no longer works. Update the collector and restart it; anything it queued is delivered afterwards. ' : ''}
            This token is shown once. It can only send telemetry for its own host and cannot read analytics.
          </Notice>
          <Snippet title="/etc/agentbench-collector.env (mode 600)" text={collectorEnv(credential.token)} />
          {!credential.rotated && <Snippet title="/etc/systemd/system/agentbench-collector.service" text={collectorUnit} />}
          <Snippet title="Apply" text={credential.rotated ? 'sudo systemctl restart agentbench-collector' : 'sudo systemctl daemon-reload && sudo systemctl enable --now agentbench-collector'} />
          <Button variant="secondary" onClick={() => setCredential(null)}>I have saved the credential</Button>
        </Card>
      )}
      {failure && <Notice>{failure.message}</Notice>}
      <Card title="Registered collectors">
        {isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !data?.items.length ? (
          <EmptyState title="No collectors enrolled" body="Create an identity for this server or another machine. Installation is always manual; AgentBench never installs remote collectors automatically." />
        ) : (
          <DataTable caption="Collectors" headers={['Collector', 'Host', 'Version', 'Credential prefix', 'Last heartbeat', 'Status', 'Last error', 'Actions']}>
            {data.items.map((collector) => (
              <tr key={collector.id}>
                <td data-label="Collector" className="table-primary">{collector.name}</td>
                <td data-label="Host">{collector.host_name}</td>
                <td data-label="Version">{collector.version || '—'}</td>
                <td data-label="Credential prefix" className="mono-cell">{collector.token_prefix}…</td>
                <td data-label="Last heartbeat">{formatDate(collector.last_heartbeat_at)}</td>
                <td data-label="Status"><Badge tone={collector.status === 'online' ? 'good' : collector.status === 'revoked' ? 'bad' : 'warn'}>{collector.status}</Badge></td>
                <td data-label="Last error">{collector.last_error || '—'}</td>
                <td data-label="Actions">
                  {collector.status !== 'revoked' && (
                    <div className="row-actions">
                      <Button variant="ghost" size="sm" aria-label={`Rotate credential for ${collector.name}`} title="Rotate credential" disabled={rotate.isPending} onClick={() => { if (window.confirm(`Replace the credential of ${collector.name}? The current one stops working immediately.`)) rotate.mutate(collector.id) }}><KeyRound size={14} /></Button>
                      <Button variant="ghost" size="sm" aria-label="Revoke collector" title="Revoke collector" onClick={() => { if (window.confirm('Revoke this ingestion credential?')) revoke.mutate(collector.id) }}><Trash2 size={14} /></Button>
                    </div>
                  )}
                </td>
              </tr>
            ))}
          </DataTable>
        )}
      </Card>
      <div className="dashboard-grid">
        <Card title="Linux quick start">
          <ol className="steps-list">
            <li>Build or download the collector binary for your architecture.</li>
            <li>Enroll it here and save the shown environment file with mode 600.</li>
            <li>Install the systemd unit and run it as the unprivileged user who owns the agent data.</li>
            <li>Keep the server on HTTPS for remote hosts. Loopback HTTP is for local development only.</li>
          </ol>
        </Card>
        <Card title="Security boundary">
          <Notice>Collectors send allowlisted telemetry only. The backend cannot issue arbitrary commands, request credentials or read dashboards through a collector token.</Notice>
          <Notice>Buffer: 2,000 events maximum · batches: 100 · exponential backoff · heartbeat and graceful shutdown.</Notice>
        </Card>
      </div>
      <Dialog open={open} onClose={() => setOpen(false)} title="Enroll collector">
        <form className="form-grid" onSubmit={submit}>
          <Field label="Host">
            <select value={hostID} onChange={(event) => setHostID(event.target.value)}>
              <option value="__new__">Create new host</option>
              {hosts?.items.map((host) => <option key={host.id} value={host.id}>{host.name}</option>)}
            </select>
          </Field>
          {hostID === '__new__' && <Field label="New host alias"><input name="host" required maxLength={80} placeholder="Ubuntu laptop" /></Field>}
          <Field label="Collector name"><input name="name" required maxLength={80} placeholder="laptop-primary" /></Field>
          {enroll.isError && <div className="form-error" role="alert">{enroll.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>Cancel</Button><Button type="submit" disabled={enroll.isPending}>Create scoped credential</Button></div>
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
  return <><PageHeader title="Integrations" description={`Capability matrix verified ${data?.verified_at ?? ''}. Unavailable metrics remain unavailable.`} actions={isAdmin && <Button disabled={collect.isPending} onClick={() => collect.mutate()}><RefreshCw size={15} />Collect local OpenCode</Button>} />{collect.isSuccess && <Notice tone="success">OpenCode collection completed without changing global agent configuration.</Notice>}{collect.isError && <Notice>{collect.error.message}</Notice>}{isLoading ? <LoadingState /> : <div className="integration-grid">{data?.items.map((integration) => <Card key={integration.id}><div className="integration-head"><div className="integration-logo">{integration.name.slice(0, 1)}</div><div><h3>{integration.name}</h3><span>{integration.harness}</span></div><Badge tone={integration.status === 'implemented' ? 'good' : integration.status === 'manual_import_only' ? 'info' : 'warn'}>{integration.status.replaceAll('_', ' ')}</Badge></div><p>{integration.mechanism}</p><dl className="detail-list"><div><dt>Historical import</dt><dd>{integration.historical ? 'Supported' : 'Not supported'}</dd></div><div><dt>Live collection</dt><dd>{typeof integration.live === 'string' ? integration.live : integration.live ? 'Supported with OTLP configuration' : 'Unavailable'}</dd></div><div><dt>User configuration</dt><dd>{integration.configuration_required ? 'Explicit opt-in required' : 'No global changes'}</dd></div></dl><div className="capability-tags">{integration.metrics.map((metric) => <span key={metric}>{metric}</span>)}</div><details><summary>Unavailable / limitations</summary><ul>{integration.unavailable.map((item) => <li key={item}>{item}</li>)}</ul></details></Card>)}</div>}<div className="dashboard-grid"><Card title="Claude Code · OTLP HTTP/JSON opt-in" action={<Button size="sm" variant="ghost" onClick={() => copySnippet('claude', claudeSnippet)}>{copiedId === 'claude' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'claude' ? 'Copied' : 'Copy'}</Button>}><p className="section-description">Set these variables only in a new shell or your own user settings. Do not enable prompt, response, tool-detail or raw-body logging.</p><pre>{claudeSnippet}</pre></Card><Card title="Gemini CLI · OTLP HTTP/JSON opt-in" action={<Button size="sm" variant="ghost" onClick={() => copySnippet('gemini', geminiSnippet)}>{copiedId === 'gemini' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'gemini' ? 'Copied' : 'Copy'}</Button>}><p className="section-description">Gemini defaults may include prompts. Explicitly disable prompt logging before enabling export. The receiver currently supports HTTP/JSON, not gRPC.</p><pre>{geminiSnippet}</pre><Notice>Provider subscription quotas are not inferred from these telemetry streams.</Notice></Card><Card title="Codex CLI · OTLP HTTP/JSON opt-in" action={<Button size="sm" variant="ghost" onClick={() => copySnippet('codex', codexSnippet)}>{copiedId === 'codex' ? <Check size={14} /> : <Copy size={14} />}{copiedId === 'codex' ? 'Copied' : 'Copy'}</Button>}><p className="section-description">Works with codex and codex exec. Use live collection or file import for a run, not both, or its tokens are counted twice.</p><pre>{codexSnippet}</pre><Notice>Codex always adds command arguments to tool events. The receiver discards them on arrival, so send this stream only to a server you control.</Notice></Card></div><Notice>{data?.privacy}</Notice></>
}

export interface ImportRecord { id: string; source: string; status: string; rows_accepted: number; rows_rejected: number; error_summary: string; created_at: string; completed_at: string | null }
export function ImportsPage() {
  const client = useQueryClient(); const filterQuery = useFilterQuery(); const [result, setResult] = useState(''); const [busy, setBusy] = useState(false)
  const { data } = useQuery({ queryKey: ['imports'], queryFn: () => api<{ items: ImportRecord[] }>('/imports') })
  const submit = async (event: FormEvent<HTMLFormElement>, preview: boolean) => { event.preventDefault(); const formElement = event.currentTarget; const form = new FormData(formElement); form.set('preview', String(preview)); setBusy(true); setResult(''); try { const response = await api<{ status: string; accepted: number; rejected: number; duplicates: number }>('/imports', { method: 'POST', body: form }); setResult(`${preview ? 'Preview' : 'Import'} ${response.status}: ${response.accepted} accepted, ${response.rejected} rejected, ${response.duplicates} duplicates. Raw file not persisted.`); if (!preview) { formElement.reset(); void client.invalidateQueries({ queryKey: ['imports'] }) } } catch (cause) { setResult(cause instanceof Error ? cause.message : 'Import failed') } finally { setBusy(false) } }
  return <><PageHeader title="Import & export" description="Preview bounded official or canonical metadata files, detect duplicates and export filtered aggregates safely." /><div className="dashboard-grid"><Card title="Import telemetry"><form className="form-grid" onSubmit={(event) => void submit(event, false)}><Field label="Source format"><select name="source"><option value="opencode-stats">OpenCode stats JSON (daily)</option><option value="codex-jsonl">Codex exec --json JSONL</option><option value="events-json">Canonical events JSON</option><option value="events-jsonl">Canonical events JSONL</option><option value="usage-csv">Canonical usage CSV</option></select></Field><Field label="File (maximum 4 MiB)"><input name="file" type="file" accept=".json,.jsonl,.csv" required /></Field><div className="button-row"><Button type="button" variant="secondary" disabled={busy} onClick={(event) => { const form = event.currentTarget.form; if (form?.reportValidity()) void submit({ currentTarget: form, preventDefault: () => undefined } as FormEvent<HTMLFormElement>, true) }}>Preview</Button><Button type="submit" disabled={busy}><Upload size={15} />{busy ? 'Processing…' : 'Import'}</Button></div>{result && <Notice>{result}</Notice>}<p className="field-note">Up to 100 events, or 10,000 usage CSV rows, per file. Raw files and filenames are not stored. CSV cells are escaped against spreadsheet formulas on export.</p></form></Card><Card title="Export & retention"><p className="section-description">Export the current aggregate model with unknown numeric fields left empty. Formula-like strings are neutralized for spreadsheet safety.</p><div className="button-row"><a href={`/api/v1/export/usage.csv?${filterQuery}`} className="button button-secondary button-md"><CloudDownload size={15} />Export usage CSV</a><a href={`/api/v1/export/report.json?${filterQuery}`} className="button button-secondary button-md"><FileJson size={15} />Export JSON report</a></div><Link to="/settings" className="text-link">Configure retention or delete scoped data</Link></Card></div><Card title="Import history"><DataTable caption="Import history" headers={['Source', 'Status', 'Accepted', 'Rejected', 'Errors', 'Created', 'Completed']}>{data?.items.map((item) => <tr key={item.id}><td data-label="Source">{item.source}</td><td data-label="Status"><Badge tone={item.status === 'completed' ? 'good' : 'warn'}>{item.status}</Badge></td><td data-label="Accepted">{item.rows_accepted}</td><td data-label="Rejected">{item.rows_rejected}</td><td data-label="Errors">{item.error_summary || '—'}</td><td data-label="Created">{formatDate(item.created_at)}</td><td data-label="Completed">{formatDate(item.completed_at)}</td></tr>)}</DataTable></Card></>
}
