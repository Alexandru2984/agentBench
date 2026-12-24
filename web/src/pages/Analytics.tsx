import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Calculator, Info } from 'lucide-react'
import { api } from '../lib/api'
import { decimal, formatBucket, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import { useFilterQuery } from '../components/Layout'
import { AnalyticsChart } from '../components/Chart'
import { ExportLinks } from '../components/ExportLinks'
import { Badge, Button, Card, DataTable, EmptyState, ErrorState, Field, LoadingState, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { DimensionItem, InsightsResponse, TokenPoint } from '../lib/types'
import { tr, trCode, trn, trServer } from '../lib/translate'

export function TokenAnalyticsPage() {
  const filterQuery = useFilterQuery()
  const [bucket, setBucket] = useState('day')
  const query = `${filterQuery}&bucket=${bucket}`
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['tokens', query],
    queryFn: () => api<{ series: TokenPoint[]; definitions: Record<string, string> }>(`/analytics/tokens?${query}`),
  })
  const { data: insights } = useQuery({
    queryKey: ['insights', filterQuery],
    queryFn: () => api<InsightsResponse>(`/analytics/insights?${filterQuery}`),
  })

  const totals =
    data && data.series.length > 0
      ? data.series.reduce(
          (sum, point) => ({
            input: sum.input + (point.input ?? 0),
            output: sum.output + (point.output ?? 0),
            cache: sum.cache + (point.cache_read ?? 0),
            reasoning: sum.reasoning + (point.reasoning ?? 0),
            cost: sum.cost + (point.harness_cost_micros ?? 0),
          }),
          { input: 0, output: 0, cache: 0, reasoning: 0, cost: 0 },
        )
      : undefined

  const labels =
    data?.series.map((point) => formatBucket(point.bucket, bucket)) ?? []

  return (
    <>
      <PageHeader
        title={tr('Token analytics')}
        description={tr('Normalized token categories, cache efficiency and observed trends. Reasoning is not blindly added to output.')}
        actions={
          <ExportLinks />
        }
      />
      <div className="metric-grid five">
        <MetricCard label={tr('Input')} value={formatNumber(totals?.input)} />
        <MetricCard label={tr('Output')} value={formatNumber(totals?.output)} />
        <MetricCard label={tr('Cache read')} value={formatNumber(totals?.cache)} tone="accent" />
        <MetricCard label={tr('Reasoning (included)')} value={formatNumber(totals?.reasoning)} />
        <MetricCard label={tr('Harness cost')} value={formatMoneyMicros(totals?.cost)} />
      </div>

      <Card
        title={tr('Consumption over time')}
        action={
          <Tabs
            label={tr('Time bucket')}
            value={bucket}
            onChange={setBucket}
            items={[['hour', 'Hour'], ['day', 'Day'], ['week', 'Week'], ['month', 'Month']].map(([value, label]) => ({ value: value!, label: tr(label!) }))}
          />
        }
      >
        {isLoading ? (
          <LoadingState />
        ) : error ? (
          <ErrorState error={error} retry={() => void refetch()} />
        ) : !data?.series.length ? (
          <EmptyState />
        ) : (
          <AnalyticsChart
            title={tr('Processed token categories')}
            labels={labels}
            series={[
              { name: tr('Input'), data: data.series.map((p) => p.input), stack: 'tokens' },
              { name: tr('Output'), data: data.series.map((p) => p.output), stack: 'tokens' },
              { name: tr('Cache read'), data: data.series.map((p) => p.cache_read), stack: 'tokens' },
              { name: tr('Cache write'), data: data.series.map((p) => p.cache_write), stack: 'tokens' },
            ]}
            valueFormatter={(value) => formatNumber(value)}
            height={360}
          />
        )}
      </Card>

      {!!data?.series.length && (
        <div className="dashboard-grid">
          <Card className="span-2" title={tr('Cache-hit ratio trend')}>
            <AnalyticsChart
              title={tr('Cache-hit ratio percentage')}
              labels={labels}
              series={[
                {
                  name: tr('Cache hit %'),
                  data: data.series.map((p) => (p.cache_hit_ratio == null ? null : Number((p.cache_hit_ratio * 100).toFixed(1)))),
                },
              ]}
              valueFormatter={(value) => `${decimal(value)}%`}
              height={240}
            />
          </Card>
          <Card title={tr('Tool & error activity')}>
            {insights?.tools.length || insights?.errors.length ? (
              <div className="insights-list">
                {insights.tools.slice(0, 5).map((tool) => (
                  <div key={tool.category} className="tool-mini-row">
                    <span><strong>{trCode(tool.category)}</strong></span>
                    <span>
                      {trn(tool.calls, '{count} call', '{count} calls', { count: formatNumber(tool.calls) })}
                      {tool.avg_duration_ms != null && ` · ${tr('{value} ms avg', { value: formatNumber(tool.avg_duration_ms) })}`}
                    </span>
                  </div>
                ))}
                {insights.errors.slice(0, 4).map((err) => (
                  <div key={err.category} className="tool-mini-row">
                    <Badge tone="bad">{trCode(err.category)}</Badge>
                    <span>{trn(err.count, '{count} event', '{count} events', { count: formatNumber(err.count) })}</span>
                  </div>
                ))}
              </div>
            ) : (
              <p className="muted-text">{tr('Per-tool and error category breakdowns require event-level telemetry (OTLP or Codex JSONL).')}</p>
            )}
          </Card>
        </div>
      )}

      <div className="dashboard-grid">
        <Card className="span-2" title={tr('Cache efficiency')}>
          <DataTable caption={tr('Cache efficiency by time bucket')} headers={[tr('Period'), tr('Cache read'), tr('Total processed'), tr('Cache hit ratio'), tr('Observations')]}>
            {[...(data?.series ?? [])].reverse().map((point) => (
              <tr key={point.bucket}>
                <td data-label={tr('Period')}>{formatBucket(point.bucket, bucket)}</td>
                <td data-label={tr('Cache read')}>{formatNumber(point.cache_read)}</td>
                <td data-label={tr('Total processed')}>{formatNumber(point.total_processed)}</td>
                <td data-label={tr('Cache hit ratio')}>{percent(point.cache_hit_ratio)}</td>
                <td data-label={tr('Observations')}>{point.observations}</td>
              </tr>
            ))}
          </DataTable>
        </Card>
        <Card title={<span><Info size={16} />{tr('Metric definitions')}</span>}>
          <dl className="definition-list">
            {Object.entries(data?.definitions ?? {}).map(([key, value]) => (
              <div key={key}>
                <dt>{trCode(key)}</dt>
                <dd>{trServer(value)}</dd>
              </div>
            ))}
          </dl>
          <Notice>{tr('Cache savings are not money actually saved. Context-window occupancy cannot be inferred from cumulative historical token totals.')}</Notice>
        </Card>
      </div>
    </>
  )
}

interface SimulatorPreset {
  label: string
  input: number
  output: number
  cacheRead: number
  cacheWrite: number
}

const simulatorTemplates: SimulatorPreset[] = [
  { label: 'Tier A ($3 / $15)', input: 3, output: 15, cacheRead: 0.3, cacheWrite: 3.75 },
  { label: 'Tier B ($1.25 / $10)', input: 1.25, output: 10, cacheRead: 0.31, cacheWrite: 1.25 },
  { label: 'Fast Tier ($0.80 / $4)', input: 0.8, output: 4, cacheRead: 0.08, cacheWrite: 1 },
]

const tokenCount = (value: number) => trn(value, '{count} token', '{count} tokens', { count: formatNumber(value) })

export function ModelAnalyticsPage() {
  const filterQuery = useFilterQuery()
  const [dimension, setDimension] = useState('model')
  const [simTarget, setSimTarget] = useState('__all__')
  const [simRates, setSimRates] = useState({ input: 3, output: 15, cacheRead: 0.3, cacheWrite: 3.75 })
  const query = `${filterQuery}&dimension=${dimension}`
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['dimensions', query],
    queryFn: () => api<{ items: DimensionItem[]; caveat: string }>(`/analytics/dimensions?${query}`),
  })
  const items = data?.items ?? []
  const labels = items.slice(0, 12).map((item) => (item.label.length > 32 ? item.label.slice(0, 29) + '…' : item.label))

  const simVolume = useMemo(() => {
    const selected = simTarget === '__all__' ? items : items.filter((item) => item.label === simTarget)
    return selected.reduce(
      (acc, item) => ({
        input: acc.input + (item.tokens.input ?? 0),
        output: acc.output + (item.tokens.output ?? 0),
        cacheRead: acc.cacheRead + (item.tokens.cache_read ?? 0),
        cacheWrite: acc.cacheWrite + (item.tokens.cache_write ?? 0),
      }),
      { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    )
  }, [items, simTarget])

  const simBreakdown = {
    inputMicros: Math.round((simVolume.input * simRates.input)),
    outputMicros: Math.round((simVolume.output * simRates.output)),
    cacheReadMicros: Math.round((simVolume.cacheRead * simRates.cacheRead)),
    cacheWriteMicros: Math.round((simVolume.cacheWrite * simRates.cacheWrite)),
  }
  const simTotalMicros = simBreakdown.inputMicros + simBreakdown.outputMicros + simBreakdown.cacheReadMicros + simBreakdown.cacheWriteMicros

  return (
    <>
      <PageHeader
        title={tr('Models, providers & harnesses')}
        description={tr('Compare observed consumption and activity. These are operational distributions, not subjective quality rankings.')}
      />
      <Tabs
        label={tr('Comparison dimension')}
        value={dimension}
        onChange={(next) => { setDimension(next); setSimTarget('__all__') }}
        items={[['model', 'Model'], ['provider', 'Provider'], ['harness', 'Harness'], ['project', 'Project'], ['host', 'Host']].map(([value, label]) => ({ value: value!, label: tr(label!) }))}
      />
      {isLoading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState error={error} retry={() => void refetch()} />
      ) : !items.length ? (
        <Card><EmptyState /></Card>
      ) : (
        <>
          <div className="dashboard-grid">
            <Card className="span-2" title={tr('Processed tokens by {dimension}', { dimension: tr(dimension) })}>
              <AnalyticsChart
                title={tr('Token distribution by {dimension}', { dimension: tr(dimension) })}
                labels={labels}
                series={[
                  { name: tr('Input'), data: items.slice(0, 12).map((item) => item.tokens.input), type: 'bar' },
                  { name: tr('Output'), data: items.slice(0, 12).map((item) => item.tokens.output), type: 'bar' },
                  { name: tr('Cache read'), data: items.slice(0, 12).map((item) => item.tokens.cache_read), type: 'bar' },
                ]}
                valueFormatter={(value) => formatNumber(value)}
              />
            </Card>
            <Card title={tr('Activity share')}>
              <AnalyticsChart
                title={tr('Request or step activity')}
                labels={labels}
                series={[{ name: tr('Steps / requests'), data: items.slice(0, 12).map((item) => item.steps), type: 'bar' }]}
                valueFormatter={(value) => formatNumber(value)}
              />
            </Card>
          </div>

          <Card title={tr('Comparison matrix')}>
            <DataTable
              caption={tr('Comparison by {dimension}', { dimension: tr(dimension) })}
              headers={[tr(dimension), tr('Input'), tr('Output'), tr('Cache read'), tr('Cache write'), tr('Reasoning'), tr('Steps / requests'), tr('Harness cost'), tr('Sources')]}
            >
              {items.map((item) => (
                <tr key={item.label}>
                  <td data-label={tr(dimension)} className="table-primary">{item.label}</td>
                  <td data-label={tr('Input')}>{formatNumber(item.tokens.input)}</td>
                  <td data-label={tr('Output')}>{formatNumber(item.tokens.output)}</td>
                  <td data-label={tr('Cache read')}>{formatNumber(item.tokens.cache_read)}</td>
                  <td data-label={tr('Cache write')}>{formatNumber(item.tokens.cache_write)}</td>
                  <td data-label={tr('Reasoning')}>{formatNumber(item.tokens.reasoning)}</td>
                  <td data-label={tr('Steps')}>{formatNumber(item.steps)}</td>
                  <td data-label={tr('Harness cost')}>{formatMoneyMicros(item.harness_cost_micros)}</td>
                  <td data-label={tr('Sources')}>{item.sources}</td>
                </tr>
              ))}
            </DataTable>
          </Card>

          <Card
            title={<span><Calculator size={15} />{tr('What-if API cost simulator')}</span>}
            action={
              <div className="button-row">
                {simulatorTemplates.map((tpl) => (
                  <Button key={tpl.label} type="button" variant="ghost" size="sm" onClick={() => setSimRates({ input: tpl.input, output: tpl.output, cacheRead: tpl.cacheRead, cacheWrite: tpl.cacheWrite })}>
                    {tr(tpl.label)}
                  </Button>
                ))}
              </div>
            }
          >
            <p className="section-description">{tr('Simulate hypothetical API-equivalent cost on your observed token volume using custom USD per 1M token rates.')}</p>
            <div className="simulator-grid">
              <Field label={tr('Observed scope ({dimension})', { dimension: tr(dimension) })}>
                <select value={simTarget} onChange={(e) => setSimTarget(e.target.value)}>
                  <option value="__all__">{tr('All observed ({count})', { count: items.length })}</option>
                  {items.map((item) => <option key={item.label} value={item.label}>{item.label}</option>)}
                </select>
              </Field>
              <Field label={tr('Input $/1M')}>
                <input type="number" min="0" step="0.01" value={simRates.input} onChange={(e) => setSimRates({ ...simRates, input: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label={tr('Output $/1M')}>
                <input type="number" min="0" step="0.01" value={simRates.output} onChange={(e) => setSimRates({ ...simRates, output: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label={tr('Cache read $/1M')}>
                <input type="number" min="0" step="0.01" value={simRates.cacheRead} onChange={(e) => setSimRates({ ...simRates, cacheRead: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label={tr('Cache write $/1M')}>
                <input type="number" min="0" step="0.01" value={simRates.cacheWrite} onChange={(e) => setSimRates({ ...simRates, cacheWrite: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
            </div>
            <div className="metric-grid five simulator-output">
              <MetricCard label={tr('Simulated total')} value={formatMoneyMicros(simTotalMicros)} detail={tr('Hypothetical estimate')} tone="accent" />
              <MetricCard label={tr('Input share')} value={formatMoneyMicros(simBreakdown.inputMicros)} detail={tokenCount(simVolume.input)} />
              <MetricCard label={tr('Output share')} value={formatMoneyMicros(simBreakdown.outputMicros)} detail={tokenCount(simVolume.output)} />
              <MetricCard label={tr('Cache read share')} value={formatMoneyMicros(simBreakdown.cacheReadMicros)} detail={tokenCount(simVolume.cacheRead)} />
              <MetricCard label={tr('Cache write share')} value={formatMoneyMicros(simBreakdown.cacheWriteMicros)} detail={tokenCount(simVolume.cacheWrite)} />
            </div>
          </Card>
        </>
      )}
      <Notice>{trServer(data?.caveat ?? '')} {tr('Use benchmark acceptance, engineering outcomes and reproducible conditions for quality comparisons.')}</Notice>
    </>
  )
}
