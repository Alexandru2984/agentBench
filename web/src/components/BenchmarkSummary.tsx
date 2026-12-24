import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { formatDuration, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import type { BenchmarkGroup, Spread } from '../lib/types'
import { Badge, Card, EmptyState, ErrorState, LoadingState } from './ui'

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
      <figcaption><span>Median cost: $0 to {formatMoneyMicros(maximum)}</span><span>Success rate: 0% to 100%</span></figcaption>
    </figure>
  )
}

export function BenchmarkSummary() {
  const { data, isLoading, error } = useQuery({ queryKey: ['benchmark-summary'], queryFn: () => api<{ items: BenchmarkGroup[]; method: string }>('/benchmarks/summary') })
  if (isLoading) return <LoadingState />
  if (error) return <ErrorState error={error} />
  if (!data?.items.length) return <Card><EmptyState title="No finished runs yet" body="Record completed or failed runs across two or more models on the same benchmark to compare success, time and cost." /></Card>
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
                    {group.pareto && groups.length > 1 && <Badge tone="good">Efficient</Badge>}
                    <Badge tone={group.runs < 5 ? 'warn' : 'neutral'}>{group.runs} {group.runs === 1 ? 'run' : 'runs'}</Badge>
                  </div>
                </header>
                <div className="interval" role="img" aria-label={`Success ${percent(group.success_rate)}, 95% interval ${percent(group.success_low)} to ${percent(group.success_high)}`}>
                  <span style={{ left: `${group.success_low * 100}%`, right: `${100 - group.success_high * 100}%` }} />
                  <i style={{ left: `${group.success_rate * 100}%` }} />
                </div>
                <dl>
                  <div><dt>Success</dt><dd>{group.successes}/{group.runs}<small>{percent(group.success_low)} – {percent(group.success_high)}</small></dd></div>
                  <div><dt>Time</dt><dd>{spreadText(group.duration_seconds, formatDuration)}</dd></div>
                  <div><dt>Cost</dt><dd>{spreadText(group.cost_micros, formatMoneyMicros)}</dd></div>
                  <div><dt>Tokens</dt><dd>{spreadText(group.tokens, formatNumber)}</dd></div>
                  <div><dt>Interventions</dt><dd>{spreadText(group.interventions, formatNumber)}</dd></div>
                </dl>
              </article>
            ))}
          </div>
        </Card>
      ))}
      <p className="method-note">{data.method} Fewer than 5 runs rarely separate two models.</p>
    </>
  )
}
