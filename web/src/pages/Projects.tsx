import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { GitBranch, Plus, Trash2, Upload } from 'lucide-react'
import { api, deleteRequest, jsonBody } from '../lib/api'
import { formatDate, formatNumber, percent } from '../lib/format'
import { useFilterQuery, useIsAdmin } from '../components/Layout'
import { AnalyticsChart } from '../components/Chart'
import { Badge, Button, Card, DataTable, Dialog, EmptyState, ErrorState, Field, LoadingState, MetricCard, Notice, PageHeader } from '../components/ui'
import type { Project, QualityReportItem } from '../lib/types'

interface GitSnapshot { id: number; project_id: string; project: string; observed_at: string; from: string; to: string; commits: number; files_changed: number; lines_added: number; lines_removed: number; attribution: string }
export function ProjectsPage() {
  const client = useQueryClient(); const filters = useFilterQuery(); const isAdmin = useIsAdmin(); const [open, setOpen] = useState(false)
  const { data, isLoading, error } = useQuery({ queryKey: ['projects'], queryFn: () => api<{ items: Project[]; attribution_note: string }>('/projects') })
  const { data: snapshots } = useQuery({ queryKey: ['git-snapshots'], queryFn: () => api<{ items: GitSnapshot[]; quality_note: string }>('/git-snapshots') })
  const create = useMutation({ mutationFn: (body: unknown) => api('/projects', jsonBody(body)), onSuccess: () => { void client.invalidateQueries({ queryKey: ['projects'] }); setOpen(false) } })
  const snapshot = useMutation({ mutationFn: (project: string) => api(`/projects/${project}/git-snapshot`, jsonBody({ from: new Date(new URLSearchParams(filters).get('from') ?? '').toISOString(), to: new Date((new URLSearchParams(filters).get('to') ?? '') + 'T23:59:59.999Z').toISOString() })), onSuccess: () => void client.invalidateQueries({ queryKey: ['git-snapshots'] }) })
  const remove = useMutation({ mutationFn: (id: string) => api(`/projects/${id}`, deleteRequest), onSuccess: () => void client.invalidateQueries({ queryKey: ['projects'] }) })
  const submit = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); const raw = Object.fromEntries(new FormData(event.currentTarget).entries()); create.mutate({ ...raw, repository_path: raw.repository_path || null, host_id: null }) }
  return <><PageHeader eyebrow="ENGINEERING CONTEXT" title="Projects & Git activity" description="Explicitly registered projects only. Read-only, bounded Git metadata — never source diffs or commit messages." actions={<Button onClick={() => setOpen(true)}><Plus size={15} />Register project</Button>} />{isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !data?.items.length ? <Card><EmptyState title="No projects registered" body="Register an alias and optionally an existing Git work tree. AgentBench never scans your home directory for repositories." /></Card> : <Card><DataTable caption="Registered projects" headers={['Project', 'External identifier', 'Host', 'Sessions', 'Last Git observation', 'Status', 'Actions']}>{data.items.map((project) => <tr key={project.id}><td data-label="Project" className="table-primary">{project.alias}</td><td data-label="External ID" className="mono-cell">{project.external_id}</td><td data-label="Host">{project.host_name ?? '—'}</td><td data-label="Sessions">{project.sessions}</td><td data-label="Last Git observation">{formatDate(project.last_git_snapshot_at)}</td><td data-label="Status"><Badge tone={project.collection_enabled ? 'good' : 'neutral'}>{project.collection_enabled ? 'Collection enabled' : 'Paused'}</Badge></td><td data-label="Actions"><div className="row-actions">{isAdmin && project.repository_registered && <Button variant="ghost" size="sm" title="Collect read-only Git snapshot" onClick={() => snapshot.mutate(project.id)}><GitBranch size={14} /></Button>}<Button variant="ghost" size="sm" title="Delete project" onClick={() => { if (window.confirm(`Delete ${project.alias} and its associated project data?`)) remove.mutate(project.id) }}><Trash2 size={14} /></Button></div></td></tr>)}</DataTable></Card>}<div className="dashboard-grid"><Card className="span-2" title="Observed repository activity">{snapshots?.items.length ? <AnalyticsChart title="Commits per snapshot" labels={snapshots.items.slice(0, 20).reverse().map((item) => `${item.project} · ${new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(new Date(item.observed_at))}`)} series={[{ name: 'Commits', data: snapshots.items.slice(0, 20).reverse().map((item) => item.commits), type: 'bar' }, { name: 'Files changed', data: snapshots.items.slice(0, 20).reverse().map((item) => item.files_changed), type: 'bar' }]} /> : <EmptyState title="No Git snapshots" body="Use the Git action on a registered repository to collect a bounded snapshot for the global date range." />}</Card><Card title="Attribution safeguards"><Notice>{data?.attribution_note}</Notice><Notice>{snapshots?.quality_note}</Notice><p className="section-description">AgentBench never changes authorship, trailers, hooks, Git configuration or history. Parallel agent and human edits remain ambiguous.</p></Card></div><Card title="Snapshot history"><DataTable caption="Git snapshots" headers={['Project', 'Range', 'Commits', 'Files changed', 'Lines added', 'Lines removed', 'Attribution']}>{snapshots?.items.map((item) => <tr key={item.id}><td data-label="Project">{item.project}</td><td data-label="Range">{formatDate(item.from, false)} → {formatDate(item.to, false)}</td><td data-label="Commits">{formatNumber(item.commits)}</td><td data-label="Files changed">{formatNumber(item.files_changed)}</td><td data-label="Lines added" className="positive">+{formatNumber(item.lines_added)}</td><td data-label="Lines removed" className="negative">−{formatNumber(item.lines_removed)}</td><td data-label="Attribution">{item.attribution.replaceAll('_', ' ')}</td></tr>)}</DataTable></Card><Dialog open={open} onClose={() => setOpen(false)} title="Register project"><form className="form-grid" onSubmit={submit}><Field label="Project alias"><input name="alias" required maxLength={100} placeholder="AgentBench" /></Field><Field label="External identifier" hint="A stable pseudonymous harness project ID or your own identifier."><input name="external_id" required maxLength={256} placeholder="my-project" /></Field><Field label="Existing Git work tree (optional)" hint="Absolute path. This path is stored privately and never returned by the projects API."><input name="repository_path" placeholder="/home/user/project" /></Field>{create.isError && <div className="form-error">{create.error.message}</div>}<div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>Cancel</Button><Button type="submit">Register</Button></div></form></Dialog></>
}

interface ResourceSample { observed_at: string; host_id: string; cpu_percent: number | null; memory_used_bytes: number | null; memory_total_bytes: number | null; load_1: number | null; disk_available_bytes: number | null; process_count: number | null; agent_cpu_percent: number | null; agent_rss_bytes: number | null; agent_io_read_bytes: number | null; agent_io_write_bytes: number | null; agent_io_read_ops: number | null; agent_io_write_ops: number | null; host_io_read_bytes: number | null; host_io_write_bytes: number | null; agent_io_read_delta_bytes: number | null; agent_io_write_delta_bytes: number | null; host_io_read_delta_bytes: number | null; host_io_write_delta_bytes: number | null; attribution: string }
export function ResourcesPage() {
  const query = useFilterQuery()
  const { data, isLoading, error } = useQuery({ queryKey: ['resources', query], queryFn: () => api<{ items: ResourceSample[]; attribution_note: string; io_note: string }>(`/resources?${query}`), refetchInterval: 30000 })
  const items = [...(data?.items ?? [])].reverse()
  const labels = items.map((item) => new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(item.observed_at)))
  const latest = data?.items[0]
  const dailyWrites = Object.values(items.reduce<Record<string, { day: string; agent: number; host: number }>>((days, item) => {
    const day = item.observed_at.slice(0, 10)
    const current = days[day] ?? { day, agent: 0, host: 0 }
    current.agent += item.agent_io_write_delta_bytes ?? 0
    current.host += item.host_io_write_delta_bytes ?? 0
    days[day] = current
    return days
  }, {})).sort((a, b) => b.day.localeCompare(a.day))
  return <><PageHeader eyebrow="LOCAL INFRASTRUCTURE" title="Resource monitoring" description="Conservative host and harness measurements from enrolled collectors. No packet inspection or unrelated process monitoring." /><div className="metric-grid"><MetricCard label="Latest host CPU" value={latest?.cpu_percent == null ? '—' : `${latest.cpu_percent.toFixed(1)}%`} /><MetricCard label="Latest memory" value={latest?.memory_used_bytes == null ? '—' : `${formatNumber(latest.memory_used_bytes / 1e9)} GB`} detail={latest?.memory_total_bytes ? `of ${formatNumber(latest.memory_total_bytes / 1e9)} GB` : undefined} /><MetricCard label="Load average" value={latest?.load_1?.toFixed(2) ?? '—'} /><MetricCard label="Agent harness RSS" value={latest?.agent_rss_bytes == null ? '—' : `${formatNumber(latest.agent_rss_bytes / 1e6)} MB`} detail={latest?.attribution} /><MetricCard label="Agent logical writes" value={latest?.agent_io_write_bytes == null ? '—' : `${formatNumber(latest.agent_io_write_bytes / 1e9)} GB`} detail="Cumulative for shared OpenCode process" /><MetricCard label="Latest write deltas" value={latest?.agent_io_write_delta_bytes == null && latest?.host_io_write_delta_bytes == null ? '—' : `${formatNumber((latest.agent_io_write_delta_bytes ?? 0) / 1e6)} / ${formatNumber((latest.host_io_write_delta_bytes ?? 0) / 1e6)} MB`} detail="Agent logical / host block-layer" /></div>{isLoading ? <LoadingState /> : error ? <ErrorState error={error} /> : !items.length ? <Card><EmptyState title="No resource samples" body="Enroll and run the Linux collector to sample host health at a conservative interval." /></Card> : <div className="dashboard-grid"><Card className="span-2" title="Host CPU & load"><AnalyticsChart title="Host CPU percentage and load" labels={labels} series={[{ name: 'CPU %', data: items.map((item) => item.cpu_percent) }, { name: 'Load 1m', data: items.map((item) => item.load_1) }, { name: 'Agent CPU %', data: items.map((item) => item.agent_cpu_percent) }]} valueFormatter={(value) => value.toFixed(1)} /></Card><Card title="Memory history"><AnalyticsChart title="Memory GiB" labels={labels} series={[{ name: 'Host used GiB', data: items.map((item) => item.memory_used_bytes == null ? null : item.memory_used_bytes / 1e9) }, { name: 'Agent RSS GiB', data: items.map((item) => item.agent_rss_bytes == null ? null : item.agent_rss_bytes / 1e9) }]} valueFormatter={(value) => `${value.toFixed(1)} GiB`} /></Card><Card title="Write volume per sample"><AnalyticsChart title="Write MiB per sample" labels={labels} series={[{ name: 'Agent logical writes MiB', data: items.map((item) => item.agent_io_write_delta_bytes == null ? null : item.agent_io_write_delta_bytes / 1e6) }, { name: 'Host block-layer writes MiB', data: items.map((item) => item.host_io_write_delta_bytes == null ? null : item.host_io_write_delta_bytes / 1e6) }]} valueFormatter={(value) => `${value.toFixed(1)} MiB`} /></Card></div>}<Card title="Daily observed write volume"><DataTable caption="Daily logical and block-layer write volume" headers={['Day', 'Agent logical writes', 'Host block-layer writes']}>{dailyWrites.map((item) => <tr key={item.day}><td data-label="Day">{item.day}</td><td data-label="Agent logical writes">{formatNumber(item.agent / 1e6)} MB</td><td data-label="Host block-layer writes">{formatNumber(item.host / 1e6)} MB</td></tr>)}</DataTable><p className="table-footnote">Sums of available per-sample deltas in the selected range. Missing baseline samples remain uncounted; these are not NAND wear metrics.</p></Card><Notice>{data?.attribution_note}</Notice><Notice>{data?.io_note}</Notice></>
}

export function QualityPage() {
  const client = useQueryClient()
  const { data: projects } = useQuery({ queryKey: ['projects'], queryFn: () => api<{ items: Project[] }>('/projects') })
  const { data: reports, isLoading: loadingReports } = useQuery({ queryKey: ['quality-reports'], queryFn: () => api<{ items: QualityReportItem[] }>('/quality-reports') })
  const removeReport = useMutation({
    mutationFn: (id: string) => api(`/quality-reports/${id}`, deleteRequest),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['quality-reports'] }),
  })
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const formElement = event.currentTarget
    setBusy(true)
    setMessage('')
    const form = new FormData(formElement)
    const observedAt = String(form.get('observed_at') ?? '')
    if (observedAt) form.set('observed_at', new Date(observedAt).toISOString())
    else form.delete('observed_at')
    try {
      const result = await api<{ tests_total: number | null; findings: number | null; coverage_basis_points: number | null }>('/quality-reports', { method: 'POST', body: form })
      setMessage(`Summary imported: ${result.tests_total ?? '—'} tests, ${result.findings ?? '—'} findings, ${result.coverage_basis_points == null ? '—' : result.coverage_basis_points / 100 + '%'} coverage.`)
      formElement.reset()
      void client.invalidateQueries()
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : 'Import failed')
    } finally {
      setBusy(false)
    }
  }

  const history = reports?.items ?? []
  const trendItems = [...history].slice(0, 20).reverse()

  return (
    <>
      <PageHeader
        eyebrow="ENGINEERING OUTCOMES"
        title="Quality report imports"
        description="Import bounded JUnit XML, LCOV or SARIF summaries. Source snippets, paths and diagnostics are discarded at the boundary."
      />
      <div className="dashboard-grid">
        <Card title="Import report">
          <form className="form-grid" onSubmit={submit}>
            <Field label="Report type">
              <select name="report_type">
                <option value="junit">JUnit XML</option>
                <option value="lcov">LCOV coverage</option>
                <option value="sarif">SARIF findings summary</option>
              </select>
            </Field>
            <Field label="Report file">
              <input name="file" type="file" accept=".xml,.info,.lcov,.sarif,.json" required />
            </Field>
            <Field label="Project (optional)">
              <select name="project_id">
                <option value="">Unassociated</option>
                {projects?.items.map((project) => <option key={project.id} value={project.id}>{project.alias}</option>)}
              </select>
            </Field>
            <Field label="Observed at (optional)">
              <input name="observed_at" type="datetime-local" />
            </Field>
            <Button type="submit" disabled={busy}><Upload size={15} />{busy ? 'Importing…' : 'Import summary'}</Button>
            {message && <Notice>{message}</Notice>}
          </form>
        </Card>
        <Card className="span-2" title="Quality summary trend">
          {trendItems.length ? (
            <AnalyticsChart
              title="Pass rate and coverage (%)"
              labels={trendItems.map((item) => new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(new Date(item.observed_at)))}
              series={[
                { name: 'Test pass %', data: trendItems.map((i) => (i.pass_rate == null ? null : Number((i.pass_rate * 100).toFixed(1)))), color: '#44d7b6' },
                { name: 'Coverage %', data: trendItems.map((i) => (i.coverage_basis_points == null ? null : Number((i.coverage_basis_points / 100).toFixed(1)))), color: '#73a6ff' },
              ]}
              valueFormatter={(v) => `${v.toFixed(1)}%`}
              height={240}
            />
          ) : (
            <EmptyState title="No quality summaries yet" body="Import a JUnit, LCOV or SARIF file to track pass rates, coverage and static-analysis findings over time." />
          )}
        </Card>
      </div>

      <Card title="Imported quality history">
        {loadingReports ? (
          <LoadingState />
        ) : !history.length ? (
          <div className="empty-inline">No reports recorded yet.</div>
        ) : (
          <DataTable caption="Quality report history" headers={['Observed', 'Type', 'Project', 'Tests (pass/total)', 'Coverage', 'Findings', 'Actions']}>
            {history.map((item) => (
              <tr key={item.id}>
                <td data-label="Observed">{formatDate(item.observed_at)}</td>
                <td data-label="Type"><Badge tone="info">{item.report_type.toUpperCase()}</Badge></td>
                <td data-label="Project">{item.project ?? 'Unassociated'}</td>
                <td data-label="Tests">
                  {item.tests_total == null ? '—' : `${formatNumber(item.tests_passed)} / ${formatNumber(item.tests_total)} (${percent(item.pass_rate)})`}
                </td>
                <td data-label="Coverage">{item.coverage_basis_points == null ? '—' : `${(item.coverage_basis_points / 100).toFixed(2)}%`}</td>
                <td data-label="Findings">{formatNumber(item.findings)}</td>
                <td data-label="Actions">
                  <Button size="sm" variant="ghost" aria-label="Delete quality report" onClick={() => removeReport.mutate(item.id)}>
                    <Trash2 size={14} />
                  </Button>
                </td>
              </tr>
            ))}
          </DataTable>
        )}
      </Card>

      <div className="dashboard-grid">
        <Card className="span-2" title="Interpretation safeguards">
          <Notice>Passing tests do not prove complete correctness. Static-analysis findings do not establish overall software quality.</Notice>
          <Notice>More lines, commits or tokens do not necessarily mean better engineering. Use independent outcome measures and explicit benchmark acceptance criteria.</Notice>
        </Card>
      </div>
    </>
  )
}
