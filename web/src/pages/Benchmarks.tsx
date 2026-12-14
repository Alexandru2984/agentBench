import { useMemo, useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FlaskConical, Pencil, Plus, Trash2 } from 'lucide-react'
import { api, deleteRequest, jsonBody, patchBody } from '../lib/api'
import { formatDuration, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import { AnalyticsChart } from '../components/Chart'
import { Badge, Button, Card, DataTable, Dialog, EmptyState, Field, LoadingState, Notice, PageHeader, Tabs } from '../components/ui'
import type { BenchmarkDefinition, BenchmarkRun, SessionItem } from '../lib/types'

const values = (event: FormEvent<HTMLFormElement>) => Object.fromEntries(new FormData(event.currentTarget).entries())

export function BenchmarksPage() {
  const client = useQueryClient()
  const [definitionOpen, setDefinitionOpen] = useState(false)
  const [runOpen, setRunOpen] = useState(false)
  const [editing, setEditing] = useState<BenchmarkRun | null>(null)
  const [view, setView] = useState('definitions')

  const { data: definitions, isLoading } = useQuery({
    queryKey: ['benchmarks'],
    queryFn: () => api<{ items: BenchmarkDefinition[]; methodology: string }>('/benchmarks'),
  })
  const { data: runs } = useQuery({
    queryKey: ['benchmark-runs'],
    queryFn: () => api<{ items: BenchmarkRun[]; comparison_note: string }>('/benchmark-runs'),
  })
  const { data: sessions } = useQuery({
    queryKey: ['sessions', 'benchmark-picker'],
    queryFn: () => api<{ items: SessionItem[] }>('/sessions?page_size=50&sort=last_event_at'),
    enabled: runOpen,
  })

  const createDefinition = useMutation({
    mutationFn: (body: unknown) => api('/benchmarks', jsonBody(body)),
    onSuccess: () => { void client.invalidateQueries({ queryKey: ['benchmarks'] }); setDefinitionOpen(false) },
  })
  const removeDefinition = useMutation({
    mutationFn: (id: string) => api(`/benchmarks/${id}`, deleteRequest),
    onSuccess: () => { void client.invalidateQueries({ queryKey: ['benchmarks'] }); void client.invalidateQueries({ queryKey: ['benchmark-runs'] }) },
  })
  const createRun = useMutation({
    mutationFn: (body: unknown) => api('/benchmark-runs', jsonBody(body)),
    onSuccess: () => { void client.invalidateQueries({ queryKey: ['benchmark-runs'] }); void client.invalidateQueries({ queryKey: ['benchmarks'] }); setRunOpen(false) },
  })
  const updateRun = useMutation({
    mutationFn: ({ id, body }: { id: string; body: unknown }) => api(`/benchmark-runs/${id}`, patchBody(body)),
    onSuccess: () => { void client.invalidateQueries({ queryKey: ['benchmark-runs'] }); setEditing(null) },
  })
  const removeRun = useMutation({
    mutationFn: (id: string) => api(`/benchmark-runs/${id}`, deleteRequest),
    onSuccess: () => { void client.invalidateQueries({ queryKey: ['benchmark-runs'] }); void client.invalidateQueries({ queryKey: ['benchmarks'] }) },
  })

  const submitDefinition = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = values(event)
    createDefinition.mutate({
      ...raw,
      version: Number(raw.version),
      time_budget_minutes: raw.time_budget_minutes ? Number(raw.time_budget_minutes) : null,
      token_budget: raw.token_budget ? Number(raw.token_budget) : null,
    })
  }

  const submitRun = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = values(event)
    createRun.mutate({ ...raw, session_id: raw.session_id ? String(raw.session_id) : null, started_at: null })
  }

  const submitOutcome = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!editing) return
    const raw = values(event)
    const started = raw.started_at ? new Date(String(raw.started_at)).toISOString() : null
    const ended = raw.ended_at ? new Date(String(raw.ended_at)).toISOString() : null
    updateRun.mutate({
      id: editing.id,
      body: {
        ...raw,
        started_at: started,
        ended_at: ended,
        acceptance_total: raw.acceptance_total ? Number(raw.acceptance_total) : null,
        acceptance_passed: raw.acceptance_passed ? Number(raw.acceptance_passed) : null,
        human_interventions: Number(raw.human_interventions),
      },
    })
  }

  const completed = runs?.items.filter((run) => run.status === 'completed' || run.status === 'failed') ?? []

  const matrix = useMemo(() => {
    const groups = new Map<string, { benchmark: string; model: string; harness: string; count: number; passSum: number; passCount: number; durSum: number; durCount: number; tokSum: number; tokCount: number; interventions: number }>()
    for (const run of runs?.items ?? []) {
      const key = `${run.benchmark_id}::${run.harness}::${run.model}`
      const cur = groups.get(key) ?? { benchmark: `${run.benchmark} v${run.benchmark_version}`, model: run.model, harness: run.harness, count: 0, passSum: 0, passCount: 0, durSum: 0, durCount: 0, tokSum: 0, tokCount: 0, interventions: 0 }
      cur.count++
      if (run.acceptance_rate != null) { cur.passSum += run.acceptance_rate; cur.passCount++ }
      if (run.duration_seconds != null) { cur.durSum += run.duration_seconds; cur.durCount++ }
      if (run.observed_tokens != null) { cur.tokSum += run.observed_tokens; cur.tokCount++ }
      cur.interventions += run.human_interventions
      groups.set(key, cur)
    }
    return [...groups.values()]
  }, [runs])

  return (
    <>
      <PageHeader
        eyebrow="REPRODUCIBLE EVALUATION"
        title="Benchmark suite"
        description="Explicit, bounded tasks with manually initiated agent runs, isolated fixtures and structured outcomes."
        actions={
          <>
            <Button variant="secondary" onClick={() => setRunOpen(true)} disabled={!definitions?.items.length}><Plus size={15} />Register run</Button>
            <Button onClick={() => setDefinitionOpen(true)}><FlaskConical size={15} />New definition</Button>
          </>
        }
      />

      <Tabs
        label="Benchmark view"
        value={view}
        onChange={setView}
        items={[
          { value: 'definitions', label: 'Definitions' },
          { value: 'runs', label: 'Runs & comparisons' },
          { value: 'matrix', label: 'Head-to-head matrix' },
        ]}
      />

      {isLoading ? (
        <LoadingState />
      ) : view === 'definitions' ? (
        <>
          {!definitions?.items.length ? (
            <Card><EmptyState title="No benchmark definitions" body="Create a versioned task with acceptance criteria and an isolated synthetic or explicitly authorized fixture." /></Card>
          ) : (
            <div className="benchmark-grid">
              {definitions.items.map((benchmark) => (
                <Card key={benchmark.id}>
                  <div className="benchmark-head">
                    <Badge tone="info">{benchmark.category}</Badge>
                    <div className="row-actions">
                      <span>v{benchmark.version}</span>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Delete benchmark ${benchmark.title}`}
                        onClick={() => { if (window.confirm(`Delete benchmark "${benchmark.title}" and its runs?`)) removeDefinition.mutate(benchmark.id) }}
                      >
                        <Trash2 size={14} />
                      </Button>
                    </div>
                  </div>
                  <h3>{benchmark.title}</h3>
                  <p>{benchmark.description}</p>
                  <dl className="detail-list">
                    <div><dt>Fixture</dt><dd>{benchmark.fixture_reference || 'Not specified'}</dd></div>
                    <div><dt>Time budget</dt><dd>{benchmark.time_budget_minutes ? `${benchmark.time_budget_minutes} min` : '—'}</dd></div>
                    <div><dt>Token budget</dt><dd>{formatNumber(benchmark.token_budget)}</dd></div>
                    <div><dt>Runs</dt><dd>{benchmark.runs}</dd></div>
                  </dl>
                  <details>
                    <summary>Acceptance criteria</summary>
                    <p>{benchmark.acceptance_criteria || 'No criteria recorded'}</p>
                  </details>
                </Card>
              ))}
            </div>
          )}
        </>
      ) : view === 'matrix' ? (
        <Card title="Head-to-head model comparison matrix">
          {!matrix.length ? (
            <EmptyState title="No runs to compare yet" body="Register runs across two or more models on the same benchmark definition to compare acceptance, duration, tokens and human interventions." />
          ) : (
            <DataTable caption="Benchmark model comparison matrix" headers={['Benchmark', 'Model / harness', 'Sample size', 'Mean acceptance', 'Mean duration', 'Mean tokens', 'Mean interventions']}>
              {matrix.map((row) => (
                <tr key={`${row.benchmark}-${row.harness}-${row.model}`}>
                  <td data-label="Benchmark" className="table-primary">{row.benchmark}</td>
                  <td data-label="Model / harness">{row.model}<small>{row.harness}</small></td>
                  <td data-label="Sample size"><Badge tone={row.count >= 3 ? 'good' : 'warn'}>n={row.count}</Badge></td>
                  <td data-label="Mean acceptance">{row.passCount ? percent(row.passSum / row.passCount) : '—'}</td>
                  <td data-label="Mean duration">{row.durCount ? formatDuration(row.durSum / row.durCount) : '—'}</td>
                  <td data-label="Mean tokens">{row.tokCount ? formatNumber(row.tokSum / row.tokCount) : '—'}</td>
                  <td data-label="Mean interventions">{(row.interventions / row.count).toFixed(1)}</td>
                </tr>
              ))}
            </DataTable>
          )}
        </Card>
      ) : (
        <>
          {completed.length > 0 && (
            <div className="dashboard-grid">
              <Card className="span-2" title="Acceptance vs. observed tokens">
                <AnalyticsChart
                  title="Acceptance pass rate and token usage"
                  labels={completed.slice(0, 20).map((run) => `${run.model} · ${run.benchmark}`)}
                  series={[
                    { name: 'Acceptance %', data: completed.slice(0, 20).map((run) => (run.acceptance_rate == null ? null : run.acceptance_rate * 100)), type: 'bar', color: '#44d7b6' },
                    { name: 'Observed tokens (thousands)', data: completed.slice(0, 20).map((run) => (run.observed_tokens == null ? null : run.observed_tokens / 1000)), type: 'bar', color: '#73a6ff' },
                  ]}
                  valueFormatter={(value) => formatNumber(value)}
                />
              </Card>
              <Card title="Time to completion">
                <AnalyticsChart
                  title="Run duration minutes"
                  labels={completed.slice(0, 20).map((run) => run.model)}
                  series={[{ name: 'Minutes', data: completed.slice(0, 20).map((run) => (run.duration_seconds == null ? null : run.duration_seconds / 60)), type: 'bar', color: '#ffb86b' }]}
                  valueFormatter={(value) => `${value.toFixed(1)}m`}
                />
              </Card>
            </div>
          )}
          <Card title="Registered runs">
            {!runs?.items.length ? (
              <EmptyState title="No benchmark runs" body="Register a run, start the agent manually in an isolated fixture, then record its outcome. AgentBench does not launch paid requests." />
            ) : (
              <DataTable caption="Benchmark runs" headers={['Benchmark', 'Model / harness', 'Status', 'Acceptance', 'Duration', 'Observed tokens', 'Cost', 'Interventions', 'Actions']}>
                {runs.items.map((run) => (
                  <tr key={run.id}>
                    <td data-label="Benchmark" className="table-primary">{run.benchmark}<small>v{run.benchmark_version}</small></td>
                    <td data-label="Model / harness">{run.model}<small>{run.harness} · {run.provider}</small></td>
                    <td data-label="Status"><Badge tone={run.status === 'completed' ? 'good' : run.status === 'failed' ? 'bad' : 'info'}>{run.status}</Badge></td>
                    <td data-label="Acceptance">{run.acceptance_total == null ? '—' : `${run.acceptance_passed}/${run.acceptance_total} · ${percent(run.acceptance_rate)}`}</td>
                    <td data-label="Duration">{formatDuration(run.duration_seconds)}</td>
                    <td data-label="Observed tokens">{formatNumber(run.observed_tokens)}</td>
                    <td data-label="Cost">{formatMoneyMicros(run.harness_cost_micros)}</td>
                    <td data-label="Interventions">{run.human_interventions}</td>
                    <td data-label="Actions">
                      <div className="row-actions">
                        <Button size="sm" variant="ghost" aria-label="Record run outcome" onClick={() => setEditing(run)}><Pencil size={14} /></Button>
                        <Button size="sm" variant="ghost" aria-label="Delete benchmark run" onClick={() => { if (window.confirm('Delete this benchmark run?')) removeRun.mutate(run.id) }}><Trash2 size={14} /></Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </DataTable>
            )}
          </Card>
        </>
      )}

      <Notice>{runs?.comparison_note} Environment, model configuration, human interventions and benchmark version are recorded to avoid false controlled-experiment claims.</Notice>

      <Dialog open={definitionOpen} onClose={() => setDefinitionOpen(false)} title="Create benchmark definition">
        <form className="form-grid" onSubmit={submitDefinition}>
          <Field label="Slug (letters and digits)"><input name="slug" required pattern="[A-Za-z0-9]+" /></Field>
          <Field label="Title"><input name="title" required /></Field>
          <Field label="Category"><select name="category">{['bug-fixing', 'backend', 'frontend', 'algorithm', 'database', 'refactoring', 'test-writing', 'documentation', 'performance', 'accessibility', 'code-review'].map((value) => <option key={value}>{value}</option>)}</select></Field>
          <Field label="Version"><input name="version" type="number" min="1" defaultValue="1" /></Field>
          <Field label="Description"><textarea name="description" required /></Field>
          <Field label="Isolated fixture reference"><input name="fixture_reference" placeholder="fixtures/bug-fix-001" /></Field>
          <Field label="Initial commit"><input name="initial_commit" pattern="[0-9a-fA-F]*" /></Field>
          <Field label="Acceptance criteria"><textarea name="acceptance_criteria" required /></Field>
          <Field label="Time budget (minutes)"><input name="time_budget_minutes" type="number" min="1" /></Field>
          <Field label="Token budget"><input name="token_budget" type="number" min="1" /></Field>
          {createDefinition.isError && <div className="form-error">{createDefinition.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setDefinitionOpen(false)}>Cancel</Button><Button type="submit">Create definition</Button></div>
        </form>
      </Dialog>

      <Dialog open={runOpen} onClose={() => setRunOpen(false)} title="Register manual benchmark run">
        <form className="form-grid" onSubmit={submitRun}>
          <Field label="Benchmark"><select name="benchmark_id">{definitions?.items.map((item) => <option key={item.id} value={item.id}>{item.title} · v{item.version}</option>)}</select></Field>
          <Field label="Linked session (optional)" hint="Link an observed session to auto-populate tokens, requests and cost.">
            <select name="session_id">
              <option value="">None (manual)</option>
              {sessions?.items.map((s) => <option key={s.id} value={s.id}>{s.model || s.external_id} · {s.harness} ({formatNumber(s.tokens.total_processed)} tok)</option>)}
            </select>
          </Field>
          <Field label="Harness"><input name="harness" required placeholder="opencode" /></Field>
          <Field label="Provider"><input name="provider" placeholder="anthropic" /></Field>
          <Field label="Exact model identifier"><input name="model" required /></Field>
          <Field label="Harness version"><input name="harness_version" /></Field>
          <Field label="Operating system"><input name="os" /></Field>
          <Field label="Toolchain"><input name="toolchain" /></Field>
          <Field label="Hardware profile"><input name="hardware" /></Field>
          <Field label="Network conditions"><input name="network" /></Field>
          <Field label="Reasoning configuration"><input name="reasoning_configuration" /></Field>
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setRunOpen(false)}>Cancel</Button><Button type="submit">Register run</Button></div>
        </form>
      </Dialog>

      <Dialog open={!!editing} onClose={() => setEditing(null)} title="Record benchmark outcome">
        <form key={editing?.id ?? 'edit'} className="form-grid" onSubmit={submitOutcome}>
          <Field label="Status"><select name="status" defaultValue={editing?.status}><option value="registered">Registered</option><option value="running">Running</option><option value="completed">Completed</option><option value="failed">Failed</option><option value="cancelled">Cancelled</option></select></Field>
          <Field label="Started at"><input name="started_at" type="datetime-local" /></Field>
          <Field label="Ended at"><input name="ended_at" type="datetime-local" /></Field>
          <Field label="Acceptance checks total"><input name="acceptance_total" type="number" min="0" defaultValue={editing?.acceptance_total ?? ''} /></Field>
          <Field label="Acceptance checks passed"><input name="acceptance_passed" type="number" min="0" defaultValue={editing?.acceptance_passed ?? ''} /></Field>
          <Field label="Human interventions"><input name="human_interventions" type="number" min="0" defaultValue={editing?.human_interventions ?? 0} /></Field>
          <Field label="Notes"><textarea name="notes" defaultValue={editing?.notes} /></Field>
          {updateRun.isError && <div className="form-error">{updateRun.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setEditing(null)}>Cancel</Button><Button type="submit">Save outcome</Button></div>
        </form>
      </Dialog>
    </>
  )
}
