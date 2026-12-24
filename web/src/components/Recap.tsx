import { formatDate, formatMoneyMicros, formatNumber, percent } from '../lib/format'
import type { Recap } from '../lib/types'
import { ActivityCalendar } from './Heatmap'

export const plural = (count: number, noun: string) => `${formatNumber(count)} ${noun}${count === 1 ? '' : 's'}`
export const cacheShare = ({ tokens }: Recap) => tokens.input + tokens.cache_read > 0 ? tokens.cache_read / (tokens.input + tokens.cache_read) : null

export function ModelBars({ models, total }: { models: { model: string; tokens: number }[]; total: number }) {
  return (
    <ol className="model-bars">
      {models.map((item) => (
        <li key={item.model}>
          <span>{item.model}</span><strong>{formatNumber(item.tokens)}<small>{percent(total ? item.tokens / total : 0)}</small></strong>
          <i style={{ width: `${models[0]!.tokens ? item.tokens / models[0]!.tokens * 100 : 0}%` }} />
        </li>
      ))}
    </ol>
  )
}

export function RecapView({ recap }: { recap: Recap }) {
  const cached = cacheShare(recap)
  return (
    <>
      <dl className="recap-facts">
        <div className="lead"><dt>Tokens processed</dt><dd>{formatNumber(recap.tokens.total)}</dd></div>
        <div><dt>Active days</dt><dd>{recap.active_days}</dd></div>
        <div><dt>Longest streak</dt><dd>{plural(recap.longest_streak, 'day')}</dd></div>
        <div><dt>Input from cache</dt><dd>{percent(cached)}</dd></div>
        {recap.busiest_day && <div><dt>Busiest day</dt><dd>{formatNumber(recap.busiest_day.tokens)}<small>{formatDate(recap.busiest_day.day)}</small></dd></div>}
        {recap.tokens.harness_cost_micros != null && <div><dt>Reported cost</dt><dd>{formatMoneyMicros(recap.tokens.harness_cost_micros)}</dd></div>}
      </dl>
      <ActivityCalendar days={recap.days} from={recap.from} to={recap.to} />
      {!!recap.models?.length && <><h2 className="recap-heading">Models</h2><ModelBars models={recap.models} total={recap.tokens.total} /></>}
    </>
  )
}
