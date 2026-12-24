import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pause, Pencil, Play, Plus, ShieldAlert, Trash2 } from 'lucide-react'
import { api, deleteRequest, jsonBody, patchBody } from '../lib/api'
import { decimal, formatDate, formatMoneyMicros, formatNumber } from '../lib/format'
import { Badge, Button, Card, Dialog, EmptyState, ErrorState, Field, LoadingState, MetricCard, Notice, PageHeader } from '../components/ui'
import type { BudgetRule } from '../lib/types'
import { tr, trCode, trServer } from '../lib/translate'

const metricLabels: Record<BudgetRule['metric'], string> = {
  daily_tokens: 'Daily processed tokens',
  monthly_tokens: 'Monthly processed tokens',
  daily_cost_micros: 'Daily harness cost (USD)',
  monthly_cost_micros: 'Monthly harness cost (USD)',
  daily_errors: 'Daily error events',
}

const isCostMetric = (metric: BudgetRule['metric']) => metric.endsWith('_cost_micros')

function formatRuleValue(metric: BudgetRule['metric'], value: number): string {
  return isCostMetric(metric) ? formatMoneyMicros(value) : formatNumber(value)
}

export function BudgetsPage() {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<BudgetRule | null>(null)
  const [metric, setMetric] = useState<BudgetRule['metric']>('daily_tokens')
  const [formError, setFormError] = useState('')

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['budgets'],
    queryFn: () => api<{ items: BudgetRule[]; note: string }>('/budgets'),
    refetchInterval: 60000,
  })

  const save = useMutation({
    mutationFn: (payload: { id?: string; body: unknown }) =>
      payload.id ? api(`/budgets/${payload.id}`, patchBody(payload.body)) : api('/budgets', jsonBody(payload.body)),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['budgets'] })
      setOpen(false)
      setEditing(null)
      setFormError('')
    },
    onError: (cause) => setFormError(cause instanceof Error ? cause.message : tr('Unable to save guardrail')),
  })

  const remove = useMutation({
    mutationFn: (id: string) => api(`/budgets/${id}`, deleteRequest),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['budgets'] }),
  })

  const openCreate = () => {
    setEditing(null)
    setMetric('daily_tokens')
    setFormError('')
    setOpen(true)
  }

  const openEdit = (rule: BudgetRule) => {
    setEditing(rule)
    setMetric(rule.metric)
    setFormError('')
    setOpen(true)
  }

  const toggleRule = (rule: BudgetRule) => {
    save.mutate({
      id: rule.id,
      body: {
        name: rule.name,
        metric: rule.metric,
        threshold: rule.threshold,
        harness: rule.harness,
        provider: rule.provider,
        model: rule.model,
        enabled: !rule.enabled,
      },
    })
  }

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    const selectedMetric = String(raw.metric) as BudgetRule['metric']
    const numeric = Number(raw.threshold)
    if (!Number.isFinite(numeric) || numeric <= 0) {
      setFormError(tr('Threshold must be a positive number.'))
      return
    }
    const threshold = isCostMetric(selectedMetric) ? Math.round(numeric * 1_000_000) : Math.round(numeric)
    if (threshold <= 0) {
      setFormError(tr('Threshold is too small.'))
      return
    }
    save.mutate({
      id: editing?.id,
      body: {
        name: String(raw.name ?? '').trim(),
        metric: selectedMetric,
        threshold,
        harness: String(raw.harness ?? '').trim(),
        provider: String(raw.provider ?? '').trim(),
        model: String(raw.model ?? '').trim(),
        enabled: raw.enabled === 'on',
      },
    })
  }

  const items = data?.items ?? []
  const activeCount = items.filter((r) => r.enabled).length
  const warningCount = items.filter((r) => r.status === 'warning').length
  const exceededCount = items.filter((r) => r.status === 'exceeded').length

  return (
    <>
      <PageHeader
        title={tr('Budgets & alerts')}
        description={tr('Track daily or monthly token, cost and error thresholds across harnesses and models. Alerts trigger at 80% (warning) and 100% (critical).')}
        actions={<Button onClick={openCreate}><Plus size={15} />{tr('New guardrail')}</Button>}
      />

      <div className="metric-grid">
        <MetricCard label={tr('Active guardrails')} value={activeCount} detail={tr('{count} configured in total', { count: items.length })} tone="accent" />
        <MetricCard label={tr('Within limit')} value={items.filter((r) => r.status === 'ok').length} detail={tr('Below 80% threshold')} />
        <MetricCard label={tr('Approaching limit')} value={warningCount} detail={tr('80%–99% of threshold')} />
        <MetricCard label={tr('Exceeded')} value={exceededCount} detail={tr('Notification emitted')} />
      </div>

      {isLoading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState error={error} retry={() => void refetch()} />
      ) : !items.length ? (
        <Card>
          <EmptyState
            title={tr('No budget guardrails yet')}
            body={tr('Create a daily or monthly token, harness-cost or error guardrail to monitor spend and receive in-app or Resend alerts.')}
            action={<Button onClick={openCreate}><ShieldAlert size={15} />{tr('Create first guardrail')}</Button>}
          />
        </Card>
      ) : (
        <div className="quota-grid">
          {items.map((rule) => (
            <Card key={rule.id}>
              <div className="quota-head">
                <div>
                  <strong>{rule.name}</strong>
                  <span>{tr(metricLabels[rule.metric])}</span>
                </div>
                <Badge tone={rule.status === 'exceeded' ? 'bad' : rule.status === 'warning' ? 'warn' : rule.status === 'paused' ? 'neutral' : 'good'}>
                  {trCode(rule.status)}
                </Badge>
              </div>
              <div className="quota-value">
                {decimal(rule.percent_used)}<small>{tr('% of limit')}</small>
              </div>
              <div className="budget-track" role="meter" aria-valuenow={Math.min(100, Math.round(rule.percent_used))} aria-valuemin={0} aria-valuemax={100} aria-label={tr('{name} usage', { name: rule.name })}>
                <span className={`budget-fill status-${rule.status}`} style={{ width: `${Math.min(100, rule.percent_used)}%` }} />
              </div>
              <div className="quota-meta">
                <span>{formatRuleValue(rule.metric, rule.current_value)} / {formatRuleValue(rule.metric, rule.threshold)}</span>
                <span>{tr('Since {date}', { date: formatDate(rule.period_start, false) })}</span>
              </div>
              {(rule.harness || rule.provider || rule.model) && (
                <div className="capability-tags">
                  {rule.harness && <span>{tr('harness')}: {rule.harness}</span>}
                  {rule.provider && <span>{tr('provider')}: {rule.provider}</span>}
                  {rule.model && <span>{tr('model')}: {rule.model}</span>}
                </div>
              )}
              <div className="row-actions budget-actions">
                <Button size="sm" variant="ghost" onClick={() => toggleRule(rule)} aria-label={tr(rule.enabled ? 'Pause {name}' : 'Resume {name}', { name: rule.name })}>
                  {rule.enabled ? <Pause size={14} /> : <Play size={14} />}
                  {rule.enabled ? tr('Pause') : tr('Resume')}
                </Button>
                <Button size="sm" variant="ghost" onClick={() => openEdit(rule)} aria-label={tr('Edit {name}', { name: rule.name })}>
                  <Pencil size={14} />
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  aria-label={tr('Delete {name}', { name: rule.name })}
                  onClick={() => { if (window.confirm(tr('Delete guardrail "{name}"?', { name: rule.name }))) remove.mutate(rule.id) }}
                >
                  <Trash2 size={14} />
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      <Notice>{data?.note ? trServer(data.note) : tr('Guardrails evaluate observed telemetry only; AgentBench never interrupts running agents or modifies provider billing.')}</Notice>

      <Dialog open={open} onClose={() => { setOpen(false); setEditing(null); setFormError('') }} title={editing ? tr('Edit budget guardrail') : tr('Create budget guardrail')}>
        <form key={editing?.id ?? 'new'} className="form-grid" onSubmit={submit}>
          <Field label={tr('Guardrail name')}>
            <input name="name" required maxLength={120} defaultValue={editing?.name ?? ''} placeholder={tr('Daily Claude token budget')} />
          </Field>
          <Field label={tr('Metric')}>
            <select name="metric" value={metric} onChange={(e) => setMetric(e.target.value as BudgetRule['metric'])}>
              {Object.entries(metricLabels).map(([key, label]) => (
                <option key={key} value={key}>{tr(label)}</option>
              ))}
            </select>
          </Field>
          <Field
            label={isCostMetric(metric) ? tr('Threshold (USD)') : metric === 'daily_errors' ? tr('Threshold (error count)') : tr('Threshold (tokens)')}
            hint={isCostMetric(metric) ? tr('Stored in exact micro-USD. Alerts fire at 80% and 100%.') : tr('Alerts fire at 80% (warning) and 100% (critical).')}
          >
            <input
              name="threshold"
              type="number"
              required
              min={isCostMetric(metric) ? '0.01' : '1'}
              step={isCostMetric(metric) ? '0.01' : '1'}
              defaultValue={editing ? (isCostMetric(editing.metric) ? editing.threshold / 1_000_000 : editing.threshold) : ''}
              placeholder={isCostMetric(metric) ? '15.00' : metric === 'daily_errors' ? '10' : '5000000'}
            />
          </Field>
          <div className="form-row three">
            <Field label={tr('Harness (optional)')}>
              <input name="harness" maxLength={80} defaultValue={editing?.harness ?? ''} placeholder="opencode" />
            </Field>
            <Field label={tr('Provider (optional)')}>
              <input name="provider" maxLength={80} defaultValue={editing?.provider ?? ''} placeholder="anthropic" />
            </Field>
            <Field label={tr('Model (optional)')}>
              <input name="model" maxLength={160} defaultValue={editing?.model ?? ''} placeholder="claude-sonnet" />
            </Field>
          </div>
          <label className="check-field">
            <input type="checkbox" name="enabled" defaultChecked={editing?.enabled ?? true} />
            {tr('Active guardrail')}
          </label>
          {formError && <div className="form-error" role="alert">{formError}</div>}
          <div className="dialog-actions">
            <Button type="button" variant="secondary" onClick={() => setOpen(false)}>{tr('Cancel')}</Button>
            <Button type="submit" disabled={save.isPending}>{save.isPending ? tr('Saving…') : tr('Save guardrail')}</Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}
