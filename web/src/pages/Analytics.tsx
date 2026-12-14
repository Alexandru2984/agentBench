import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Calculator, CloudDownload, FileJson, Info } from 'lucide-react'
import { api } from '../lib/api'
import { formatDate, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import { useFilterQuery } from '../components/Layout'
import { AnalyticsChart } from '../components/Chart'
import { Badge, Button, Card, DataTable, EmptyState, ErrorState, Field, LoadingState, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { DimensionItem, InsightsResponse, TokenPoint } from '../lib/types'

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
    data?.series.map((point) =>
      bucket === 'hour'
        ? new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' }).format(new Date(point.bucket))
        : new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(new Date(point.bucket)),
    ) ?? []

  return (
    <>
      <PageHeader
        eyebrow="USAGE ANALYTICS"
        title="Token analytics"
        description="Normalized token categories, cache efficiency and observed trends. Reasoning is not blindly added to output."
        actions={
          <>
            <a className="button button-secondary button-md" href={`/api/v1/export/usage.csv?${filterQuery}`}>
              <CloudDownload size={15} />Export CSV
            </a>
            <a className="button button-secondary button-md" href={`/api/v1/export/report.json?${filterQuery}`}>
              <FileJson size={15} />Export JSON
            </a>
          </>
        }
      />
      <div className="metric-grid five">
        <MetricCard label="Input" value={formatNumber(totals?.input)} />
        <MetricCard label="Output" value={formatNumber(totals?.output)} />
        <MetricCard label="Cache read" value={formatNumber(totals?.cache)} tone="accent" />
        <MetricCard label="Reasoning (included)" value={formatNumber(totals?.reasoning)} />
        <MetricCard label="Harness cost" value={formatMoneyMicros(totals?.cost)} />
      </div>

      <Card
        title="Consumption over time"
        action={
          <Tabs
            label="Time bucket"
            value={bucket}
            onChange={setBucket}
            items={['hour', 'day', 'week', 'month'].map((value) => ({ value, label: value[0]?.toUpperCase() + value.slice(1) }))}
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
            title="Processed token categories"
            labels={labels}
            series={[
              { name: 'Input', data: data.series.map((p) => p.input), stack: 'tokens' },
              { name: 'Output', data: data.series.map((p) => p.output), stack: 'tokens' },
              { name: 'Cache read', data: data.series.map((p) => p.cache_read), stack: 'tokens' },
              { name: 'Cache write', data: data.series.map((p) => p.cache_write), stack: 'tokens' },
            ]}
            valueFormatter={(value) => formatNumber(value)}
            height={360}
          />
        )}
      </Card>

      {!!data?.series.length && (
        <div className="dashboard-grid">
          <Card className="span-2" title="Cache-hit ratio trend">
            <AnalyticsChart
              title="Cache-hit ratio percentage"
              labels={labels}
              series={[
                {
                  name: 'Cache hit %',
                  data: data.series.map((p) => (p.cache_hit_ratio == null ? null : Number((p.cache_hit_ratio * 100).toFixed(1)))),
                  color: '#44d7b6',
                },
              ]}
              valueFormatter={(value) => `${value.toFixed(1)}%`}
              height={240}
            />
          </Card>
          <Card title="Tool &amp; error activity">
            {insights?.tools.length || insights?.errors.length ? (
              <div className="insights-list">
                {insights.tools.slice(0, 5).map((tool) => (
                  <div key={tool.category} className="tool-mini-row">
                    <span><strong>{tool.category}</strong></span>
                    <span>
                      {formatNumber(tool.calls)} calls
                      {tool.avg_duration_ms != null ? ` · ${formatNumber(tool.avg_duration_ms)} ms avg` : ''}
                    </span>
                  </div>
                ))}
                {insights.errors.slice(0, 4).map((err) => (
                  <div key={err.category} className="tool-mini-row">
                    <Badge tone="bad">{err.category}</Badge>
                    <span>{formatNumber(err.count)} events</span>
                  </div>
                ))}
              </div>
            ) : (
              <p className="muted-text">Per-tool and error category breakdowns require event-level telemetry (OTLP or Codex JSONL).</p>
            )}
          </Card>
        </div>
      )}

      <div className="dashboard-grid">
        <Card title="Cache efficiency">
          <DataTable caption="Cache efficiency by time bucket" headers={['Bucket', 'Cache read', 'Total processed', 'Cache hit ratio', 'Observations']}>
            {data?.series.map((point) => (
              <tr key={point.bucket}>
                <td data-label="Bucket">{formatDate(point.bucket)}</td>
                <td data-label="Cache read">{formatNumber(point.cache_read)}</td>
                <td data-label="Total processed">{formatNumber(point.total_processed)}</td>
                <td data-label="Cache hit ratio">{percent(point.cache_hit_ratio)}</td>
                <td data-label="Observations">{point.observations}</td>
              </tr>
            ))}
          </DataTable>
        </Card>
        <Card title={<span><Info size={16} />Metric definitions</span>}>
          <dl className="definition-list">
            {Object.entries(data?.definitions ?? {}).map(([key, value]) => (
              <div key={key}>
                <dt>{key.replaceAll('_', ' ')}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
          <Notice>Cache savings are not money actually saved. Context-window occupancy cannot be inferred from cumulative historical token totals.</Notice>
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
        eyebrow="COMPARISONS"
        title="Models, providers & harnesses"
        description="Compare observed consumption and activity. These are operational distributions, not subjective quality rankings."
      />
      <Card>
        <Tabs
          label="Comparison dimension"
          value={dimension}
          onChange={(next) => { setDimension(next); setSimTarget('__all__') }}
          items={['model', 'provider', 'harness', 'project', 'host'].map((value) => ({ value, label: value[0]?.toUpperCase() + value.slice(1) }))}
        />
      </Card>
      {isLoading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState error={error} retry={() => void refetch()} />
      ) : !items.length ? (
        <Card><EmptyState /></Card>
      ) : (
        <>
          <div className="dashboard-grid">
            <Card className="span-2" title={`Processed tokens by ${dimension}`}>
              <AnalyticsChart
                title={`${dimension} token distribution`}
                labels={labels}
                series={[
                  { name: 'Input', data: items.slice(0, 12).map((item) => item.tokens.input), type: 'bar' },
                  { name: 'Output', data: items.slice(0, 12).map((item) => item.tokens.output), type: 'bar' },
                  { name: 'Cache read', data: items.slice(0, 12).map((item) => item.tokens.cache_read), type: 'bar' },
                ]}
                valueFormatter={(value) => formatNumber(value)}
              />
            </Card>
            <Card title="Activity share">
              <AnalyticsChart
                title="Request or step activity"
                labels={labels}
                series={[{ name: 'Steps / requests', data: items.slice(0, 12).map((item) => item.steps), type: 'bar', color: '#73a6ff' }]}
                valueFormatter={(value) => formatNumber(value)}
              />
            </Card>
          </div>

          <Card title="Comparison matrix">
            <DataTable
              caption={`${dimension} comparison`}
              headers={[dimension, 'Input', 'Output', 'Cache read', 'Cache write', 'Reasoning', 'Steps / requests', 'Harness cost', 'Sources']}
            >
              {items.map((item) => (
                <tr key={item.label}>
                  <td data-label={dimension} className="table-primary">{item.label}</td>
                  <td data-label="Input">{formatNumber(item.tokens.input)}</td>
                  <td data-label="Output">{formatNumber(item.tokens.output)}</td>
                  <td data-label="Cache read">{formatNumber(item.tokens.cache_read)}</td>
                  <td data-label="Cache write">{formatNumber(item.tokens.cache_write)}</td>
                  <td data-label="Reasoning">{formatNumber(item.tokens.reasoning)}</td>
                  <td data-label="Steps">{formatNumber(item.steps)}</td>
                  <td data-label="Harness cost">{formatMoneyMicros(item.harness_cost_micros)}</td>
                  <td data-label="Sources">{item.sources}</td>
                </tr>
              ))}
            </DataTable>
          </Card>

          <Card
            title={<span><Calculator size={15} />What-if API cost simulator</span>}
            action={
              <div className="button-row">
                {simulatorTemplates.map((tpl) => (
                  <Button key={tpl.label} type="button" variant="ghost" size="sm" onClick={() => setSimRates({ input: tpl.input, output: tpl.output, cacheRead: tpl.cacheRead, cacheWrite: tpl.cacheWrite })}>
                    {tpl.label}
                  </Button>
                ))}
              </div>
            }
          >
            <p className="section-description">Simulate hypothetical API-equivalent cost on your observed token volume using custom USD per 1M token rates.</p>
            <div className="simulator-grid">
              <Field label={`Observed scope (${dimension})`}>
                <select value={simTarget} onChange={(e) => setSimTarget(e.target.value)}>
                  <option value="__all__">All observed ({items.length})</option>
                  {items.map((item) => <option key={item.label} value={item.label}>{item.label}</option>)}
                </select>
              </Field>
              <Field label="Input $/1M">
                <input type="number" min="0" step="0.01" value={simRates.input} onChange={(e) => setSimRates({ ...simRates, input: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label="Output $/1M">
                <input type="number" min="0" step="0.01" value={simRates.output} onChange={(e) => setSimRates({ ...simRates, output: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label="Cache read $/1M">
                <input type="number" min="0" step="0.01" value={simRates.cacheRead} onChange={(e) => setSimRates({ ...simRates, cacheRead: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
              <Field label="Cache write $/1M">
                <input type="number" min="0" step="0.01" value={simRates.cacheWrite} onChange={(e) => setSimRates({ ...simRates, cacheWrite: Math.max(0, Number(e.target.value) || 0) })} />
              </Field>
            </div>
            <div className="metric-grid five simulator-output">
              <MetricCard label="Simulated total" value={formatMoneyMicros(simTotalMicros)} detail="Hypothetical estimate" tone="accent" />
              <MetricCard label="Input share" value={formatMoneyMicros(simBreakdown.inputMicros)} detail={`${formatNumber(simVolume.input)} tokens`} />
              <MetricCard label="Output share" value={formatMoneyMicros(simBreakdown.outputMicros)} detail={`${formatNumber(simVolume.output)} tokens`} />
              <MetricCard label="Cache read share" value={formatMoneyMicros(simBreakdown.cacheReadMicros)} detail={`${formatNumber(simVolume.cacheRead)} tokens`} />
              <MetricCard label="Cache write share" value={formatMoneyMicros(simBreakdown.cacheWriteMicros)} detail={`${formatNumber(simVolume.cacheWrite)} tokens`} />
            </div>
          </Card>
        </>
      )}
      <Notice>{data?.caveat} Use benchmark acceptance, engineering outcomes and reproducible conditions for quality comparisons.</Notice>
    </>
  )
}
