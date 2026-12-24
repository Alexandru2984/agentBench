import { useQuery } from '@tanstack/react-query'
import { CalendarRange, TriangleAlert } from 'lucide-react'
import { api } from '../lib/api'
import { formatDate, formatMoneyMicros, formatNumber } from '../lib/format'
import type { ForecastResponse } from '../lib/types'
import { Card } from './ui'

export function ForecastCard({ query }: { query: string }) {
  const filters = new URLSearchParams(query)
  filters.delete('from')
  filters.delete('to')
  const scope = filters.toString()
  const { data } = useQuery({ queryKey: ['forecast', scope], queryFn: () => api<ForecastResponse>(`/analytics/forecast?${scope}`) })
  if (!data) return null
  const { tokens, cost_micros: cost, month_to_date: observed } = data
  const position = (value: number) => tokens ? `${Math.min(100, value / Math.max(tokens.high, 1) * 100)}%` : '0%'
  const spikes = data.anomalies.slice(-3).reverse()
  return (
    <Card title={<span><CalendarRange size={15} />Month-end forecast</span>}>
      {tokens ? (
        <>
          <div className="forecast-value">{formatNumber(tokens.projected)}<small>tokens by {formatDate(data.month_end)}</small></div>
          <div className="forecast-track" role="img" aria-label={`${formatNumber(observed.tokens)} used so far, projected ${formatNumber(tokens.projected)}, range ${formatNumber(tokens.low)} to ${formatNumber(tokens.high)}`}>
            <span className="forecast-range" style={{ left: position(tokens.low), right: 0 }} />
            <span className="forecast-observed" style={{ width: position(observed.tokens) }} />
            <span className="forecast-marker" style={{ left: position(tokens.projected) }} />
          </div>
          <dl className="forecast-facts">
            <div><dt>So far</dt><dd>{formatNumber(observed.tokens)}</dd></div>
            <div><dt>Likely range</dt><dd>{formatNumber(tokens.low)} – {formatNumber(tokens.high)}</dd></div>
            {cost && <div><dt>Reported cost</dt><dd>{formatMoneyMicros(cost.projected)}</dd></div>}
          </dl>
        </>
      ) : (
        <p className="muted-text">A forecast needs {data.minimum_history_days} full days of history. {data.history_days} so far.</p>
      )}
      {spikes.length > 0 && (
        <ul className="spike-list">
          {spikes.map((spike) => (
            <li key={spike.date}><TriangleAlert size={14} /><span>{formatDate(spike.date)}</span><strong>{spike.ratio.toFixed(1)}× a typical day</strong></li>
          ))}
        </ul>
      )}
      <details className="method-note"><summary>How this is calculated</summary><p>{data.method}</p></details>
    </Card>
  )
}
