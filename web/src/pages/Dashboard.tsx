import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, ArrowRight, CloudDownload, Database, FileJson, Flame, RefreshCw, ShieldAlert, TrendingDown, TrendingUp, Wrench, Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, jsonBody } from '../lib/api'
import { formatMoneyMicros, formatMoneyMinor, formatNumber, percent } from '../lib/format'
import { useFilterQuery, useIsAdmin } from '../components/Layout'
import { AnalyticsChart } from '../components/Chart'
import { ActivityCalendarHeatmap, HourlyPunchcardHeatmap } from '../components/Heatmap'
import { ForecastCard } from '../components/Forecast'
import { Badge, Button, Card, EmptyState, ErrorState, LoadingState, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { BudgetRule, DimensionItem, InsightsResponse, Overview, TokenPoint } from '../lib/types'

export function useOpenCodeCollect() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => api<{ sessions_observed: number }>('/integrations/opencode/collect', jsonBody({})),
    onSuccess: () => { void client.invalidateQueries() },
  })
}

function DeltaPill({ value, suffix = '%', invert = false }: { value: number | null | undefined; suffix?: string; invert?: boolean }) {
  if (value == null || !Number.isFinite(value)) return null
  const positive = value > 0
  const good = invert ? !positive : positive
  const tone = Math.abs(value) < 0.05 ? 'neutral' : good ? 'good' : 'warn'
  return (
    <span className={`delta-pill delta-${tone}`} title="Change vs previous equal-length period">
      {positive ? <TrendingUp size={11} /> : value < 0 ? <TrendingDown size={11} /> : null}
      {positive ? '+' : ''}{value.toFixed(1)}{suffix}
    </span>
  )
}

export function OverviewPage() {
  const query = useFilterQuery()
  const isAdmin = useIsAdmin()
  const [chartMode, setChartMode] = useState<'bar' | 'line'>('bar')
  const [heatTab, setHeatTab] = useState<'calendar' | 'punchcard'>('calendar')

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['overview', query],
    queryFn: () => api<Overview>(`/overview?${query}`),
    refetchInterval: 60000,
  })
  const { data: series } = useQuery({
    queryKey: ['tokens', query, 'day'],
    queryFn: () => api<{ series: TokenPoint[] }>(`/analytics/tokens?${query}&bucket=day`),
    enabled: !!data,
  })
  const { data: models } = useQuery({
    queryKey: ['dimensions', query, 'model'],
    queryFn: () => api<{ items: DimensionItem[] }>(`/analytics/dimensions?${query}&dimension=model`),
    enabled: !!data,
  })
  const { data: insights } = useQuery({
    queryKey: ['insights', query],
    queryFn: () => api<InsightsResponse>(`/analytics/insights?${query}`),
    enabled: !!data,
  })
  const { data: budgets } = useQuery({
    queryKey: ['budgets'],
    queryFn: () => api<{ items: BudgetRule[] }>('/budgets'),
    enabled: !!data,
  })

  const collect = useOpenCodeCollect()
  const hasData = !!data && (data.sessions > 0 || data.tokens.total_processed != null)
  const deltas = insights?.period_comparison.deltas
  const cacheRatio = insights?.period_comparison.current.cache_hit_ratio

  return (
    <>
      <PageHeader
        eyebrow="WORKSPACE PULSE"
        title="AI engineering, in focus."
        description="Observed activity across your agents, models and projects. Unknown values stay unknown."
        actions={
          <>
            <a className="button button-secondary button-md" href={`/api/v1/export/usage.csv?${query}`}>
              <CloudDownload size={15} />Export
            </a>
            <a className="button button-secondary button-md" href={`/api/v1/export/report.json?${query}`}>
              <FileJson size={15} />JSON
            </a>
            {isAdmin && (
              <Button onClick={() => collect.mutate()} disabled={collect.isPending}>
                <RefreshCw size={15} className={collect.isPending ? 'spin' : ''} />
                {collect.isPending ? 'Collecting…' : 'Collect OpenCode'}
              </Button>
            )}
          </>
        }
      />

      {collect.isSuccess && (
        <Notice tone="success">
          Official OpenCode stats and {formatNumber(collect.data.sessions_observed)} session snapshots collected. No agent configuration was changed.
        </Notice>
      )}
      {collect.isError && <Notice>{collect.error.message}</Notice>}

      {isLoading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState error={error} retry={() => void refetch()} />
      ) : data && (
        <>
          <div className="metric-grid five">
            <MetricCard
              label="Processed tokens"
              value={formatNumber(data.tokens.total_processed)}
              detail={
                <span className="metric-detail-row">
                  <span>{formatNumber(data.tokens.input)} in · {formatNumber(data.tokens.output)} out</span>
                  <DeltaPill value={deltas?.total_tokens_pct} />
                </span>
              }
              tone="accent"
            />
            <MetricCard
              label="Cache read"
              value={formatNumber(data.tokens.cache_read)}
              detail={
                <span className="metric-detail-row">
                  <span>{cacheRatio != null ? `${percent(cacheRatio)} hit` : `${formatNumber(data.tokens.cache_write)} write`}</span>
                  <DeltaPill value={deltas?.cache_hit_pp} suffix="pp" />
                </span>
              }
            />
            <MetricCard
              label="Sessions observed"
              value={formatNumber(data.sessions)}
              detail={
                <span className="metric-detail-row">
                  <span>{formatNumber(data.active_sessions)} recently observed</span>
                  <DeltaPill value={deltas?.sessions_pct} />
                </span>
              }
            />
            <MetricCard
              label="Harness-reported cost"
              value={formatMoneyMicros(data.harness_cost_micros, data.currency || 'USD')}
              detail={
                <span className="metric-detail-row">
                  <span>Not subscription billing</span>
                  <DeltaPill value={deltas?.harness_cost_pct} invert />
                </span>
              }
            />
            <MetricCard
              label="Monthly subscriptions"
              value={
                data.monthly_subscription_currencies && data.monthly_subscription_currencies.length > 1
                  ? data.monthly_subscription_currencies.map((item) => formatMoneyMinor(item.monthly_minor, item.currency)).join(' + ')
                  : formatMoneyMinor(data.monthly_subscription_minor, data.currency || 'USD')
              }
              detail={`${formatNumber(data.projects)} registered projects`}
            />
          </div>

          {!hasData ? (
            <Card>
              <EmptyState action={isAdmin ? <Button onClick={() => collect.mutate()}><Zap size={16} />Connect local OpenCode</Button> : <Link className="button button-primary button-md" to="/collectors"><Zap size={16} />Enroll a collector</Link>} />
            </Card>
          ) : (
            <div className="dashboard-grid">
              <Card
                className="span-2"
                title="Token flow"
                action={
                  <div className="card-header-actions">
                    <Tabs
                      label="Chart display mode"
                      value={chartMode}
                      onChange={(v) => setChartMode(v as 'bar' | 'line')}
                      items={[{ value: 'bar', label: 'Bars' }, { value: 'line', label: 'Trend' }]}
                    />
                    <Link to="/analytics/tokens" className="text-link">Detailed analytics <ArrowRight size={13} /></Link>
                  </div>
                }
              >
                {series?.series.length ? (
                  <AnalyticsChart
                    title="Daily processed tokens by category"
                    labels={series.series.map((point) => new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(new Date(point.bucket)))}
                    series={[
                      { name: 'Input', data: series.series.map((point) => point.input), stack: 'tokens', type: chartMode },
                      { name: 'Output', data: series.series.map((point) => point.output), stack: 'tokens', type: chartMode },
                      { name: 'Cache read', data: series.series.map((point) => point.cache_read), stack: 'tokens', type: chartMode },
                      { name: 'Cache write', data: series.series.map((point) => point.cache_write), stack: 'tokens', type: chartMode },
                    ]}
                    valueFormatter={(value) => formatNumber(value)}
                  />
                ) : (
                  <EmptyState />
                )}
              </Card>

              <ForecastCard query={query} />

              <Card title="Workspace health">
                <div className="health-list">
                  <div>
                    <span className="health-icon good"><Activity size={17} /></span>
                    <span>Recently active sessions<small>Observed in the last 15 minutes</small></span>
                    <strong>{data.active_sessions}</strong>
                  </div>
                  <div>
                    <span className="health-icon"><CloudDownload size={17} /></span>
                    <span>Collectors online<small>Heartbeat within 3 minutes</small></span>
                    <strong>{data.collectors_online}</strong>
                  </div>
                  <div>
                    <span className="health-icon"><Database size={17} /></span>
                    <span>Registered projects<small>Explicitly registered only</small></span>
                    <strong>{data.projects}</strong>
                  </div>
                </div>
                <div className="coverage-box">
                  <strong>Observed usage</strong>
                  <p>{data.coverage.message}</p>
                </div>
              </Card>

              <Card
                className="span-2"
                title={<span><Flame size={15} />Activity heatmap</span>}
                action={
                  <Tabs
                    label="Heatmap mode"
                    value={heatTab}
                    onChange={(v) => setHeatTab(v as 'calendar' | 'punchcard')}
                    items={[{ value: 'calendar', label: '91-day calendar' }, { value: 'punchcard', label: '7×24 hours' }]}
                  />
                }
              >
                {heatTab === 'calendar' ? (
                  <ActivityCalendarHeatmap data={insights?.daily_heatmap ?? []} />
                ) : (
                  <HourlyPunchcardHeatmap data={insights?.hourly_punchcard ?? []} />
                )}
              </Card>

              <Card
                title={<span><ShieldAlert size={15} />Budget guardrails</span>}
                action={<Link to="/budgets" className="text-link">Manage <ArrowRight size={13} /></Link>}
              >
                {!budgets?.items.length ? (
                  <div className="budget-mini-empty">
                    <p className="muted-text">Set daily or monthly token, cost or error guardrails to receive automatic alerts.</p>
                    <Link to="/budgets" className="button button-secondary button-sm">Create guardrail</Link>
                  </div>
                ) : (
                  <div className="budget-mini-list">
                    {budgets.items.slice(0, 4).map((rule) => (
                      <div key={rule.id} className="budget-mini-item">
                        <div className="budget-mini-top">
                          <span>{rule.name}</span>
                          <Badge tone={rule.status === 'exceeded' ? 'bad' : rule.status === 'warning' ? 'warn' : rule.status === 'paused' ? 'neutral' : 'good'}>
                            {rule.percent_used.toFixed(0)}%
                          </Badge>
                        </div>
                        <div className="budget-track">
                          <span className={`budget-fill status-${rule.status}`} style={{ width: `${Math.min(100, rule.percent_used)}%` }} />
                        </div>
                        <small>
                          {rule.metric.endsWith('_cost_micros')
                            ? `${formatMoneyMicros(rule.current_value)} / ${formatMoneyMicros(rule.threshold)}`
                            : `${formatNumber(rule.current_value)} / ${formatNumber(rule.threshold)}`}
                        </small>
                      </div>
                    ))}
                  </div>
                )}
              </Card>

              <Card title="Model distribution" action={<Link to="/analytics/models" className="text-link">Compare <ArrowRight size={13} /></Link>}>
                <div className="distribution-list">
                  {models?.items.slice(0, 6).map((item) => {
                    const maximum = models.items[0]?.tokens.total_processed ?? 1
                    return (
                      <div key={item.label}>
                        <div><span>{item.label}</span><strong>{formatNumber(item.tokens.total_processed)}</strong></div>
                        <div className="distribution-track">
                          <span style={{ width: `${Math.min(100, ((item.tokens.total_processed ?? 0) / (maximum || 1)) * 100)}%` }} />
                        </div>
                      </div>
                    )
                  })}
                  {!models?.items.length && <p className="muted-text">Model details unavailable for this range.</p>}
                </div>
              </Card>

              <Card title={<span><Wrench size={15} />Observed insights &amp; tools</span>}>
                {insights?.highlights.length ? (
                  <div className="insights-list">
                    {insights.highlights.map((h) => (
                      <div key={h.id} className={`insight-pill insight-${h.tone}`}>
                        <strong>{h.title}</strong>
                        <p>{h.body}</p>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="muted-text">Insights appear automatically once sufficient usage events are observed.</p>
                )}
                {!!insights?.tools.length && (
                  <div className="tool-mini-list">
                    <div className="nav-label">Top tools observed</div>
                    {insights.tools.slice(0, 5).map((tool) => (
                      <div key={tool.category} className="tool-mini-row">
                        <span>{tool.category}</span>
                        <span>{formatNumber(tool.calls)} calls{tool.errors > 0 ? ` · ${tool.errors} err` : ''}</span>
                      </div>
                    ))}
                  </div>
                )}
              </Card>

              <Card title="Quick paths">
                <div className="quick-links">
                  <Link to="/sessions"><span>Explore session metadata</span><ArrowRight size={15} /></Link>
                  <Link to="/budgets"><span>Configure budget guardrails</span><ArrowRight size={15} /></Link>
                  <Link to="/subscriptions"><span>Track subscription efficiency</span><ArrowRight size={15} /></Link>
                  <Link to="/benchmarks"><span>Compare reproducible runs</span><ArrowRight size={15} /></Link>
                  <Link to="/integrations"><span>Review integration coverage</span><ArrowRight size={15} /></Link>
                </div>
              </Card>
            </div>
          )}
        </>
      )}
    </>
  )
}
