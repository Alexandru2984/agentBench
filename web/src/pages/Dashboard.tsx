import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, RefreshCw, TrendingDown, TrendingUp, Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, jsonBody } from '../lib/api'
import { calendarDay, decimal, formatBucket, formatMoneyMicros, formatMoneyMinor, formatNumber, percent } from '../lib/format'
import { useFilterQuery, useIsAdmin } from '../components/Layout'
import { AnalyticsChart } from '../components/Chart'
import { ActivityCalendar, HourlyPunchcardHeatmap } from '../components/Heatmap'
import { ExportLinks } from '../components/ExportLinks'
import { ForecastCard } from '../components/Forecast'
import { ModelBars } from '../components/Recap'
import { Badge, Button, Card, EmptyState, ErrorState, LoadingState, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { BudgetRule, DimensionItem, InsightsResponse, Overview, TokenPoint } from '../lib/types'
import { tr, trCode, trn, trServer } from '../lib/translate'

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
    <span className={`delta-pill delta-${tone}`} title={tr('Change vs previous equal-length period')}>
      {positive ? <TrendingUp size={11} /> : value < 0 ? <TrendingDown size={11} /> : null}
      {positive ? '+' : ''}{decimal(value)}{suffix}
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
        title={tr('Overview')}
        description={tr('Activity across your agents, models and projects.')}
        actions={
          <>
            <ExportLinks />
            {isAdmin && (
              <Button onClick={() => collect.mutate()} disabled={collect.isPending}>
                <RefreshCw size={16} className={collect.isPending ? 'spin' : ''} />{collect.isPending ? tr('Collecting…') : tr('Collect OpenCode')}
              </Button>
            )}
          </>
        }
      />

      {collect.isSuccess && (
        <Notice tone="success">
          {trn(collect.data.sessions_observed, 'Official OpenCode stats and {count} session snapshot collected. No agent configuration was changed.', 'Official OpenCode stats and {count} session snapshots collected. No agent configuration was changed.', { count: formatNumber(collect.data.sessions_observed) })}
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
              label={tr('Processed tokens')}
              value={formatNumber(data.tokens.total_processed)}
              detail={
                <span className="metric-detail-row">
                  <span>{tr('{input} in · {output} out', { input: formatNumber(data.tokens.input), output: formatNumber(data.tokens.output) })}</span>
                  <DeltaPill value={deltas?.total_tokens_pct} />
                </span>
              }
              tone="accent"
            />
            <MetricCard
              label={tr('Cache read')}
              value={formatNumber(data.tokens.cache_read)}
              detail={
                <span className="metric-detail-row">
                  <span>{cacheRatio != null ? tr('{value} hit', { value: percent(cacheRatio) }) : tr('{value} write', { value: formatNumber(data.tokens.cache_write) })}</span>
                  <DeltaPill value={deltas?.cache_hit_pp} suffix="pp" />
                </span>
              }
            />
            <MetricCard
              label={tr('Sessions observed')}
              value={formatNumber(data.sessions)}
              detail={
                <span className="metric-detail-row">
                  <span>{tr('{count} recently observed', { count: formatNumber(data.active_sessions) })}</span>
                  <DeltaPill value={deltas?.sessions_pct} />
                </span>
              }
            />
            <MetricCard
              label={tr('Harness-reported cost')}
              value={formatMoneyMicros(data.harness_cost_micros, data.currency || 'USD')}
              detail={
                <span className="metric-detail-row">
                  <span>{tr('Not subscription billing')}</span>
                  <DeltaPill value={deltas?.harness_cost_pct} invert />
                </span>
              }
            />
            <MetricCard
              label={tr('Monthly subscriptions')}
              value={
                data.monthly_subscription_currencies && data.monthly_subscription_currencies.length > 1
                  ? data.monthly_subscription_currencies.map((item) => formatMoneyMinor(item.monthly_minor, item.currency)).join(' + ')
                  : formatMoneyMinor(data.monthly_subscription_minor, data.currency || 'USD')
              }
              detail={trn(data.projects, '{count} registered project', '{count} registered projects', { count: formatNumber(data.projects) })}
            />
          </div>

          {!hasData ? (
            <Card>
              <EmptyState action={isAdmin ? <Button onClick={() => collect.mutate()}><Zap size={16} />{tr('Connect local OpenCode')}</Button> : <Link className="button button-primary button-md" to="/collectors"><Zap size={16} />{tr('Enroll a collector')}</Link>} />
            </Card>
          ) : (
            <div className="dashboard-grid">
              <Card
                className="span-2"
                title={tr('Tokens per day')}
                action={
                  <div className="card-header-actions">
                    <Tabs
                      label={tr('Chart display mode')}
                      value={chartMode}
                      onChange={(v) => setChartMode(v as 'bar' | 'line')}
                      items={[{ value: 'bar', label: tr('Bars') }, { value: 'line', label: tr('Trend') }]}
                    />
                    <Link to="/analytics/tokens" className="text-link">{tr('Detailed analytics')} <ArrowRight size={13} /></Link>
                  </div>
                }
              >
                {series?.series.length ? (
                  <AnalyticsChart
                    title={tr('Daily processed tokens by category')}
                    labels={series.series.map((point) => formatBucket(point.bucket))}
                    series={[
                      { name: tr('Input'), data: series.series.map((point) => point.input), stack: 'tokens', type: chartMode },
                      { name: tr('Output'), data: series.series.map((point) => point.output), stack: 'tokens', type: chartMode },
                      { name: tr('Cache read'), data: series.series.map((point) => point.cache_read), stack: 'tokens', type: chartMode },
                      { name: tr('Cache write'), data: series.series.map((point) => point.cache_write), stack: 'tokens', type: chartMode },
                    ]}
                    valueFormatter={(value) => formatNumber(value)}
                  />
                ) : (
                  <EmptyState />
                )}
              </Card>

              <ForecastCard query={query} />

              <Card
                className="span-2"
                title={tr('Activity')}
                action={
                  <Tabs
                    label={tr('Heatmap mode')}
                    value={heatTab}
                    onChange={(v) => setHeatTab(v as 'calendar' | 'punchcard')}
                    items={[{ value: 'calendar', label: tr('Calendar') }, { value: 'punchcard', label: tr('7×24 hours') }]}
                  />
                }
              >
                {heatTab === 'calendar' ? (
                  <ActivityCalendar days={insights?.daily_heatmap ?? []} from={calendarDay(181)} />
                ) : (
                  <HourlyPunchcardHeatmap data={insights?.hourly_punchcard ?? []} />
                )}
              </Card>

              <Card
                title={tr('Budgets')}
                action={<Link to="/budgets" className="text-link">{tr('Manage')} <ArrowRight size={13} /></Link>}
              >
                {!budgets?.items.length ? (
                  <div className="budget-mini-empty">
                    <p className="muted-text">{tr('Set daily or monthly token, cost or error guardrails to receive automatic alerts.')}</p>
                    <Link to="/budgets" className="button button-secondary button-sm">{tr('Create guardrail')}</Link>
                  </div>
                ) : (
                  <div className="budget-mini-list">
                    {budgets.items.slice(0, 4).map((rule) => (
                      <div key={rule.id} className="budget-mini-item">
                        <div className="budget-mini-top">
                          <span>{rule.name}</span>
                          <Badge tone={rule.status === 'exceeded' ? 'bad' : rule.status === 'warning' ? 'warn' : rule.status === 'paused' ? 'neutral' : 'good'}>
                            {decimal(rule.percent_used, 0)}%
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

              <Card title={tr('Models')} action={<Link to="/analytics/models" className="text-link">{tr('Compare')} <ArrowRight size={13} /></Link>}>
                {models?.items.length
                  ? <ModelBars models={models.items.slice(0, 6).map((item) => ({ model: item.label, tokens: item.tokens.total_processed ?? 0 }))} total={data.tokens.total_processed ?? 0} />
                  : <p className="muted-text">{tr('No model details in this range.')}</p>}
              </Card>

              <Card title={tr('Worth a look')}>
                {insights?.highlights.length ? (
                  <div className="insights-list">
                    {insights.highlights.map((h) => (
                      <div key={h.id} className={`insight-pill insight-${h.tone}`}>
                        <strong>{trServer(h.title)}</strong>
                        <p>{trServer(h.body)}</p>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="muted-text">{tr('Insights appear automatically once sufficient usage events are observed.')}</p>
                )}
                {!!insights?.tools.length && (
                  <div className="tool-mini-list">
                    <h3>{tr('Most used tools')}</h3>
                    {insights.tools.slice(0, 4).map((tool) => (
                      <div key={tool.category} className="tool-mini-row">
                        <span>{trCode(tool.category)}</span>
                        <span>{trn(tool.calls, '{count} call', '{count} calls', { count: formatNumber(tool.calls) })}{tool.errors > 0 && ` · ${trn(tool.errors, '{count} error', '{count} errors')}`}</span>
                      </div>
                    ))}
                  </div>
                )}
              </Card>

              <Card title={tr('Right now')}>
                <dl className="detail-list">
                  <div><dt>{tr('Active in the last 15 minutes')}</dt><dd>{data.active_sessions}</dd></div>
                  <div><dt>{tr('Collectors online')}</dt><dd>{data.collectors_online}</dd></div>
                  <div><dt>{tr('Registered projects')}</dt><dd>{data.projects}</dd></div>
                </dl>
                <p className="field-note">{trServer(data.coverage.message)}</p>
              </Card>
            </div>
          )}
        </>
      )}
    </>
  )
}
