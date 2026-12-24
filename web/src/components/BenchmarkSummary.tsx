import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { formatDuration, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import type { BenchmarkGroup, Spread } from '../lib/types'
import { Badge, Card, EmptyState, ErrorState, LoadingState } from './ui'
import { tr, trn, trServer } from '../lib/translate'

const spreadText = (spread: Spread | null, format: (value: number) => string) =>
  !spread ? '—' : <>{format(spread.median)}{spread.n > 1 && <small>{format(spread.q1)} – {format(spread.q3)}</small>}</>

function Frontier({ groups }: { groups: BenchmarkGroup[] }) {
  const points = groups.filter((group) => group.cost_micros)
  if (points.length < 2) return null
  const maximum = Math.max(...points.map((group) => group.cost_micros!.median), 1)
  return (
    <figure className="frontier">
      <div className="frontier-plot" aria-hidden="true">
        {points.map((group) => {
          const x = group.cost_micros!.median / maximum * 100
          return (
            <span key={`${group.harness}-${group.provider}-${group.model}`} className={`frontier-point ${group.pareto ? 'efficient' : ''} ${x > 60 ? 'flip' : ''}`} style={{ left: `${x}%`, bottom: `${group.success_rate * 100}%` }}>
              <i /><b>{group.model}</b>
            </span>
          )
        })}
      </div>
      <figcaption><span>{tr('Median cost: {low} to {high}', { low: formatMoneyMicros(0), high: formatMoneyMicros(maximum) })}</span><span>{tr('Success rate: 0% to 100%')}</span></figcaption>
    </figure>
  )
}

export function BenchmarkSummary() {
  const { data, isLoading, error } = useQuery({ queryKey: ['benchmark-summary'], queryFn: () => api<{ items: BenchmarkGroup[]; method: string }>('/benchmarks/summary') })
  if (isLoading) return <LoadingState />
  if (error) return <ErrorState error={error} />
  if (!data?.items.length) return <Card><EmptyState title={tr('No finished runs yet')} body={tr('Record completed or failed runs across two or more models on the same benchmark to compare success, time and cost.')} /></Card>
  const benchmarks = new Map<string, BenchmarkGroup[]>()
  for (const group of data.items) benchmarks.set(group.benchmark_id, [...(benchmarks.get(group.benchmark_id) ?? []), group])
  return (
    <>
      {[...benchmarks.values()].map((groups) => (
        <Card key={groups[0]!.benchmark_id} title={`${groups[0]!.benchmark} · v${groups[0]!.benchmark_version}`}>
          <Frontier groups={groups} />
          <div className="comparison-list">
            {[...groups].sort((a, b) => b.success_low - a.success_low).map((group) => (
              <article key={`${group.harness}-${group.provider}-${group.model}`} className="comparison-row">
                <header>
                  <div><strong>{group.model}</strong><small>{group.harness}{group.provider && ` · ${group.provider}`}</small></div>
                  <div className="comparison-badges">
                    {group.pareto && groups.length > 1 && <Badge tone="good">{tr('Efficient')}</Badge>}
                    <Badge tone={group.runs < 5 ? 'warn' : 'neutral'}>{trn(group.runs, '{count} run', '{count} runs')}</Badge>
                  </div>
                </header>
                <div className="interval" role="img" aria-label={tr('Success {rate}, 95% interval {low} to {high}', { rate: percent(group.success_rate), low: percent(group.success_low), high: percent(group.success_high) })}>
                  <span style={{ left: `${group.success_low * 100}%`, right: `${100 - group.success_high * 100}%` }} />
                  <i style={{ left: `${group.success_rate * 100}%` }} />
                </div>
                <dl>
                  <div><dt>{tr('Success')}</dt><dd>{group.successes}/{group.runs}<small>{percent(group.success_low)} – {percent(group.success_high)}</small></dd></div>
                  <div><dt>{tr('Time')}</dt><dd>{spreadText(group.duration_seconds, formatDuration)}</dd></div>
                  <div><dt>{tr('Cost')}</dt><dd>{spreadText(group.cost_micros, formatMoneyMicros)}</dd></div>
                  <div><dt>{tr('Tokens')}</dt><dd>{spreadText(group.tokens, formatNumber)}</dd></div>
                  <div><dt>{tr('Interventions')}</dt><dd>{spreadText(group.interventions, formatNumber)}</dd></div>
                </dl>
              </article>
            ))}
          </div>
        </Card>
      ))}
      <p className="method-note">{trServer(data.method)} {tr('Fewer than 5 runs rarely separate two models.')}</p>
    </>
  )
}
