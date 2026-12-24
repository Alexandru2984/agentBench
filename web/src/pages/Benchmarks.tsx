import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FlaskConical, Pencil, Plus, Trash2 } from 'lucide-react'
import { api, deleteRequest, jsonBody, patchBody } from '../lib/api'
import { decimal, formatDuration, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import { BenchmarkSummary } from '../components/BenchmarkSummary'
import { AnalyticsChart } from '../components/Chart'
import { Badge, Button, Card, DataTable, Dialog, EmptyState, Field, LoadingState, Notice, PageHeader, Tabs } from '../components/ui'
import type { BenchmarkDefinition, BenchmarkRun, SessionItem } from '../lib/types'
import { tr, trCode, trn, trServer } from '../lib/translate'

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

  return (
    <>
      <PageHeader
        title={tr('Benchmark suite')}
        description={tr('Explicit, bounded tasks with manually initiated agent runs, isolated fixtures and structured outcomes.')}
        actions={
          <>
            <Button variant="secondary" onClick={() => setRunOpen(true)} disabled={!definitions?.items.length}><Plus size={15} />{tr('Register run')}</Button>
            <Button onClick={() => setDefinitionOpen(true)}><FlaskConical size={15} />{tr('New definition')}</Button>
          </>
        }
      />

      <Tabs
        label={tr('Benchmark view')}
        value={view}
        onChange={setView}
        items={[
          { value: 'definitions', label: tr('Definitions') },
          { value: 'runs', label: tr('Runs & comparisons') },
          { value: 'matrix', label: tr('Model comparison') },
        ]}
      />

      {isLoading ? (
        <LoadingState />
      ) : view === 'definitions' ? (
        <>
          {!definitions?.items.length ? (
            <Card><EmptyState title={tr('No benchmark definitions')} body={tr('Create a versioned task with acceptance criteria and an isolated synthetic or explicitly authorized fixture.')} /></Card>
          ) : (
            <div className="benchmark-grid">
              {definitions.items.map((benchmark) => (
                <Card key={benchmark.id}>
                  <div className="benchmark-head">
                    <Badge tone="info">{trCode(benchmark.category)}</Badge>
                    <div className="row-actions">
                      <span>v{benchmark.version}</span>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={tr('Delete benchmark {name}', { name: benchmark.title })}
                        onClick={() => { if (window.confirm(tr('Delete benchmark "{name}" and its runs?', { name: benchmark.title }))) removeDefinition.mutate(benchmark.id) }}
                      >
                        <Trash2 size={14} />
                      </Button>
                    </div>
                  </div>
                  <h3>{benchmark.title}</h3>
                  <p>{benchmark.description}</p>
                  <dl className="detail-list">
                    <div><dt>{tr('Fixture')}</dt><dd>{benchmark.fixture_reference || tr('Not specified')}</dd></div>
                    <div><dt>{tr('Time budget')}</dt><dd>{benchmark.time_budget_minutes ? `${benchmark.time_budget_minutes} min` : '—'}</dd></div>
                    <div><dt>{tr('Token budget')}</dt><dd>{formatNumber(benchmark.token_budget)}</dd></div>
                    <div><dt>{tr('Runs')}</dt><dd>{benchmark.runs}</dd></div>
                  </dl>
                  <details>
                    <summary>{tr('Acceptance criteria')}</summary>
                    <p>{benchmark.acceptance_criteria || tr('No criteria recorded')}</p>
                  </details>
                </Card>
              ))}
            </div>
          )}
        </>
      ) : view === 'matrix' ? (
        <BenchmarkSummary />
      ) : (
        <>
          {completed.length > 0 && (
            <div className="dashboard-grid">
              <Card className="span-2" title={tr('Acceptance')}>
                <AnalyticsChart
                  title={tr('Acceptance checks passed, percent')}
                  labels={completed.slice(0, 20).map((run) => `${run.model} · ${run.benchmark}`)}
                  series={[
                    { name: tr('Acceptance %'), data: completed.slice(0, 20).map((run) => (run.acceptance_rate == null ? null : run.acceptance_rate * 100)), type: 'bar' },
                  ]}
                  valueFormatter={(value) => formatNumber(value)}
                />
              </Card>
              <Card title={tr('Time to completion')}>
                <AnalyticsChart
                  title={tr('Run duration minutes')}
                  labels={completed.slice(0, 20).map((run) => run.model)}
                  series={[{ name: tr('Minutes'), data: completed.slice(0, 20).map((run) => (run.duration_seconds == null ? null : run.duration_seconds / 60)), type: 'bar' }]}
                  valueFormatter={(value) => `${decimal(value)}m`}
                />
              </Card>
            </div>
          )}
          <Card title={tr('Registered runs')}>
            {!runs?.items.length ? (
              <EmptyState title={tr('No benchmark runs')} body={tr('Register a run, start the agent manually in an isolated fixture, then record its outcome. AgentBench does not launch paid requests.')} />
            ) : (
              <DataTable caption={tr('Benchmark runs')} headers={[tr('Benchmark'), tr('Model / harness'), tr('Status'), tr('Acceptance'), tr('Duration'), tr('Observed tokens'), tr('Cost'), tr('Interventions'), tr('Actions')]}>
                {runs.items.map((run) => (
                  <tr key={run.id}>
                    <td data-label={tr('Benchmark')} className="table-primary">{run.benchmark}<small>v{run.benchmark_version}</small></td>
                    <td data-label={tr('Model / harness')}>{run.model}<small>{run.harness} · {run.provider}</small></td>
                    <td data-label={tr('Status')}><Badge tone={run.status === 'completed' ? 'good' : run.status === 'failed' ? 'bad' : 'info'}>{trCode(run.status)}</Badge></td>
                    <td data-label={tr('Acceptance')}>{run.acceptance_total == null ? '—' : `${run.acceptance_passed}/${run.acceptance_total} · ${percent(run.acceptance_rate)}`}</td>
                    <td data-label={tr('Duration')}>{formatDuration(run.duration_seconds)}</td>
                    <td data-label={tr('Observed tokens')}>{formatNumber(run.observed_tokens)}</td>
                    <td data-label={tr('Cost')}>{formatMoneyMicros(run.harness_cost_micros)}</td>
                    <td data-label={tr('Interventions')}>{run.human_interventions}</td>
                    <td data-label={tr('Actions')}>
                      <div className="row-actions">
                        <Button size="sm" variant="ghost" aria-label={tr('Record run outcome')} onClick={() => setEditing(run)}><Pencil size={14} /></Button>
                        <Button size="sm" variant="ghost" aria-label={tr('Delete benchmark run')} onClick={() => { if (window.confirm(tr('Delete this benchmark run?'))) removeRun.mutate(run.id) }}><Trash2 size={14} /></Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </DataTable>
            )}
          </Card>
        </>
      )}

      <Notice>{trServer(runs?.comparison_note ?? '')} {tr('Environment, model configuration, human interventions and benchmark version are recorded to avoid false controlled-experiment claims.')}</Notice>

      <Dialog open={definitionOpen} onClose={() => setDefinitionOpen(false)} title={tr('Create benchmark definition')}>
        <form className="form-grid" onSubmit={submitDefinition}>
          <Field label={tr('Slug (letters and digits)')}><input name="slug" required pattern="[A-Za-z0-9]+" /></Field>
          <Field label={tr('Title')}><input name="title" required /></Field>
          <Field label={tr('Category')}><select name="category">{['bug-fixing', 'backend', 'frontend', 'algorithm', 'database', 'refactoring', 'test-writing', 'documentation', 'performance', 'accessibility', 'code-review'].map((value) => <option key={value} value={value}>{tr(value)}</option>)}</select></Field>
          <Field label={tr('Version')}><input name="version" type="number" min="1" defaultValue="1" /></Field>
          <Field label={tr('Description')}><textarea name="description" required /></Field>
          <Field label={tr('Isolated fixture reference')}><input name="fixture_reference" placeholder="fixtures/bug-fix-001" /></Field>
          <Field label={tr('Initial commit')}><input name="initial_commit" pattern="[0-9a-fA-F]*" /></Field>
          <Field label={tr('Acceptance criteria')}><textarea name="acceptance_criteria" required /></Field>
          <Field label={tr('Time budget (minutes)')}><input name="time_budget_minutes" type="number" min="1" /></Field>
          <Field label={tr('Token budget')}><input name="token_budget" type="number" min="1" /></Field>
          {createDefinition.isError && <div className="form-error">{createDefinition.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setDefinitionOpen(false)}>{tr('Cancel')}</Button><Button type="submit">{tr('Create definition')}</Button></div>
        </form>
      </Dialog>

      <Dialog open={runOpen} onClose={() => setRunOpen(false)} title={tr('Register manual benchmark run')}>
        <form className="form-grid" onSubmit={submitRun}>
          <Field label={tr('Benchmark')}><select name="benchmark_id">{definitions?.items.map((item) => <option key={item.id} value={item.id}>{item.title} · v{item.version}</option>)}</select></Field>
          <Field label={tr('Linked session (optional)')} hint={tr('Link an observed session to auto-populate tokens, requests and cost.')}>
            <select name="session_id">
              <option value="">{tr('None (manual)')}</option>
              {sessions?.items.map((s) => <option key={s.id} value={s.id}>{s.model || s.external_id} · {s.harness} ({trn(s.tokens.total_processed ?? 0, '{count} token', '{count} tokens', { count: formatNumber(s.tokens.total_processed) })})</option>)}
            </select>
          </Field>
          <Field label={tr('Harness')}><input name="harness" required placeholder="opencode" /></Field>
          <Field label={tr('Provider')}><input name="provider" placeholder="anthropic" /></Field>
          <Field label={tr('Exact model identifier')}><input name="model" required /></Field>
          <Field label={tr('Harness version')}><input name="harness_version" /></Field>
          <Field label={tr('Operating system')}><input name="os" /></Field>
          <Field label={tr('Toolchain')}><input name="toolchain" /></Field>
          <Field label={tr('Hardware profile')}><input name="hardware" /></Field>
          <Field label={tr('Network conditions')}><input name="network" /></Field>
          <Field label={tr('Reasoning configuration')}><input name="reasoning_configuration" /></Field>
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setRunOpen(false)}>{tr('Cancel')}</Button><Button type="submit">{tr('Register run')}</Button></div>
        </form>
      </Dialog>

      <Dialog open={!!editing} onClose={() => setEditing(null)} title={tr('Record benchmark outcome')}>
        <form key={editing?.id ?? 'edit'} className="form-grid" onSubmit={submitOutcome}>
          <Field label={tr('Status')}><select name="status" defaultValue={editing?.status}><option value="registered">{tr('Registered')}</option><option value="running">{tr('Running')}</option><option value="completed">{tr('Completed')}</option><option value="failed">{tr('Failed')}</option><option value="cancelled">{tr('Cancelled')}</option></select></Field>
          <Field label={tr('Started at')}><input name="started_at" type="datetime-local" /></Field>
          <Field label={tr('Ended at')}><input name="ended_at" type="datetime-local" /></Field>
          <Field label={tr('Acceptance checks total')}><input name="acceptance_total" type="number" min="0" defaultValue={editing?.acceptance_total ?? ''} /></Field>
          <Field label={tr('Acceptance checks passed')}><input name="acceptance_passed" type="number" min="0" defaultValue={editing?.acceptance_passed ?? ''} /></Field>
          <Field label={tr('Human interventions')}><input name="human_interventions" type="number" min="0" defaultValue={editing?.human_interventions ?? 0} /></Field>
          <Field label={tr('Notes')}><textarea name="notes" defaultValue={editing?.notes} /></Field>
          {updateRun.isError && <div className="form-error">{updateRun.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setEditing(null)}>{tr('Cancel')}</Button><Button type="submit">{tr('Save outcome')}</Button></div>
        </form>
      </Dialog>
    </>
  )
}
